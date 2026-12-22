package gatling

import (
	"reflect"
	"testing"
)

// VerdictUnknown is one gate never returns, so no version reaches it through
// Apply. It is the zero Verdict, and it must refuse as VerdictRefused does.
func TestApplyVerdictRefuses(t *testing.T) {
	t.Parallel()

	p := Policy{Min: Version{Major: 3, Minor: 11, Patch: 5}, Max: Version{Major: 3, Minor: 12, Patch: 0}}
	// A version inside the range, so that only the verdict can refuse it, and
	// neither of its ends, so that an end reported in its place shows.
	found := Version{Major: 3, Minor: 11, Patch: 9}

	for _, given := range []Verdict{VerdictUnknown, VerdictRefused} {
		t.Run(given.String(), func(t *testing.T) {
			t.Parallel()

			verdict, warning, err := p.applyVerdict(given, found, readOptions{})

			if verdict != VerdictRefused || warning != (Warning{}) {
				t.Fatalf("verdict, warning = %v, %+v, want %v and no warning", verdict, warning, VerdictRefused)
			}

			// Compared whole and as returned: a wrapper around the refusal is
			// another type and another message to a caller.
			want := &VersionError{Found: "3.11.9", Version: found, Parsed: true, Min: p.Min, Max: p.Max}
			if !reflect.DeepEqual(err, want) {
				t.Fatalf("err = %#v, want %#v", err, want)
			}

			const message = "gatling: version 3.11.9 is below the supported range 3.11.5 through 3.12.0"
			if got := err.Error(); got != message {
				t.Fatalf("Error() = %q, want %q", got, message)
			}
		})
	}
}
