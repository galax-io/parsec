package simlog_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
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

// readsTo opens a stream and reads it to the error that ends it, the
// constructor's own or the one Next returned.
type readsTo func(io.Reader) error

// lastError reads rd to the error that ends it. It takes what a constructor
// returns, so a refusal to open is that error.
func lastError[T any, R interface{ Next() (T, error) }](rd R, err error) error {
	for err == nil {
		_, err = rd.Next()
	}

	return err
}

// brokenAt is one place a source can fail, and how parsec names that place.
type brokenAt struct {
	name string
	// at is how many bytes of the log arrive before the failure.
	at int
	// says is what the codec puts ahead of the cause.
	says string
}

// brokenLog is a recorded log, the places its source is broken at, and the
// constructors that read its format.
type brokenLog struct {
	format gatling.Format
	raw    []byte
	places []brokenAt
	codec  map[string]readsTo
}

// brokenLogs is one recording of each format. A source fails before the first
// byte, inside the run header past the bytes that identify the format, inside
// the last record, and after it.
func brokenLogs(t *testing.T) []brokenLog {
	t.Helper()

	textRaw, binaryRaw := corpusLog(t, "3.11.5"), corpusLog(t, "3.15.1")

	return []brokenLog{
		{
			format: gatling.FormatText,
			raw:    textRaw,
			places: []brokenAt{
				{name: "at the start", at: 0, says: "gatling: reading line 1"},
				{name: "inside the header", at: bytes.Index(textRaw, []byte("RUN\t")) + 10, says: "gatling: reading line 4"},
				{name: "inside a record", at: len(textRaw) - 3, says: "gatling: reading line 70"},
				{name: "between records", at: len(textRaw), says: "gatling: reading line 71"},
			},
			codec: map[string]readsTo{
				"text.NewReader":    func(r io.Reader) error { return lastError(text.NewReader(r)) },
				"text.NewRunReader": func(r io.Reader) error { return lastError(text.NewRunReader(r)) },
			},
		},
		{
			format: gatling.FormatBinary,
			raw:    binaryRaw,
			places: []brokenAt{
				{name: "at the start", at: 0, says: "gatling: byte 0: reading the run record"},
				{name: "inside the header", at: 20, says: "gatling: byte 20: reading the simulation class"},
				{name: "inside a record", at: len(binaryRaw) - 3, says: "gatling: byte 3949: reading a user event time"},
				{name: "between records", at: len(binaryRaw), says: "gatling: byte 3952: reading the next record"},
			},
			codec: map[string]readsTo{
				"binary.NewReader":    func(r io.Reader) error { return lastError(binary.NewReader(r)) },
				"binary.NewRunReader": func(r io.Reader) error { return lastError(binary.NewRunReader(r)) },
			},
		},
	}
}

func corpusLog(t *testing.T, version string) []byte {
	t.Helper()

	raw, err := os.ReadFile(repoPath("testdata", "corpus", "gatling", version, "simulation.log"))
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

// sourceFailure is a log whose source breaks at one place, read through one
// constructor.
type sourceFailure struct {
	name   string
	format gatling.Format
	// identifying says the source breaks before simlog has named the format.
	identifying bool
	// says is what parsec puts ahead of the cause.
	says string
	// cause is what the source returns, and read what the read returns for it.
	cause error
	read  func() error
}

// sourceFailures breaks the source of a log of each format at every place, with
// every cause, through every constructor that reads the format.
func sourceFailures(t *testing.T, causes map[string]error) []sourceFailure {
	t.Helper()

	var out []sourceFailure

	for _, log := range brokenLogs(t) {
		constructors := maps.Clone(log.codec)
		constructors["simlog.NewReader"] = func(r io.Reader) error { return lastError(simlog.NewReader(r)) }
		constructors["simlog.NewRunReader"] = func(r io.Reader) error { return lastError(simlog.NewRunReader(r)) }
		constructors["simlog.OpenRun"] = func(r io.Reader) error { return lastError(openRun(r)) }

		for constructor, read := range constructors {
			_, isCodec := log.codec[constructor]

			for _, place := range log.places {
				identifying, says := !isCodec && place.at == 0, place.says
				if identifying {
					says = "gatling: reading the start of the stream"
				}

				for name, cause := range causes {
					out = append(out, sourceFailure{
						name:        fmt.Sprintf("%s/%s/%s/%s", log.format, constructor, place.name, name),
						format:      log.format,
						identifying: identifying,
						says:        says,
						cause:       cause,
						read: func() error {
							return read(io.MultiReader(bytes.NewReader(log.raw[:place.at]), iotest.ErrReader(cause)))
						},
					})
				}
			}
		}
	}

	return out
}

// errNestedSyntax and errNestedCut are what a source that is itself read through
// parsec fails with: the ending of some other log.
var (
	errNestedSyntax = &gatling.SyntaxError{Format: gatling.FormatText, Line: 7, Expected: "a record", Found: "noise"}
	errNestedCut    = &gatling.TruncationError{Format: gatling.FormatBinary, Offset: 9, Expected: "a name", Dropped: 3}
)

// markedCauses is every way a source's own error can hold an ending: the three
// values, the two types that answer to one, each bare and wrapped, and several
// at once.
func markedCauses() map[string]error {
	endings := map[string]error{
		"io.EOF":             io.EOF,
		"ErrTruncated":       model.ErrTruncated,
		"ErrDamaged":         model.ErrDamaged,
		"a TruncationError":  errNestedCut,
		"a SyntaxError":      errNestedSyntax,
		"both marks":         fmt.Errorf("%w: %w", model.ErrTruncated, model.ErrDamaged),
		"both types":         fmt.Errorf("%w: %w", errNestedCut, errNestedSyntax),
		"a cut and io.EOF":   fmt.Errorf("%w: %w", errNestedCut, io.EOF),
		"damage and io.EOF":  fmt.Errorf("%w: %w", errNestedSyntax, io.EOF),
		"marks and io.EOF":   fmt.Errorf("%w: %w: %w", model.ErrTruncated, model.ErrDamaged, io.EOF),
		"a mark in its type": fmt.Errorf("%w: %w", errNestedCut, model.ErrDamaged),
	}

	causes := make(map[string]error, 2*len(endings))
	for name, err := range endings {
		causes[name] = err
		causes["wrapping "+name] = fmt.Errorf("upload aborted: %w", err)
	}

	// A bare io.EOF is not a failure: it is how a source says it is over.
	delete(causes, "io.EOF")

	return causes
}

// isMark reports whether err is itself one of the two marks. A source failure
// hides that value and nothing else a caller could look for.
func isMark(err error) bool {
	return err == model.ErrTruncated || err == model.ErrDamaged //nolint:errorlint // the value itself, not what wraps it
}

// A failure of the source says nothing about the log, whatever the source's own
// error holds: it is not the clean end, not a log cut short, and not damage
// found in the log.
func TestASourceFailureCarriesNoEnding(t *testing.T) {
	t.Parallel()

	causes := markedCauses()
	causes["bufio.ErrBufferFull"] = bufio.ErrBufferFull
	causes["wrapping bufio.ErrBufferFull"] = fmt.Errorf("upload aborted: %w", bufio.ErrBufferFull)

	for name, cause := range markedCauses() {
		causes["bufio.ErrBufferFull and "+name] = fmt.Errorf("%w: %w", bufio.ErrBufferFull, cause)
	}

	for _, f := range sourceFailures(t, causes) {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()

			err := f.read()

			assertMarks(t, err, nil)

			if !isMark(f.cause) && !errors.Is(err, f.cause) {
				t.Errorf("the cause is not reachable through the error: %v", err)
			}

			if !errors.As(f.cause, new(*gatling.SyntaxError)) && errors.As(err, new(*gatling.SyntaxError)) {
				t.Errorf("a source failure is reported as damage in the log: %v", err)
			}

			if !errors.As(f.cause, new(*gatling.TruncationError)) && errors.As(err, new(*gatling.TruncationError)) {
				t.Errorf("a source failure is reported as a log cut short: %v", err)
			}
		})
	}
}

// What a source failure says, and what it lets a caller reach, is the contract
// of v0.1.0: the place, then the cause's own text, with every error of the cause
// still found by errors.Is and errors.As.
//
// The text codec leaves the place out when the cause holds a SyntaxError, which
// names a line of its own.
func TestASourceFailureKeepsItsText(t *testing.T) {
	t.Parallel()

	causes := markedCauses()
	causes["a plain failure"] = errStream

	for _, f := range sourceFailures(t, causes) {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()

			err := f.read()

			var wantSyntax, gotSyntax *gatling.SyntaxError

			holdsSyntax := errors.As(f.cause, &wantSyntax)

			want := f.says + ": " + f.cause.Error()
			if holdsSyntax && f.format == gatling.FormatText && !f.identifying {
				want = f.cause.Error()
			}

			if got := err.Error(); got != want {
				t.Errorf("Error() = %q\nwant      %q", got, want)
			}

			if !isMark(f.cause) && !errors.Is(err, f.cause) {
				t.Errorf("the cause is not reachable through the error: %v", err)
			}

			if errors.As(err, &gotSyntax) != holdsSyntax || gotSyntax != wantSyntax {
				t.Errorf("errors.As finds the SyntaxError %v, the cause holds %v", gotSyntax, wantSyntax)
			}

			var wantCut, gotCut *gatling.TruncationError
			if errors.As(err, &gotCut) != errors.As(f.cause, &wantCut) || gotCut != wantCut {
				t.Errorf("errors.As finds the TruncationError %v, the cause holds %v", gotCut, wantCut)
			}
		})
	}
}

// Every reader of a Gatling run is a [model.RunReader] as it stands, and so is a
// consumer's own implementation of [simlog.RunReader].
var (
	_ model.RunReader  = simlog.RunReader(nil)
	_ model.RunReader  = (*text.RunReader)(nil)
	_ model.RunReader  = (*binary.RunReader)(nil)
	_ simlog.RunReader = consumersDouble{}
	_ model.RunReader  = consumersDouble{}
)

type consumersDouble struct{}

func (consumersDouble) Run() model.Run            { return model.Run{} }
func (consumersDouble) Next() (model.Item, error) { return model.Item{}, io.EOF }

// A refusal to open is not an ending: nothing was read, so there is no run that
// ended one way or another.
func TestARefusalIsNotAnEnding(t *testing.T) {
	t.Parallel()

	throughSimlog := func(r io.Reader, opts ...gatling.Option) error { return lastError(simlog.NewRunReader(r, opts...)) }
	throughText := func(r io.Reader, opts ...gatling.Option) error { return lastError(text.NewRunReader(r, opts...)) }
	throughBinary := func(r io.Reader, opts ...gatling.Option) error { return lastError(binary.NewRunReader(r, opts...)) }

	tests := []struct {
		name string
		open func(io.Reader, ...gatling.Option) error
		log  string
		opts []gatling.Option
		is   func(error) bool
	}{
		{
			name: "not a Gatling log", open: throughSimlog, log: "just some notes about the run\n",
			is: func(err error) bool { return errors.As(err, new(*gatling.FormatError)) },
		},
		{
			name: "too short to tell", open: throughSimlog, log: "RU",
			is: func(err error) bool { return errors.As(err, new(*gatling.FormatError)) },
		},
		{
			name: "an empty stream", open: throughSimlog, log: "",
			is: func(err error) bool { return errors.As(err, new(*gatling.FormatError)) },
		},
		{
			name: "a version below the range", open: throughSimlog, log: textLog("3.9.0"),
			is: func(err error) bool { return errors.As(err, new(*gatling.VersionError)) },
		},
		{
			name: "a version above the range, strict", open: throughSimlog, log: textLog("3.13.0"),
			opts: []gatling.Option{gatling.WithStrict()},
			is:   func(err error) bool { return errors.As(err, new(*gatling.UnverifiedError)) },
		},
		{
			name: "a binary log through the text codec", open: throughText, log: string(corpusLog(t, "3.15.1")),
			is: func(err error) bool { return errors.As(err, new(*gatling.UnsupportedFormatError)) },
		},
		{
			name: "a text log through the binary codec", open: throughBinary, log: string(corpusLog(t, "3.11.5")),
			is: func(err error) bool { return errors.As(err, new(*gatling.UnsupportedFormatError)) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.open(strings.NewReader(tt.log), tt.opts...)
			if !tt.is(err) {
				t.Fatalf("err = %v (%T); not the refusal this case is about", err, err)
			}

			assertMarks(t, err, nil)
		})
	}
}

// assertMarks fails unless err matches want and no other ending. A nil want is
// an error that marks none.
func assertMarks(t *testing.T, err, want error) {
	t.Helper()

	for _, mark := range []error{io.EOF, model.ErrTruncated, model.ErrDamaged} {
		if got, isWanted := errors.Is(err, mark), mark == want; got != isWanted { //nolint:errorlint // which mark is wanted, not what an error wraps
			t.Errorf("errors.Is(err, %q) = %v, want %v; err is %v", mark, got, isWanted, err)
		}
	}
}

// A Gatling reader promises more than [model.RunReader] asks: the run is
// complete before the first item, and reading on changes nothing in it.
func TestAGatlingRunIsCompleteBeforeItsFirstItem(t *testing.T) {
	t.Parallel()

	for _, log := range corpusLogs(t) {
		version := filepath.Base(filepath.Dir(log))

		t.Run(version, func(t *testing.T) {
			t.Parallel()

			rd, err := simlog.NewRunReader(open(t, log))
			if err != nil {
				t.Fatalf("NewRunReader: %v", err)
			}

			before := rd.Run()
			if before.ToolVersion != version || before.ID == "" || before.Start.IsZero() {
				t.Fatalf("Run() before the first item = %+v; want the run of Gatling %s described", before, version)
			}

			if n := len(items(t, rd)); n == 0 {
				t.Fatal("the log yielded no items, so reading it proved nothing")
			}

			if after := rd.Run(); !reflect.DeepEqual(after, before) {
				t.Fatalf("Run() after the end = %+v\nbefore the first item   %+v", after, before)
			}
		})
	}
}

// otherTool is a run recorded by a tool that is not Gatling, whose artefact
// names the version only after the first item. No such decoder exists here yet,
// so there is no real one to read through.
type otherTool struct {
	run  model.Run
	left int
	end  error
}

const otherToolVersion = "2.1.0"

func (o *otherTool) Run() model.Run { return o.run }

func (o *otherTool) Next() (model.Item, error) {
	if o.left == 0 {
		return model.Item{}, o.end
	}

	o.left--
	o.run.ToolVersion = otherToolVersion

	return model.Item{Kind: model.ItemSample}, nil
}

func TestOneLoopReadsAnotherTool(t *testing.T) {
	t.Parallel()

	const recorded = 3

	tests := []struct {
		ending string
		err    error
	}{
		{ending: cleanEnd, err: io.EOF},
		{ending: truncation, err: fmt.Errorf("othertool: line 4: %w", model.ErrTruncated)},
		{ending: damage, err: fmt.Errorf("othertool: line 4: %w", model.ErrDamaged)},
		{ending: sourceFailed, err: errStream},
	}

	for _, tt := range tests {
		t.Run(tt.ending, func(t *testing.T) {
			t.Parallel()

			rd := &otherTool{run: model.Run{Tool: "othertool"}, left: recorded, end: tt.err}
			if got := rd.Run().ToolVersion; got != "" {
				t.Fatalf("the run names version %q before anything was read, so completing it proves nothing", got)
			}

			n, ending, err := readToEnd(rd)
			if n != recorded || ending != tt.ending {
				t.Fatalf("readToEnd = %d items, %s (%v); want %d, %s", n, ending, err, recorded, tt.ending)
			}

			if got := rd.Run(); got.Tool != "othertool" || got.ToolVersion != otherToolVersion {
				t.Errorf("Run() after the end = %+v; want the whole description", got)
			}

			if _, again := rd.Next(); again != err { //nolint:errorlint // the same value is the promise under test
				t.Errorf("a later Next returned %v, want the same %v", again, err)
			}
		})
	}
}

// endedLog is one recording made to end one of the four ways.
type endedLog struct {
	ending string
	// mark is what the error must match, and nil for a source failure.
	mark error
	log  func() io.Reader
	// lost is how many of the recording's records the ending costs.
	lost int
}

// endedLogs ends the log at path every way a read can end. The corpus stays as
// it was recorded: what is cut or added is cut or added in memory.
func endedLogs(t *testing.T, path string) []endedLog {
	t.Helper()

	raw, err := os.ReadFile(path) //nolint:gosec // a corpus path from the test's own glob
	if err != nil {
		t.Fatal(err)
	}

	// Bytes that begin no record of the format.
	noise := []byte("NOISE\there\n")
	if formatOf(t, path) == gatling.FormatBinary {
		noise = []byte{0xFF}
	}

	cut := raw[:len(raw)-3]

	return []endedLog{
		{ending: cleanEnd, mark: io.EOF, log: func() io.Reader { return bytes.NewReader(raw) }},
		{ending: truncation, mark: model.ErrTruncated, log: func() io.Reader { return bytes.NewReader(cut) }, lost: 1},
		{ending: damage, mark: model.ErrDamaged, log: func() io.Reader { return bytes.NewReader(slices.Concat(raw, noise)) }},
		{
			ending: sourceFailed, lost: 1,
			log: func() io.Reader { return io.MultiReader(bytes.NewReader(cut), iotest.ErrReader(errStream)) },
		},
	}
}

// headerEnding is a log that ends inside its run header.
type headerEnding struct {
	name   string
	format gatling.Format
	log    []byte
	mark   error
}

// headerEndings cuts and damages the header of a log of each format, past the
// bytes that identify it.
//
// The damaged text header has a word where the run start, a number, belongs. The
// damaged binary one has a negative length of the simulation class, which follows
// the kind byte and the version: a length, six characters and an encoding marker.
func headerEndings(t *testing.T) []headerEnding {
	t.Helper()

	textRaw, binaryRaw := corpusLog(t, "3.11.5"), corpusLog(t, "3.15.1")

	noStart := bytes.Replace(textRaw, []byte("\t1788379664977\t"), []byte("\tyesterday\t"), 1)

	const classLength = 1 + 4 + len("3.15.1") + 1

	noClass := slices.Concat(binaryRaw[:classLength], []byte{0xFF, 0xFF, 0xFF, 0xFF}, binaryRaw[classLength+4:])

	return []headerEnding{
		{name: "text/" + truncation, format: gatling.FormatText, log: textRaw[:bytes.Index(textRaw, []byte("RUN\t"))+10], mark: model.ErrTruncated},
		{name: "text/" + damage, format: gatling.FormatText, log: noStart, mark: model.ErrDamaged},
		{name: "binary/" + truncation, format: gatling.FormatBinary, log: binaryRaw[:20], mark: model.ErrTruncated},
		{name: "binary/" + damage, format: gatling.FormatBinary, log: noClass, mark: model.ErrDamaged},
	}
}

// One loop, written against the model alone, names how the read of any Gatling
// log ended.
//
// A log that ends inside its header is marked as it would be further in: the
// format was known, and what failed was the log. There is no reader, so there
// is no beginning of a run to use either.
func TestOneLoopNamesEveryEnding(t *testing.T) {
	t.Parallel()

	for _, path := range corpusLogs(t) {
		whole, err := simlog.NewRunReader(open(t, path))
		if err != nil {
			t.Fatalf("NewRunReader: %v", err)
		}

		recorded := len(items(t, whole))

		for _, tt := range endedLogs(t, path) {
			t.Run(filepath.Base(filepath.Dir(path))+"/"+tt.ending, func(t *testing.T) {
				t.Parallel()

				rd, err := simlog.NewRunReader(tt.log())
				if err != nil {
					t.Fatalf("NewRunReader: %v", err)
				}

				n, ending, err := readToEnd(rd)
				if want := recorded - tt.lost; n != want || ending != tt.ending {
					t.Errorf("readToEnd = %d items, %s; want %d, %s", n, ending, want, tt.ending)
				}

				assertMarks(t, err, tt.mark)

				if _, again := rd.Next(); again != err { //nolint:errorlint // the same value is the promise under test
					t.Errorf("a later Next returned %v, want the same %v", again, err)
				}
			})
		}
	}

	for _, tt := range headerEndings(t) {
		t.Run("inside the header/"+tt.name, func(t *testing.T) {
			t.Parallel()

			rd, err := simlog.NewRunReader(bytes.NewReader(tt.log))
			if err == nil || rd != nil {
				t.Fatalf("NewRunReader = %v, %v; want no reader and an error", rd, err)
			}

			assertMarks(t, err, tt.mark)
		})
	}
}

// The wire-facing readers end the same four ways, and answer the same.
func TestRecordReadersCarryTheSameMarks(t *testing.T) {
	t.Parallel()

	for _, path := range corpusLogs(t) {
		whole, err := simlog.NewReader(open(t, path))
		if err != nil {
			t.Fatalf("NewReader: %v", err)
		}

		recorded := len(records(t, whole))

		for _, tt := range endedLogs(t, path) {
			t.Run(filepath.Base(filepath.Dir(path))+"/"+tt.ending, func(t *testing.T) {
				t.Parallel()

				rd, err := simlog.NewReader(tt.log())
				if err != nil {
					t.Fatalf("NewReader: %v", err)
				}

				n := 0
				for _, err = rd.Next(); err == nil; _, err = rd.Next() {
					n++
				}

				if want := recorded - tt.lost; n != want {
					t.Errorf("%d records were delivered, want %d", n, want)
				}

				assertMarks(t, err, tt.mark)

				if _, again := rd.Next(); again != err { //nolint:errorlint // the same value is the promise under test
					t.Errorf("a later Next returned %v, want the same %v", again, err)
				}
			})
		}
	}
}
