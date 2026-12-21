package binary_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/binary"
	"github.com/galax-io/parsec/internal/gatlingtest"
)

// codec is what the shared corpus code needs of this codec: which recordings it
// reads, how it opens a log, and how it numbers a record. A binary log has no
// lines, so its records are numbered by position.
var codec = gatlingtest.Codec{
	Corpus: repoPath("testdata", "corpus", "gatling"),
	Format: gatling.FormatBinary,
	NewReader: func(r io.Reader) (gatlingtest.RecordReader, error) {
		rd, err := binary.NewReader(r)
		if err != nil {
			return nil, err
		}

		return rd, nil
	},
	NewRunReader: func(r io.Reader) (gatlingtest.ItemReader, error) {
		rd, err := binary.NewRunReader(r)
		if err != nil {
			return nil, err
		}

		return rd, nil
	},
	Number: gatlingtest.ByPosition,
}

func repoPath(parts ...string) string {
	return filepath.Join(append([]string{"..", ".."}, parts...)...)
}

// format says which Gatling log format wrote a file, from its opening bytes. A log
// the format detector refuses is FormatUnknown; a log that cannot be read fails
// the test.
func format(t *testing.T, path string) gatling.Format {
	t.Helper()

	got, err := gatlingtest.FormatOf(path)

	var refused *gatling.FormatError
	if errors.As(err, &refused) {
		return gatling.FormatUnknown
	}

	if err != nil {
		t.Fatal(err)
	}

	return got
}

// openCorpus opens one recording's log and closes it with the test.
func openCorpus(t *testing.T, dir string) io.Reader {
	t.Helper()

	f, err := os.Open(filepath.Join(dir, "simulation.log")) //nolint:gosec // a corpus path from the test's own glob
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = f.Close() })

	return f
}

// records reads a whole log into a slice, copying each record's group path
// because the reader reuses the slice behind it.
func records(t *testing.T, r io.Reader, opts ...gatling.Option) []gatling.Record {
	t.Helper()

	rd, err := binary.NewReader(r, opts...)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	var out []gatling.Record

	for {
		rec, err := rd.Next()
		if errors.Is(err, io.EOF) {
			return out
		}

		if err != nil {
			t.Fatalf("Next: %v", err)
		}

		// Copied without changing whether it is nil. `append([]string(nil), ...)`
		// and slices.Clone both flatten an empty non-nil slice to nil, which
		// would hide from every test built on this helper whether the reader
		// hands out one or the other.
		if rec.Groups != nil {
			rec.Groups = append(make([]string, 0, len(rec.Groups)), rec.Groups...)
		}

		out = append(out, rec)
	}
}
