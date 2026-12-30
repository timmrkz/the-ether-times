package research

import (
	"slices"
	"testing"

	"ethertimes/internal/grammar"
	"ethertimes/internal/graph"
	"ethertimes/internal/store"
)

// fact is what words on the page at link tell, and which of it has the act.
func fact(t *testing.T, link, words, act string) (graph.Fact, int) {
	t.Helper()
	f := graph.Take(graph.Fact{Page: link, Words: words})
	at := slices.IndexFunc(f.Small, func(s grammar.Fact) bool { return s.Act.Word == act })
	if at < 0 {
		t.Fatalf("no %q in %+v", act, f.Small)
	}
	return f, at
}

// The same words on another site, another page of one site, a second one that quotes the
// same company and what the app wrote itself add nothing to a fact. Somebody who tells it
// on their own does, in a short sentence too.
func TestEachOriginHasOneVoice(t *testing.T) {
	t.Parallel()
	const site, words, others0 = "https://a.example/deal", "Coinbase bought Deribit for $2.93 billion.", "The exchange Deribit was bought by Coinbase for $2.93 billion."
	const kraken, account, blog = "https://www.kraken.com/deal", "https://twitter.com/kraken/status/1", "https://blog.kraken.com/deal"
	for name, c := range map[string]struct {
		page, words string
		others      []graph.Fact
		want        int
	}{
		"nobody else":              {site, words, nil, 0},
		"another in its own words": {site, words, []graph.Fact{{Page: "https://b.example/1", Words: others0}}, 1},
		"another in plain order":   {site, words, []graph.Fact{{Page: "https://b.example/1", Words: "Coinbase bought the options venue Deribit for $2.93 billion."}}, 1},
		"two, each in its own":     {site, words, []graph.Fact{{Page: "https://b.example/1", Words: others0}, {Page: "https://x.com/carol/status/1", Words: "On Monday Deribit was bought for $2.93 billion by Coinbase."}}, 2},
		"two that quote one":       {site, words, []graph.Fact{{Page: "https://b.example/1", Words: "Coinbase said that it bought Deribit."}, {Page: "https://c.example/1", Words: "The owners of Deribit agreed to a price of $2.93 billion, Coinbase said."}}, 1},
		"a copy":                   {site, words, []graph.Fact{{Page: "https://b.example/1", Words: "Breaking: " + words}}, 0},
		"a copy with a few more":   {site, "On Monday the largest American exchange, Coinbase, bought Deribit for $2.93 billion.", []graph.Fact{{Page: "https://b.example/1", Words: "On Monday the largest American crypto exchange, Coinbase, bought its rival Deribit for $2.93 billion."}}, 0},
		"another page of its site": {site, words, []graph.Fact{{Page: "https://a.example/more", Words: others0}}, 0},
		"its site, a source named": {site, words, []graph.Fact{{Page: "https://a.example/more", Words: "Kraken said that Deribit was bought by Coinbase for $2.93 billion."}}, 0},
		"no page, the app's own":   {site, words, []graph.Fact{{Page: "brief:2026-12-20", Words: others0}}, 0},
		"its account and its blog": {kraken, words, []graph.Fact{{Page: account, Words: others0}, {Page: blog, Words: others0}}, 0},
		"it is quoted":             {account, words, []graph.Fact{{Page: "https://b.example/1", Words: "Kraken said that Deribit was bought by Coinbase for $2.93 billion."}}, 0},
		"two letters by two":       {"https://ann.substack.com/p/1", words, []graph.Fact{{Page: "https://bob.substack.com/p/1", Words: others0}}, 1},
		"two names alike":          {"https://crypto.news/1", words, []graph.Fact{{Page: "https://cryptoslate.com/1", Words: others0}}, 1},
	} {
		f, at := fact(t, c.page, c.words, "bought")
		if got := others(f, at, graph.TakeAll(c.others)); len(got) != c.want {
			t.Errorf("%s: %d, want %d", name, len(got), c.want)
		}
	}
}

// Whoever tells the fact that has the answer speaks for it, wherever the app kept them, and
// so does the user where they said it is right. What they said of the question itself does
// not: the hint would know what it is there to learn.
func TestMemoryAndTheUserSpeakForAFact(t *testing.T) {
	t.Parallel()
	const kept, about = "https://kept.example", "s?1"
	f, at := fact(t, "https://a.example", "Coinbase bought Deribit for $2.93 billion.", "bought")
	const same, another = "The exchange Deribit was bought by Coinbase for $2.93 billion.", "The exchange Deribit was bought by Coinbase for $1.5 billion."
	for name, c := range map[string]struct {
		held, right, of string
		want            float64
	}{
		"kept from another":       {held: same, want: 0.5},
		"another price":           {held: another},
		"and the user said so":    {held: same, right: same, of: "s?2", want: 2. / 3},
		"said of this question":   {held: same, right: same, of: about, want: 0.5},
		"said of another's price": {held: another, right: another, of: "s?2"},
	} {
		r := Run{
			Archive: ArchiveFrom(slices.Values(briefs(nil, []store.Item{{ID: "k", URL: kept, Title: "Options", Text: c.held}})), nil),
			Right: func(but string) map[string]bool {
				return map[string]bool{store.Sentence{Words: c.right, Page: kept}.ID(): c.of != but}
			},
		}
		if got := r.voices(t.Context(), nil, f, at, about, nil); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	// What the run has just read is no memory yet, and speaks too.
	if got := (Run{}).voices(t.Context(), nil, f, at, about, taken([]found{foundOf(again{page: kept, words: same}, 1)})); got != 0.5 {
		t.Errorf("read in this run: %v, want 0.5", got)
	}
}

// What the user pressed before the app asked who else tells an answer still teaches it the
// rest, and nothing of that.
func TestAnOlderPickSaysNothingOfVoices(t *testing.T) {
	t.Parallel()
	older := []float64{0.8, 0.6, 1, 0, 0.5, 0.5, 0.1}
	for _, c := range []struct {
		way  int
		had  []float64
		want []float64
	}{
		{3, older, append(slices.Clone(older), 0)},
		{answersWay, append(slices.Clone(older), 0.5), append(slices.Clone(older), 0.5)},
		{answersWay, older, nil},
	} {
		if got := AnswerHints(store.Choice{Kind: store.ChoiceAnswers, Way: c.way, Hints: [][]float64{c.had}}, 0); !slices.Equal(got, c.want) {
			t.Errorf("way %d with %d hints: %v, want %v", c.way, len(c.had), got, c.want)
		}
	}
}
