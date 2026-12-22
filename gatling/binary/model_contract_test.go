package binary_test

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/binary"
	"github.com/galax-io/parsec/model"
)

// decoderError reads a log through [binary.Reader] to the error that ends it.
func decoderError(t *testing.T, log io.Reader) error {
	t.Helper()

	rd, err := binary.NewReader(log)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	for {
		if _, err := rd.Next(); err != nil {
			return err
		}
	}
}

// The run is what the run record of the log says, field for field. The record
// is written out here because runRecord leaves the description empty.
func TestRunDescribesTheLogItWasOpenedOn(t *testing.T) {
	t.Parallel()

	w := (&builder{}).u8(0).str("3.15.1").str("io.example.CheckoutSimulation").i64(runStart).str("nightly soak")
	w.i32(1).str("scenario")
	w.i32(2)

	for _, payload := range []string{"first", "second"} {
		w.i32(length(len(payload)))
		w.b = append(w.b, payload...)
	}

	rd, err := binary.NewRunReader(bytes.NewReader(w.bytes()))
	if err != nil {
		t.Fatalf("NewRunReader: %v", err)
	}

	want := model.Run{
		ID:           "io.example.CheckoutSimulation",
		Name:         "io.example.CheckoutSimulation",
		Description:  "nightly soak",
		Start:        time.Date(2026, time.September, 6, 4, 48, 14, 356_000_000, time.UTC),
		Tool:         "gatling",
		ToolVersion:  "3.15.1",
		Capabilities: binary.Capabilities(),
		Assertions:   []string{"first", "second"},
	}

	if got := rd.Run(); !reflect.DeepEqual(got, want) {
		t.Errorf("Run() = %+v\nwant %+v", got, want)
	}
}

// The assertions of a returned run are the caller's own: overwriting one does
// not reach the next run the reader hands out.
func TestRunAssertionsAreTheCallersOwn(t *testing.T) {
	t.Parallel()

	log := (&builder{}).runRecord("3.15.1", []string{"scenario"}, []string{"first", "second"}).bytes()

	rd, err := binary.NewRunReader(bytes.NewReader(log))
	if err != nil {
		t.Fatalf("NewRunReader: %v", err)
	}

	rd.Run().Assertions[0] = "CLOBBERED"

	if got, want := rd.Run().Assertions, []string{"first", "second"}; !slices.Equal(got, want) {
		t.Errorf("Run().Assertions = %q after a caller overwrote one; want %q", got, want)
	}
}

// A run with nothing to warn about and no assertions says so with nil, so that
// a caller testing for nil and one testing the length agree.
func TestEmptyWarningsAndAssertionsAreBothNil(t *testing.T) {
	t.Parallel()

	log := (&builder{}).runRecord("3.15.1", []string{"scenario"}, nil).bytes()

	rd, err := binary.NewRunReader(bytes.NewReader(log))
	if err != nil {
		t.Fatalf("NewRunReader: %v", err)
	}

	if run := rd.Run(); run.Warnings != nil || run.Assertions != nil {
		t.Errorf("Run() warnings = %#v, assertions = %#v; want nil for both", run.Warnings, run.Assertions)
	}
}

// NewRunReader gates the version as NewReader does: the same refusal with no
// reader, or a reading with one warning that names this codec's range.
func TestNewRunReaderGatesTheVersionAsNewReaderDoes(t *testing.T) {
	t.Parallel()

	logOf := func(version string) io.Reader { return bytes.NewReader(minimal(version)) }

	refusals := []struct {
		name    string
		version string
		opts    []gatling.Option
	}{
		{name: "below the range", version: "3.0.0"},
		{name: "above the range under strict", version: "3.16.0", opts: []gatling.Option{gatling.WithStrict()}},
	}

	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, want := binary.NewReader(logOf(tt.version), tt.opts...)
			rd, got := binary.NewRunReader(logOf(tt.version), tt.opts...)

			if want == nil || rd != nil || reflect.TypeOf(got) != reflect.TypeOf(want) || got.Error() != want.Error() {
				t.Errorf("NewRunReader() = %v, %T %v; want no reader and NewReader's %T %v", rd, got, got, want, want)
			}
		})
	}

	t.Run("above the range", func(t *testing.T) {
		t.Parallel()

		rd, err := binary.NewRunReader(logOf("3.16.0"))
		if err != nil {
			t.Fatalf("NewRunReader: %v", err)
		}

		oldest, newest := binary.SupportedVersions()
		verified := oldest.String() + " through " + newest.String()

		if got := rd.Run().Warnings; len(got) != 1 || !strings.Contains(got[0].Reason, verified) {
			t.Errorf("Run().Warnings = %v; want one naming the range %s", got, verified)
		}
	})
}

// Next hands on the decoder's own error beside the zero item, and that same
// error ever after, however the read ended.
func TestNextReturnsTheZeroItemBesideAnError(t *testing.T) {
	t.Parallel()

	log := (&builder{}).runRecord("3.15.1", []string{"scenario"}, nil).request("GET /a", true).bytes()
	followedBy := func(kind byte) []byte { return append(slices.Clone(log), kind) }
	errSource := errors.New("the source failed")

	tests := []struct {
		name  string
		open  func() io.Reader
		ended func(error) bool
	}{
		{
			name:  "clean end",
			open:  func() io.Reader { return bytes.NewReader(log) },
			ended: func(err error) bool { return errors.Is(err, io.EOF) },
		},
		{
			name:  "cut short",
			open:  func() io.Reader { return bytes.NewReader(followedBy(1)) },
			ended: func(err error) bool { return errors.As(err, new(*gatling.TruncationError)) },
		},
		{
			name:  "damaged",
			open:  func() io.Reader { return bytes.NewReader(followedBy(99)) },
			ended: func(err error) bool { return errors.As(err, new(*gatling.SyntaxError)) },
		},
		{
			name:  "source failure",
			open:  func() io.Reader { return io.MultiReader(bytes.NewReader(log), iotest.ErrReader(errSource)) },
			ended: func(err error) bool { return errors.Is(err, errSource) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			want := decoderError(t, tt.open())

			rd, err := binary.NewRunReader(tt.open())
			if err != nil {
				t.Fatalf("NewRunReader: %v", err)
			}

			if first, err := rd.Next(); err != nil || first.Sample.Name != "GET /a" {
				t.Fatalf("the first Next() = %+v, %v; want the request", first, err)
			}

			item, got := rd.Next()
			again, repeated := rd.Next()

			if !tt.ended(got) || reflect.TypeOf(got) != reflect.TypeOf(want) || got.Error() != want.Error() {
				t.Fatalf("Next() error = %T %v; want the decoder's own %T %v", got, got, want, want)
			}

			if repeated != got { //nolint:errorlint // the contract is the same value again, not a chain that holds it
				t.Errorf("the next Next() error = %v; want the same value again", repeated)
			}

			if !reflect.DeepEqual(item, model.Item{}) || !reflect.DeepEqual(again, model.Item{}) {
				t.Errorf("items beside the error = %+v, %+v; want the zero item twice", item, again)
			}
		})
	}
}
