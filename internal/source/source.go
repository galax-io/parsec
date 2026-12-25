// Package source reports a failure of the stream a decoder reads from.
//
// One rule is shared by the three packages that read a stream: a failure of
// the source carries no ending of the log. A cause whose chain holds io.EOF — a
// torn upload, a closed transport — would otherwise satisfy
// errors.Is(err, io.EOF), and every caller whose loop breaks on the clean end
// of a log would read a broken stream as a complete run. A cause that holds
// [model.ErrTruncated] or [model.ErrDamaged], as a source itself read through
// this module returns, would pass for a cut or for damage in this log.
//
// It is internal because it is not part of the public API: a consumer sees the
// errors it builds, never how they are built.
package source

import (
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/galax-io/parsec/model"
)

// endings is every value that says how a log ended. A failure of the source
// answers to none of them, whatever its cause holds.
var endings = []error{io.EOF, model.ErrTruncated, model.ErrDamaged}

// Failed reports cause, a failure of the source, prefixed with msg. The cause
// stays reachable through errors.Is and errors.As, with one exception: errors.Is
// is false for io.EOF, [model.ErrTruncated] and [model.ErrDamaged], whatever the
// cause's chain holds.
func Failed(msg string, cause error) error {
	return Unmarked(fmt.Errorf("%s: %w", msg, cause))
}

// Unmarked reports err, a failure of the source, in its own words. It is err
// itself when no ending is in its chain, and otherwise an error with the same
// text that hides the endings alone, as [Failed] does.
func Unmarked(err error) error {
	isMarked := slices.ContainsFunc(endings, func(ending error) bool { return errors.Is(err, ending) })
	if !isMarked {
		return err
	}

	return &unmarkedError{cause: err}
}

// unmarkedError is a failure whose cause's chain holds an ending. An error chain
// cannot lose one link, so it has no Unwrap for errors.Is to walk into; it
// answers Is and As for the cause instead, and says no to the endings alone.
type unmarkedError struct {
	cause error
}

func (e *unmarkedError) Error() string { return e.cause.Error() }

// Is reports whether target is in the cause's chain, unless target is an ending.
func (e *unmarkedError) Is(target error) bool {
	return !slices.Contains(endings, target) && errors.Is(e.cause, target)
}

// As finds the first error in the cause's chain that matches target.
func (e *unmarkedError) As(target any) bool { return errors.As(e.cause, target) }
