package gatlingtest

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/galax-io/parsec/gatling"
)

// The openings below are the shortest bytes gatling.Detect settles on.
var (
	textOpening   = []byte("ASSERTION\tfirst\n")
	runOnly       = []byte("RUN\t")
	binaryOpening = []byte{0x00, 0x00, 0x00, 0x00, 0x06, '3', '.', '1', '5', '.', '1'}
	notALog       = []byte("not a log")
	cutOpening    = []byte("ASSER")
)

// writeLog writes content as dir/simulation.log, making dir, and returns the log's path.
func writeLog(t *testing.T, dir string, content []byte) string {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "simulation.log")

	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// logDirAsFile makes simulation.log a directory, which no read of it survives,
// whatever the file system does with permissions.
func logDirAsFile(t *testing.T, dir string) string {
	t.Helper()

	path := filepath.Join(dir, "simulation.log")

	if err := os.MkdirAll(path, 0o750); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestOpeningOfALongLogIsTheDetectWindow(t *testing.T) {
	t.Parallel()

	path := writeLog(t, t.TempDir(), []byte("ASSERTION\tand a very long rest of the log\n"))

	got, err := Opening(path)
	if err != nil {
		t.Fatalf("Opening: %v", err)
	}

	if want := []byte("ASSERTION\t"); !bytes.Equal(got, want) || len(got) != gatling.DetectSize {
		t.Errorf("Opening = %q, want the first %d bytes %q", got, gatling.DetectSize, want)
	}
}

func TestOpeningOfAShortLogIsAllOfIt(t *testing.T) {
	t.Parallel()

	path := writeLog(t, t.TempDir(), runOnly)

	got, err := Opening(path)
	if err != nil {
		t.Fatalf("Opening of a short log: %v", err)
	}

	if !bytes.Equal(got, runOnly) {
		t.Errorf("Opening = %q, want %q", got, runOnly)
	}
}

func TestOpeningOfAnEmptyLogIsAReadErrorNamingIt(t *testing.T) {
	t.Parallel()

	path := writeLog(t, t.TempDir(), nil)

	_, err := Opening(path)
	if err == nil {
		t.Fatal("Opening of an empty log returned no error")
	}

	if !strings.Contains(err.Error(), path) {
		t.Errorf("error %q does not name %s", err, path)
	}

	if !errors.Is(err, io.EOF) {
		t.Errorf("error %v does not wrap io.EOF", err)
	}
}

func TestOpeningOfAMissingLogNamesIt(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "simulation.log")

	_, err := Opening(path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Opening of a missing log = %v, want an error naming %s", err, path)
	}
}

func TestOpeningOfALogThatIsADirectoryNamesIt(t *testing.T) {
	t.Parallel()

	path := logDirAsFile(t, t.TempDir())

	_, err := Opening(path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Opening of a directory = %v, want an error naming %s", err, path)
	}
}

func TestFormatOfNamesTheFormatTheOpeningSettles(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		content []byte
		want    gatling.Format
	}{
		{"a text opening", textOpening, gatling.FormatText},
		{"RUN alone is shorter than the window yet conclusive", runOnly, gatling.FormatText},
		{"a binary opening", binaryOpening, gatling.FormatBinary},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writeLog(t, t.TempDir(), tc.content)

			got, err := FormatOf(path)
			if err != nil {
				t.Fatalf("FormatOf: %v", err)
			}

			if got != tc.want {
				t.Errorf("FormatOf = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFormatOfRefusesWhatDetectRefusesAndNamesTheLog(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		content   []byte
		wantShort bool
	}{
		{"an unrecognized log", notALog, false},
		{"a log that stops inside a possible opening", cutOpening, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writeLog(t, t.TempDir(), tc.content)

			_, err := FormatOf(path)
			if err == nil {
				t.Fatal("FormatOf returned no error")
			}

			if !strings.Contains(err.Error(), path) {
				t.Errorf("error %q does not name %s", err, path)
			}

			var fe *gatling.FormatError
			if !errors.As(err, &fe) {
				t.Fatalf("error %v does not unwrap to *gatling.FormatError", err)
			}

			if fe.Short != tc.wantShort {
				t.Errorf("FormatError.Short = %v, want %v", fe.Short, tc.wantShort)
			}
		})
	}
}

func TestFormatOfAReadFailureIsNotADetectRefusal(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		path func(t *testing.T) string
	}{
		{"an empty log", func(t *testing.T) string {
			t.Helper()

			return writeLog(t, t.TempDir(), nil)
		}},
		{"a missing log", func(t *testing.T) string {
			t.Helper()

			return filepath.Join(t.TempDir(), "simulation.log")
		}},
		{"a log that is a directory", func(t *testing.T) string {
			t.Helper()

			return logDirAsFile(t, t.TempDir())
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := tc.path(t)

			_, err := FormatOf(path)
			if err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("FormatOf = %v, want an error naming %s", err, path)
			}

			var fe *gatling.FormatError
			if errors.As(err, &fe) {
				t.Errorf("error %v is a *gatling.FormatError: a read failure is not Detect refusing the log", err)
			}
		})
	}
}

// fixtureCorpus lays out one text entry (b-text), one binary entry (a-binary)
// and a directory with no simulation.log (lastrun), and returns the corpus.
func fixtureCorpus(t *testing.T) string {
	t.Helper()

	corpus := t.TempDir()
	writeLog(t, filepath.Join(corpus, "b-text"), textOpening)
	writeLog(t, filepath.Join(corpus, "a-binary"), binaryOpening)

	if err := os.MkdirAll(filepath.Join(corpus, "lastrun"), 0o750); err != nil {
		t.Fatal(err)
	}

	return corpus
}

func names(dirs []string) []string {
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = filepath.Base(d)
	}

	return out
}

func TestRecordingsListsTheEntriesOfTheFormatAsked(t *testing.T) {
	t.Parallel()

	corpus := fixtureCorpus(t)

	for _, tc := range []struct {
		f    gatling.Format
		want []string
	}{
		{gatling.FormatText, []string{"b-text"}},
		{gatling.FormatBinary, []string{"a-binary"}},
	} {
		dirs, err := Recordings(corpus, tc.f)
		if err != nil {
			t.Fatalf("Recordings(%v): %v", tc.f, err)
		}

		if got := names(dirs); !slices.Equal(got, tc.want) {
			t.Errorf("Recordings(%v) = %v, want %v", tc.f, got, tc.want)
		}
	}
}

func TestRecordingsListsALogOfOnlyRunAsText(t *testing.T) {
	t.Parallel()

	corpus := t.TempDir()
	writeLog(t, filepath.Join(corpus, "short"), runOnly)

	dirs, err := Recordings(corpus, gatling.FormatText)
	if err != nil {
		t.Fatalf("Recordings: %v", err)
	}

	if got := names(dirs); !slices.Equal(got, []string{"short"}) {
		t.Errorf("Recordings = %v, want [short]: a log's length is no criterion", got)
	}
}

func TestRecordingsListsInTheOrderOfTheirDirectoryNames(t *testing.T) {
	t.Parallel()

	corpus := t.TempDir()
	for _, name := range []string{"3.9.0", "3.11.5", "3.10.0", "3.12.0"} {
		writeLog(t, filepath.Join(corpus, name), textOpening)
	}

	dirs, err := Recordings(corpus, gatling.FormatText)
	if err != nil {
		t.Fatalf("Recordings: %v", err)
	}

	want := []string{"3.10.0", "3.11.5", "3.12.0", "3.9.0"}
	if got := names(dirs); !slices.Equal(got, want) {
		t.Errorf("Recordings = %v, want the lexicographic order %v", got, want)
	}
}

func TestRecordingsFailsOnAnEntryItCannotRead(t *testing.T) {
	t.Parallel()

	for _, f := range []gatling.Format{gatling.FormatText, gatling.FormatBinary} {
		for _, tc := range []struct {
			name   string
			damage func(t *testing.T, dir string) string
		}{
			{"an empty log", func(t *testing.T, dir string) string {
				t.Helper()

				return writeLog(t, dir, nil)
			}},
			{"a log that is a directory", logDirAsFile},
		} {
			t.Run(f.String()+"/"+tc.name, func(t *testing.T) {
				t.Parallel()

				corpus := fixtureCorpus(t)
				bad := tc.damage(t, filepath.Join(corpus, "c-bad"))

				dirs, err := Recordings(corpus, f)
				if err == nil {
					t.Fatalf("Recordings = %v, want an error", names(dirs))
				}

				if !strings.Contains(err.Error(), bad) {
					t.Errorf("error %q does not name %s", err, bad)
				}

				if len(dirs) != 0 {
					t.Errorf("Recordings = %v with the error, want no directory: the entries before the bad one are not a result", names(dirs))
				}
			})
		}
	}
}

func TestRecordingsFailsOnACorpusWithNoRecordingAtAll(t *testing.T) {
	t.Parallel()

	corpus := t.TempDir()

	if err := os.MkdirAll(filepath.Join(corpus, "lastrun"), 0o750); err != nil {
		t.Fatal(err)
	}

	for _, f := range []gatling.Format{gatling.FormatText, gatling.FormatBinary} {
		_, err := Recordings(corpus, f)
		if err == nil || !strings.Contains(err.Error(), corpus) {
			t.Errorf("Recordings(%v) of an empty corpus = %v, want an error naming %s", f, err, corpus)
		}
	}
}

func TestRecordingsFailsWhenNoEntryIsOfTheFormatAsked(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		f     gatling.Format
		other []byte
	}{
		{gatling.FormatText, binaryOpening},
		{gatling.FormatBinary, textOpening},
	} {
		corpus := t.TempDir()
		writeLog(t, filepath.Join(corpus, "only"), tc.other)

		_, err := Recordings(corpus, tc.f)
		if err == nil || !strings.Contains(err.Error(), tc.f.String()) {
			t.Errorf("Recordings(%v) over entries of the other format = %v, want an error naming %q", tc.f, err, tc.f)
		}
	}
}

func TestCodecDirsIsRecordingsOfItsCorpusAndFormat(t *testing.T) {
	t.Parallel()

	corpus := fixtureCorpus(t)

	for _, tc := range []struct {
		f    gatling.Format
		want string
	}{
		{gatling.FormatBinary, filepath.Join(corpus, "a-binary")},
		{gatling.FormatText, filepath.Join(corpus, "b-text")},
	} {
		c := Codec{Corpus: corpus, Format: tc.f}

		if got := c.Dirs(t); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("Dirs of %v = %v, want [%s]", tc.f, got, tc.want)
		}
	}
}

func TestRecordingsFailsOnALogItCanReadButNotRecognize(t *testing.T) {
	t.Parallel()

	for _, f := range []gatling.Format{gatling.FormatText, gatling.FormatBinary} {
		for _, tc := range []struct {
			name    string
			content []byte
		}{
			{"an unrecognized log", notALog},
			{"a log that stops inside a possible opening", cutOpening},
		} {
			t.Run(f.String()+"/"+tc.name, func(t *testing.T) {
				t.Parallel()

				corpus := fixtureCorpus(t)
				bad := writeLog(t, filepath.Join(corpus, "c-bad"), tc.content)

				dirs, err := Recordings(corpus, f)
				if err == nil {
					t.Fatalf("Recordings = %v, want an error: an unrecognized entry must not be passed over", names(dirs))
				}

				if !strings.Contains(err.Error(), bad) {
					t.Errorf("error %q does not name %s", err, bad)
				}

				if len(dirs) != 0 {
					t.Errorf("Recordings = %v with the error, want no directory: the entries before the bad one are not a result", names(dirs))
				}
			})
		}
	}
}
