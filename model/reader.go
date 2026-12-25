package model

import "errors"

// ErrTruncated marks a read that ended because the bytes ran out inside a
// record: the run was cut short rather than damaged. The items delivered before
// it are a true beginning of the run, and whether to use them is the caller's
// decision. Test for it with [errors.Is].
//
// It carries no detail. The error that matches it may: a Gatling reader returns
// a [github.com/galax-io/parsec/gatling.TruncationError].
var ErrTruncated = errors.New("model: the run is cut short")

// ErrDamaged marks a read that ended at something that cannot be decoded. The
// items delivered before it are not a result, and no total may be derived from
// them. Test for it with [errors.Is].
//
// It carries no detail. The error that matches it may: a Gatling reader returns
// a [github.com/galax-io/parsec/gatling.SyntaxError].
var ErrDamaged = errors.New("model: the run is damaged")

// RunReader reads one run, whichever tool recorded it. A consumer that takes
// one reads every source with the same loop.
//
// A read ends in one of four ways, and each is terminal: every later Next
// returns the same error.
//
//   - Clean end: the error is [io.EOF], and the run is complete.
//   - Truncation: the error matches [ErrTruncated].
//   - Damage: the error matches [ErrDamaged].
//   - Source failure: the error matches none of the three, whatever the source's
//     own error holds. The stream broke, which says nothing about the run, and
//     what was delivered is not a result.
//
// Ask errors.Is before reaching for a tool's own error type with errors.As: a
// source failure keeps its cause reachable, and that cause may be such a type.
//
// A refusal to open a run is not an ending: no reader exists yet, and what the
// package that opens it returns is that package's to say.
//
// A value may be used by one goroutine at a time.
//
// The method set is final. A consumer's own implementation satisfies it, so a
// further method would break the implementer.
type RunReader interface {
	// Run describes the run: everything about it that does not grow with its
	// length. It may be called at any time and is complete only once Next has
	// returned an error, because a source may learn part of it on the way. After
	// a clean end it is the whole description; after a truncation it is what the
	// source stated before the cut; after damage or a source failure nothing is
	// promised about it. A reader may promise more.
	Run() Run
	// Next returns the next item of the run, or the error that ended the read.
	//
	// The returned item's Groups slice is only valid until the next call. Copy
	// it to keep it.
	Next() (Item, error)
}
