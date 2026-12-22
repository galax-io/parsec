package wire

import (
	"slices"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/model"
)

// RecordReader is what a [RunReader] reads: a codec's reader of wire records,
// past its version gate. The Reader of gatling/text and the one of
// gatling/binary each satisfy it.
type RecordReader interface {
	// Header is the run header.
	Header() gatling.Header
	// Warnings is what the version gate raised.
	Warnings() []gatling.Warning
	// Assertions is the payloads the log declared ahead of its events.
	Assertions() []string
	// Next is the next record, or the error that ended the read.
	Next() (gatling.Record, error)
}

// RunReader reads the records of a codec as canonical results. The RunReader of
// each codec holds one, so a run is built and read the same way for every
// format.
//
// It keeps no read state of its own, and a value may be used by one goroutine
// at a time, as the record reader under it may.
type RunReader struct {
	records RecordReader
	run     model.Run
}

// NewRunReader returns a RunReader over records, for a codec that declares caps
// and whose corpus covers oldest through newest. It takes the header, the
// warnings and the assertions from records and reads no record. It cannot fail:
// whoever opened records has already gated the version.
func NewRunReader(records RecordReader, caps model.Capabilities, oldest, newest gatling.Version) RunReader {
	return RunReader{
		records: records,
		run:     NewRun(records.Header(), caps, Warnings(records.Warnings(), oldest, newest), records.Assertions()),
	}
}

// Run returns everything about the run that does not grow with its length. The
// Warnings and Assertions slices are copies, the caller's own.
func (x *RunReader) Run() model.Run {
	run := x.run
	run.Warnings = slices.Clone(x.run.Warnings)
	run.Assertions = slices.Clone(x.run.Assertions)

	return run
}

// Next returns the next event of the run, passing over a record that is not
// one. An error of the record reader is returned as it is, beside the zero
// item, and a record that came with it is dropped.
//
// The Groups slice of the returned item is the record's own and is not copied,
// so it lasts only as long as the record reader keeps it.
func (x *RunReader) Next() (model.Item, error) {
	var it model.Item

	for {
		rec, err := x.records.Next()
		if err != nil {
			return model.Item{}, err
		}

		if Item(&it, &rec) {
			return it, nil
		}
	}
}
