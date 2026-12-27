package lab

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// saysWhat is a model that finds a page to say a sentence only where the page
// has each of its words with a capital, and takes a sentence apart at its "and".
func saysWhat(_ context.Context, a stories.Ask) (string, error) {
	if len(a.Choices) == 0 {
		return `{"statements":["` + strings.Join(strings.Split(strings.TrimSuffix(a.User, "."), " and "), `","`) + `"]}`, nil
	}
	list, page, _ := strings.Cut(a.User, "\nSentences of one page")
	page, _, _ = strings.Cut(page, "\nGive one verdict")
	var odds []string
	for _, line := range strings.Split(strings.TrimSpace(list), "\n")[1:] {
		_, says, _ := strings.Cut(line, ". ")
		yes := 0.9
		for _, w := range strings.Fields(strings.TrimSuffix(says, ".")) {
			if w != strings.ToLower(w) && !strings.Contains(page, w) {
				yes = 0.1
			}
		}
		odds = append(odds, fmt.Sprintf("[%.1f,%.1f]", yes, 1-yes))
	}
	return "[" + strings.Join(odds, ",") + "]", nil
}

// Two pages each tell a half. Only what one of them says alone is told, a
// sentence whose statements each have a page of their own is no hole, and one
// with a statement no page says is. No page is asked for nothing.
func TestASentenceIsToldOnlyByOnePage(t *testing.T) {
	t.Parallel()
	facts := []store.Fact{
		{ID: 1, Quote: "Alba sold Birch.", Page: "https://one.example/a"},
		{ID: 2, Before: "Alba is a fund.", Quote: "It bought Cedar.", Page: "https://two.example/b", Also: []string{"https://three.example/c"}},
		{ID: 3, Quote: "Dorn runs it.", Page: "https://three.example/c"},
	}
	for name, tc := range map[string]struct {
		research  store.Research
		came      string
		said      string
		page      string
		partPages string
		asks      int
	}{
		"one page says it": {
			research: store.Research{Core: "Alba bought Cedar (2, 3)."},
			came:     Told, said: "0 of 1 said by no one page, 0 holes", page: "https://two.example/b",
			asks: 2,
		},
		"two pages joined": {
			research: store.Research{Core: "Birch went to Dorn."},
			came:     Hole, said: "1 of 1 said by no one page, 1 holes",
			asks: 4,
		},
		"a page that only states a fact again": {
			research: store.Research{Core: "Cedar went to Alba and Dorn."},
			came:     Told, said: "0 of 1 said by no one page, 0 holes", page: "https://three.example/c",
			asks: 3,
		},
		"each half has a page": {
			research: store.Research{Core: "Alba sold Birch and Alba bought Cedar."},
			came:     Told, said: "1 of 1 said by no one page, 0 holes", page: "", partPages: "https://one.example/a https://two.example/b",
			asks: 6,
		},
		"each half has a page, of somebody without a name": {
			research: store.Research{Core: "an investor sold Birch and an investor bought Cedar."},
			came:     Hole, said: "1 of 1 said by no one page, 1 holes", partPages: "https://one.example/a https://two.example/b",
			asks: 7,
		},
		"a half no page says": {
			research: store.Research{Core: "Alba sold Birch.", Background: "Alba is a fund.", Bridges: []store.Bridge{{Words: "Alba sold Birch and Emil bought Cedar."}}},
			came:     Hole, said: "1 of 3 said by no one page, 1 holes", partPages: "https://one.example/a ",
			asks: 7,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, brief := opened(t)
			tc.research.Facts = facts
			if err := st.UpdateBrief(brief, func(b *store.Brief) error { b.Stories[0].Research = &tc.research; return nil }); err != nil {
				t.Fatal(err)
			}
			asks := 0
			l := &Lab{Store: st, Model: func(ctx context.Context, a stories.Ask) (string, error) { asks++; return saysWhat(ctx, a) }}
			o, err := l.one(t.Context(), Test{Key: "onepage", try: onePage}, Case{No: 1, Brief: brief, Story: "s"})
			if err != nil {
				t.Fatal(err)
			}
			if o.Came != tc.came || o.Said != tc.said {
				t.Errorf("it came to %q, %q, %q, want %q, %q", o.Came, o.Said, o.Why, tc.came, tc.said)
			}
			if asks != tc.asks {
				t.Errorf("it asked %d times, want %d", asks, tc.asks)
			}
			var parts []string
			for _, c := range o.Checks {
				for _, p := range c.Parts {
					page := p.Page
					if p.Odds < saidAt {
						page = ""
					}
					parts = append(parts, page)
				}
			}
			if got := strings.Join(parts, " "); got != tc.partPages {
				t.Errorf("its statements are said by %q, want %q", got, tc.partPages)
			}
			if tc.page != "" && o.Checks[0].Page != tc.page {
				t.Errorf("the page is %q, want %q", o.Checks[0].Page, tc.page)
			}
		})
	}
}

func TestWhoIsNameless(t *testing.T) {
	t.Parallel()
	for says, want := range map[string]bool{
		"An early Ethereum investor sold Birch.": true,
		"The wallets bought Cedar.":              true,
		"Whales sold Birch.":                     true,
		"An investor of Ethereum sold Birch.":    true,
		"The address moved Birch.":               true,
		"The investor Emil sold Birch.":          false,
		"The Alba investor sold Birch.":          false,
		"Alba's wallet bought Cedar.":            false,
		"The fund Alba runs is old.":             false,
		"Alba sold Birch to an investor.":        false,
		"The upgrade raises the limit.":          false,
		"":                                       false,
	} {
		if got := nameless(says); got != want {
			t.Errorf("%q is nameless: %t, want %t", says, got, want)
		}
	}
}

// An answer that does not fit the sentences fails the case and is never read
// as a hole.
func TestAnAnswerThatDoesNotFitIsNoHole(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]string{
		"too few sentences": `[]`, "too few odds": `[[0.1]]`, "no odds": `{"checks":["no"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, brief := opened(t)
			if err := st.UpdateBrief(brief, func(b *store.Brief) error {
				b.Stories[0].Research.Facts = []store.Fact{{ID: 1, Quote: "It is live.", Page: "https://one.example/a"}}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			l := &Lab{Store: st, Model: func(context.Context, stories.Ask) (string, error) { return answer, nil }}
			o, err := l.one(t.Context(), Test{Key: "onepage", try: onePage}, Case{No: 1, Brief: brief, Story: "s"})
			if err != nil {
				t.Fatal(err)
			}
			if o.Came != Failed || o.Why == "" || strings.Contains(o.Said, "hole") {
				t.Errorf("it came to %q, %q, %q", o.Came, o.Why, o.Said)
			}
		})
	}
}
