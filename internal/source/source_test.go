package source_test

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"testing"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/internal/source"
	"github.com/galax-io/parsec/model"
)

var errBroken = errors.New("transport closed")

const reading = "gatling: reading line 3"

// Whatever the cause, the error says where the read was and then what the
// source said, and the cause's own errors stay reachable.
func TestFailedNamesThePlaceAndKeepsTheCause(t *testing.T) {
	t.Parallel()

	pathErr := &fs.PathError{Op: "read", Path: "simulation.log", Err: io.EOF}

	tests := []struct {
		name  string
		cause error
		// reaches is an error of the cause that must still be found.
		reaches error
	}{
		{name: "a plain failure", cause: errBroken, reaches: errBroken},
		{name: "a failure beside io.EOF", cause: fmt.Errorf("%w: %w", errBroken, io.EOF), reaches: errBroken},
		{name: "a type holding io.EOF", cause: pathErr, reaches: pathErr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := source.Failed(reading, tt.cause)

			if got, want := err.Error(), reading+": "+tt.cause.Error(); got != want {
				t.Errorf("Error() = %q, want %q", got, want)
			}

			if !errors.Is(err, tt.reaches) {
				t.Errorf("errors.Is does not find %v in %v", tt.reaches, err)
			}
		})
	}

	var got *fs.PathError
	if err := source.Failed(reading, pathErr); !errors.As(err, &got) || got != pathErr {
		t.Errorf("errors.As finds %v, want the source's own %v", got, pathErr)
	}
}

// A failure of the source is never the clean end of a log.
func TestFailedHidesTheEndOfTheStream(t *testing.T) {
	t.Parallel()

	causes := map[string]error{
		"io.EOF":                  io.EOF,
		"wrapping io.EOF":         fmt.Errorf("upload aborted: %w", io.EOF),
		"io.EOF beside a failure": fmt.Errorf("%w: %w", errBroken, io.EOF),
		"a type holding io.EOF":   &fs.PathError{Op: "read", Path: "simulation.log", Err: io.EOF},
	}

	for name, cause := range causes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := source.Failed(reading, cause)

			if errors.Is(err, io.EOF) {
				t.Errorf("errors.Is(err, io.EOF) is true for %v", err)
			}

			if got, want := err.Error(), reading+": "+cause.Error(); got != want {
				t.Errorf("Error() = %q, want %q", got, want)
			}

			// A link that led to the cause would let a caller walk to io.EOF.
			if inner := errors.Unwrap(err); inner != nil {
				t.Errorf("errors.Unwrap(err) = %v, want nil", inner)
			}
		})
	}
}

// An error that holds no ending has nothing to hide, so it comes back as the
// value it was: a caller comparing it with == still finds it.
func TestUnmarkedReturnsAnErrorWithNoEndingAsItIs(t *testing.T) {
	t.Parallel()

	for _, err := range []error{errBroken, fmt.Errorf("proxy: %w", errBroken), io.ErrUnexpectedEOF} {
		if got := source.Unmarked(err); got != err { //nolint:errorlint // identity is the promise under test
			t.Errorf("Unmarked(%v) = %v, want the same value", err, got)
		}
	}
}

// Unmarked hides the end of the stream as Failed does, and adds no text.
func TestUnmarkedHidesTheEndOfTheStream(t *testing.T) {
	t.Parallel()

	cause := fmt.Errorf("%w: %w", errBroken, io.EOF)
	err := source.Unmarked(cause)

	if errors.Is(err, io.EOF) {
		t.Errorf("errors.Is(err, io.EOF) is true for %v", err)
	}

	if got, want := err.Error(), cause.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}

	if !errors.Is(err, errBroken) {
		t.Errorf("errors.Is does not find %v in %v", errBroken, err)
	}
}

// A source that is itself read through parsec fails with the ending of some
// other log. Whichever endings its error holds, and however deep, neither
// function lets one through; everything else in the error stays reachable.
func TestNoEndingSurvivesInASourceFailure(t *testing.T) {
	t.Parallel()

	cut := &gatling.TruncationError{Format: gatling.FormatBinary, Offset: 9, Dropped: 3}
	damaged := &gatling.SyntaxError{Format: gatling.FormatText, Line: 7}

	causes := map[string]error{
		"ErrTruncated":                 model.ErrTruncated,
		"wrapping ErrTruncated":        fmt.Errorf("proxy: %w", model.ErrTruncated),
		"ErrDamaged":                   model.ErrDamaged,
		"wrapping ErrDamaged":          fmt.Errorf("proxy: %w", model.ErrDamaged),
		"a TruncationError":            cut,
		"wrapping a TruncationError":   fmt.Errorf("proxy: %w", cut),
		"a SyntaxError":                damaged,
		"wrapping a SyntaxError":       fmt.Errorf("proxy: %w", damaged),
		"both marks and io.EOF":        fmt.Errorf("%w: %w: %w", model.ErrTruncated, model.ErrDamaged, io.EOF),
		"both types, beside a failure": fmt.Errorf("%w: %w: %w", errBroken, cut, damaged),
	}

	for name, cause := range causes {
		for via, err := range map[string]error{"Failed": source.Failed(reading, cause), "Unmarked": source.Unmarked(cause)} {
			t.Run(via+"/"+name, func(t *testing.T) {
				t.Parallel()

				for _, ending := range []error{io.EOF, model.ErrTruncated, model.ErrDamaged} {
					if errors.Is(err, ending) {
						t.Errorf("errors.Is(err, %q) is true for a source failure: %v", ending, err)
					}
				}

				want := cause.Error()
				if via == "Failed" {
					want = reading + ": " + want
				}

				if got := err.Error(); got != want {
					t.Errorf("Error() = %q, want %q", got, want)
				}

				if got, want := errors.Is(err, errBroken), errors.Is(cause, errBroken); got != want {
					t.Errorf("errors.Is(err, errBroken) = %v, want %v", got, want)
				}

				var gotCut, wantCut *gatling.TruncationError
				if errors.As(err, &gotCut) != errors.As(cause, &wantCut) || gotCut != wantCut {
					t.Errorf("errors.As finds the TruncationError %v, the cause holds %v", gotCut, wantCut)
				}

				var gotDamage, wantDamage *gatling.SyntaxError
				if errors.As(err, &gotDamage) != errors.As(cause, &wantDamage) || gotDamage != wantDamage {
					t.Errorf("errors.As finds the SyntaxError %v, the cause holds %v", gotDamage, wantDamage)
				}

				if inner := errors.Unwrap(err); inner != nil {
					t.Errorf("errors.Unwrap(err) = %v, want nil: it leads to the ending", inner)
				}
			})
		}
	}
}
