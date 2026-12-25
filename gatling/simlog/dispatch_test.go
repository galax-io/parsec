package simlog

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/galax-io/parsec/gatling"
)

// Both constructors refuse the same bytes with the same error. A consumer that
// moves from one to the other keeps its errors.As branches, so a refusal that
// lost its type or its fields in one of them would break that consumer alone.
func TestNewRunReaderRefusesAsNewReaderDoes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{
			name: "a foreign file",
			body: "just some notes about the run\n",
		},
		{
			name: "a version below the range",
			body: "RUN\tio.example.Sim\tsim\t1788379664977\t \t3.9.0\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, want := NewReader(strings.NewReader(tt.body))
			if want == nil {
				t.Fatal("NewReader accepted the log; want a refusal to compare against")
			}

			_, got := NewRunReader(strings.NewReader(tt.body))
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("NewRunReader = _, %v (%T); NewReader refuses the same bytes with %v (%T)",
					got, got, want, want)
			}
		})
	}
}

// A format Detect names and the table omits is a defect of this module. The
// caller is told so, by an error that is not the one meaning "this reader is
// the wrong one": there is no other reader to go to.
//
//nolint:paralleltest // it empties a row of the package's table, which a parallel test would read.
func TestAFormatMissingFromTheTableIsAnInternalError(t *testing.T) {
	logs := map[gatling.Format]string{
		gatling.FormatText:   filepath.Join("..", "..", "testdata", "corpus", "gatling", "3.11.5", "simulation.log"),
		gatling.FormatBinary: filepath.Join("..", "..", "testdata", "corpus", "gatling", "3.15.1", "simulation.log"),
	}

	constructors := []struct {
		name string
		open func(io.Reader) (gotReader bool, err error)
	}{
		{"NewReader", func(r io.Reader) (bool, error) { rd, err := NewReader(r); return rd != nil, err }},
		{"NewRunReader", func(r io.Reader) (bool, error) { rd, err := NewRunReader(r); return rd != nil, err }},
	}

	for i, row := range codecs {
		for _, constructor := range constructors {
			t.Run(row.format.String()+"/"+constructor.name, func(t *testing.T) {
				log, err := os.Open(logs[row.format])
				if err != nil {
					t.Fatalf("opening a %s log: %v", row.format, err)
				}

				t.Cleanup(func() { _ = log.Close() })

				codecs[i] = codec{}

				t.Cleanup(func() { codecs[i] = row })

				gotReader, err := constructor.open(log)
				if gotReader {
					t.Error("a reader came back beside the refusal; want nil")
				}

				if err == nil {
					t.Fatal("a log whose format has no row in the table was accepted")
				}

				if errors.As(err, new(*gatling.UnsupportedFormatError)) {
					t.Errorf("err is a %T, which sends the caller to another reader; the defect is this module's", err)
				}

				for _, want := range []string{"internal error", row.format.String()} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("err = %q; want it to say %q", err, want)
					}
				}
			})
		}

		t.Run(row.format.String()+"/OpenRun names the format", func(t *testing.T) {
			raw, err := os.ReadFile(logs[row.format])
			if err != nil {
				t.Fatalf("reading a %s log: %v", row.format, err)
			}

			codecs[i] = codec{}

			t.Cleanup(func() { codecs[i] = row })

			_, want := NewReader(bytes.NewReader(raw))
			if want == nil {
				t.Fatal("NewReader accepted the log; want a refusal to compare against")
			}

			rd, format, err := OpenRun(bytes.NewReader(raw))
			if rd != nil || format != row.format || !reflect.DeepEqual(err, want) {
				t.Errorf("OpenRun = %v, %v, %v; want nil, %v, %v", rd, format, err, row.format, want)
			}
		})
	}
}
