package gatlingtest

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/galax-io/parsec/gatling"
)

// Canonical renders a decoded log as text, one line per record, so a golden file
// is reviewable by eye and a difference names the record it is in.
//
// The header comes first, then the assertions and warnings the reader found,
// then the records, each numbered by the codec's Numbering: a text log has
// lines to number by, a binary one has none and is numbered by position. An
// error of the codec's constructor or of the stream is returned as it is.
func (c Codec) Canonical(r io.Reader) ([]byte, error) {
	rd, err := c.NewReader(r)
	if err != nil {
		return nil, err
	}

	var b bytes.Buffer

	h := rd.Header()
	fmt.Fprintf(&b, "HEADER class=%q run=%q start=%d description=%q version=%s\n",
		h.SimulationClass, h.RunID, h.Start, h.Description, h.Version)

	for _, p := range rd.Assertions() {
		fmt.Fprintf(&b, "ASSERTION payload=%q\n", p)
	}

	for _, w := range rd.Warnings() {
		fmt.Fprintf(&b, "WARNING %s\n", w.String())
	}

	for pos := 1; ; pos++ {
		rec, err := rd.Next()
		if errors.Is(err, io.EOF) {
			return b.Bytes(), nil
		}

		if err != nil {
			return nil, err
		}

		WriteRecord(&b, c.Number(pos, rec), rec)
	}
}

// WriteRecord writes the canonical line of one record, numbered n.
func WriteRecord(b *bytes.Buffer, n int, rec gatling.Record) {
	switch rec.Kind {
	case gatling.KindUser:
		fmt.Fprintf(b, "%d USER scenario=%q event=%s timestamp=%d\n", n, rec.Scenario, rec.Event, rec.Timestamp)
	case gatling.KindRequest:
		fmt.Fprintf(b, "%d REQUEST groups=%q name=%q start=%d end=%d status=%s message=%q\n",
			n, rec.Groups, rec.Name, rec.Start, rec.End, rec.Status, rec.Message)
	case gatling.KindGroup:
		fmt.Fprintf(b, "%d GROUP groups=%q start=%d end=%d cumulated=%d status=%s\n",
			n, rec.Groups, rec.Start, rec.End, rec.CumulatedResponseTime, rec.Status)
	case gatling.KindError:
		fmt.Fprintf(b, "%d ERROR message=%q timestamp=%d\n", n, rec.Message, rec.Timestamp)
	case gatling.KindAssertion:
		fmt.Fprintf(b, "%d ASSERTION payload=%q\n", n, rec.Payload)
	case gatling.KindRun, gatling.KindUnknown:
		fmt.Fprintf(b, "%d %s unexpected in the event stream\n", n, rec.Kind)
	default:
		fmt.Fprintf(b, "%d %s\n", n, rec.Kind)
	}
}

// FirstDiff reports the first differing line of two canonical streams, counting
// lines from 1. When one stream is a prefix of the other, or they are equal, it
// reports the two lengths.
func FirstDiff(got, want []byte) string {
	g, w := bytes.Split(got, []byte("\n")), bytes.Split(want, []byte("\n"))
	for i := 0; i < len(g) && i < len(w); i++ {
		if !bytes.Equal(g[i], w[i]) {
			return fmt.Sprintf("line %d:\n got  %s\n want %s", i+1, g[i], w[i])
		}
	}

	return fmt.Sprintf("got %d lines, want %d", len(g), len(w))
}
