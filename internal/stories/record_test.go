package stories

import (
	"context"
	"errors"
	"testing"

	"ethertimes/internal/store"
)

// gnosis is a story of a number 69 % under its record, of whose own year the
// highest is 8 million, as the prompt test of 26 December 2026 had it.
func gnosis() (store.Story, map[string]store.Item) {
	f := store.Item{ID: "f", Kind: "finding", Title: "Weekly operations on Gnosis Chain up 88 % in 30 days",
		Text:   "Weekly operations on Gnosis Chain were 7.2 million. It is 69 % under its record: 23.1 million on 12 March 2023.",
		Series: &store.Series{Values: []float64{3.8e6, 8e6, 7.2e6}, Highest: 23.1e6, Lowest: 1.1e6}}
	return store.Story{ID: "s", Items: []string{"f"}}, map[string]store.Item{"f": f}
}

// A headline that has a number near its record while it is far under it is
// right to the model, which reads both as words. Go knows better: the model is
// asked for another, and where it has none the finding's own name stands there.
// A headline the user would have to put right costs them the time the app is
// there to save.
func TestAHeadlineNearARecordItIsFarFromIsPutRight(t *testing.T) {
	t.Parallel()
	s, items := gnosis()
	const said, name = "Weekly operations near 2023 record", "Weekly operations on Gnosis Chain up 88 % in 30 days"
	for what, c := range map[string]struct {
		instead map[string]string
		fails   bool
		want    string
	}{
		"the model has a better one":   {instead: map[string]string{said: "Gnosis Chain operations up 88 %"}, want: "Gnosis Chain operations up 88 %"},
		"it has the same in others":    {instead: map[string]string{said: "Gnosis Chain operations approach their record"}, want: name},
		"it leaves it as it is":        {want: name},
		"it takes a number of its own": {instead: map[string]string{said: "Gnosis Chain operations up 40 %"}, want: name},
		"it does not answer":           {fails: true, want: name},
	} {
		m := &checker{checks: []map[string]ruling{nil}, instead: c.instead}
		var r Result
		got := backing(t, func(ctx context.Context, a Ask) (string, error) {
			if c.fails && mends(a) {
				return "", errors.New("the model is gone")
			}
			return m.ask(ctx, a)
		}).checked(context.Background(), &r, []store.Draft{{Headline: said, Blurb: "It was a busy week."}}, func(d []store.Draft) factCheck {
			return BackedCheck(s, d, items, nil, "", nil)
		})
		if got[0].Headline != c.want || got[0].Mended != said || got[0].Unstated != "" || len(r.NoSource) > 0 || got[0].Blurb != "It was a busy week." || r.Mended != 1 {
			t.Errorf("%s: got %+v, %+v, want the headline %q", what, got[0], r, c.want)
		}
	}
}

// The headlines and sentences here are of the user's briefs of 19 to 27
// December 2026, with the numbers they were written from.
func TestWhatIsNearARecordIsReadFromTheNumber(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text                   string
		value, highest, lowest float64
		sources                string
		want                   bool
	}{
		{text: "Weekly operations near 2023 record", value: 0.152, highest: 13.3, lowest: 0.08, want: true},
		{text: "World Chain value rises toward record high", value: 39, highest: 100, lowest: 29, want: true},
		{text: "RARI surge nears historical high gap", value: 25, highest: 100, lowest: 17, want: true},
		{text: "Fraxtal transaction surge nears all time high", value: 334536, highest: 511943, lowest: 60000, want: true},
		{text: "This activity level approaches the record of 511,943 set on June 1, 2025.", value: 334536, highest: 511943, lowest: 60000, want: true},
		{text: "Ink transactions approach all time record", value: 7.82, highest: 9.79, lowest: 0.9},
		{text: "Arbitrum One activity nears record low", value: 23, highest: 100, lowest: 20},
		{text: "Arbitrum One activity nears record low", value: 23, highest: 100, lowest: 10, want: true},
		// A low, however it is said, is held to the lowest.
		{text: "Activity near record-low levels", value: 11, highest: 100, lowest: 10},
		{text: "Fees near the lowest on record", value: 11, highest: 100, lowest: 10},
		{text: "Fees are close to their lowest level on record.", value: 11, highest: 100, lowest: 10},
		{text: "Volume near record weekly low", value: 11, highest: 100, lowest: 10},
		{text: "Fees near the lowest on record", value: 40, highest: 100, lowest: 10, want: true},
		{text: "Fees near the highest on record", value: 40, highest: 100, lowest: 10, want: true},
		// A share of the record, and a day that is over.
		{text: "Operations are close to a third of their record.", value: 36, highest: 100, lowest: 4},
		{text: "Operations are just under half their record.", value: 48, highest: 100, lowest: 4},
		{text: "Operations have fallen since nearing a record in June.", value: 36, highest: 100, lowest: 4},
		// Another number of the chain that a page says is near its record.
		{text: "USDe on Ink nears its all-time high", value: 1, highest: 9, lowest: 1, sources: "USDe supply on Ink is approaching an all-time high."},
		// What is no claim of being near one.
		{text: "Fraxtal revenue hits record", value: 36, highest: 100, lowest: 4},
		{text: "Operations are still far from their record.", value: 36, highest: 100, lowest: 4},
		{text: "Operations are nowhere near their record.", value: 36, highest: 100, lowest: 4},
		{text: "Fees near a high of the year", value: 36, highest: 100, lowest: 4},
		{text: "Weekly operations near 2023 record"},
	} {
		h := heights{value: c.value, highest: c.highest, lowest: c.lowest}
		if got := h.denies(c.text, c.sources); got != c.want {
			t.Errorf("%q with %v of %v to %v: denied is %v, want %v", c.text, c.value, c.lowest, c.highest, got, c.want)
		}
	}
}

// Every word of the user's own is held to the number the same way.
func TestYourOwnRecordIsHeldToTheNumberToo(t *testing.T) {
	t.Parallel()
	s, items := gnosis()
	s.HandEdit = &store.Draft{Headline: "Gnosis Chain nears its record", Blurb: "It was a busy week."}
	m := &checker{checks: []map[string]ruling{nil}, instead: map[string]string{"nears": "Gnosis Chain operations up 88 %"}}
	found, _, err := backing(t, m.ask).CheckWords(context.Background(), WordsCheck{story: s, mine: typedSentences(s), in: reading{items: items}})
	if err != nil || len(found) != 2 || found[0].Differs || !found[1].Differs {
		t.Errorf("got %+v, err %v, want the headline alone in red", found, err)
	}
}

// A finding from before the highest and the lowest were kept has its year.
func TestAnOlderFindingIsReadByItsYear(t *testing.T) {
	t.Parallel()
	s, items := gnosis()
	items["f"].Series.Highest, items["f"].Series.Lowest = 0, 0
	if got := heightsOf(s, items); got.highest != 8e6 || got.lowest != 3.8e6 || got.value != 7.2e6 {
		t.Errorf("got %+v, want the heights of its year", got)
	}
}
