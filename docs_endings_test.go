package parsec_test

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// The loop on a page is what a consumer copies. One that tells the endings apart
// by a Gatling type ties the consumer to Gatling, and is rewritten for every
// tool that follows, so every loop shown asks the shared marks and names the
// Gatling types only as where the details are.
func TestTheDocsTeachTheSharedMarks(t *testing.T) {
	t.Parallel()

	t.Run("pages", func(t *testing.T) {
		t.Parallel()

		pages := []struct {
			path string
			// loops is how many read loops the page shows.
			loops int
		}{
			{path: "README.md", loops: 1},
			{path: "gatling/simlog/example_test.go", loops: 1},
			{path: "docs/how-to/consume-and-fold-a-run.md", loops: 1},
			{path: "docs/how-to/follow-a-live-log.md", loops: 1},
			{path: "docs/tutorials/read-and-summarize-a-gatling-run.md", loops: 2},
		}

		for _, page := range pages {
			assertTeachesTheSharedMarks(t, page.path, page.loops)
		}
	})

	t.Run("reference", func(t *testing.T) {
		t.Parallel()

		const path = "docs/reference/packages-and-api.md"

		text := readPage(t, path)

		for _, name := range []string{"model.RunReader", "io.EOF", "model.ErrTruncated", "model.ErrDamaged"} {
			if !strings.Contains(text, name) {
				t.Errorf("%s does not name %s", path, name)
			}
		}

		lower := strings.ToLower(text)

		for _, term := range []string{"clean end", "truncation", "damage", "source failure"} {
			if !strings.Contains(lower, term) {
				t.Errorf("%s does not use the glossary's term %q", path, term)
			}
		}
	})

	t.Run("glossary", func(t *testing.T) {
		t.Parallel()

		marks := []string{"io.EOF", "model.ErrTruncated", "model.ErrDamaged"}

		// Each term and the one mark it is recognised by. A source failure is
		// recognised by having none.
		want := []struct{ term, mark string }{
			{term: "Clean end", mark: "io.EOF"},
			{term: "Truncation", mark: "model.ErrTruncated"},
			{term: "Damage", mark: "model.ErrDamaged"},
			{term: "Source failure"},
		}

		rows := glossaryRows(readPage(t, "GLOSSARY.md"))
		if len(rows) != len(want) {
			t.Fatalf("GLOSSARY.md defines %d terms, want %d", len(rows), len(want))
		}

		for i, w := range want {
			if !strings.Contains(rows[i], "**"+w.term+"**") {
				t.Errorf("row %d of GLOSSARY.md is %q, want the term %q", i+1, rows[i], w.term)
			}

			named := slices.DeleteFunc(slices.Clone(marks), func(mark string) bool { return !strings.Contains(rows[i], mark) })
			if got := strings.Join(named, ", "); got != w.mark {
				t.Errorf("GLOSSARY.md recognises %q by %q, want %q", w.term, got, w.mark)
			}
		}
	})
}

// assertTeachesTheSharedMarks fails unless each of the page's read loops asks
// both marks, and none of them asks a Gatling type.
func assertTeachesTheSharedMarks(t *testing.T, path string, loops int) {
	t.Helper()

	text := readPage(t, path)

	for _, check := range []string{"errors.Is(err, model.ErrTruncated)", "errors.Is(err, model.ErrDamaged)"} {
		if got := strings.Count(text, check); got < loops {
			t.Errorf("%s asks %s %d times, and shows %d read loops", path, check, got, loops)
		}
	}

	for _, details := range []string{"gatling.TruncationError", "gatling.SyntaxError"} {
		if !strings.Contains(text, details) {
			t.Errorf("%s does not name %s as where the details are", path, details)
		}
	}

	for _, old := range []string{"cutShort", "errors.As(err, &"} {
		if strings.Contains(text, old) {
			t.Errorf("%s still tells an ending by its Gatling type (found %q)", path, old)
		}
	}
}

func readPage(t *testing.T, path string) string {
	t.Helper()

	raw, err := os.ReadFile(path) //nolint:gosec // a page this test spells out
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

// glossaryRows is the rows of the glossary's table, without its head.
func glossaryRows(text string) []string {
	var rows []string

	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, "|") {
			rows = append(rows, line)
		}
	}

	return rows[min(2, len(rows)):]
}
