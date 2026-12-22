package binary_test

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"testing"

	"github.com/galax-io/parsec/gatling/binary"
	"github.com/galax-io/parsec/internal/source"
)

// TestSourceFailureBetweenRecordsIsExact pins what a caller is told when the
// source fails where the next record would begin: the byte it stopped at, what
// was being read and the source's own failure, with nothing added around them.
func TestSourceFailureBetweenRecordsIsExact(t *testing.T) {
	t.Parallel()

	log := minimal("3.15.1")
	broken := errors.New("transport closed")
	at := fmt.Sprintf("gatling: byte %d: reading the next record", len(log))

	tests := []struct {
		name    string
		cause   error
		message string
	}{
		{"a plain failure", broken, at + ": transport closed"},
		{"a failure wrapping io.EOF", fmt.Errorf("%w: %w", broken, io.EOF), at + ": transport closed: EOF"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rd, err := binary.NewReader(&failAfter{b: log, err: tt.cause})
			if err != nil {
				t.Fatalf("NewReader: %v", err)
			}

			_, err = rd.Next()
			if err == nil || err.Error() != tt.message {
				t.Fatalf("Next = _, %v; want %q", err, tt.message)
			}

			// Compared whole and as returned: a wrapper that keeps the message is
			// still another type to a caller.
			if want := source.Failed(at, tt.cause); !reflect.DeepEqual(err, want) {
				t.Fatalf("Next = _, %#v; want %#v", err, want)
			}

			if errors.Is(err, io.EOF) || !errors.Is(err, broken) {
				t.Fatalf("Next = _, %v; want the source's failure reachable and io.EOF not", err)
			}
		})
	}
}
