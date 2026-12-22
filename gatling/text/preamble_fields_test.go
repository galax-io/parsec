package text_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/text"
)

// withSurplusField returns a header line with one field more than a run record
// of the covered range has.
func withSurplusField(header string) string {
	return strings.TrimSuffix(header, "\n") + "\textra\n"
}

// checkOneWarning holds a read to exactly the warning raised for the release
// aboveRangeHeader names.
func checkOneWarning(t *testing.T, r *text.Reader) {
	t.Helper()

	oldest, newest := text.SupportedVersions()
	want := []gatling.Warning{{Version: ver(3, 13, 0), Min: oldest, Max: newest}}

	if got := r.Warnings(); !slices.Equal(got, want) {
		t.Fatalf("Warnings() = %v, want %v", got, want)
	}
}

// Inside the covered range the run record has an exact number of fields, and a
// surplus one is reported ahead of a surplus field on an earlier assertion.
func TestStrictPreambleRefusesASurplusRunField(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, assertion string
	}{
		{"surplus on the run record", "ASSERTION\tpayload\n"},
		{"surplus on an earlier assertion too", "ASSERTION\tpayload\textra\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := text.NewReader(strings.NewReader(tt.assertion + withSurplusField(headerLine)))

			var syntaxErr *gatling.SyntaxError
			if !errors.As(err, &syntaxErr) {
				t.Fatalf("NewReader = _, %v; want a *gatling.SyntaxError", err)
			}

			want := gatling.SyntaxError{Format: gatling.FormatText, Line: 2, Expected: "RUN with 6 fields", Found: "7 fields"}
			if *syntaxErr != want {
				t.Fatalf("got %#v, want %#v", *syntaxErr, want)
			}
		})
	}
}

// Above the covered range the field counts of the preamble are minimums.
func TestLenientPreambleAcceptsASurplusRunField(t *testing.T) {
	t.Parallel()

	r, err := text.NewReader(strings.NewReader(withSurplusField(aboveRangeHeader)))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	want := gatling.Header{
		SimulationClass: "io.galaxio.parsec.corpus.CorpusSimulation",
		RunID:           "corpussimulation",
		Start:           1788379354534,
		Version:         ver(3, 13, 0),
	}
	if got := r.Header(); got != want {
		t.Fatalf("Header() = %+v, want %+v", got, want)
	}

	checkOneWarning(t, r)
}

func TestLenientPreambleAcceptsASurplusAssertionField(t *testing.T) {
	t.Parallel()

	r, err := text.NewReader(strings.NewReader("ASSERTION\tpayload\textra\n" + aboveRangeHeader))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	if got, want := r.Assertions(), []string{"payload"}; !slices.Equal(got, want) {
		t.Fatalf("Assertions() = %q, want %q", got, want)
	}

	checkOneWarning(t, r)
}
