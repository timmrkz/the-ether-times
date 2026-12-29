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

// A number the app knows whole looks bent where a sentence gives it to another or
// to one day, and never where anything speaks for the sentence.
func TestANumberLooksBentOnlyWhereNothingSpeaksForTheSentence(t *testing.T) {
	t.Parallel()
	s, items := fund()
	for _, c := range []struct {
		name, before, text, page, fact string
		of                             string
	}{
		{name: "another fund's, told as its own", text: "It paid $1.28 million in the 30 days before.", of: "Omega Trust"},
		{name: "another fund's, with its name", text: "Omega Trust paid $1.28 million in the 30 days before."},
		{name: "another fund's, named the sentence before", before: "Omega Trust is larger.", text: "It paid $1.28 million a month before."},
		{name: "one a page gives to the fund too", text: "It raised $1.28 million.", page: "Alpha Fund raised $1.28 million in May."},
		{name: "one a fact gives to the fund too", text: "It raised $1.28 million.", fact: "Alpha Fund raised $1.28 million in May."},
		{name: "the same number of something else, by the week", text: "On 28 December, inflows were $1.73 million.", page: "Inflows this week: $1.73 million."},
		{name: "rounded, so it may be any other", text: "It paid $1.3 million in the 30 days before."},
		{name: "30 days told as one", text: "On 28 December 2026, the fund paid $1.73 million.", of: "Alpha Fund"},
		{name: "30 days told as the day it was read", text: "The fund paid $1.73 million on December 29.", of: "Alpha Fund"},
		{name: "30 days, said to be", text: "The fund paid $1.73 million in the 30 days to 28 December 2026."},
		{name: "30 days, in short", text: "Trailing 30d fees were $1.73 million on 28 December."},
		{name: "30 days, said before", before: "Fees over 30 days grew.", text: "They reached $1.73 million on 28 December 2026."},
		{name: "a day of something else", text: "After the upgrade on 3 December, fees climbed to $1.73 million."},
		{name: "a rate beside it", text: "The fund paid $1.73 million, about $58,000 per day."},
		{name: "no day", text: "The fund paid $1.73 million."},
		{name: "one a page gives to that day too", text: "On 28 December 2026, the fund paid $1.73 million.", page: "Alpha Fund paid $1.73 million on 28 December."},
		{name: "a number nobody knows", text: "On 28 December 2026, the fund paid $9 million."},
	} {
		s := s
		if c.fact != "" {
			s.Research = &store.Research{Facts: append(slices.Clone(s.Research.Facts), store.Fact{ID: 2, Quote: c.fact})}
		}
		got := readingsOf(s, items).bent(c.before, c.text, items["f"].Text+"\n"+c.page)
		if len(got) > 1 || (len(got) == 1) != (c.of != "") || len(got) == 1 && got[0].Of != c.of {
			t.Errorf("%s: %q bends %+v, want one of %q", c.name, c.text, got, c.of)
		}
	}
	// In a story of news the headline and its posts say whose a number may be.
	s.Items, items = []string{"n"}, map[string]store.Item{"n": {ID: "n", Title: "Omega Trust opens to everybody"}}
	if got := readingsOf(s, items).bent("", "It paid $1.28 million.", ""); got != nil {
		t.Errorf("the number of whom the news is about bends %+v", got)
	}
}

// Of a sentence that looks to bend a number the model hears what the app knows of
// it, and only the model's words take its place. Whatever else comes of that,
// the sentence stays as it was, with no red: it may be right, and the next one
// may lean on it.
func TestABentNumberIsPutRightByTheModelAlone(t *testing.T) {
	t.Parallel()
	const right, bent, mended = "Alpha Fund buys treasury bills.", "It paid $1.28 million in the 30 days before.", "It paid $1.39 million in the 30 days before."
	const next = "That is less than now."
	s, items := fund()
	for name, c := range map[string]struct {
		draft   store.Draft
		instead string
		fails   bool
		want    store.Draft
		told    string
	}{
		"put right":            {draft: store.Draft{Blurb: right + " " + bent + " " + next}, instead: mended, want: store.Draft{Blurb: right + " " + mended + " " + next, Mended: bent}, told: "sentence 2"},
		"given back as it is":  {draft: store.Draft{Blurb: right + " " + bent + " " + next}, instead: bent, want: store.Draft{Blurb: right + " " + bent + " " + next}, told: "sentence 2"},
		"nothing said of it":   {draft: store.Draft{Blurb: right + " " + bent + " " + next}, want: store.Draft{Blurb: right + " " + bent + " " + next}, told: "sentence 2"},
		"no word of the model": {draft: store.Draft{Blurb: right + " " + bent + " " + next}, fails: true, want: store.Draft{Blurb: right + " " + bent + " " + next}, told: "sentence 2"},
		"a headline":           {draft: store.Draft{Headline: "Fund paid $1.28 million", Blurb: right}, want: store.Draft{Headline: "Fund paid $1.28 million", Blurb: right}, told: "sentence 2"},
		"nothing bent":         {draft: store.Draft{Blurb: right + " " + mended}, want: store.Draft{Blurb: right + " " + mended}},
	} {
		m, r := &checker{checks: []map[string]ruling{nil, nil}, instead: map[string]string{"$1.28": c.instead}}, &Result{}
		mending := ""
		ask := func(ctx context.Context, a Ask) (string, error) {
			if mends(a) {
				if mending = a.User; c.fails {
					return "", errors.New("the model is gone")
				}
			}
			return m.ask(ctx, a)
		}
		got := backing(t, ask).checked(t.Context(), r, []store.Draft{c.draft}, func(drafts []store.Draft) factCheck { return BackedCheck(s, drafts, items, nil, "", nil) })
		got[0].Checked = 0
		if got[0] != c.want {
			t.Errorf("%s: the draft is %+v, want %+v", name, got[0], c.want)
		}
		told := "For " + c.told + ": Omega Trust, fees on Ethereum: $1.28 million in the 30 days to 28 November 2026."
		if (c.told != "") != (r.Bent == 1) || c.told != "" && !strings.Contains(mending, told) || c.told == "" && mending != "" {
			t.Errorf("%s: %d bent, and the model was told %q", name, r.Bent, mending)
		}
	}
}

// The user's own words are never held against the numbers the app knows: only
// what the sources contradict turns them red.
func TestTheUsersWordsAreNotHeldAgainstKnownNumbers(t *testing.T) {
	t.Parallel()
	s, items := fund()
	check := wordsCheck(s, []sentence{{text: "It paid $1.28 million in the 30 days before."}}, "", items, nil, nil)
	if got := check.bends(0, check.all[0].text); got != nil {
		t.Errorf("their sentence bends %+v", got)
	}
}

// A list tells the same sum two days running now and then, so the day of either is
// one the sum may be told as.
func TestASumOfTwoDaysRunningIsHeldToBoth(t *testing.T) {
	t.Parallel()
	s, items := fund()
	again := items["f"].Numbers[0]
	again.To = again.To.AddDate(0, 0, -5)
	s.Research = &store.Research{Facts: []store.Fact{{ID: 1, Quote: items["f"].Text, Numbers: []store.Number{again}}}}
	if got := readingsOf(s, items).bent("", "On 28 December 2026, the fund paid $1.73 million.", items["f"].Text); len(got) != 2 {
		t.Errorf("it bends %+v, want the sum of both days", got)
	}
}
