package text

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/galax-io/parsec/gatling"
)

// Reader decodes a Gatling 3.11.5 or 3.12.0 text simulation.log from a stream.
//
// NewReader consumes the preamble and the run header and applies the version
// gate, so Header, Assertions and Warnings are available before the first Next.
// Records then arrive one at a time in file order. Peak memory does not grow
// with the log.
//
// A read ends in one of four ways, and each ending is terminal — every later
// Next returns the same value. Tell them apart with errors.Is.
//
//   - Clean end: the error is [io.EOF]. The log ended at a line boundary and
//     every record it held was delivered.
//   - Truncation: the error matches [model.ErrTruncated]. The final line was
//     never terminated, which is how a run killed mid-flight ends. Every record
//     before the cut was delivered and is exactly what an intact log would have
//     given. The *gatling.TruncationError carries the details.
//   - Damage: the error matches [model.ErrDamaged]. A line could not be decoded,
//     and the *gatling.SyntaxError names it. Nothing may be derived from what was
//     delivered.
//   - Source failure: the error matches none of the three, whatever the source's
//     own error holds. Nothing may be derived from what was delivered.
//
// A value may be used by one goroutine at a time. Every call mutates state the
// reader does not synchronise, and the text codec interns the names a log
// repeats in a map — so two goroutines calling Next on one reader do not risk a
// wrong number, they risk "fatal error: concurrent map read and map write",
// which is a runtime throw recover cannot catch. Give each goroutine its own
// reader over its own stream.
type Reader struct {
	sc       *scanner
	p        *parser
	header   gatling.Header
	asserts  []string
	assertsN int
	warnings []gatling.Warning
	err      error
}

// maxAssertionBytes caps what the preamble may retain. One assertion payload
// runs to tens of kilobytes and a simulation declares a handful, so a real log
// stays far below this; a truncated or damaged file whose header never arrives
// would otherwise be held whole, which is the one place the reader's bounded
// memory depended on the input being well formed.
const maxAssertionBytes = 8 << 20

// The constructor is NewReader rather than New: it constructs an io-style
// reader, and the standard library names those NewReader everywhere
// (bufio, csv, gzip), so callers find it where they expect it.

// NewReader reads the preamble and the run header and gates on the version it
// names. It fails when no header can be found, when the version is below the
// supported range, and when the version is not a plain release. A version above
// the range succeeds and records a warning — or, under [gatling.WithStrict],
// fails with a *gatling.UnverifiedError instead.
//
// A failure to open is not an ending of a read, and a refusal matches no mark.
// A log cut short or damaged inside its preamble or header does match
// [model.ErrTruncated] or [model.ErrDamaged], and there is no reader. A failure
// of the source matches neither, nor [io.EOF].
//
// The source may still be being written. A Read that blocks is a wait, not an
// end, and a record split across reads is delivered once, when its last byte
// arrives; the [github.com/galax-io/parsec/gatling/simlog] package documentation
// states the contract in full, and it holds for this constructor too.
//
// It allocates its line buffer up front, once, and refuses any line past
// MaxLineLen, so no line can grow past the ceiling. Beyond that buffer, a
// bounded table of the names the log repeats and a bounded preamble, the
// reader holds only the records it hands out.
func NewReader(r io.Reader, opts ...gatling.Option) (*Reader, error) {
	rd := &Reader{sc: newScanner(r)}

	// Assertion records precede the header, one per declared assertion. Their
	// field count cannot be judged until the header names the version, so a
	// line with too few fields, or a surplus, is remembered — with the count
	// that made it one — and ruled on afterwards: a version the gate refuses
	// outranks it, as it does in the binary codec, where the version comes
	// first.
	shortLine, shortFields := 0, 0
	surplusLine, surplusFields := 0, 0

	for {
		line, isTerminated, err := rd.sc.next()
		if err != nil {
			return nil, preambleFault(rd.preambleError(err), shortLine, shortFields)
		}

		if !isTerminated {
			return nil, preambleFault(unterminated(rd.sc.lineNo, len(line)), shortLine, shortFields)
		}

		kind := kindOf(line)

		switch string(kind) {
		case kindAssertion:
			fields, n := split(nil, line, assertionFields)
			if n < assertionFields {
				if shortLine == 0 {
					shortLine, shortFields = rd.sc.lineNo, n
				}

				continue
			}

			if n > assertionFields && surplusLine == 0 {
				surplusLine, surplusFields = rd.sc.lineNo, n
			}

			// The one fault that cannot wait for the version: waiting is what
			// this ceiling exists to prevent.
			if rd.assertsN += len(fields[1]); rd.assertsN > maxAssertionBytes {
				return nil, preambleFault(&gatling.SyntaxError{
					Format:   gatling.FormatText,
					Line:     rd.sc.lineNo,
					Expected: "a run header within " + strconv.Itoa(maxAssertionBytes) + " bytes of assertions",
					Found:    "assertions still",
				}, shortLine, shortFields)
			}

			rd.asserts = append(rd.asserts, string(fields[1]))

		case kindRun:
			return rd.finishPreamble(line, shortLine, shortFields, surplusLine, surplusFields, opts)

		default:
			// Only line 1 is the head of the stream, and only there can the
			// bytes say what format this is. Further in, an unknown kind is a
			// damaged text log and nothing else.
			if rd.sc.lineNo == 1 {
				if wrong := wrongFormat(line); wrong != nil {
					return nil, wrong
				}
			}

			return nil, preambleFault(&gatling.SyntaxError{
				Format:   gatling.FormatText,
				Line:     rd.sc.lineNo,
				Expected: "ASSERTION or RUN before the run header",
				Found:    quote(kind),
			}, shortLine, shortFields)
		}
	}
}

// preambleError turns the end of input before a header into a syntax error. Any
// other error of the scanner already says what failed and where.
func (r *Reader) preambleError(err error) error {
	// Identity, for the reason scanner.next gives: a source failing with an
	// error that wraps io.EOF has not reached the end of anything, and blaming
	// the file for a transport fault sends a caller to inspect a log that is
	// fine.
	if err == io.EOF { //nolint:errorlint // deliberate: identity, not wrapping; see above
		return &gatling.SyntaxError{Format: gatling.FormatText, Line: r.sc.lineNo, Expected: "a run header", Found: "end of input"}
	}

	return err
}

// preambleFault is err, unless an assertion line before it had too few fields:
// with no version to rule on, the earliest fault in the file is the one
// reported.
func preambleFault(err error, shortLine, shortFields int) error {
	if shortLine != 0 {
		return fieldCountError(shortLine, kindAssertion, assertionFields, shortFields)
	}

	return err
}

// refusedVersion reports whether err is the version's own refusal — a release
// outside the range, or a string that is not a release — which outranks every
// other fault in the preamble.
func refusedVersion(err error) bool {
	return errors.As(err, new(*gatling.VersionError)) || errors.As(err, new(*gatling.UnverifiedError))
}

// unterminated reports a line the writer never finished. That is not a damaged
// log: Gatling writes through a buffer flushed in blocks, so a run stopped by a
// signal, an OOM kill or a full disk ends exactly here, and the lines before it
// are as true as any other. dropped is the tail that was never terminated.
//
// A prefix that ends on a line boundary is a different thing and is not this
// error. In the record stream it is a shorter valid log; in the preamble it is a
// log with no run header, which preambleError reports, because a cut on a
// boundary leaves no evidence of itself either way.
func unterminated(lineNo, dropped int) error {
	return &gatling.TruncationError{
		Format:   gatling.FormatText,
		Line:     lineNo,
		Expected: "the rest of the line",
		Dropped:  int64(dropped),
	}
}

// finishPreamble reads the version off the header line, applies the gate,
// decodes the rest of the header and settles the field count rule for
// everything read so far — in that order, so that the gate rules before any
// other field is judged. A version the gate refuses outranks every earlier
// fault in the preamble; any other fault is reported in file order.
func (r *Reader) finishPreamble(line []byte, shortLine, shortFields, surplusLine, surplusFields int, opts []gatling.Option) (*Reader, error) {
	fields, n, version, err := parseHeaderVersion(line, r.sc.lineNo)

	var (
		verdict gatling.Verdict
		warning gatling.Warning
	)

	if err == nil {
		// The decision is not made here. versionPolicy holds this codec's
		// range and gatling.Policy holds the rule, so a second codec cannot
		// disagree with this one about what a version means.
		verdict, warning, err = versionPolicy.Apply(version, opts...)
	}

	if refusedVersion(err) {
		return nil, err
	}

	if fault := preambleFault(err, shortLine, shortFields); fault != nil {
		return nil, fault
	}

	hdr, err := parseHeaderRest(fields, version, r.sc.lineNo)
	if err != nil {
		return nil, err
	}

	// Read from the verdict, not from whether a warning came back. The two
	// coincide today, but leniency relaxes real checks — a surplus field is
	// accepted, an error record's timestamp is searched for rather than counted
	// to — and tying that to the presence of a struct would let any warning
	// raised for some later reason silently relax the parser for a version the
	// corpus fully covers.
	isLenient := verdict == gatling.VerdictUnverified
	if isLenient {
		r.warnings = append(r.warnings, warning)
	} else {
		if n != runFields {
			return nil, fieldCountError(r.sc.lineNo, kindRun, runFields, n)
		}

		if surplusLine != 0 {
			return nil, fieldCountError(surplusLine, kindAssertion, assertionFields, surplusFields)
		}
	}

	r.header = hdr
	r.p = newParser(isLenient)

	return r, nil
}

// Header returns the run header. Valid as soon as NewReader returns.
func (r *Reader) Header() gatling.Header { return r.header }

// Assertions returns the payloads written ahead of the header, in file order,
// verbatim and uninterpreted. Their number is a property of the simulation
// rather than of the log, so a real run holds a handful; the preamble is
// capped regardless, because a damaged file is not bound by that.
func (r *Reader) Assertions() []string { return slices.Clone(r.asserts) }

// Warnings returns what the version gate raised: empty for a covered version,
// one warning for a version above the range.
func (r *Reader) Warnings() []gatling.Warning { return slices.Clone(r.warnings) }

// Next returns the next record. It returns [io.EOF] at the end of the log. Any
// other error ends the read — there is no next record after it, and the same
// error is returned on every later call. One that matches [model.ErrTruncated]
// says the log was cut short and that the records already delivered are what it
// recorded. One that matches [model.ErrDamaged] says a line could not be
// decoded, and one that matches neither says the source failed: in both cases
// the records are not a result. See [Reader] for the four endings in full.
//
// The returned record's Groups slice is valid until the next call to Next;
// copy it to keep it.
func (r *Reader) Next() (gatling.Record, error) {
	if r.err != nil {
		return gatling.Record{}, r.err
	}

	line, isTerminated, err := r.sc.next()
	if err != nil {
		// Latched, like every other ending. bufio's readErr clears its own
		// stored error, so a source that returns io.EOF and then more bytes — a
		// file still being appended to, read without a blocking wrapper — would
		// otherwise deliver records after the end this call declared, and the
		// two codecs behind simlog.RecordReader would disagree about a contract
		// both of them state.
		r.err = err

		return gatling.Record{}, err
	}

	if !isTerminated {
		r.err = unterminated(r.sc.lineNo, len(line))

		return gatling.Record{}, r.err
	}

	rec, err := r.p.parse(line, r.sc.lineNo)
	if err != nil {
		r.err = err

		return gatling.Record{}, err
	}

	return rec, nil
}

// wrongFormat answers a log of the other format, from bytes this reader has
// already consumed.
//
// A *gatling.SyntaxError says the position it names could not be decoded — a
// damaged log. A log Gatling wrote in its other format is not damaged, and a
// caller with a mixed archive that catches that error and quarantines the file
// would quarantine every binary log it holds. It returns nil unless the head
// names the binary format, so a genuinely damaged text log still reaches the
// syntax error it deserves.
//
// line is the scanner's buffer and is refilled in place, so the head is copied
// before it travels in an error a caller keeps.
func wrongFormat(line []byte) error {
	head := line
	if len(head) > gatling.DetectSize {
		head = head[:gatling.DetectSize]
	}

	// Detect names a format only when it is sure, and answers FormatUnknown with
	// an error otherwise. The error says the bytes are not conclusively any
	// Gatling log, which is not this function's business to report: the caller's
	// own answer stands. The format alone decides.
	format, _ := gatling.Detect(head)
	if format != gatling.FormatBinary {
		return nil
	}

	return fmt.Errorf("%w; gatling/binary reads this format, and gatling/simlog reads either "+
		"without being told which",
		&gatling.UnsupportedFormatError{Format: format, Head: bytes.Clone(head)})
}
