package research

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/engine/reader"
	"ethertimes/internal/graph"
	"ethertimes/internal/store"
)

// Whoever gives the same answer to a question tells the same fact, in whatever words. The
// same words on another site, another page of one site, a second one that quotes the same
// company and what the app wrote itself add nothing to it.
func TestEachOriginHasOneVoice(t *testing.T) {
	t.Parallel()
	const site, words, else1 = "https://a.example/deal", "Coinbase bought Deribit for $2.93 billion.", "In the largest deal of the year $2.93 billion went to the owners of Deribit."
	const account, blog = "https://twitter.com/kraken/status/1", "https://blog.kraken.com/deal"
	for name, c := range map[string]struct {
		page, words string
		others      map[string]string
		want        int
	}{
		"nobody else":                     {site, words, nil, 0},
		"another in its own words":        {site, words, map[string]string{"https://b.example/1": else1}, 1},
		"another in plain order":          {site, words, map[string]string{"https://b.example/1": "Coinbase bought the options venue Deribit for $2.93 billion."}, 1},
		"two, each in its own":            {site, words, map[string]string{"https://b.example/1": else1, "https://x.com/carol/status/1": "The price for the options venue was $2.93 billion."}, 2},
		"two that quote one":              {site, words, map[string]string{"https://b.example/1": "Kraken said that $2.93 billion was paid.", "https://c.example/1": "The owners of Deribit got $2.93 billion, Kraken said."}, 1},
		"a copy":                          {site, words, map[string]string{"https://b.example/1": "Breaking: " + words}, 0},
		"a copy with a few more":          {site, "On Monday the largest American exchange, Coinbase, bought Deribit for $2.93 billion.", map[string]string{"https://b.example/1": "On Monday the largest American crypto exchange, Coinbase, bought its rival Deribit for $2.93 billion."}, 0},
		"another page of its site":        {site, words, map[string]string{"https://a.example/more": else1}, 0},
		"its site, a source named":        {site, words, map[string]string{"https://a.example/more": "Kraken said that $2.93 billion was paid."}, 0},
		"no page, the app's own":          {site, words, map[string]string{"brief:2026-12-20": else1}, 0},
		"the app's own, from there":       {"brief:2026-12-20", words, map[string]string{"https://b.example/1": else1}, 0},
		"its account and its blog":        {"https://www.kraken.com/deal", words, map[string]string{account: else1, blog: else1}, 0},
		"it is quoted":                    {account, words, map[string]string{"https://b.example/1": "Kraken said that $2.93 billion was paid."}, 0},
		"it is quoted by its report":      {account, words, map[string]string{"https://b.example/1": "The owners of Deribit got $2.93 billion on Monday, according to Kraken’s report."}, 0},
		"whom it has it from is not said": {site, words, map[string]string{"https://b.example/1": "The owners of Deribit got $2.93 billion on Monday, according to the report."}, 0},
		"a paper with a the is quoted":    {"https://www.theblock.co/1", words, map[string]string{"https://b.example/1": "The owners of Deribit got $2.93 billion on Monday, according to The Block."}, 0},
		"two letters by two":              {"https://ann.substack.com/p/1", words, map[string]string{"https://bob.substack.com/p/1": else1}, 1},
		"two names alike":                 {"https://crypto.news/1", words, map[string]string{"https://cryptoslate.com/1": else1}, 1},
	} {
		of := func(page, words string) voice {
			return voice{graph.Take(graph.Fact{Page: page, Words: words}), "$2.93 billion"}
		}
		var same []voice
		for page, words := range c.others {
			same = append(same, of(page, words))
		}
		if got := others("How much did Coinbase pay for Deribit?", of(c.page, c.words), same); len(got) != c.want {
			t.Errorf("%s: %d, want %d", name, len(got), c.want)
		}
	}
}

// Whoever gives the same answer speaks for it, read in this run or kept from an earlier
// one, and so does the user where they said it is right. What they said for the story
// itself does not: the hint would know what it is there to learn.
func TestWhatWasReadMemoryAndTheUserSpeakForAnAnswer(t *testing.T) {
	t.Parallel()
	const page, about = "https://b.example", "s?1"
	const same, another = "Coinbase paid $2.9 billion for Deribit, the largest deal of the year.", "A rival had offered $1.5 billion in cash and stock for Deribit a month before."
	first := foundOf(again{page: "https://a.example", words: "Coinbase bought Deribit for $2.93 billion on Monday."}, 1)
	price := func(words string) reader.Mark { // what the reading model marks
		at := strings.Index(words, "$")
		return reader.Mark{From: at, To: at + strings.Index(words[at:], "illion") + len("illion"), Sure: 0.9}
	}
	first.read, first.mark = true, price(first.words)
	for name, c := range map[string]struct {
		read, kept, right, of string
		want                  float64
	}{
		"nobody":                {},
		"read":                  {read: same, want: 0.5},
		"kept":                  {kept: same, want: 0.5},
		"both, which is one":    {read: same, kept: same, want: 0.5},
		"another price":         {read: another, kept: another},
		"denied":                {read: "Coinbase did not pay $2.93 billion for Deribit, its spokesman wrote."},
		"asked":                 {read: "Did Coinbase really pay $2.93 billion for Deribit?"},
		"paid by somebody else": {read: "Kraken paid $2.93 billion for Bitstamp in the largest deal of the year."},
		"and the user said so":  {kept: same, right: same, of: "s2?1", want: 2. / 3},
		"said for this story":   {kept: same, right: same, of: about, want: 0.5},
		"said of another price": {kept: another, right: another, of: "s2?1"},
	} {
		r := Run{Mark: func(_ context.Context, _ string, sentences []string) ([]reader.Mark, error) {
			out := make([]reader.Mark, len(sentences))
			for i, s := range sentences {
				if out[i] = price(s); !strings.Contains(s, "$2.9") {
					t.Errorf("%s: %q was read, which has no such price", name, s)
				}
			}
			return out, nil
		}, Right: func(but string) map[string]bool {
			return map[string]bool{store.Sentence{Words: c.right, Page: page}.ID(): c.of != but}
		}}
		if c.kept != "" {
			r.Archive = ArchiveFrom(slices.Values(briefs(nil, []store.Item{{ID: "k", URL: page, Title: "Options", Text: c.kept}})), nil)
		}
		all := []found{first}
		if c.read != "" {
			all = append(all, foundOf(again{page: page, words: c.read}, 1))
		}
		const asked = "How much did Coinbase pay for Deribit?"
		if got := r.voices(t.Context(), store.Question{Text: asked}, graph.Ask("", asked, time.Time{}), about, all[:1], all)[0]; got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
		r.Mark, r.Right = nil, nil
		if got := r.voices(t.Context(), store.Question{Text: asked}, graph.Ask("", asked, time.Time{}), about, all[:1], all)[0]; got != 0 {
			t.Errorf("%s: %v with nobody to say what a sentence answers", name, got)
		}
	}
}
