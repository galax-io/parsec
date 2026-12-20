package gatlingtest

import (
	"fmt"
	"strings"

	"github.com/galax-io/parsec/internal/corpus"
	"github.com/galax-io/parsec/model"
)

// KeyOf spells a position as a Key: its group path joined with ",", and, for a
// request, its name.
func KeyOf(pos model.Position) Key {
	k := Key{Path: strings.Join(pos.Groups(), ",")}

	if pos.Kind() != model.PositionGroup {
		k.Name = pos.Name()
	}

	return k
}

// Compare holds the two folds of one run to each other and returns a line for
// every discrepancy: an empty result means they agree. It compares the totals,
// the rows with their counts, and the span in milliseconds. It does not compare
// either fold to a report.
func Compare(records Tally, positions Positions) []string {
	var diffs []string

	if positions.Global != records.Global {
		diffs = append(diffs, fmt.Sprintf("Global: positions %+v, records %+v", positions.Global, records.Global))
	}

	if len(positions.Requests) != len(records.Requests) {
		diffs = append(diffs, fmt.Sprintf("request rows: positions %d, records %d",
			len(positions.Requests), len(records.Requests)))
	}

	if len(positions.Groups) != len(records.Groups) {
		diffs = append(diffs, fmt.Sprintf("group rows: positions %d, records %d",
			len(positions.Groups), len(records.Groups)))
	}

	diffs = compareRows(diffs, "request", positions.Requests, records.Requests)
	diffs = compareRows(diffs, "group", positions.Groups, records.Groups)

	return append(diffs, compareSpan(records, positions)...)
}

func compareRows(diffs []string, what string, positions map[model.Position]corpus.Triple, records map[Key]corpus.Triple) []string {
	for pos, got := range positions {
		want, ok := records[KeyOf(pos)]

		switch {
		case !ok:
			diffs = append(diffs, fmt.Sprintf("%s %s: positions have it, the records have no row for it", what, pos))
		case got != want:
			diffs = append(diffs, fmt.Sprintf("%s %s: positions %+v, records %+v", what, pos, got, want))
		}
	}

	return diffs
}

func compareSpan(records Tally, positions Positions) []string {
	var diffs []string

	// The presence flag is not read: both copies this replaced did not, and a
	// span that is absent compares as the zero instant, which no record equals.
	start, _ := positions.Bounds.Start()
	end, _ := positions.Bounds.End()

	if start.UnixMilli() != records.Start {
		diffs = append(diffs, fmt.Sprintf("start: positions %d, records %d", start.UnixMilli(), records.Start))
	}

	if end.UnixMilli() != records.End {
		diffs = append(diffs, fmt.Sprintf("end: positions %d, records %d", end.UnixMilli(), records.End))
	}

	return diffs
}
