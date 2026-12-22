package wire_test

import (
	"errors"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/galax-io/parsec/gatling"
	"github.com/galax-io/parsec/gatling/internal/wire"
	"github.com/galax-io/parsec/model"
)

// records is a [wire.RecordReader] that yields what it is given, for the reads
// no decoder can be made to produce.
type records struct {
	header     gatling.Header
	warnings   []gatling.Warning
	assertions []string
	yields     []yield
}

// yield is what one call of records.Next returns.
type yield struct {
	rec gatling.Record
	err error
}

func (r *records) Header() gatling.Header      { return r.header }
func (r *records) Warnings() []gatling.Warning { return r.warnings }
func (r *records) Assertions() []string        { return r.assertions }

func (r *records) Next() (gatling.Record, error) {
	y := r.yields[0]
	r.yields = r.yields[1:]

	return y.rec, y.err
}

// The range the fake's codec covers, and a version above it.
var (
	oldest     = gatling.Version{Major: 3, Minor: 1, Patch: 0}
	newest     = gatling.Version{Major: 3, Minor: 2, Patch: 0}
	unverified = gatling.Version{Major: 3, Minor: 99, Patch: 0}
)

// The run is put together from what the record reader says and from what the
// codec passes in: its capability set and its version range.
func TestRunIsBuiltFromTheRecordReader(t *testing.T) {
	t.Parallel()

	source := &records{
		header: gatling.Header{
			SimulationClass: "io.example.Sim",
			RunID:           "sim",
			Start:           start,
			Description:     "nightly",
			Version:         unverified,
		},
		warnings:   []gatling.Warning{{Version: unverified, Min: oldest, Max: newest}},
		assertions: []string{"first", "second"},
	}
	caps := model.NewCapabilities(model.FieldSampleDuration)

	rd := wire.NewRunReader(source, caps, oldest, newest)

	want := model.Run{
		ID:           "sim",
		Name:         "io.example.Sim",
		Description:  "nightly",
		Start:        time.UnixMilli(start).UTC(),
		Tool:         "gatling",
		ToolVersion:  "3.99.0",
		Capabilities: caps,
		Warnings:     wire.Warnings(source.warnings, oldest, newest),
		Assertions:   []string{"first", "second"},
	}

	if got := rd.Run(); !reflect.DeepEqual(got, want) {
		t.Errorf("Run() = %+v\nwant %+v", got, want)
	}
}

// Next hands on the record reader's own error, and nothing of a record that came
// with it.
func TestNextHandsOnTheRecordReadersError(t *testing.T) {
	t.Parallel()

	broken := errors.New("broken")
	source := &records{yields: []yield{{rec: gatling.Record{Kind: gatling.KindError, Message: "half read"}, err: broken}}}

	rd := wire.NewRunReader(source, model.NewCapabilities(), oldest, newest)

	item, err := rd.Next()

	if err != broken { //nolint:errorlint // the contract is that very value, not a chain that holds it
		t.Errorf("Next() error = %v; want the record reader's own %v", err, broken)
	}

	if !reflect.DeepEqual(item, model.Item{}) {
		t.Errorf("Next() item = %+v; want the zero item beside the error", item)
	}
}

// A record that is not an event is passed over, never handed out as an empty
// item.
func TestNextSkipsARecordThatIsNotAnEvent(t *testing.T) {
	t.Parallel()

	source := &records{yields: []yield{
		{rec: gatling.Record{Kind: gatling.KindUnknown}},
		{rec: gatling.Record{Kind: gatling.KindError, Message: "boom", Timestamp: start}},
		{err: io.EOF},
	}}

	rd := wire.NewRunReader(source, model.NewCapabilities(), oldest, newest)

	item, err := rd.Next()

	want := model.Item{Kind: model.ItemError, Error: model.RunError{Message: "boom", At: time.UnixMilli(start).UTC()}}
	if err != nil || !reflect.DeepEqual(item, want) {
		t.Fatalf("the first Next() = %+v, %v; want the error event", item, err)
	}

	if item, err := rd.Next(); !errors.Is(err, io.EOF) || !reflect.DeepEqual(item, model.Item{}) {
		t.Errorf("the second Next() = %+v, %v; want the zero item and io.EOF", item, err)
	}
}

// The slices of a returned run are the caller's own: overwriting one does not
// reach the next run.
func TestRunHandsOutItsOwnSlices(t *testing.T) {
	t.Parallel()

	source := &records{
		warnings:   []gatling.Warning{{Version: unverified, Min: oldest, Max: newest}},
		assertions: []string{"first"},
	}

	rd := wire.NewRunReader(source, model.NewCapabilities(), oldest, newest)

	mine := rd.Run()
	mine.Warnings[0] = model.Warning{Version: "clobbered"}
	mine.Assertions[0] = "clobbered"

	again := rd.Run()

	if want := wire.Warnings(source.warnings, oldest, newest); !reflect.DeepEqual(again.Warnings, want) {
		t.Errorf("Run().Warnings = %v after a caller overwrote one; want %v", again.Warnings, want)
	}

	if want := []string{"first"}; !reflect.DeepEqual(again.Assertions, want) {
		t.Errorf("Run().Assertions = %q after a caller overwrote one; want %q", again.Assertions, want)
	}
}
