package text_test

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/text"
	"github.com/galax-io/parsec/model"
)

// decoderError reads a log through [text.Reader] to the error that ends it.
func decoderError(t *testing.T, log io.Reader) error {
	t.Helper()

	rd, err := text.NewReader(log)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	for {
		if _, err := rd.Next(); err != nil {
			return err
		}
	}
}

// The run is what the preamble and the run header of the log say, field for
// field.
func TestRunDescribesTheLogItWasOpenedOn(t *testing.T) {
	t.Parallel()

	log := "ASSERTION\tFIRST\nASSERTION\tSECOND\n" +
		"RUN\tio.example.CheckoutSimulation\tcheckoutsimulation\t1788379354534\tnightly soak\t3.11.5\n"

	rd, err := text.NewRunReader(strings.NewReader(log))
	if err != nil {
		t.Fatalf("NewRunReader: %v", err)
	}

	want := model.Run{
		ID:           "checkoutsimulation",
		Name:         "io.example.CheckoutSimulation",
		Description:  "nightly soak",
		Start:        time.Date(2026, time.September, 2, 20, 2, 34, 534_000_000, time.UTC),
		Tool:         "gatling",
		ToolVersion:  "3.11.5",
		Capabilities: text.Capabilities(),
		Assertions:   []string{"FIRST", "SECOND"},
	}

	if got := rd.Run(); !reflect.DeepEqual(got, want) {
		t.Errorf("Run() = %+v\nwant %+v", got, want)
	}
}

// NewRunReader gates the version as NewReader does: the same refusal with no
// reader, or a reading with one warning that names this codec's range.
func TestNewRunReaderGatesTheVersionAsNewReaderDoes(t *testing.T) {
	t.Parallel()

	logOf := func(version string) io.Reader {
		return strings.NewReader("RUN\tio.example.Sim\tsim\t1788379354534\t \t" + version + "\n")
	}

	refusals := []struct {
		name    string
		version string
		opts    []gatling.Option
	}{
		{name: "below the range", version: "3.10.0"},
		{name: "above the range under strict", version: "3.13.0", opts: []gatling.Option{gatling.WithStrict()}},
	}

	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, want := text.NewReader(logOf(tt.version), tt.opts...)
			rd, got := text.NewRunReader(logOf(tt.version), tt.opts...)

			if want == nil || rd != nil || reflect.TypeOf(got) != reflect.TypeOf(want) || got.Error() != want.Error() {
				t.Errorf("NewRunReader() = %v, %T %v; want no reader and NewReader's %T %v", rd, got, got, want, want)
			}
		})
	}

	t.Run("above the range", func(t *testing.T) {
		t.Parallel()

		rd, err := text.NewRunReader(logOf("3.13.0"))
		if err != nil {
			t.Fatalf("NewRunReader: %v", err)
		}

		oldest, newest := text.SupportedVersions()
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

	log := modelPreamble + "REQUEST\t\tGET /ok\t1788379356162\t1788379356173\tOK\t \n"
	errSource := errors.New("the source failed")

	tests := []struct {
		name  string
		open  func() io.Reader
		ended func(error) bool
	}{
		{
			name:  "clean end",
			open:  func() io.Reader { return strings.NewReader(log) },
			ended: func(err error) bool { return errors.Is(err, io.EOF) },
		},
		{
			name:  "cut short",
			open:  func() io.Reader { return strings.NewReader(log + "USER\ts\tSTART") },
			ended: func(err error) bool { return errors.As(err, new(*gatling.TruncationError)) },
		},
		{
			name:  "damaged",
			open:  func() io.Reader { return strings.NewReader(log + "NONSENSE\twhat\n") },
			ended: func(err error) bool { return errors.As(err, new(*gatling.SyntaxError)) },
		},
		{
			name:  "source failure",
			open:  func() io.Reader { return io.MultiReader(strings.NewReader(log), iotest.ErrReader(errSource)) },
			ended: func(err error) bool { return errors.Is(err, errSource) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			want := decoderError(t, tt.open())

			rd, err := text.NewRunReader(tt.open())
			if err != nil {
				t.Fatalf("NewRunReader: %v", err)
			}

			if first, err := rd.Next(); err != nil || first.Sample.Name != "GET /ok" {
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
