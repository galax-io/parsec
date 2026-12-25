package simlog_test

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/simlog"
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

// A caller that reports the format gets it with the reader, from the one call,
// and the run is the one NewRunReader reads. The source can only be read
// forward, a byte at a time, so a byte lost to identification shows up here.
func TestOpenRunNamesTheFormat(t *testing.T) {
	t.Parallel()

	for _, log := range corpusLogs(t) {
		t.Run(filepath.Base(filepath.Dir(log)), func(t *testing.T) {
			t.Parallel()

			rd, format, err := simlog.OpenRun(iotest.OneByteReader(open(t, log)))
			if err != nil {
				t.Fatalf("OpenRun = _, _, %v", err)
			}

			if want := formatOf(t, log); format != want {
				t.Errorf("OpenRun = _, %v, nil; want %v", format, want)
			}

			want, err := simlog.NewRunReader(open(t, log))
			if err != nil {
				t.Fatalf("NewRunReader = _, %v", err)
			}

			if !reflect.DeepEqual(rd.Run(), want.Run()) {
				t.Errorf("Run() = %+v; NewRunReader reports %+v", rd.Run(), want.Run())
			}

			if !reflect.DeepEqual(items(t, rd), items(t, want)) {
				t.Error("the items differ from the ones NewRunReader yields")
			}
		})
	}
}

// The options reach the codec: without them a version newer than any recording
// opens with one warning, and under WithStrict it is refused. The format is
// named either way.
func TestOpenRunAppliesTheOptions(t *testing.T) {
	t.Parallel()

	logs := map[gatling.Format][]byte{
		gatling.FormatText:   withVersion(t, "3.12.0", "3.12.9"),
		gatling.FormatBinary: withVersion(t, "3.15.1", "3.99.1"),
	}

	for want, raw := range logs {
		t.Run(want.String(), func(t *testing.T) {
			t.Parallel()

			rd, format, err := simlog.OpenRun(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("OpenRun = _, _, %v; want it to open", err)
			}

			if format != want {
				t.Errorf("OpenRun = _, %v, nil; want %v", format, want)
			}

			if got := rd.Run().Warnings; len(got) != 1 {
				t.Errorf("Run().Warnings = %+v (%d); want exactly 1", got, len(got))
			}
		})

		t.Run(want.String()+" under strict", func(t *testing.T) {
			t.Parallel()

			rd, format, err := simlog.OpenRun(bytes.NewReader(raw), gatling.WithStrict())
			if !errors.As(err, new(*gatling.UnverifiedError)) {
				t.Errorf("OpenRun with WithStrict = _, _, %v; want a *gatling.UnverifiedError", err)
			}

			if rd != nil || format != want {
				t.Errorf("OpenRun with WithStrict = %v, %v, _; want nil, %v", rd, format, want)
			}
		})
	}
}

// refusal is a stream no reader comes from, and the format named beside it.
type refusal struct {
	name   string
	stream func() io.Reader
	want   gatling.Format
	// is reports whether the error is the one this case is about.
	is func(error) bool
}

// isA reports whether an error's chain holds an E.
func isA[E error](err error) bool {
	return errors.As(err, new(E))
}

// isStreamFailure reports whether an error comes from the source breaking.
func isStreamFailure(err error) bool {
	return errors.Is(err, errStream)
}

// refusals is every way opening can fail. A source is broken on each side of
// the ten bytes that identify a log.
func refusals(t *testing.T) []refusal {
	t.Helper()

	whole := func(raw []byte) func() io.Reader {
		return func() io.Reader { return bytes.NewReader(raw) }
	}

	brokenAfter := func(raw []byte, n int) func() io.Reader {
		return func() io.Reader { return io.MultiReader(bytes.NewReader(raw[:n]), iotest.ErrReader(errStream)) }
	}

	textRaw, binaryRaw := []byte(textLog("3.12.0")), corpusLog(t, "3.15.1")
	badLength := bytes.Clone(binaryRaw)
	copy(badLength[11:], "\xff\xff\xff\xff")

	return []refusal{
		{"a foreign file", whole([]byte("just some notes about the run\n")), gatling.FormatUnknown, isA[*gatling.FormatError]},
		{"an empty stream", whole(nil), gatling.FormatUnknown, isA[*gatling.FormatError]},
		{"a stream too short to tell", whole([]byte("RU")), gatling.FormatUnknown, isA[*gatling.FormatError]},
		{"text/broken at once", brokenAfter(textRaw, 0), gatling.FormatUnknown, isStreamFailure},
		{"text/broken after 9 bytes", brokenAfter(textRaw, 9), gatling.FormatUnknown, isStreamFailure},
		{"text/broken after 11 bytes", brokenAfter(textRaw, 11), gatling.FormatText, isStreamFailure},
		{"text/below the range", whole([]byte(textLog("3.9.0"))), gatling.FormatText, isA[*gatling.VersionError]},
		{"text/not a version", whole([]byte(textLog("3.x.0"))), gatling.FormatText, isA[*gatling.VersionError]},
		{"text/a header cut short", whole(textRaw[:20]), gatling.FormatText, isA[*gatling.TruncationError]},
		{"text/a damaged header", whole([]byte("RUN\tio.example.Sim\tsim\tnoon\t \t3.12.0\n")), gatling.FormatText, isA[*gatling.SyntaxError]},
		{"binary/broken after 9 bytes", brokenAfter(binaryRaw, 9), gatling.FormatUnknown, isStreamFailure},
		{"binary/broken after 11 bytes", brokenAfter(binaryRaw, 11), gatling.FormatBinary, isStreamFailure},
		{"binary/below the range", whole(withVersion(t, "3.15.1", "3.13.0")), gatling.FormatBinary, isA[*gatling.VersionError]},
		{"binary/not a version", whole(withVersion(t, "3.15.1", "3.15.x")), gatling.FormatBinary, isA[*gatling.VersionError]},
		{"binary/a header cut short", whole(binaryRaw[:20]), gatling.FormatBinary, isA[*gatling.TruncationError]},
		{"binary/a damaged header", whole(badLength), gatling.FormatBinary, isA[*gatling.SyntaxError]},
	}
}

// Beside a refusal the format says whether the log was identified, which the
// error does not: a source that broke early and one that broke inside the
// header fail with the same cause. The error itself is NewRunReader's.
func TestOpenRunSaysHowFarARefusalGot(t *testing.T) {
	t.Parallel()

	for _, tt := range refusals(t) {
		t.Run(strings.ReplaceAll(tt.name, " ", "_"), func(t *testing.T) {
			t.Parallel()

			rd, format, err := simlog.OpenRun(tt.stream())
			if rd != nil {
				t.Errorf("a reader (%T) came back beside the refusal; want nil", rd)
			}

			if format != tt.want {
				t.Errorf("OpenRun = _, %v, _; want %v", format, tt.want)
			}

			if !tt.is(err) {
				t.Errorf("err = %v (%T); not the refusal this case is about", err, err)
			}

			assertSameRefusal(t, tt.stream(), err)
		})
	}
}

// assertSameRefusal fails unless NewRunReader refuses the stream with an error
// of the same type and text, which answers to the same endings.
func assertSameRefusal(t *testing.T, stream io.Reader, got error) {
	t.Helper()

	_, want := simlog.NewRunReader(stream)
	if want == nil {
		t.Fatal("NewRunReader opened the stream; want a refusal to compare against")
	}

	if got == nil {
		t.Fatalf("OpenRun opened the stream; NewRunReader refuses it with %v", want)
	}

	if reflect.TypeOf(got) != reflect.TypeOf(want) || got.Error() != want.Error() {
		t.Errorf("err = %v (%T); NewRunReader refuses with %v (%T)", got, got, want, want)
	}

	for _, ending := range []error{io.EOF, model.ErrTruncated, model.ErrDamaged} {
		if errors.Is(got, ending) != errors.Is(want, ending) {
			t.Errorf("errors.Is(err, %v) = %t; it is %t for NewRunReader", ending, errors.Is(got, ending), errors.Is(want, ending))
		}
	}
}
