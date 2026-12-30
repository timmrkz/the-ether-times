package graph

import (
	"slices"
	"testing"
	"time"

	"ethertimes/internal/store"
)

func day(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }

func fact(id, words string, d int) Fact { return Take(Fact{ID: id, Words: words, Day: day(d)}) }

// What two sentences say of each other decides whether news is old, a question
// answered or a draft in doubt, so what cannot be told has to stay Unknown.
func TestTwoFactsAreHeldAgainstEachOther(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, a, b string
		is         Relation
	}{
		{"one act told twice", "Coinbase launched a tokenized Nvidia pool on Base.", "Coinbase has launched a tokenized Nvidia pool on Base.", Same},
		{"a headline tells it as now, and small", "aave paused its v2 markets.", "Aave pauses its V2 markets.", Same},
		{"a vote that was open has passed", "The vote on Aave's fee switch is open.", "The vote on Aave's fee switch has passed.", NextStep},
		{"what was planned is done", "Binance will list Plasma on Monday.", "Binance listed Plasma.", NextStep},
		{"other names", "Coinbase bought Deribit.", "Kraken bought NinjaTrader.", Other},
		{"the vote is on something else", "The vote on Aave's fee switch is open.", "The vote on Aave's budget has passed.", Unknown},
		{"on another chain", "Coinbase launched a tokenized Nvidia pool on Base.", "Coinbase launched a tokenized Nvidia pool on Arbitrum.", Unknown},
		{"another amount", "Coinbase bought Deribit for $2.9 billion.", "Coinbase bought Deribit for $3.1 billion.", Unknown},
		{"denied on another day", "MakerDAO approved the budget.", "MakerDAO did not approve the budget.", Unknown},
		{"a name does many things", "The SEC delayed its decision on Grayscale's fund.", "The SEC approved Grayscale's fund.", Unknown},
		{"a name alone is no event", "The SEC said it could consult the CFTC.", "The SEC believes lower costs could benefit investors.", Unknown},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a, b := fact("a", c.a, 20), fact("b", c.b, 22)
			if got := Compare(a, b).Is; got != c.is {
				t.Errorf("%q and then %q: %v, not %v", c.a, c.b, got, c.is)
			}
			if got := Compare(b, a).Is; got != c.is {
				t.Errorf("handed over the other way round: %v, not %v", got, c.is)
			}
		})
	}
	if got := Compare(fact("a", "MakerDAO approved the budget.", 20), fact("b", "MakerDAO did not approve the budget.", 20)).Is; got != Against {
		t.Errorf("approved and not approved on one day: %v", got)
	}
}

func TestAFactFillsWhatAQuestionAsksFor(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		question, fact string
		is             Relation
	}{
		{"Who bought Deribit?", "Coinbase bought Deribit for $2.9 billion.", Fills},
		{"Who audited Panoptic?", "Panoptic was audited by CertiK.", Fills},
		{"How much did Binance recover from Arbitrum?", "Binance has recovered $12.61 million in ETH from Arbitrum.", Fills},
		{"What did Aave pause?", "Aave paused its V2 markets.", Fills},
		{"Who bought Deribit?", "Deribit was bought in May.", Unknown},
		{"Who audited Panoptic?", "CertiK audited Euler.", Unknown},
	} {
		if got := Compare(Ask("q", c.question), Take(Fact{Words: c.fact})).Is; got != c.is {
			t.Errorf("%q by %q: %v, not %v", c.question, c.fact, got, c.is)
		}
	}
}

// Numbers the app read itself are held against each other by whose they are, what
// they count and their days, whatever the words around them.
func TestNumbersAgreeOrSpeakAgainstEachOther(t *testing.T) {
	t.Parallel()
	of := func(whose, much string, to int) Fact {
		return Take(Fact{Words: "In the 30 days: " + much + ".", Day: day(to), Numbers: []store.Number{{Of: whose, What: "fees", Much: much, To: day(to), Days: 30}}})
	}
	ours := of("Invesco USTB", "$1.28 million", 28)
	if got := Compare(ours, of("Invesco USTB", "$1.3 million", 28)).Is; got != Same {
		t.Errorf("a number cut shorter: %v", got)
	}
	if got := Compare(ours, of("Invesco USTB", "$2.4 million", 28)).Is; got != Against {
		t.Errorf("another amount for the same days: %v", got)
	}
	if got := Compare(ours, of("BlackRock BUIDL", "$1.28 million", 28)).Is; got != Other {
		t.Errorf("another fund's number: %v", got)
	}
	later := Compare(ours, of("Invesco USTB", "$2.4 million", 29))
	if later.Is != Unknown || later.Days < 0.93 || later.Days > 0.94 {
		t.Errorf("a day later 29 of 31 days are shared: %+v", later)
	}
}

func TestAStoryIsOldOnlyWhereAllOfItWasTold(t *testing.T) {
	t.Parallel()
	told := []Fact{fact("a", "Panoptic paused its V2 markets.", 20), fact("b", "The vote on Aave's fee switch is open.", 20)}
	paused, passed, bought := fact("c", "Panoptic has paused its V2 markets.", 22), fact("d", "The vote on Aave's fee switch has passed.", 22), fact("e", "Kraken bought NinjaTrader.", 22)
	for _, c := range []struct {
		news []Fact
		is   Relation
	}{
		{[]Fact{paused}, Same},
		{[]Fact{passed}, NextStep},
		{[]Fact{paused, passed}, NextStep},
		{[]Fact{bought}, Other},
		{[]Fact{paused, bought}, Unknown},
		{nil, Unknown},
	} {
		if got := CompareAll(c.news, told); got != c.is {
			t.Errorf("%d facts of news: %v, not %v", len(c.news), got, c.is)
		}
	}
}

func TestFindGivesTheFactsOnTheRarestNamesFirst(t *testing.T) {
	t.Parallel()
	g := New([]Fact{
		fact("1", "Coinbase listed Sonic on Base.", 20),
		fact("2", "Coinbase bought Deribit for $2.9 billion.", 21),
		fact("3", "Coinbase opened an office in Paris.", 22),
		fact("4", "Kraken bought NinjaTrader.", 22),
	})
	var ids []string
	for _, n := range g.Find(Ask("q", "Who does Coinbase and Deribit belong to?"), 9, nil) {
		ids = append(ids, n.Fact.ID)
	}
	if !slices.Equal(ids, []string{"2", "3", "1"}) {
		t.Errorf("the one on Deribit, then the newest on Coinbase, and none on Kraken: %v", ids)
	}
	if got := g.Find(Ask("q", "who bought deribit?"), 1, nil); len(got) != 1 || got[0].Is != Fills {
		t.Errorf("asked in small letters: %+v", got)
	}
	near := func(f Fact) float64 { return map[string]float64{"1": 2}[f.ID] }
	if got := g.Find(Ask("q", "What did Coinbase do with Deribit?"), 1, near); got[0].Fact.ID != "1" {
		t.Errorf("one much nearer in meaning goes first: %v", got[0].Fact.ID)
	}
	if got := g.Find(g.facts[3], 9, nil); len(got) != 0 {
		t.Errorf("a fact is not near itself: %v", got)
	}
}

func TestNamesAreFoundWithAndWithoutCapitals(t *testing.T) {
	t.Parallel()
	for text, want := range map[string][]string{
		"Coinbase bought Deribit for $2.9 billion.": {"coinbase", "deribit"},
		"aave paused its v2 markets.":               {"aave"},
		"The merge of two pools took a day.":        nil,
	} {
		if got := Nodes(text); !slices.Equal(got, want) {
			t.Errorf("%q: %v, not %v", text, got, want)
		}
	}
}
