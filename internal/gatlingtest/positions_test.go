package gatlingtest

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/galax-io/parsec/internal/corpus"
	"github.com/galax-io/parsec/model"
)

// fakeItems is an item reader on a slice.
type fakeItems struct {
	items []model.Item
	next  int
	err   error // returned by Next after the items, instead of io.EOF
}

func (f *fakeItems) Next() (model.Item, error) {
	if f.next < len(f.items) {
		f.next++

		return f.items[f.next-1], nil
	}

	if f.err != nil {
		return model.Item{}, f.err
	}

	return model.Item{}, io.EOF
}

func itemCodec(r *fakeItems) Codec {
	return Codec{NewRunReader: func(io.Reader) (ItemReader, error) { return r, nil }}
}

var epoch = time.UnixMilli(1_700_000_000_000).UTC()

func sampleItem(groups []string, name string, o model.Outcome, at time.Time, d time.Duration) model.Item {
	return model.Item{
		Kind:   model.ItemSample,
		Sample: model.Sample{Groups: groups, Name: name, Outcome: o, Start: at, Duration: model.Some(d)},
	}
}

func groupItem(groups []string, o model.Outcome, at time.Time, d time.Duration) model.Item {
	return model.Item{
		Kind:  model.ItemGroup,
		Group: model.GroupSample{Groups: groups, Outcome: o, Start: at, Duration: model.Some(d)},
	}
}

func userItem(kind model.UserEventKind, at time.Time) model.Item {
	return model.Item{Kind: model.ItemUser, User: model.UserEvent{Kind: kind, At: at}}
}

func positionsOf(t *testing.T, items ...model.Item) Positions {
	t.Helper()

	p, err := itemCodec(&fakeItems{items: items}).foldPositions(strings.NewReader(""))
	if err != nil {
		t.Fatalf("foldPositions: %v", err)
	}

	return p
}

func TestASuccessfulSampleCountsInItsPositionAndInGlobal(t *testing.T) {
	t.Parallel()

	it := sampleItem([]string{"g"}, "n", model.OutcomeSuccess, epoch, time.Second)
	p := positionsOf(t, it)

	want := corpus.Triple{Total: 1, OK: 1}
	if got := p.Requests[it.Sample.Position()]; got != want {
		t.Errorf("row = %+v, want %+v", got, want)
	}

	if p.Global != want {
		t.Errorf("Global = %+v, want %+v", p.Global, want)
	}
}

func TestAFailedSampleCountsInItsPositionAndInGlobal(t *testing.T) {
	t.Parallel()

	it := sampleItem(nil, "n", model.OutcomeFailure, epoch, time.Second)
	p := positionsOf(t, it)

	want := corpus.Triple{Total: 1, KO: 1}
	if got := p.Requests[it.Sample.Position()]; got != want {
		t.Errorf("row = %+v, want %+v", got, want)
	}

	if p.Global != want {
		t.Errorf("Global = %+v, want %+v", p.Global, want)
	}
}

func TestAGroupCountsInItsPositionAndLeavesGlobalAlone(t *testing.T) {
	t.Parallel()

	it := groupItem([]string{"a", "b"}, model.OutcomeFailure, epoch, time.Second)
	p := positionsOf(t, it)

	if got, want := p.Groups[it.Group.Position()], (corpus.Triple{Total: 1, KO: 1}); got != want {
		t.Errorf("group row = %+v, want %+v", got, want)
	}

	if p.Global != (corpus.Triple{}) {
		t.Errorf("Global = %+v, want it unchanged", p.Global)
	}
}

func TestAnItemWithNoOutcomeOrNoKindFailsTheFold(t *testing.T) {
	t.Parallel()

	for name, it := range map[string]model.Item{
		"a sample with no outcome": sampleItem(nil, "n", model.OutcomeUnknown, epoch, time.Second),
		"a group with no outcome":  groupItem([]string{"g"}, model.OutcomeUnknown, epoch, time.Second),
		"an item of unknown kind":  {Kind: model.ItemUnknown},
	} {
		if _, err := itemCodec(&fakeItems{items: []model.Item{it}}).foldPositions(strings.NewReader("")); err == nil {
			t.Errorf("%s: the fold returned no error", name)
		}
	}
}

func TestEveryItemExtendsTheBoundsAUserItemIncluded(t *testing.T) {
	t.Parallel()

	p := positionsOf(t,
		sampleItem(nil, "n", model.OutcomeSuccess, epoch.Add(time.Second), time.Second),
		userItem(model.UserStart, epoch),
		userItem(model.UserEnd, epoch.Add(5*time.Second)),
	)

	start, _ := p.Bounds.Start()
	end, _ := p.Bounds.End()

	if !start.Equal(epoch) || !end.Equal(epoch.Add(5*time.Second)) {
		t.Errorf("bounds = %v..%v, want the user items to set both ends", start, end)
	}
}

func TestUserErrorAndAssertionItemsAddToNoRow(t *testing.T) {
	t.Parallel()

	p := positionsOf(t,
		userItem(model.UserStart, epoch),
		model.Item{Kind: model.ItemError, Error: model.RunError{Message: "boom", At: epoch}},
		model.Item{Kind: model.ItemAssertion, Assertion: "a"},
	)

	if p.Global != (corpus.Triple{}) || len(p.Requests) != 0 || len(p.Groups) != 0 {
		t.Errorf("fold = %+v, want no row and an untouched Global", p)
	}
}

func TestPositionsSecondsRoundsTheSpanUp(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		d    time.Duration
		want float64
	}{
		{4000 * time.Millisecond, 4},
		{4001 * time.Millisecond, 5},
	} {
		p := positionsOf(t, sampleItem(nil, "n", model.OutcomeSuccess, epoch, tc.d))

		got, err := p.Seconds()
		if err != nil || got != tc.want {
			t.Errorf("Seconds of %v = %v, %v; want %v", tc.d, got, err, tc.want)
		}
	}
}

func TestPositionsSecondsIsAnErrorWithoutAStartOrAnEnd(t *testing.T) {
	t.Parallel()

	for name, p := range map[string]Positions{
		"bounds nothing was folded into": {},
		"bounds an unplaced item spoiled": positionsOf(t,
			sampleItem(nil, "n", model.OutcomeSuccess, time.Time{}, time.Second)),
	} {
		if _, err := p.Seconds(); err == nil {
			t.Errorf("%s: Seconds returned no error", name)
		}
	}
}

func TestPositionsSecondsOfAnEndWithoutAStartIsAnErrorNamingTheStart(t *testing.T) {
	t.Parallel()

	// A user END gives the fold an end and no start: only the missing start can
	// make this an error.
	p := positionsOf(t, userItem(model.UserEnd, epoch))

	if _, ok := p.Bounds.End(); !ok {
		t.Fatal("the fixture has no end; it must have one and no start")
	}

	if _, ok := p.Bounds.Start(); ok {
		t.Fatal("the fixture has a start; it must have none")
	}

	_, err := p.Seconds()
	if err == nil || !strings.Contains(err.Error(), "no start") {
		t.Errorf("Seconds = %v, want an error naming the missing start", err)
	}
}

func TestPositionsSecondsOfNothingFoldedIsAnErrorNamingTheStart(t *testing.T) {
	t.Parallel()

	_, err := Positions{}.Seconds()
	if err == nil || !strings.Contains(err.Error(), "no start") {
		t.Errorf("Seconds = %v, want an error naming the missing start", err)
	}
}

func TestAPositionFoldEndsWithTheErrorOfNewRunReaderAndDoesNotUseTheReader(t *testing.T) {
	t.Parallel()

	boom := errors.New("cannot open")

	var nilReader *fakeItems

	c := Codec{NewRunReader: func(io.Reader) (ItemReader, error) { return nilReader, boom }}

	if _, err := c.foldPositions(strings.NewReader("")); !errors.Is(err, boom) {
		t.Errorf("foldPositions error = %v, want %v", err, boom)
	}
}

func TestAPositionFoldEndsWithTheErrorOfNext(t *testing.T) {
	t.Parallel()

	boom := errors.New("cut short")
	r := &fakeItems{items: []model.Item{sampleItem(nil, "n", model.OutcomeSuccess, epoch, time.Second)}, err: boom}

	if _, err := itemCodec(r).foldPositions(strings.NewReader("")); !errors.Is(err, boom) {
		t.Errorf("foldPositions error = %v, want %v", err, boom)
	}
}

func TestFoldPositionsOpensTheRunsLogAndReadsItThroughTheCodec(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "simulation.log"), []byte("THE LOG"), 0o600); err != nil {
		t.Fatal(err)
	}

	var seen string

	c := Codec{NewRunReader: func(r io.Reader) (ItemReader, error) {
		b, err := io.ReadAll(r)
		seen = string(b)

		return &fakeItems{items: []model.Item{sampleItem(nil, "n", model.OutcomeSuccess, epoch, time.Second)}}, err
	}}

	p := c.FoldPositions(t, dir)

	if seen != "THE LOG" {
		t.Errorf("the codec read %q, want the content of %s/simulation.log", seen, dir)
	}

	if p.Global.Total != 1 {
		t.Errorf("Global = %+v, want the one sample folded", p.Global)
	}
}
