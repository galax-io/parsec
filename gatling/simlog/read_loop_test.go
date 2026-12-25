package simlog_test

import (
	"errors"
	"io"

	"github.com/galax-io/parsec/model"
)

// The four ways a read ends, as a consumer that knows no tool names them.
const (
	cleanEnd      = "clean end"
	truncation    = "truncation"
	damage        = "damage"
	sourceFailed  = "source failure"
	cannotBeNamed = "more than one ending"
)

// readToEnd is a consumer's read loop. This file imports no tool's package, and
// that is the point of it: the loop is the same whatever recorded the run.
func readToEnd(rd model.RunReader) (items int, ending string, err error) {
	for {
		if _, err := rd.Next(); err != nil {
			return items, nameEnding(err), err
		}

		items++
	}
}

// nameEnding names the ending err marks. An error that marks two of them would
// be read differently by two consumers that ask in a different order.
func nameEnding(err error) string {
	marks := map[string]error{cleanEnd: io.EOF, truncation: model.ErrTruncated, damage: model.ErrDamaged}
	ending := sourceFailed

	for name, mark := range marks {
		if !errors.Is(err, mark) {
			continue
		}

		if ending != sourceFailed {
			return cannotBeNamed
		}

		ending = name
	}

	return ending
}
