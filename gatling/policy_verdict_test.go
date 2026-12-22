package gatling

import (
	"errors"
	"testing"
)

// VerdictUnknown is one gate never returns, so no version reaches it through
// Apply. It is the zero Verdict, and it must refuse as VerdictRefused does.
func TestApplyVerdictRefuses(t *testing.T) {
	t.Parallel()

	p := Policy{Min: Version{Major: 3, Minor: 11, Patch: 5}, Max: Version{Major: 3, Minor: 12, Patch: 0}}
	// A version inside the range, so that only the verdict can refuse it.
	found := Version{Major: 3, Minor: 12, Patch: 0}

	for _, given := range []Verdict{VerdictUnknown, VerdictRefused} {
		t.Run(given.String(), func(t *testing.T) {
			t.Parallel()

			verdict, warning, err := p.applyVerdict(given, found, readOptions{})

			if verdict != VerdictRefused || warning != (Warning{}) {
				t.Fatalf("verdict, warning = %v, %+v, want %v and no warning", verdict, warning, VerdictRefused)
			}

			var versionErr *VersionError
			if !errors.As(err, &versionErr) {
				t.Fatalf("err = %v, want a *VersionError", err)
			}

			want := VersionError{Found: "3.12.0", Version: found, Parsed: true, Min: p.Min, Max: p.Max}
			if *versionErr != want {
				t.Fatalf("got %#v, want %#v", *versionErr, want)
			}
		})
	}
}
