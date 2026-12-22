package store

import (
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/spf13/afero"
)

// How far a finding must have moved comes from what Tim took in and
// passed over: the smallest move a brief ever ran, or anything larger than
// all he passed over since when none did. Fewer than ten say nothing yet,
// and neither does a brief that did not go out. What he took in never
// ages out, or the bar would climb from pick to pick, and what he passed
// over does.
func TestBarsAreWhatTimTookInAndPassedOver(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s, err := Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	// brief is a brief that offered a finding of each of moved, and ran
	// those ran holds.
	briefs := 0
	brief := func(measure string, out bool, moved []float64, ran ...int) {
		t.Helper()
		b, err := s.OpenBrief(at)
		if err != nil {
			t.Fatal(err)
		}
		briefs++
		if err := s.UpdateBrief(b.ID, func(b *Brief) error {
			for i, m := range moved {
				id := fmt.Sprintf("%s-%d-%d", measure, briefs, i)
				b.Items = append(b.Items, Item{ID: id, Kind: "finding", Measure: measure, Moved: m, At: at})
				b.Stories = append(b.Stories, Story{ID: id, Items: []string{id}})
			}
			for _, i := range ran {
				b.Order = append(b.Order, b.Stories[i].ID)
			}
			b.Window.To = at
			if out {
				b.Step = StepSent
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		at = at.Add(24 * time.Hour)
	}
	check := func(name string, since time.Time, want map[string]string) {
		t.Helper()
		bars, err := s.Bars(since)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for k, v := range bars {
			got[k] = fmt.Sprintf("%.4f", v)
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: bars %v, want %v", name, got, want)
		}
	}

	brief(MeasureShare, true, []float64{0.02})
	since := at.Add(-time.Hour)
	brief(MeasureWeek, true, []float64{0.02, 0.05, 0.14, 0.30, 0.08}, 2, 3)
	brief(MeasureShare, true, []float64{0.05, 0.06, 0.22, 0.07, 0.08})
	brief(MeasureWeek, true, []float64{0.02, 0.05, 0.90, 0.30}, 2)
	brief(MeasureWeek, false, []float64{0.03}, 0)
	check("nine weeks and five shares", since, map[string]string{})

	brief(MeasureWeek, true, []float64{0.12})
	check("ten weeks", since, map[string]string{MeasureWeek: "0.1400"})

	brief(MeasureShare, true, []float64{0.05, 0.06, 0.12, 0.07, 0.08})
	check("ten shares, none taken", since, map[string]string{MeasureWeek: "0.1400", MeasureShare: "0.2200"})
	bars, err := s.Bars(since)
	if err != nil {
		t.Fatal(err)
	}
	for moved, under := range map[float64]bool{0.05: true, 0.22: true, 0.23: false} {
		if got := bars.Under(Item{Kind: "finding", Measure: MeasureShare, Moved: moved}); got != under {
			t.Errorf("a share that moved %v is under the bar: %v, want %v", moved, got, under)
		}
	}
	if bars.Under(Item{Kind: "finding", Measure: MeasureWeek, Moved: 0.02}) {
		t.Error("a week's move is held to its bar here, which only its reader can")
	}

	check("the briefs that showed them long ago", at, map[string]string{MeasureWeek: "0.1400"})

	// A share he takes in is the bar from then on, and his next smaller
	// week too.
	brief(MeasureShare, true, []float64{0.23}, 0)
	brief(MeasureWeek, true, []float64{0.12, 0.40}, 0, 1)
	want := map[string]string{MeasureWeek: "0.1200", MeasureShare: "0.2300"}
	check("a share and a smaller week taken in", since, want)
	check("all of it long ago", at, want)
}

// A finding of a build before 22 December 2026 says only in its words
// what it moved in and how far, and its bar is worked out from them.
func TestAnOldFindingSaysItsMoveInItsWords(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		it      Item
		measure string
		moved   string
	}{
		{Item{Kind: "finding", Title: "Fluid DEX's share of the top 20 in AMM volume on Ethereum shrinks to 51 %", Stands: 1.2}, MeasureShare, "0.14"},
		{Item{Kind: "finding", Title: "Fluid DEX's share of the top 20 in AMM volume on Ethereum shrinks to 51 %"}, "", "0.00"},
		{Item{Kind: "finding", Title: "Stablecoins on Arbitrum One down 2 % in a week", Stands: 0.5}, MeasureWeek, "0.02"},
		{Item{Kind: "finding", Title: "PancakeSwap AMM up 1024 % in a week in AMM volume on Ethereum, far from the rest of the top 20"}, MeasureWeek, "10.24"},
		{Item{Kind: "finding", Title: "Weekly transactions on Fraxtal up 124 % in 30 days"}, "", "0.00"},
		{Item{Kind: "article", Title: "Fees on Base up 40 % in a week"}, "", "0.00"},
		{Item{Kind: "finding", Title: "Fees on Base up 40 % in a week", Measure: MeasureWeek, Moved: 0.404}, MeasureWeek, "0.40"},
	} {
		if measure, moved := c.it.move(); measure != c.measure || fmt.Sprintf("%.2f", moved) != c.moved {
			t.Errorf("%q moved %.2f in %q, want %s in %q", c.it.Title, moved, measure, c.moved, c.measure)
		}
	}
}
