package stories

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// fund is a story told from a list's finding about one fund, with a fact research
// found in an earlier brief's story of another fund of that list.
func fund() (store.Story, map[string]store.Item) {
	day := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	of := func(name, much string, back int) store.Number {
		return store.Number{Of: name, What: "fees on Ethereum", Much: much, To: day.AddDate(0, 0, -30*back), Days: 30}
	}
	it := store.Item{ID: "f", Kind: "finding", URL: "https://defillama.com/fees", At: day, Title: "Alpha Fund climbs to 5th in fees on Ethereum, from 10th",
		Text:    "Alpha Fund: $1.73 million in the 30 days to 28 December 2026, 5th of 16 protocols on the board. Alpha Fund in the 30 days before: $1.39 million, 10th. The top 5 in the 30 days to 28 December 2026: Omega Trust $3.25 million, Alpha Fund $1.73 million.",
		Numbers: []store.Number{of("Alpha Fund", "$1.73 million", 0), of("Alpha Fund", "$1.39 million", 1), of("Omega Trust", "$3.25 million", 0)}}
	other := store.Fact{ID: 1, Page: "brief:2026-12-27/omega", Quote: "Omega Trust in the 30 days before: $1.28 million, 11th.", Numbers: []store.Number{of("Omega Trust", "$1.28 million", 1)}}
	return store.Story{ID: "alpha", Headline: it.Title, Items: []string{"f"}, Research: &store.Research{Facts: []store.Fact{other}}}, map[string]store.Item{"f": it}
}

// A number the app knows whole is bent where a sentence gives it to another or to
// one day, and never where anything speaks for the sentence.
func TestANumberIsBentOnlyWhereNothingSpeaksForTheSentence(t *testing.T) {
	t.Parallel()
	s, items := fund()
	for _, c := range []struct {
		name, before, text, page string
		of                       string
	}{
		{name: "another fund's, told as its own", text: "It paid $1.28 million in the 30 days before.", of: "Omega Trust"},
		{name: "another fund's, with its name", text: "Omega Trust paid $1.28 million in the 30 days before."},
		{name: "another fund's, named the sentence before", before: "Omega Trust is larger.", text: "It paid $1.28 million a month before."},
		{name: "one a page gives to the fund too", text: "It raised $1.28 million.", page: "Alpha Fund raised $1.28 million in May."},
		{name: "another number that begins like it", text: "It paid $1.3 million in the 30 days before."},
		{name: "30 days told as one", text: "On 28 December 2026, the fund paid $1.73 million.", of: "Alpha Fund"},
		{name: "30 days told as a day's", text: "It pays $1.7 million a day in fees, all in one day.", of: "Alpha Fund"},
		{name: "30 days, said to be", text: "The fund paid $1.73 million in the 30 days to 28 December 2026."},
		{name: "30 days, said before", before: "Fees over 30 days grew.", text: "They reached $1.73 million on 28 December 2026."},
		{name: "no day", text: "The fund paid $1.73 million."},
		{name: "one a page gives to that day too", text: "On 28 December 2026, the fund paid $1.73 million.", page: "Alpha Fund paid $1.73 million on 28 December."},
		{name: "a number nobody knows", text: "On 28 December 2026, the fund paid $9 million."},
	} {
		k := readingsOf(s, items)
		n, ok := k.bent(c.before, c.text, items["f"].Text+"\n"+c.page)
		if ok != (c.of != "") || n.Of != c.of {
			t.Errorf("%s: %q bends %+v, %v, want one of %q", c.name, c.text, n, ok, c.of)
		}
	}
}

// A sentence that bends a number is written again by what the app knows of it. It
// goes where that comes to nothing, or bends one still, and stays in red only
// where a draft has nothing else.
func TestABentNumberIsPutRightOrGoes(t *testing.T) {
	t.Parallel()
	const right, bent, mended = "Alpha Fund buys treasury bills.", "It paid $1.28 million in the 30 days before.", "It paid $1.39 million in the 30 days before."
	s, items := fund()
	for name, c := range map[string]struct {
		blurb   string
		instead string
		fails   bool
		want    store.Draft
	}{
		"put right":            {blurb: right + " " + bent, instead: mended, want: store.Draft{Blurb: right + " " + mended, Mended: bent}},
		"still bent":           {blurb: right + " " + bent, instead: "It paid fees of $1.28 million.", want: store.Draft{Blurb: right, Mended: bent}},
		"no word of the model": {blurb: right + " " + bent, fails: true, want: store.Draft{Blurb: right, Mended: bent}},
		"all there is":         {blurb: bent, instead: "", want: store.Draft{Blurb: bent, Unstated: bent}},
		"nothing bent":         {blurb: right + " " + mended, want: store.Draft{Blurb: right + " " + mended}},
	} {
		m, r := &checker{checks: []map[string]ruling{nil, nil}, instead: map[string]string{"$1.28": c.instead}}, &Result{}
		mending := ""
		ask := func(ctx context.Context, a Ask) (string, error) {
			if strings.HasPrefix(a.Name, "the mending") {
				if mending = a.User; c.fails {
					return "", errors.New("the model is gone")
				}
			}
			return m.ask(ctx, a)
		}
		got := backing(t, ask).checked(t.Context(), r, []store.Draft{{Blurb: c.blurb}}, func(drafts []store.Draft) factCheck { return BackedCheck(s, drafts, items, nil, "", nil) })
		got[0].Checked = 0
		if got[0] != c.want {
			t.Errorf("%s: the draft is %+v, want %+v", name, got[0], c.want)
		}
		if strings.Contains(c.blurb, bent) != (r.Bent == 1) || r.Bent == 1 && !strings.Contains(mending, "Sentence 2: Omega Trust, fees on Ethereum: $1.28 million in the 30 days to 28 November 2026.") && !strings.Contains(mending, "Sentence 1: Omega Trust") {
			t.Errorf("%s: %d bent, and the model was told %q", name, r.Bent, mending)
		}
	}
}

// What a round made of the numbers the app knows whole is kept as a choice: the
// bent sentence among those that told theirs rightly, and none where all did.
func TestARoundKeepsWhichSentenceBentANumber(t *testing.T) {
	t.Parallel()
	const right, bent = "Alpha Fund paid $1.73 million in 30 days.", "It paid $1.28 million before."
	s, items := fund()
	id := func(words string) string { return store.Sentence{Page: s.ID, Words: words}.ID() }
	for name, c := range map[string]struct {
		blurb string
		of    []string
		best  int
	}{
		"one bent":  {right + " " + bent, []string{id(right), id(bent)}, 2},
		"none bent": {right + " It is a fund.", []string{id(right)}, 0},
		"no number": {"It is a fund.", nil, 0},
	} {
		check := BackedCheck(s, []store.Draft{{Blurb: c.blurb}}, items, nil, "", nil)
		rulings := make([]ruling, len(check.all))
		for i, x := range check.all {
			rulings[i].mixed = 0.1
			_, rulings[i].bent = check.bends(i, x.text)
		}
		got := check.told(rulings)
		if c.of == nil {
			if len(got) != 0 {
				t.Errorf("%s: kept %+v", name, got)
			}
			continue
		}
		if len(got) != 1 || !slices.Equal(got[0].Of, c.of) || got[0].Best != c.best || got[0].About != s.ID || len(got[0].Hints) != len(c.of) || !slices.Equal(got[0].Hints[0], []float64{0, 0, 0.1}) {
			t.Errorf("%s: kept %+v, want of %v the %d", name, got, c.of, c.best)
		}
	}
}
