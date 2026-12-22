package text_test

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/internal/wire"
	"github.com/galax-io/parsec/gatling/text"
)

// userLine is an event record that decodes, written ahead of a broken one so
// that the line an error names is not simply the first after the header.
const userLine = "USER\tCorpus recording\tSTART\t1788379356165\n"

// recordError reads a log whose second event record is broken and returns the
// error that record raises.
func recordError(t *testing.T, header, record string) error {
	t.Helper()

	r, err := text.NewReader(strings.NewReader(header + userLine + record))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	if _, err := r.Next(); err != nil {
		t.Fatalf("Next over the intact record: %v", err)
	}

	_, err = r.Next()

	return err
}

// checkFieldError holds err to what a reader returns about a field it cannot
// read: a *gatling.SyntaxError itself, with nothing wrapped around it, saying
// which line, what was expected there and what was found.
func checkFieldError(t *testing.T, err error, line int, expected, found string) {
	t.Helper()

	var syntaxErr *gatling.SyntaxError
	if !errors.As(err, &syntaxErr) || reflect.TypeOf(err) != reflect.TypeFor[*gatling.SyntaxError]() {
		t.Fatalf("error = %v (%T), want a *gatling.SyntaxError itself", err, err)
	}

	want := gatling.SyntaxError{Format: gatling.FormatText, Line: line, Expected: expected, Found: found}
	if *syntaxErr != want {
		t.Fatalf("got %#v, want %#v", *syntaxErr, want)
	}

	message := "gatling: line " + strconv.Itoa(line) + ": expected " + expected + ", found " + found
	if got := err.Error(); got != message {
		t.Fatalf("Error() = %q, want %q", got, message)
	}
}

// TestFieldErrorTexts pins what the reader says about a time or a cumulated
// response time it cannot read, in every record that holds one.
func TestFieldErrorTexts(t *testing.T) {
	t.Parallel()

	places := []struct {
		name string
		// The broken field stands between the two halves of the record.
		before, after string
		expected      string
	}{
		{"user timestamp", "USER\tBrowse\tSTART\t", "\n", "an integer timestamp"},
		{"request start", "REQUEST\t\thome\t", "\t1788379356200\tOK\t \n", "an integer start"},
		{"request end", "REQUEST\t\thome\t1788379356180\t", "\tOK\t \n", "an integer end"},
		{"group start", "GROUP\touter\t", "\t1788379357700\t1520\tOK\n", "an integer start"},
		{"group end", "GROUP\touter\t1788379356180\t", "\t1520\tOK\n", "an integer end"},
		{"group cumulated", "GROUP\touter\t1788379356180\t1788379357700\t", "\tOK\n", "an integer cumulated response time"},
		{"error timestamp, strict", "ERROR\tboom\t", "\n", "an integer timestamp"},
	}

	broken := []struct {
		suffix, field, found string
	}{
		{"", "nope", `"nope"`},
		{", empty", "", `""`},
		{", wider than int64", "9223372036854775808", `"9223372036854775808"`},
		{", wider than int64, negative", "-9223372036854775809", `"-9223372036854775809"`},
	}

	for _, p := range places {
		for _, b := range broken {
			t.Run(p.name+b.suffix, func(t *testing.T) {
				t.Parallel()

				checkFieldError(t, recordError(t, headerLine, p.before+b.field+p.after), 3, p.expected, b.found)
			})
		}
	}

	// Above the covered range the timestamp is searched for from the end. When
	// no field reads as one, the error is about the last field.
	t.Run("error timestamp, lenient", func(t *testing.T) {
		t.Parallel()

		err := recordError(t, aboveRangeHeader, "ERROR\tboom\tnope\textra\n")

		checkFieldError(t, err, 3, "an integer timestamp", `"extra"`)
	})

	t.Run("long field", func(t *testing.T) {
		t.Parallel()

		err := recordError(t, headerLine, "USER\tBrowse\tSTART\t"+strings.Repeat("x", 100)+"\n")

		checkFieldError(t, err, 3, "an integer timestamp", `"`+strings.Repeat("x", 64)+`"`+"\u2026 (100 bytes)")
	})
}

// Above the covered range a field may follow the timestamp of an error record.
// A negative timestamp found there is an absent one, not an error.
func TestLenientErrorRecordWithAnAbsentTimestamp(t *testing.T) {
	t.Parallel()

	r, err := text.NewReader(strings.NewReader(aboveRangeHeader + "ERROR\tboom\t-1\textra\n"))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	got, err := r.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}

	if got.Kind != gatling.KindError || got.Message != "boom" || got.Timestamp != gatling.AbsentTimestamp {
		t.Fatalf("Next = %+v, want an error record saying boom at gatling.AbsentTimestamp", got)
	}
}

// TestRunStartErrorText pins what the reader says about a run start it refuses,
// and which starts it accepts on either side of the bounds.
func TestRunStartErrorText(t *testing.T) {
	t.Parallel()

	expected := "an epoch millisecond start no later than " + strconv.FormatInt(wire.MaxRunStart, 10)
	pastCeiling := strconv.FormatInt(wire.MaxRunStart+1, 10)

	// An assertion record ahead of the header puts the run record on line 2.
	log := func(start string) string {
		return "ASSERTION\tpayload\nRUN\tio.example.Sim\tsim\t" + start + "\t \t3.11.5\n"
	}

	refused := []struct {
		name, start, found string
	}{
		{"not a number", "nope", `"nope"`},
		{"empty", "", `""`},
		{"wider than int64", "9223372036854775808", `"9223372036854775808"`},
		{"negative", "-1", `"-1"`},
		{"one past the ceiling", pastCeiling, `"` + pastCeiling + `"`},
	}

	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := text.NewReader(strings.NewReader(log(tt.start)))

			checkFieldError(t, err, 2, expected, tt.found)
		})
	}

	accepted := []struct {
		name  string
		start int64
	}{
		{"zero is accepted", 0},
		{"the ceiling is accepted", wire.MaxRunStart},
	}

	for _, tt := range accepted {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, err := text.NewReader(strings.NewReader(log(strconv.FormatInt(tt.start, 10))))
			if err != nil {
				t.Fatalf("NewReader: %v", err)
			}

			if got := r.Header().Start; got != tt.start {
				t.Fatalf("Header().Start = %d, want %d", got, tt.start)
			}
		})
	}
}
