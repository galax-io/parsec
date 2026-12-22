package gatling_test

import (
	"reflect"
	"testing"

	"github.com/galax-io/parsec/gatling"
)

// checkError holds err to exactly want: that type itself, with nothing wrapped
// around it, those fields and that message.
func checkError(t *testing.T, err, want error, message string) {
	t.Helper()

	if !reflect.DeepEqual(err, want) {
		t.Fatalf("error = %#v, want %#v", err, want)
	}

	if got := err.Error(); got != message {
		t.Fatalf("Error() = %q, want %q", got, message)
	}
}

// TestDetectErrorIsExact pins all a caller sees of a refused head: the type,
// the bytes carried back, whether more could settle it, and the message.
func TestDetectErrorIsExact(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		head    string
		want    gatling.FormatError
		message string
	}{
		{
			name: "nothing", head: "",
			want: gatling.FormatError{Short: true},
			message: "gatling: not a Gatling simulation.log: 0 bytes is too few to tell, " +
				"and they are still a possible opening",
		},
		{
			name: "prefix of RUN", head: "RU",
			want: gatling.FormatError{Head: []byte("RU"), Short: true},
			message: "gatling: not a Gatling simulation.log: 2 bytes is too few to tell, " +
				"and they are still a possible opening",
		},
		{
			name: "prefix of ASSERTION", head: "ASSERT",
			want: gatling.FormatError{Head: []byte("ASSERT"), Short: true},
			message: "gatling: not a Gatling simulation.log: 6 bytes is too few to tell, " +
				"and they are still a possible opening",
		},
		{
			name: "prefix of the binary opening", head: "\x00\x00\x00\x00\x06",
			want: gatling.FormatError{Head: []byte("\x00\x00\x00\x00\x06"), Short: true},
			message: "gatling: not a Gatling simulation.log: 5 bytes is too few to tell, " +
				"and they are still a possible opening",
		},
		{
			name: "shorter than the window and no opening", head: "html",
			want:    gatling.FormatError{Head: []byte("html")},
			message: `gatling: not a Gatling simulation.log: found "html" at the start of the stream`,
		},
		{
			name: "longer than the window", head: "<html><head>",
			want:    gatling.FormatError{Head: []byte("<html><hea")},
			message: `gatling: not a Gatling simulation.log: found "<html><hea" at the start of the stream`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			format, err := gatling.Detect([]byte(tt.head))
			if format != gatling.FormatUnknown {
				t.Fatalf("Detect(%q) = %v, want %v", tt.head, format, gatling.FormatUnknown)
			}

			checkError(t, err, &tt.want, tt.message)
		})
	}
}

// TestPolicyApplyRefusalIsExact pins the two refusals Apply can return, the
// type and the message as well as the fields.
func TestPolicyApplyRefusalIsExact(t *testing.T) {
	t.Parallel()

	t.Run("below the range", func(t *testing.T) {
		t.Parallel()

		_, _, err := corpusPolicy.Apply(v(3, 10, 5))

		checkError(t, err, &gatling.VersionError{
			Found: "3.10.5", Version: v(3, 10, 5), Parsed: true, Min: v(3, 11, 5), Max: v(3, 12, 0),
		}, "gatling: version 3.10.5 is below the supported range 3.11.5 through 3.12.0")
	})

	t.Run("above the range, read strictly", func(t *testing.T) {
		t.Parallel()

		_, _, err := corpusPolicy.Apply(v(3, 13, 0), gatling.WithStrict())

		checkError(t, err, &gatling.UnverifiedError{
			Version: v(3, 13, 0), Min: v(3, 11, 5), Max: v(3, 12, 0),
		}, "gatling: version 3.13.0 is above the verified range 3.11.5 through 3.12.0: "+
			"no recording covers it, and this read is strict")
	})
}
