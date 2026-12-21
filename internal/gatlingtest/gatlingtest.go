// Package gatlingtest is the test support the Gatling codecs share.
//
// It holds which recordings of the corpus a codec reads, the canonical form of a
// decoded stream, the two independent folds of a run and their comparison. The
// readers come from the codec: this package imports neither gatling/text,
// gatling/binary nor gatling/simlog. The report Gatling wrote is read by
// internal/corpus, not here. The package is not part of the public API.
package gatlingtest

import (
	"io"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/model"
)

// RecordReader is the part of a codec's record reader the shared code reads.
type RecordReader interface {
	Header() gatling.Header
	Assertions() []string
	Warnings() []gatling.Warning
	Next() (gatling.Record, error)
}

// ItemReader is the part of a codec's model reader the shared code reads.
type ItemReader interface {
	Next() (model.Item, error)
}

// Numbering gives a record its number in the canonical form; pos counts the
// records of the stream from 1.
type Numbering func(pos int, rec gatling.Record) int

// Codec is what the two Gatling codecs differ in, and all the shared code is given.
//
// When NewReader or NewRunReader returns an error, the reader that came with it
// is not used, even if the interface is not nil: an adapter that returns a
// codec's constructor directly returns a nil pointer in a non-nil interface.
type Codec struct {
	Corpus       string         // the corpus directory, as the calling test reaches it
	Format       gatling.Format // the recordings this codec reads
	NewReader    func(io.Reader) (RecordReader, error)
	NewRunReader func(io.Reader) (ItemReader, error)
	Number       Numbering
}

// ByLine numbers a record by its line: a text log has lines.
func ByLine(_ int, rec gatling.Record) int { return rec.Line }

// ByPosition numbers a record by its position in the stream: a binary log has no lines.
func ByPosition(pos int, _ gatling.Record) int { return pos }
