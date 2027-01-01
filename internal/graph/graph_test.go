package graph

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/grammar"
	"ethertimes/internal/store"
)

func day(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }

// TestWhatElseAQuestionSaysHasToAgree: Aave raised money twice, and the question is of
// one of the two.
func TestWhatElseAQuestionSaysHasToAgree(t *testing.T) {
	t.Parallel()
	ask := Ask("q", "When did Aave raise $20 million?", day(22))
	right := Compare(ask, fact("a", "Aave raised $20 million from Paradigm on Dec. 3.", 22), nil)
	other := Compare(ask, fact("b", "Aave raised $5 million from Paradigm on Dec. 9.", 22), nil)
	if right.Is != Fills || right.Filled != "Dec. 3" {
		t.Errorf("the $20 million: %v with %q", right.Is, right.Filled)
	}
	if other.Is == Fills || other.Fit >= right.Fit {
		t.Errorf("the $5 million: %v, fit %.2f beside %.2f", other.Is, other.Fit, right.Fit)
	}
}

// TestAQuestionPicksTheFactOfItsTime: two months stand side by side, neither takes the
// other's place, and each answers for itself.
func TestAQuestionPicksTheFactOfItsTime(t *testing.T) {
	t.Parallel()
	november, december := fact("a", "Kraken processed $24 million in November.", 22), fact("b", "Kraken processed $31 million in December.", 22)
	for question, want := range map[string]string{
		"How much did Kraken process in November?":      "$24 million",
		"How much did Kraken process in December 2026?": "$31 million",
		"What did Kraken do in November?":               "processed $24 million",
	} {
		ask := Ask("q", question, day(22))
		for _, f := range []Fact{november, december} {
			got := Compare(ask, f, nil)
			if right := strings.Contains(f.Words, want); right && got.Filled != want || !right && (got.Filled != "" || got.Is == Fills) {
				t.Errorf("%q of %q: %v with %q", question, f.Words, got.Is, got.Filled)
			}
		}
	}
}

// The day of a thing is not the day of the act.
func TestADayOfAThingIsNotTheActs(t *testing.T) {
	t.Parallel()
	f := fact("a", "Aave froze the pool on 10 December after the 2 December exploit.", 22)
	froze := slices.IndexFunc(f.Small, func(s grammar.Fact) bool { return s.Act.Word == "froze" })
	if got := f.When(froze); !got.From.Equal(day(10)) || !got.To.Equal(day(10)) {
		t.Errorf("frozen %v", got)
	}
	if got := Compare(Ask("q", "What did Aave freeze after the 2 December exploit?", day(22)), f, nil); got.Filled != "the pool" && got.Filled != "pool" {
		t.Errorf("filled with %q", got.Filled)
	}
}

// TestWhatHappenedIsAnAct: a question that asks for no place but for what was done.
func TestWhatHappenedIsAnAct(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		question, words, filled string
		is                      Relation
	}{
		{"What happened to Aave?", "Attackers drained Aave on Monday.", "Attackers drained", Fills},
		{"What happened to Aave?", "Aave was exploited hours ago.", "exploited", Fills},
		{"What did Aave do?", "Aave paused withdrawals.", "paused withdrawals", Fills},
		{"What did Aave do?", "Attackers drained Aave.", "", Unknown},
		{"What happened to Aave?", "Aave is a lending market.", "", Unknown},
		{"What happened to Aave?", "Curve paused withdrawals.", "", Unknown},
		{"What did Kraken stop listing?", "Kraken stopped listing the token.", "token", Unknown},
	} {
		got := Compare(Ask("q", c.question, day(22)), fact("a", c.words, 22), nil)
		if got.Is != c.is || got.Filled != c.filled {
			t.Errorf("%q of %q: %v with %q, not %v with %q", c.question, c.words, got.Is, got.Filled, c.is, c.filled)
		}
	}
}

// TestAFactSaysWhenItWasSo: a page of 22 December tells of other days, and its own day
// stands in for none of them.
func TestAFactSaysWhenItWasSo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		words    string
		from, to time.Time
	}{
		{"Aave paused withdrawals yesterday.", day(21), day(21)},
		{"Aave paused withdrawals on December 14.", day(14), day(14)},
		{"The vote will close on Friday.", day(25), day(25)},
		{"Aave has been live since December 3.", day(3), time.Time{}},
		{"Glamsterdam activates on January 26, 2027.", time.Date(2027, 1, 26, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 26, 0, 0, 0, 0, time.UTC)},
		{"Aave paused withdrawals.", time.Time{}, time.Time{}},
	} {
		f := fact("a", c.words, 22)
		if len(f.Small) == 0 {
			t.Errorf("%q holds no small fact", c.words)
			continue
		}
		if got := f.When(0); !got.From.Equal(c.from) || !got.To.Equal(c.to) {
			t.Errorf("%q was so from %v to %v, not from %v to %v", c.words, got.From, got.To, c.from, c.to)
		}
	}
	f := fact("a", "Aave paused withdrawals yesterday.", 22)
	f.Day = day(10)
	if got := f.When(0); !got.To.Equal(day(9)) {
		t.Errorf("with the page's day put right it was so on %v, not on the 9th", got.To)
	}
}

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
		{"one says what the other tells", "Paribu says it covered the loss.", "Paribu covered the loss.", Same},
		{"what was said to come is done", "Aave says it will raise the fee.", "Aave raised the fee.", NextStep},
		{"a name written as one word, an amount cut shorter", "Hackers drained ButterNetwork for $13.58 million.", "Hackers drained Butter Network for $13.6 million.", Same},
		{"a name without its accents", "In June Nestlé launched a stablecoin on Base.", "In June Nestle launched a stablecoin on Base.", Same},
		{"the one who says it is not the one who does it", "Lido says Launchnodes left the market.", "Lido left the market.", Unknown},
		{"denied by whom it is told of", "Paribu denies it lost the funds.", "Paribu lost the funds.", Unknown},
		{"what was only asked is so", "Paribu asked whether it lost the funds.", "Paribu lost the funds.", NextStep},
		{"other names", "Coinbase bought Deribit.", "Kraken bought NinjaTrader.", Other},
		{"an old act after one to come", "Google will shut down its node engine.", "Google launched its node engine.", Unknown},
		{"the vote is on something else", "The vote on Aave's fee switch is open.", "The vote on Aave's budget has passed.", Unknown},
		{"on another chain", "Coinbase launched a tokenized Nvidia pool on Base.", "Coinbase launched a tokenized Nvidia pool on Arbitrum.", Unknown},
		{"another amount", "Coinbase bought Deribit for $2.9 billion.", "Coinbase bought Deribit for $3.1 billion.", Unknown},
		{"denied on another day", "MakerDAO approved the budget.", "MakerDAO did not approve the budget.", Unknown},
		{"a name does many things", "The SEC delayed its decision on Grayscale's fund.", "The SEC approved Grayscale's fund.", Unknown},
		{"done again on another day", "Coinbase paused withdrawals on December 14.", "Coinbase paused withdrawals yesterday.", Unknown},
		{"one day said two ways", "Coinbase paused withdrawals today.", "Coinbase paused withdrawals on Dec. 20.", Same},
		{"a name alone is no event", "The SEC said it could consult the CFTC.", "The SEC believes lower costs could benefit investors.", Unknown},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a, b := fact("a", c.a, 20), fact("b", c.b, 22)
			if got := Compare(a, b, nil).Is; got != c.is {
				t.Errorf("%q and then %q: %v, not %v", c.a, c.b, got, c.is)
			}
			if got := Compare(b, a, nil).Is; got != c.is {
				t.Errorf("handed over the other way round: %v, not %v", got, c.is)
			}
		})
	}
	if got := Compare(fact("a", "MakerDAO approved the budget.", 20), fact("b", "MakerDAO did not approve the budget.", 20), nil).Is; got != Against {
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
		{"What does Kraken offer?", "The court refused to bar Kraken from offering staking.", Unknown},
		{"Who bought Deribit?", "Deribit was bought in May.", Unknown},
		{"Who audited Panoptic?", "CertiK audited Euler.", Unknown},
	} {
		if got := Compare(Ask("q", c.question, day(22)), Take(Fact{Words: c.fact}), nil).Is; got != c.is {
			t.Errorf("%q by %q: %v, not %v", c.question, c.fact, got, c.is)
		}
	}
}

// What the app was given whole is held against each other by whose it is, what is said
// and its days, whatever the words around it.
func TestGivenFactsAgreeOrSpeakAgainstEachOther(t *testing.T) {
	t.Parallel()
	of := func(whose, much string, to int) Fact {
		return Take(Fact{Words: "In the 30 days: " + much + ".", Day: day(to), Given: []store.Given{{Of: whose, What: "fees", Is: much, To: day(to), Days: 30}}})
	}
	ours := of("Invesco USTB", "$1.28 million", 28)
	if got := Compare(ours, of("Invesco USTB", "$1.3 million", 28), nil).Is; got != Same {
		t.Errorf("a number cut shorter: %v", got)
	}
	if got := Compare(ours, of("Invesco USTB", "$2.4 million", 28), nil).Is; got != Against {
		t.Errorf("another amount for the same days: %v", got)
	}
	if got := Compare(ours, of("BlackRock BUIDL", "$1.28 million", 28), nil).Is; got != Other {
		t.Errorf("another fund's number: %v", got)
	}
	if got := Compare(ours, of("Invesco USTB", "$2.4 million", 29), nil).Is; got != Unknown {
		t.Errorf("another amount a day later: %v", got)
	}
	runs := func(on string) Fact {
		return Take(Fact{Words: "Obex runs on " + on + ".", Day: day(22), Given: []store.Given{{Of: "Obex", What: "runs on", Is: on}}})
	}
	if got := Compare(runs("Ethereum"), runs("Ethereum"), nil).Is; got != Same {
		t.Errorf("a thing told twice: %v", got)
	}
	if got := Compare(runs("Ethereum"), runs("Base"), nil).Is; got == Against {
		t.Error("an app can run on two chains")
	}
}

// A question is filled by what the app was given as by what it read.
func TestAGivenFactFillsAGap(t *testing.T) {
	t.Parallel()
	f := Take(Fact{Words: "In the 30 days: $1.28 million, 11th.", Day: day(28), Given: []store.Given{{Of: "Invesco USTB", What: "fees", Is: "$1.28 million", To: day(28), Days: 30}}})
	if got := Compare(Ask("q", "How much are the fees of Invesco USTB?", day(28)), f, nil); got.Filled != "$1.28 million" {
		t.Errorf("filled with %q, fit %.2f", got.Filled, got.Fit)
	}
	if when := f.When(len(f.Small) - 1); !when.To.Equal(day(28)) || !when.From.Equal(day(28).AddDate(0, 0, -29)) {
		t.Errorf("its 30 days are %v", when)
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
	for _, n := range g.Find(Ask("q", "Who does Coinbase and Deribit belong to?", day(22)), 9) {
		ids = append(ids, n.Fact.ID)
	}
	if !slices.Equal(ids, []string{"2", "3", "1"}) {
		t.Errorf("the one on Deribit, then the newest on Coinbase, and none on Kraken: %v", ids)
	}
	if got := g.Find(Ask("q", "what did coinbase open in paris?", day(22)), 1); len(got) != 1 || got[0].Fact.ID != "3" || got[0].Is != Fills {
		t.Errorf("asked in small letters: %+v", got)
	}
	// Nothing in "Echo has a new owner" tells a name, but the question does.
	owned := New([]Fact{fact("5", "Echo has a new owner.", 23), fact("6", "An echo was heard in the call of Kraken.", 23)})
	if got := owned.Find(Ask("q", "Which exchange now owns Echo?", day(22)), 9); len(got) != 1 || got[0].Fact.ID != "5" {
		t.Errorf("a name found in the question alone: %+v", got)
	}
	// One name in two spellings, whichever of them is asked for.
	for _, c := range [][2]string{{"Up Shift looks after $412 million.", "How much does Upshift manage?"}, {"By then Aave and Upshift held $412 million.", "How much does Up Shift manage?"}} {
		if got := New([]Fact{fact("7", c[0], 23), fact("8", c[0], 23), fact("9", c[0], 23)}).Find(Ask("q", c[1], day(22)), 9); len(got) != 3 {
			t.Errorf("%q is not found by %q", c[0], c[1])
		}
	}
	if got := g.Find(g.facts[3], 9); len(got) != 0 {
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
		if got := Take(Fact{Words: text}).Nodes; !slices.Equal(got, want) {
			t.Errorf("%q: %v, not %v", text, got, want)
		}
	}
}

// A name known already is found in a text by its words alone, where neither a capital
// nor the grammar tells one, the longest there is, and none that hardly any fact has.
func TestANameKnownIsFoundInAnyText(t *testing.T) {
	t.Parallel()
	var facts []Fact
	for i := range 3 {
		facts = append(facts, fact(fmt.Sprint(i), "Coinbase and Uniswap Labs opened a pool.", i+1), fact(fmt.Sprint("u", i), "Uniswap raised its fee.", i+1))
	}
	g := New(append(facts, fact("once", "Deribit was bought.", 9)))
	for text, want := range map[string][]string{
		"https://news.example/coinbase-and-uniswap-labs-open-pool": {"coinbase", "uniswaplabs"},
		"UNISWAP RAISES ITS FEE, SAYS COINBASE":                    {"uniswap", "coinbase"},
		"deribit was sold":                                         nil,
	} {
		if got := g.named(spell(text, grammar.Things(text))); !slices.Equal(got, want) {
			t.Errorf("%q names %q, not %q", text, got, want)
		}
	}
	if got := Take(Fact{Words: "Read it on mempoolbrief.com before Coinbase does."}).Nodes; !slices.Equal(got, []string{"coinbase"}) {
		t.Errorf("a site's address gives the names %q", got)
	}
}

// How much of a question a fact has counts its names, in the title of its page too, its
// act and what stands in the place asked for, as far as the grammar is sure of each, and
// a question of what is has no act to share.
func TestHowMuchOfAQuestionAFactHas(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		question, title, fact string
		fit                   float64
	}{
		{"Who bought Deribit?", "", "Coinbase bought Deribit.", 1},
		{"Who bought Deribit?", "Deribit has a new owner", "Coinbase bought it.", 1},
		{"Who bought Deribit?", "", "Coinbase bought it.", 2. / 3},
		{"What is Aztec on Ethereum?", "", "Uniswap is an exchange on Ethereum.", 1. / 2},
		{"When does Glamsterdam activate?", "", "Glamsterdam activates on 26 January 2027.", 1},
		{"Who bought Deribit?", "", "It rained.", 0},
	} {
		got := Compare(Ask("", c.question, day(22)), Take(Fact{Title: c.title, Words: c.fact}), nil)
		if math.Abs(got.Fit-c.fit) > 0.1 || (got.Is == Fills) != (c.fit == 1) {
			t.Errorf("%q has %.2f of %q and is %v, want %.2f", c.fact, got.Fit, c.question, got.Is, c.fit)
		}
	}
}

// What the question says itself is no answer to it, a word with a hyphen neither.
func TestTheQuestionsOwnWordsFillNothing(t *testing.T) {
	t.Parallel()
	for _, fact := range []string{"Lido will adopt hash-based proofs.", "Lido will adopt proofs."} {
		if got := Compare(Ask("", "When will Lido adopt hash-based proofs?", day(22)), Take(Fact{Words: fact}), nil); got.Filled != "" {
			t.Errorf("%q fills it with %q", fact, got.Filled)
		}
	}
}

// Who, what, when and how much are one question to the graph: each is the place of a fact
// left empty, and what stands there is the answer, never the sentence.
func TestAGapIsFilledByTheThingItselfWhateverItsKind(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ question, fact, want string }{
		{"Who operates Ink?", "Kraken runs Ink, a rollup built on the OP Stack.", "Kraken"},
		{"How much did Aave raise?", "Aave raised $20 million from Paradigm on Dec. 3.", "$20 million"},
		{"When did Aave raise $20 million?", "Aave raised $20 million from Paradigm on Dec. 3.", "Dec. 3"},
		{"Who did Aave raise $20 million from?", "Aave raised $20 million from Paradigm on Dec. 3.", "Paradigm"},
		{"What did ARK activate?", "ARK activated a DAO governance framework with embedded artificial intelligence", "DAO governance framework"},
		{"How many clients does Upshift have?", "Upshift has 40 clients and 3 offices.", "40 clients"},
		{"Who runs Ink?", "Ink runs on the OP Stack.", ""},
		{"Who runs Ink?", "Coinbase says that Kraken runs Ink.", "Kraken"},
		{"Who runs Ink?", "Coinbase fears that Kraken runs Ink.", ""},
		{"Why did Aave raise $20 million?", "Aave raised $20 million from Paradigm.", ""},
	} {
		got := Compare(Ask("", c.question, day(22)), Take(Fact{Words: c.fact}), nil)
		if c.want != "" && got.Filled != c.want || c.want == "" && got.Is == Fills {
			t.Errorf("%q is filled by %q of %q and is %v, want %q", c.question, got.Filled, c.fact, got.Is, c.want)
		}
	}
}

// Who no longer runs it is no answer to who runs it, and the fact says so.
func TestADenialAnswersNothingAndSaysWhoItIsNot(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ question, fact, denied string }{
		{"Who runs Ink?", "Kraken no longer runs Ink.", "Kraken"},
		{"Which bank backs USD1?", "Citi does not back USD1.", "Citi"},
		{"Who runs Ink?", "Kraken runs Ink.", ""},
		{"How much did Aave lose?", "Aave denies it lost $5 million.", "$5 million"},
		{"What did Aave do?", "Aave did not pause its markets.", ""},
	} {
		got := Compare(Ask("", c.question, day(22)), Take(Fact{Words: c.fact}), nil)
		if got.Denied != c.denied || (c.denied != "" || c.question == "What did Aave do?") && (got.Is == Fills || got.Filled != "") {
			t.Errorf("%q is filled by %q of %q, is %v and denied by %q, want %q", c.question, got.Filled, c.fact, got.Is, got.Denied, c.denied)
		}
	}
}

func TestManyFactsAreTakenApartInTheirOrder(t *testing.T) {
	t.Parallel()
	in := make([]Fact, 3*takeAtOnce+1)
	for i := range in {
		in[i] = Fact{ID: fmt.Sprint(i), Words: fmt.Sprintf("Coinbase listed %d coins.", i)}
	}
	for i, f := range TakeAll(in) {
		if f.ID != in[i].ID || !slices.Equal(f.Nodes, []string{"coinbase"}) {
			t.Fatalf("at %d stands %+v", i, f)
		}
	}
}

// What gives an answer has it in it, in any spelling and maybe rounded.
func TestWhatMayGiveAnAnswer(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		words, answer string
		want          bool
	}{
		{"Of 4,000 ETH some $13.6 million was gone.", "$13.58 million", true},
		{"Some $15 million was gone.", "$13.58 million", false},
		{"Then the ethereum foundation's team left.", "Ethereum Foundation", true},
		{"Some 25 validators left.", "20 validators", false},
		{"Nobody said.", "", false},
	} {
		if got := MayGive(c.words, c.answer); got != c.want {
			t.Errorf("%q has %q: %v, want %v", c.words, c.answer, got, c.want)
		}
	}
}

// Two small counts are one only where they are the same, and an amount may be rounded.
func TestOneAnswerInOtherWords(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"$13.58 million", "$13.6 million", true},
		{"$61 million", "61 million dollars", true},
		{"4,000 ETH", "4,000 ether", true},
		{"4,000 ETH", "about 4,000", true},
		{"4,000 ETH", "4,000 BTC", false},
		{"$4 million", "4 million USDe", false},
		{"20 validators", "25 validators", false},
		{"20 validators", "20 validators", true},
		{"six predictable bits", "the last two months", false},
		{"Ethereum Foundation", "ethereum foundation", true},
		{"Aave", "Lido", false},
	} {
		if got := OneAnswer(c.a, c.b); got != c.want {
			t.Errorf("%q and %q are one: %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// A question says whom it is about by a name that is neither what it asks for, nor a
// kind of thing, nor named everywhere.
func TestAQuestionSaysWhomItIsAbout(t *testing.T) {
	t.Parallel()
	facts := []Fact{fact("a", "Kraken runs Ink.", 22), fact("b", "Many DAOs vote on Sunday.", 22), fact("c", "The ID of a user is secret.", 22)}
	for i := range 40 {
		facts = append(facts, fact(fmt.Sprint(i), fmt.Sprintf("Ethereum has %d clients.", i+2), 22))
	}
	g := New(facts)
	for question, want := range map[string]bool{
		"Who runs Ink?":                     true,
		"How much ETH was stolen from Ink?": true,
		"Who runs Aave?":                    true, // named for the first time
		"How much was stolen?":              false,
		"How much ETH was stolen?":          false,
		"How much was stolen on Ethereum?":  false,
		"Which DAO voted on the proposal?":  false,
		"Which users had IDs exposed?":      false,
		"Who voted for the DAO?":            false,
		"How much did Ink pay on Ethereum?": true,
	} {
		if got := g.Whom(Ask("q", question, day(22))); got != want {
			t.Errorf("%q says whom: %v, want %v", question, got, want)
		}
	}
}

// Who the CEO is and whom the CEO is are one question, and as sure as it gets of one that
// has no act to compare is less than whole.
func TestWhatSomethingIsReadsBothWays(t *testing.T) {
	t.Parallel()
	ask := Ask("q", "Who is the CEO of Consensys?", day(22))
	for words, want := range map[string]bool{
		"Jane Doe is the CEO of Consensys.":     true,
		"The CEO of Consensys is Jane Doe.":     true,
		"Jane Doe is the counsel of Consensys.": false,
		"MetaMask is a wallet of Consensys.":    false,
	} {
		got := Compare(ask, fact("a", words, 22), nil)
		if share := got.Fit / got.Most; share >= 0.7 != want || got.Most != 0.75 || share > 1 {
			t.Errorf("%q fits %.2f of %.2f, want it to fit: %v", words, got.Fit, got.Most, want)
		}
	}
	if got := Compare(Ask("q", "Who runs Ink?", day(22)), fact("a", "Ink runs Kraken.", 22), nil); got.Is == Fills {
		t.Errorf("who runs it is whom it runs: %+v", got)
	}
}
