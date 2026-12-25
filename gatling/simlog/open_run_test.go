package simlog_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/binary"
	"github.com/galax-io/parsec/gatling/simlog"
	"github.com/galax-io/parsec/gatling/text"
	"github.com/galax-io/parsec/model"
)

// openRun is simlog.OpenRun without the format, for the tests that hold every
// constructor to one answer.
func openRun(r io.Reader, opts ...gatling.Option) (simlog.RunReader, error) {
	rd, _, err := simlog.OpenRun(r, opts...)

	return rd, err
}

// withVersion returns a recorded log whose header claims another version of the
// same length, so that everything around the version stays as Gatling wrote it.
func withVersion(t *testing.T, recorded, claimed string) []byte {
	t.Helper()

	raw := corpusLog(t, recorded)
	if len(recorded) != len(claimed) || !bytes.Contains(raw, []byte(recorded)) {
		t.Fatalf("cannot put %s in place of %s", claimed, recorded)
	}

	return bytes.Replace(raw, []byte(recorded), []byte(claimed), 1)
}

// codecRun opens a log through the codec of its format, and not through simlog.
func codecRun(format gatling.Format, raw []byte) (simlog.RunReader, error) {
	if format == gatling.FormatBinary {
		return binary.NewRunReader(bytes.NewReader(raw))
	}

	return text.NewRunReader(bytes.NewReader(raw))
}

// A caller that reports the format gets it with the reader, from the one call,
// and the run is the one the log's own codec reads. The source can only be read
// forward, a byte at a time, so a byte lost to identification shows up here.
// Strictness changes nothing for a version the corpus covers.
func TestOpenRunNamesTheFormat(t *testing.T) {
	t.Parallel()

	options := map[string][]gatling.Option{
		"by default":   nil,
		"under strict": {gatling.WithStrict()},
	}

	for _, log := range corpusLogs(t) {
		for name, opts := range options {
			t.Run(filepath.Base(filepath.Dir(log))+" "+name, func(t *testing.T) {
				t.Parallel()

				rd, format, err := simlog.OpenRun(iotest.OneByteReader(open(t, log)), opts...)
				if err != nil {
					t.Fatalf("OpenRun = _, _, %v", err)
				}

				if want := formatOf(t, log); format != want {
					t.Errorf("OpenRun = _, %v, nil; want %v", format, want)
				}

				codec, err := runCodecFor(t, log)
				if err != nil {
					t.Fatalf("the codec refused the log: %v", err)
				}

				if !reflect.DeepEqual(rd.Run(), codec.Run()) {
					t.Errorf("Run() = %+v; the codec reports %+v", rd.Run(), codec.Run())
				}

				assertSameItems(t, items(t, rd), items(t, codec))
			})
		}
	}
}

// Without options a version newer than any recording opens, and the run carries
// the codec's one warning about it. Under WithStrict it is one of the refusals
// below.
func TestOpenRunWarnsAboutANewerVersion(t *testing.T) {
	t.Parallel()

	for want, raw := range newerLogs(t) {
		t.Run(want.String(), func(t *testing.T) {
			t.Parallel()

			rd, format, err := simlog.OpenRun(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("OpenRun = _, _, %v; want it to open", err)
			}

			if format != want {
				t.Errorf("OpenRun = _, %v, nil; want %v", format, want)
			}

			codec, err := codecRun(want, raw)
			if err != nil {
				t.Fatalf("the codec refused the log: %v", err)
			}

			if got := rd.Run(); len(got.Warnings) != 1 || !reflect.DeepEqual(got, codec.Run()) {
				t.Errorf("Run() = %+v; want the codec's, with one warning: %+v", got, codec.Run())
			}

			assertSameItems(t, items(t, rd), items(t, codec))
		})
	}
}

// assertSameItems fails at the first item that is not the codec's, and when
// there is nothing to compare.
func assertSameItems(t *testing.T, got, want []model.Item) {
	t.Helper()

	if len(got) == 0 || len(got) != len(want) {
		t.Fatalf("read %d items; the codec yields %d", len(got), len(want))
	}

	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Fatalf("item %d = %+v; the codec yields %+v", i, got[i], want[i])
		}
	}
}

// newerLogs is a log of each format from a version newer than any recording.
func newerLogs(t *testing.T) map[gatling.Format][]byte {
	t.Helper()

	return map[gatling.Format][]byte{
		gatling.FormatText:   withVersion(t, "3.12.0", "3.12.9"),
		gatling.FormatBinary: withVersion(t, "3.15.1", "3.99.1"),
	}
}

// refusal is a stream no reader comes from, and the format named beside it.
type refusal struct {
	name   string
	stream func() io.Reader
	opts   []gatling.Option
	want   gatling.Format
	// is reports whether the error is the one this case is about.
	is func(error) bool
}

// isA reports whether an error's chain holds an E.
func isA[E error](err error) bool {
	return errors.As(err, new(E))
}

// isNoProgress reports whether an error comes from a source that stalled.
func isNoProgress(err error) bool {
	return errors.Is(err, io.ErrNoProgress)
}

// whole is a source that yields raw and ends.
func whole(raw []byte) func() io.Reader {
	return func() io.Reader { return bytes.NewReader(raw) }
}

// refusedLogs is every log opening refuses, identified or not.
func refusedLogs(t *testing.T) []refusal {
	t.Helper()

	strict := []gatling.Option{gatling.WithStrict()}
	newer := newerLogs(t)

	textOld, binaryOld := []byte(textLog("3.9.0")), withVersion(t, "3.15.1", "3.13.0")

	refused := []refusal{
		{"a foreign file", whole([]byte("just some notes about the run\n")), nil, gatling.FormatUnknown, isA[*gatling.FormatError]},
		{"an empty stream", whole(nil), nil, gatling.FormatUnknown, isA[*gatling.FormatError]},
		{"a stream too short to tell", whole([]byte("RU")), nil, gatling.FormatUnknown, isA[*gatling.FormatError]},
		{"a stalled stream", func() io.Reader { return stalledReader{} }, nil, gatling.FormatUnknown, isNoProgress},
		{"text/below the range", whole(textOld), nil, gatling.FormatText, isA[*gatling.VersionError]},
		{"text/below the range under strict", whole(textOld), strict, gatling.FormatText, isA[*gatling.VersionError]},
		{"text/newer under strict", whole(newer[gatling.FormatText]), strict, gatling.FormatText, isA[*gatling.UnverifiedError]},
		{"text/not a version", whole([]byte(textLog("3.x.0"))), nil, gatling.FormatText, isA[*gatling.VersionError]},
		{"binary/below the range", whole(binaryOld), nil, gatling.FormatBinary, isA[*gatling.VersionError]},
		{"binary/below the range under strict", whole(binaryOld), strict, gatling.FormatBinary, isA[*gatling.VersionError]},
		{"binary/newer under strict", whole(newer[gatling.FormatBinary]), strict, gatling.FormatBinary, isA[*gatling.UnverifiedError]},
		{"binary/not a version", whole(withVersion(t, "3.15.1", "3.15.x")), nil, gatling.FormatBinary, isA[*gatling.VersionError]},
	}

	for _, header := range headerEndings(t) {
		format := gatling.FormatText
		if strings.HasPrefix(header.name, gatling.FormatBinary.String()) {
			format = gatling.FormatBinary
		}

		marked := func(err error) bool { return errors.Is(err, header.mark) }
		refused = append(refused, refusal{header.name + " in the header", whole(header.log), nil, format, marked})
	}

	return refused
}

// brokenSources is a log of each format whose source fails on each side of the
// bytes that identify it, with each kind of cause a source returns.
func brokenSources(t *testing.T) []refusal {
	t.Helper()

	logs := map[gatling.Format][]byte{
		gatling.FormatText:   []byte(textLog("3.12.0")),
		gatling.FormatBinary: corpusLog(t, "3.15.1"),
	}

	causes := map[string]error{
		"a plain failure":           errStream,
		"io.ErrUnexpectedEOF":       io.ErrUnexpectedEOF,
		"a failure wrapping io.EOF": fmt.Errorf("upload aborted: %w", io.EOF),
		"a failure wrapping a mark": fmt.Errorf("upload aborted: %w", model.ErrTruncated),
	}

	var out []refusal

	for format, raw := range logs {
		for name, cause := range causes {
			failed := func(err error) bool {
				return errors.Is(err, cause) && !errors.Is(err, io.EOF) && !errors.Is(err, model.ErrTruncated)
			}
			brokenAfter := func(n int) func() io.Reader {
				return func() io.Reader { return io.MultiReader(bytes.NewReader(raw[:n]), iotest.ErrReader(cause)) }
			}
			beside := func() io.Reader {
				return iotest.DataErrReader(io.MultiReader(bytes.NewReader(raw[:gatling.DetectSize]), iotest.ErrReader(cause)))
			}

			out = append(out,
				refusal{format.String() + "/at once/" + name, brokenAfter(0), nil, gatling.FormatUnknown, failed},
				refusal{format.String() + "/a byte short/" + name, brokenAfter(gatling.DetectSize - 1), nil, gatling.FormatUnknown, failed},
				refusal{format.String() + "/beside the last byte/" + name, beside, nil, gatling.FormatUnknown, failed},
				refusal{format.String() + "/right after/" + name, brokenAfter(gatling.DetectSize), nil, format, failed},
			)
		}
	}

	return out
}

// Beside a refusal the format says whether the log was identified, which the
// error does not: a source that broke early and one that broke inside the
// header fail with the same cause. The error itself is the one NewRunReader
// returns, and NewReader, which opens a log by its own path.
func TestOpenRunSaysHowFarARefusalGot(t *testing.T) {
	t.Parallel()

	for _, tt := range slices.Concat(refusedLogs(t), brokenSources(t)) {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rd, format, err := simlog.OpenRun(tt.stream(), tt.opts...)
			if err == nil {
				t.Fatal("OpenRun opened the stream; want a refusal")
			}

			if rd != nil {
				t.Errorf("a reader (%T) came back beside the refusal; want nil", rd)
			}

			if format != tt.want {
				t.Errorf("OpenRun = _, %v, _; want %v", format, tt.want)
			}

			if !tt.is(err) {
				t.Errorf("err = %v (%T); not the refusal this case is about", err, err)
			}

			if _, want := simlog.NewReader(tt.stream(), tt.opts...); !reflect.DeepEqual(err, want) {
				t.Errorf("err = %v (%T); NewReader refuses with %v (%T)", err, err, want, want)
			}

			if _, want := simlog.NewRunReader(tt.stream(), tt.opts...); !reflect.DeepEqual(err, want) {
				t.Errorf("err = %v (%T); NewRunReader refuses with %v (%T)", err, err, want, want)
			}
		})
	}
}
