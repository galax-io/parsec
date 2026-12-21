package gatlingtest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/galax-io/parsec/gatling"
)

// Opening reads at most gatling.DetectSize bytes from the start of the log at
// path. A log shorter than that is read whole and is no error: its length is no
// criterion, gatling.Detect decides on the bytes there are. An empty log is a
// read error, as is one that cannot be opened.
func Opening(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // a corpus path from the test's own glob
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}

	defer func() { _ = f.Close() }()

	buf := make([]byte, gatling.DetectSize)

	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}

	return buf[:n], nil
}

// FormatOf says which Gatling log format wrote the log at path, from its opening
// bytes. When the log cannot be read, the error is not a *gatling.FormatError;
// when it can be read and gatling.Detect refuses it, the error wraps the
// *gatling.FormatError and names the path.
func FormatOf(path string) (gatling.Format, error) {
	head, err := Opening(path)
	if err != nil {
		return gatling.FormatUnknown, err
	}

	f, err := gatling.Detect(head)
	if err != nil {
		return gatling.FormatUnknown, fmt.Errorf("detecting the format of %s: %w", path, err)
	}

	return f, nil
}

// Recordings lists the recorded runs of corpus whose simulation.log is of
// format f, in the lexicographic order of their directories. A directory without
// a simulation.log is no recording. A log that cannot be read, or that is of no
// recognized format, is an error: an entry is never passed over. So is a corpus
// with no recording and one with none of format f.
func Recordings(corpus string, f gatling.Format) ([]string, error) {
	logs, err := filepath.Glob(filepath.Join(corpus, "*", "simulation.log"))
	if err != nil {
		return nil, fmt.Errorf("globbing the corpus %s: %w", corpus, err)
	}

	if len(logs) == 0 {
		return nil, fmt.Errorf("no recorded run under %s: the runs are committed, so this is a broken checkout", corpus)
	}

	var dirs []string

	for _, log := range logs {
		got, err := FormatOf(log)
		if err != nil {
			return nil, err
		}

		if got == f {
			dirs = append(dirs, filepath.Dir(log))
		}
	}

	if len(dirs) == 0 {
		return nil, fmt.Errorf("no %s recorded run under %s", f, corpus)
	}

	return dirs, nil
}

// Dirs is the recorded runs this codec reads: Recordings of its corpus and
// format. A corpus that cannot be listed fails the test.
func (c Codec) Dirs(tb testing.TB) []string {
	tb.Helper()

	dirs, err := Recordings(c.Corpus, c.Format)
	if err != nil {
		tb.Fatal(err)
	}

	return dirs
}
