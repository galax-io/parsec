package gatlingtest

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/galax-io/parsec/internal/corpus"
	"github.com/galax-io/parsec/model"
)

func TestKeyOfAGroupPositionIsItsJoinedPathWithNoName(t *testing.T) {
	t.Parallel()

	if got, want := KeyOf(model.NewGroupPosition([]string{"a", "b"})), (Key{Path: "a,b"}); got != want {
		t.Errorf("KeyOf = %+v, want %+v", got, want)
	}
}

func TestKeyOfARequestPositionIsItsJoinedPathAndName(t *testing.T) {
	t.Parallel()

	if got, want := KeyOf(model.NewSamplePosition([]string{"a"}, "n")), (Key{Path: "a", Name: "n"}); got != want {
		t.Errorf("KeyOf under a group = %+v, want %+v", got, want)
	}

	if got, want := KeyOf(model.NewSamplePosition(nil, "n")), (Key{Name: "n"}); got != want {
		t.Errorf("KeyOf with no group = %+v, want %+v", got, want)
	}
}

// agreeing is a records fold and a position fold, built by hand, that agree:
// one request row under one group, one group row, and a span of 0..4000 ms
// from epoch.
func agreeing() (Tally, Positions) {
	reqPos := model.NewSamplePosition([]string{"g"}, "n")
	grpPos := model.NewGroupPosition([]string{"g"})

	var b model.Bounds

	b.Extend(&model.Item{Kind: model.ItemUser, User: model.UserEvent{Kind: model.UserStart, At: epoch}})
	b.Extend(&model.Item{Kind: model.ItemUser, User: model.UserEvent{Kind: model.UserEnd, At: epoch.Add(4 * time.Second)}})

	ta := NewTally()
	ta.Request(Key{Path: "g", Name: "n"}, true)
	ta.Group(Key{Path: "g"}, false)
	ta.Open(epoch.UnixMilli())
	ta.Close(epoch.Add(4 * time.Second).UnixMilli())

	return ta, Positions{
		Global:   corpus.Triple{Total: 1, OK: 1},
		Requests: map[model.Position]corpus.Triple{reqPos: {Total: 1, OK: 1}},
		Groups:   map[model.Position]corpus.Triple{grpPos: {Total: 1, KO: 1}},
		Bounds:   b,
	}
}

func TestCompareOfFoldsThatAgreeIsEmpty(t *testing.T) {
	t.Parallel()

	ta, p := agreeing()

	if got := Compare(ta, p); len(got) != 0 {
		t.Errorf("Compare = %q, want no discrepancy", got)
	}
}

func TestCompareNamesEachKindOfDiscrepancy(t *testing.T) {
	t.Parallel()

	reqPos := model.NewSamplePosition([]string{"g"}, "n")
	grpPos := model.NewGroupPosition([]string{"g"})
	other := model.NewSamplePosition([]string{"g"}, "other")
	otherGrp := model.NewGroupPosition([]string{"h"})

	for _, tc := range []struct {
		name   string
		mutate func(ta *Tally, p *Positions)
		want   []string // substrings one single line must carry: the field or position and both values
	}{
		{
			"different Global totals",
			func(_ *Tally, p *Positions) { p.Global = corpus.Triple{Total: 9, OK: 9} },
			[]string{"Global", "{Total:9 OK:9 KO:0}", "{Total:1 OK:1 KO:0}"},
		},
		{
			"a different number of request rows",
			func(ta *Tally, _ *Positions) { ta.Requests[Key{Path: "g", Name: "extra"}] = corpus.Triple{} },
			[]string{"request rows: positions 1, records 2"},
		},
		{
			"a different number of group rows",
			func(ta *Tally, _ *Positions) { ta.Groups[Key{Path: "x"}] = corpus.Triple{} },
			[]string{"group rows: positions 1, records 2"},
		},
		{
			"a request position the records have no row for",
			func(_ *Tally, p *Positions) {
				delete(p.Requests, reqPos)
				p.Requests[other] = corpus.Triple{Total: 1, OK: 1}
			},
			[]string{other.String()},
		},
		{
			"a request row whose counts differ",
			func(_ *Tally, p *Positions) { p.Requests[reqPos] = corpus.Triple{Total: 2, OK: 2} },
			[]string{reqPos.String(), "{Total:2 OK:2 KO:0}", "{Total:1 OK:1 KO:0}"},
		},
		{
			"a group position the records have no row for",
			func(_ *Tally, p *Positions) {
				delete(p.Groups, grpPos)
				p.Groups[otherGrp] = corpus.Triple{Total: 1, KO: 1}
			},
			[]string{otherGrp.String()},
		},
		{
			"a group row whose counts differ",
			func(_ *Tally, p *Positions) { p.Groups[grpPos] = corpus.Triple{Total: 3, KO: 3} },
			[]string{grpPos.String(), "{Total:3 OK:0 KO:3}", "{Total:1 OK:0 KO:1}"},
		},
		{
			"a different start",
			func(ta *Tally, _ *Positions) { ta.Start += 5 },
			[]string{"start", "positions 1700000000000", "records 1700000000005"},
		},
		{
			"a different end",
			func(ta *Tally, _ *Positions) { ta.End += 7 },
			[]string{"end", "positions 1700000004000", "records 1700000004007"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ta, p := agreeing()
			tc.mutate(&ta, &p)

			got := Compare(ta, p)
			if len(got) == 0 {
				t.Fatalf("Compare = %q, want a line with each of %q", got, tc.want)
			}

			if !oneLineCarries(got, tc.want) {
				t.Errorf("Compare = %q, want one line with each of %q", got, tc.want)
			}
		})
	}
}

func TestCompareReportsEveryDiscrepancyNotOnlyTheFirst(t *testing.T) {
	t.Parallel()

	ta, p := agreeing()
	ta.Start += 5
	ta.End += 7

	if got := Compare(ta, p); len(got) != 2 {
		t.Errorf("Compare = %q, want two lines", got)
	}
}

func TestCompareComparesBoundsInMilliseconds(t *testing.T) {
	t.Parallel()

	ta, p := agreeing()

	if ta.Start == math.MaxInt64 || ta.End == math.MinInt64 {
		t.Fatal("the fixture has no span")
	}

	// Sub-millisecond differences in the position fold's instants do not count.
	var b model.Bounds

	b.Extend(&model.Item{Kind: model.ItemUser, User: model.UserEvent{Kind: model.UserStart, At: epoch.Add(400 * time.Microsecond)}})
	b.Extend(&model.Item{Kind: model.ItemUser, User: model.UserEvent{Kind: model.UserEnd, At: epoch.Add(4 * time.Second)}})
	p.Bounds = b

	if got := Compare(ta, p); len(got) != 0 {
		t.Errorf("Compare = %q, want the same millisecond to agree", got)
	}
}

// oneLineCarries reports whether a single line holds every one of the parts: a
// diagnostic that names the field in one line and a value in another is no
// diagnostic of the discrepancy.
func oneLineCarries(lines, parts []string) bool {
	for _, line := range lines {
		if !slices.ContainsFunc(parts, func(p string) bool { return !strings.Contains(line, p) }) {
			return true
		}
	}

	return false
}
