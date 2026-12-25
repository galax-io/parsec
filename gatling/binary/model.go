package binary

import (
	"io"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/internal/wire"
	"github.com/galax-io/parsec/model"
)

// RunReader reads a Gatling binary simulation.log as canonical results.
//
// It is the model-facing counterpart of [Reader]: the same log, the same version
// gate, the same bounded memory, but it yields [model.Item] values rather than
// the log's own wire records. Reach for this unless you need to see what the log
// contained, which is what Reader is for.
//
// It produces the same values the text codec produces for an equivalent run. A
// report written against the model cannot tell which format it was reading, and
// that is the point of the milestone rather than a coincidence: the conversion
// is one function in gatling/internal/wire that both codecs call.
//
// It satisfies [model.RunReader], so a consumer written against that interface
// reads this log with the loop it reads every other source with, and it promises
// more about Run: [RunReader.Run] is complete as soon as NewRunReader returns
// and does not change.
//
// A value may be used by one goroutine at a time. Every call mutates state the
// reader does not synchronise, and the text codec interns the names a log
// repeats in a map — so two goroutines calling Next on one reader do not risk a
// wrong number, they risk "fatal error: concurrent map read and map write",
// which is a runtime throw recover cannot catch. Give each goroutine its own
// reader over its own stream.
type RunReader struct {
	shared wire.RunReader
}

// NewRunReader reads the run record and gates on the version it names, failing
// for the same reasons [NewReader] does.
func NewRunReader(r io.Reader, opts ...gatling.Option) (*RunReader, error) {
	rd, err := NewReader(r, opts...)
	if err != nil {
		return nil, err
	}

	oldest, newest := SupportedVersions()

	return &RunReader{shared: wire.NewRunReader(rd, Capabilities(), oldest, newest)}, nil
}

// Run is everything about the run that does not grow with its length: what the
// header named, what this source cannot record, and any version warning. It is
// complete before the first item and never changes.
//
// The slices are the caller's own — mutating them cannot disturb another caller
// or this reader, which is the same promise gatling/text makes.
func (x *RunReader) Run() model.Run { return x.shared.Run() }

// Next returns the next item of the run, or [io.EOF] at the end.
//
// Any other error ends the read, and every later call returns it. One that
// matches [model.ErrTruncated] says the log was cut short and that the items
// already delivered are the ones the run recorded. One that matches
// [model.ErrDamaged] says the log could not be decoded, and one that matches
// neither says the source failed: in both cases the items are not a result. The
// *gatling.TruncationError and the *gatling.SyntaxError carry the details.
//
// The returned item's Groups slice is only valid until the next call — copy it
// to keep it, for the reason [Reader.Next] gives.
func (x *RunReader) Next() (model.Item, error) { return x.shared.Next() }
