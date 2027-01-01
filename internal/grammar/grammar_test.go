package grammar

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// What research, the archive and the app's memory read off a question: who does
// what to whom, and what is asked for. Each is a way questions are built, and the
// wants were written from reading them.
func TestAQuestionIsTakenApart(t *testing.T) {
	for _, c := range []struct {
		question string
		want     Parts
	}{
		{"What requirements does HMRC set for smart contracts?", Parts{Kind: "what", Asked: "requirements", Verb: "set", Doer: "HMRC", Object: "smart contracts"}},
		{"What are the main reasons for the delay of the upgrade?", Parts{Kind: "what", Asked: "main reasons", Of: "delay", Verb: "are", Rest: []string{"upgrade"}}},
		{"Which banks joined the pilot?", Parts{Kind: "which", Asked: "banks", Verb: "joined", Object: "pilot"}},
		{"How did the attacker drain the bridge?", Parts{Kind: "how", Verb: "drain", Doer: "attacker", Object: "bridge"}},
		{"Who audited the contract?", Parts{Kind: "who", Verb: "audited", Object: "contract"}},
		// What it is done to comes first here.
		{"Was the upgrade delayed by the client teams?", Parts{Kind: "yes", Verb: "delayed", Doer: "client teams", Object: "upgrade"}},
		// A word that is a thing as often as an act, and here the act.
		{"What does the merger change?", Parts{Kind: "what", Verb: "change", Doer: "merger"}},
		// Of two questions in one, the first.
		{"Who audited the contract and when will the audit be published?", Parts{Kind: "who", Verb: "audited", Object: "contract"}},
	} {
		got := Apart(c.question)
		if got.Kind != c.want.Kind || got.Asked != c.want.Asked || got.Of != c.want.Of || got.Verb != c.want.Verb || got.Doer != c.want.Doer || got.Object != c.want.Object || !slices.Equal(got.Rest, c.want.Rest) || len(got.Unsure) > 0 {
			t.Errorf("%s\n got %+v\nwant %+v", c.question, got, c.want)
		}
	}
}

// Whoever reads the parts counts one in doubt for less, so it is named, and it
// stays, since more of them are right than wrong.
func TestAPartInDoubtStaysAndIsNamed(t *testing.T) {
	got := Apart("Did the market crash hit staking rewards?")
	if !slices.Equal(got.Unsure, []string{"verb", "doer", "object"}) || got.Verb != "hit" || got.Doer != "market crash" {
		t.Errorf("it is sure about %+v", got)
	}
	for sentence, unsure := range map[string]bool{"Kraken lists wrapped stakes.": true, "Kraken launched the token.": false} {
		if got := Things(sentence); len(got) != 2 || got[0].Unsure != unsure || got[0].Part != Doer {
			t.Errorf("%s: %+v", sentence, got)
		}
	}
}

// A link between two facts hangs on the things both speak of, so they are found in
// posts written without a capital too, each with what it does in the sentence and
// where it stands, since the app marks it there.
func TestTheThingsOfASentenceAreFoundWithoutCapitals(t *testing.T) {
	type thing struct {
		words, part, act string
		name             bool
	}
	for _, c := range []struct {
		sentence string
		want     []thing
	}{
		{"Ink is a rollup built by Kraken on Arbitrum.", []thing{{"Ink", Doer, "is", true}, {"rollup", Object, "is", false}, {"Kraken", Doer, "built", true}, {"Arbitrum", "on", "built", true}}},
		{"ethereum node operators and stakers must update their clients", []thing{{"ethereum node operators", Doer, "update", true}, {"stakers", Doer, "update", false}, {"clients", Object, "update", false}}},
		// Its marks take more bytes than letters, and it is done to the first.
		{"The drain on Swarm’s contract was found — again — by BlockSec.", []thing{{"drain", Object, "found", false}, {"Swarm", "of", "contract", true}, {"contract", "on", "drain", false}, {"BlockSec", Doer, "found", true}}},
	} {
		var got []thing
		for _, x := range Things(c.sentence) {
			name := slices.ContainsFunc(x.Words, func(w Word) bool { return w.Name > 0.5 })
			got = append(got, thing{c.sentence[x.From():x.To()], x.Part, x.Act.Word, name})
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s\n got %v\nwant %v", c.sentence, got, c.want)
		}
	}
}

// The next step of a story is news and the same step told again is not, and both
// speak of the same things: what tells them apart is what is done, when, and
// whether it is denied.
func TestAVoteThatIsOpenAndOneThatHasPassedAreTwoActs(t *testing.T) {
	for _, c := range []struct {
		sentence string
		want     Act
	}{
		{"The vote is open.", Act{Word: "open", Time: Now}},
		{"The vote has passed.", Act{Word: "passed", Time: Done}},
		{"The vote will close on Friday.", Act{Word: "close", Time: Coming}},
		{"The vote did not pass.", Act{Word: "pass", Not: true, Time: Done}},
		{"The vote could fail.", Act{Word: "fail", Time: Maybe}},
		{"The vote may fail.", Act{Word: "fail", Time: Maybe}},
		{"The vote is planned for March.", Act{Word: "planned", Time: Now}},
		{"The notes are to be sold in June.", Act{Word: "sold", Time: Coming}},
		// The past of a verb is learned, not read off its ending.
		{"Rules tighten in January.", Act{Word: "tighten", Time: Now}},
		{"The court upheld the ruling.", Act{Word: "upheld", Time: Done}},
		{"Attackers stole 8,535 ETH from Truebit.", Act{Word: "stole", Time: Done}},
		// It is denied as often at who does it, or at what it is done to.
		{"No funds were lost.", Act{Word: "lost", Not: true, Time: Done}},
		{"No user funds are at risk.", Act{Word: "are", Not: true, Time: Now}},
		{"Nobody passed the vote.", Act{Word: "passed", Not: true, Time: Done}},
		{"The team found no evidence of a breach.", Act{Word: "found", Not: true, Time: Done}},
		{"Kraken cannot list the token.", Act{Word: "list", Not: true, Time: Maybe}},
		{"The app no longer supports the chain.", Act{Word: "supports", Not: true, Time: Now}},
		{"The team found no evidence that the bank paid the fee.", Act{Word: "paid", Not: true, Time: Done, Under: "evidence"}},
		// What is said under another act is as that act has it: denied it is not so, and failing to pay is not paying.
		{"The fund says that the bank paid the fee.", Act{Word: "paid", Time: Done, Under: "says"}},
		{"The fund denies the bank paid the fee.", Act{Word: "paid", Not: true, Time: Done, Under: "denies"}},
		{"The fund did not say that the bank paid the fee.", Act{Word: "paid", Time: Maybe, Under: "say"}},
		{"The court will decide whether the ban applies.", Act{Word: "applies", Time: Maybe, Under: "decide"}},
		// Under a verb that doesn't tell it as so it may be so and no more, and no list has to name that verb.
		{"The SEC ruled out that it approved the fund.", Act{Word: "approved", Time: Maybe, Under: "ruled"}},
		{"The court ruled that the bank owed the fee.", Act{Word: "owed", Time: Done, Under: "ruled"}},
		{"The bank claims it paid the fee.", Act{Word: "paid", Time: Maybe, Under: "claims"}},
		{"The bank disclosed that it paid the fee.", Act{Word: "paid", Time: Done, Under: "disclosed"}},
		{"The bank is considering buying the fund.", Act{Word: "buying", Time: Maybe, Under: "considering"}},
		{"The bank dismissed reports that it lost funds.", Act{Word: "lost", Time: Maybe, Under: "reports"}},
		{"The bank began selling the fund.", Act{Word: "selling", Time: Now, Under: "began"}},
		{"The fund failed to pay the fee.", Act{Word: "pay", Not: true, Time: Done, Under: "failed"}},
		{"The fund plans to pay the fee.", Act{Word: "pay", Time: Coming, Under: "plans"}},
		// A "no" can stand before the act, and not at it.
		{"The fund pays the fee without selling tokens.", Act{Word: "selling", Not: true, Time: Now}},
		{"The fund paid the fee without users being asked.", Act{Word: "asked", Not: true, Time: Now}},
		{"The fund cannot pay the fee without selling tokens.", Act{Word: "selling", Time: Maybe}},
		{"No fund pays the fee without selling tokens.", Act{Word: "selling", Time: Maybe}},
		{"A bug blocked the chain from resuming withdrawals.", Act{Word: "resuming", Not: true, Time: Done}},
		{"Users are prevented from withdrawing funds.", Act{Word: "withdrawing", Not: true, Time: Now}},
		{"The ban will keep the bank from listing tokens.", Act{Word: "listing", Not: true, Time: Coming}},
		{"The bug did not stop the chain from resuming withdrawals.", Act{Word: "resuming", Time: Maybe}},
		{"Kraken stopped accepting deposits.", Act{Word: "accepting", Not: true, Time: Done, Under: "stopped"}},
		{"Kraken did not stop accepting deposits.", Act{Word: "accepting", Time: Maybe, Under: "stop"}},
		{"Kraken must stop accepting deposits.", Act{Word: "accepting", Time: Maybe, Under: "stop"}},
		{"Kraken kept accepting deposits.", Act{Word: "accepting", Time: Now, Under: "kept"}},
		{"The senate voted against advancing the bill.", Act{Word: "advancing", Not: true, Time: Maybe, Under: "voted"}},
		// Two of them make no "no", and one that is only asked for is none yet.
		{"The court refused to bar Kraken from selling tokens.", Act{Word: "selling", Time: Maybe}},
		{"Regulators failed to keep Kraken from selling tokens.", Act{Word: "selling", Time: Maybe}},
		{"The agency stopped blocking Kraken from selling tokens.", Act{Word: "selling", Time: Maybe}},
		{"Kraken denied that it stopped accepting deposits.", Act{Word: "accepting", Time: Maybe, Under: "stopped"}},
		{"Nobody voted against raising the fee.", Act{Word: "raising", Time: Maybe}},
		{"There is no law that bars banks from holding crypto.", Act{Word: "holding", Time: Maybe}},
		{"The agency asked the court to bar Kraken from selling tokens.", Act{Word: "selling", Time: Maybe}},
		// A "without" that leads in another act denies this one not.
		{"An investor who held the token without staking saw a loss.", Act{Word: "saw", Time: Done}},
		{"The attack was stopped using a patch.", Act{Word: "using", Time: Maybe, Under: "stopped"}},
		{"Aave makes money from lending tokens.", Act{Word: "lending", Time: Now}},
		// The short form of a number denies nothing, and a "no" before one still does.
		{"The president signed Law No. 42 on Monday.", Act{Word: "signed", Time: Done}},
		{"The bank was granted License No. 01/GP-BTC.", Act{Word: "granted", Time: Done}},
		{"No 51% attack was found.", Act{Word: "found", Not: true, Time: Done}},
		// Drained it was, with no warning.
		{"The wallet was drained with no warning.", Act{Word: "drained", Time: Done}},
	} {
		got := Things(c.sentence)
		if !slices.ContainsFunc(got, func(x Thing) bool { return x.Act == c.want }) {
			t.Errorf("%s: got %+v, want %+v", c.sentence, got, c.want)
		}
	}
}

// "The office confirmed that the notes qualify" tells two acts, and what is new is in
// the one under the other. The day is when, and nothing it was done to.
func TestWhatIsConfirmedStandsUnderTheConfirming(t *testing.T) {
	sentence := "The office confirmed on Dec. 15, 2026 that the notes qualify."
	type thing struct {
		words string
		act   Act
		when  bool
	}
	var got []thing
	for _, x := range Things(sentence) {
		got = append(got, thing{sentence[x.From():x.To()], x.Act, x.When})
	}
	confirmed := Act{Word: "confirmed", Time: Done}
	want := []thing{{"office", confirmed, false}, {"Dec. 15, 2026", confirmed, true}, {"notes", Act{Word: "qualify", Time: Now, Under: "confirmed"}, false}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

// In a brief about money half the sentences count something: what is counted hangs on
// what was done, and a number is a year only where nothing is counted by it.
func TestWhatIsCountedHangsOnWhatWasDone(t *testing.T) {
	type thing struct {
		words, part, act string
		when             bool
	}
	for _, c := range []struct {
		sentence string
		want     []thing
	}{
		{"BlackRock bought 10,000 ETH.", []thing{{"BlackRock", Doer, "bought", false}, {"ETH", Object, "bought", false}}},
		{"Circle froze $12 million in USDC.", []thing{{"Circle", Doer, "froze", false}, {"USDC", "in", "froze", false}}},
		{"The bridge lost 2048 ETH in 2026.", []thing{{"bridge", Doer, "lost", false}, {"ETH", Object, "lost", false}, {"2026", "in", "lost", true}}},
		{"Day traders sold the token.", []thing{{"Day traders", Doer, "sold", false}, {"token", Object, "sold", false}}},
		// What was done by somebody and to whom, whichever stands first, and in a headline.
		{"Ink is a rollup built by Kraken", []thing{{"Ink", Doer, "is", false}, {"rollup", Object, "is", false}, {"Kraken", Doer, "built", false}}},
		{"SEC Delays Decision", []thing{{"SEC", Doer, "delays", false}, {"Decision", Object, "delays", false}}},
		// A name that ends like "other" does, at the start of its sentence.
		{"tether launched a token", []thing{{"tether", Doer, "launched", false}, {"token", Object, "launched", false}}},
	} {
		var got []thing
		for _, x := range Things(c.sentence) {
			got = append(got, thing{c.sentence[x.From():x.To()], x.Part, x.Act.Word, x.When})
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s\n got %v\nwant %v", c.sentence, got, c.want)
		}
	}
}

func TestALongQuestionIsMadeShortAndAsksTheSame(t *testing.T) {
	same := func(question string) []string { return []string{question} }
	for _, c := range []struct {
		why, question string
		want          []string
	}{
		{"short already", "Which specific banks joined the pilot?", same("Which specific banks joined the pilot?")},
		{"two questions", "Who audited the contract and when will the audit be published?", []string{"Who audited the contract?", "When will the audit be published?"}},
		{"two built alike", "How much did Aave lose and how much did Morpho lose?", []string{"How much did Aave lose?", "How much did Morpho lose?"}},
		{"two question words", "How and when did the attacker drain the bridge?", []string{"How did the attacker drain the bridge?", "When did the attacker drain the bridge?"}},
		{"how much is no two", "What and how much did the attacker drain?", same("What and how much did the attacker drain?")},
		{"the second points back", "Who audited the contract and when will it be published?", same("Who audited the contract and when will it be published?")},
		{"the second points back and has a name", "Which bank issued the bond and did JPMorgan buy all of it for $50 million?", same("Which bank issued the bond and did JPMorgan buy all of it for $50 million?")},
		{"the second names nothing", "How much did Aave lose and when will the refund start?", same("How much did Aave lose and when will the refund start?")},
		{"two names", "What did the SEC and the CFTC decide on staking?", same("What did the SEC and the CFTC decide on staking?")},
		{"what it is about stands behind", "What did the SEC say regarding stablecoins that pay interest to holders who are not professional investors?", same("What did the SEC say regarding stablecoins that pay interest to holders who are not professional investors?")},
		{"what it is held against", "How does the new Aave market on Base set the interest rates compared to older lending markets?", same("How does the new Aave market on Base set the interest rates compared to older lending markets?")},
		{"no question", "Devnet 3 has two engineers.", same("Devnet 3 has two engineers.")},
		{"nothing", "", same("")},
	} {
		if got := Short(c.question); !slices.Equal(got, c.want) {
			t.Errorf("%s\n got %q\nwant %q", c.why, got, c.want)
		}
	}
}

// The model that is taught here stands in no file, so what teaching, writing and
// reading do is seen from trees to parts.
func TestAModelTaughtWrittenAndReadParsesWhatItLearned(t *testing.T) {
	trees, err := ReadTrees(strings.NewReader(strings.Repeat(taught, 3)))
	if err != nil || len(trees) != 6 {
		t.Fatalf("%d trees, %v", len(trees), err)
	}
	m, err := Read(Teach(trees, 8, 0.01).Write())
	if err != nil {
		t.Fatal(err)
	}
	got := m.read([]string{"Who", "drained", "it", "?"}, &taker{})
	if !slices.Equal(got.tags, []string{"PRON", "VERB", "PRON", "PUNCT"}) || !slices.Equal(got.heads, []int{1, none, 1, 1}) || !slices.Equal(got.labels, []string{"nsubj", "root", "obj", "punct"}) {
		t.Errorf("it read %+v", got.sentence)
	}
}

// What was taught can be read in words.
func TestWhatTheWeightsLearnedIsWrittenInWords(t *testing.T) {
	trees, err := ReadTrees(strings.NewReader(strings.Repeat(taught, 3)))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	if err := Explain(&b, Teach(trees, 8, 0.01), trees, 200); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\nVERB\n", "word drained", "word-after it", "\nnsubj\n", "word who, over drained", "right: the top hangs", "top drained"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("it doesn't say %q", want)
		}
	}

}

const taught = `# text = Who drained it?
1	Who	who	PRON	_	_	2	nsubj	_	_
2	drained	drain	VERB	_	_	0	root	_	_
3	it	it	PRON	_	_	2	obj	_	_
4	?	?	PUNCT	_	_	2	punct	_	_

# text = Is Base safe?
1	Is	be	AUX	_	_	3	cop	_	_
2	Base	Base	PROPN	_	_	3	nsubj	_	_
3	safe	safe	ADJ	_	_	0	root	_	_
4	?	?	PUNCT	_	_	3	punct	_	_

`

func TestADamagedModelIsNotRead(t *testing.T) {
	for name, b := range map[string][]byte{"none": nil, "another file": []byte("PK\x03\x04 not a model"), "cut short": modelFile[:len(modelFile)/2], "without its names": modelFile[:len(modelFile)-3]} {
		if _, err := Read(b); err == nil {
			t.Errorf("%s was read as a model", name)
		}
	}
}

// A question comes from a language model that read pages of the internet.
func FuzzApart(f *testing.F) {
	for _, s := range []string{"What does the merger change?", "How much of the €10m was $PEPE — and why?", "and or and or?", "R2. \"'s'\" -/- ?", "Is\xff it?", "?"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		p, read := Apart(s), oneForm(s)
		for _, part := range []string{p.Asked, p.Of, p.Doer, p.Object} {
			for _, w := range strings.Fields(part) {
				if !strings.Contains(read, strings.TrimLeft(w, "$")) && !strings.Contains(part, "-") {
					t.Errorf("%q is no word of %q", w, s)
				}
			}
		}
		for _, q := range Short(s) {
			if q != s && len(q) > len(read)+1 {
				t.Errorf("%q made longer: %q", s, q)
			}
		}
	})
}

// oneForm is s with one form of each mark, as the words of its parts have it.
func oneForm(s string) string {
	var b strings.Builder
	for _, r := range s {
		if x, ok := plain[r]; ok {
			b.WriteString(x)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// The sentences are those of pages and posts, and whoever marks a thing in one
// needs its place right whatever stands around it.
func FuzzThings(f *testing.F) {
	for _, s := range []string{"Curve’s pool — on Base — lost “$1.3M”.", "ether\u2024fi\u00a0and (fact 3) wstETH/WETH", "3. é é's -", "\xff\u0085x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, thing := range Things(s) {
			if thing.Head >= len(thing.Words) {
				t.Fatalf("%q has no head in %+v", s, thing)
			}
			end := 0
			for _, w := range thing.Words {
				if w.From < end || w.To > len(s) || strings.Trim(oneForm(s[w.From:w.To]), " $.") != strings.Trim(w.Text, " $.") && !strings.Contains(oneForm(s[w.From:w.To]), "\uFFFD") {
					t.Fatalf("%q is not at %d to %d of %q", w.Text, w.From, w.To, s)
				}
				if w.Name < 0 || w.Name > 1 {
					t.Fatalf("%q is a name by %v", w.Text, w.Name)
				}
				end = w.To
			}
		}
	})
}

// said is a fact in one line: the act, then each place with what stands in it, one that
// belongs to another behind a point, and an empty one with how it is asked for.
func said(text string, f Fact) string {
	b := strings.Builder{}
	b.WriteString(f.Act.Word)
	if f.Act.Not {
		b.WriteString(" not")
	}
	for _, p := range f.Places {
		b.WriteString(" |")
		if p.On != Whole {
			b.WriteString(".")
		}
		b.WriteString(" " + p.Part + ": ")
		if p.Asked != "" {
			b.WriteString("? " + p.Asked + " ")
		}
		switch {
		case len(p.Amount) > 0:
			b.WriteString(p.Much(text))
		case len(p.Words) > 0:
			b.WriteString(text[p.Words[0].From:p.Words[len(p.Words)-1].To])
		}
	}
	return strings.TrimSpace(b.String())
}

func TestASentenceIsTakenApartIntoFacts(t *testing.T) {
	for text, want := range map[string][]string{
		// One doer of two acts, and what each was done to.
		"Aave bought 10,000 ETH and sold $12 million in USDC.": {"bought | doer: Aave | object: 10,000 ETH", "sold | doer: Aave | object: $12 million | in: USDC"},
		// Whichever stands first, and in small letters.
		"ink is run by kraken": {"run | object: ink | doer: kraken"},
		// What a thing is, with the verb left out.
		"Aave, a lending protocol, was founded by Stani Kulechov.": {"is | doer: Aave | object: lending protocol", "founded | object: Aave | doer: Stani Kulechov"},
		"Ink's operator Kraken raised fees by 20%.":                {"raised | doer: Kraken | object: fees | by: 20%", "is | doer: Kraken | object: operator |. of: Ink"},
		"Kraken runs Ink, a rollup built on the OP Stack.":         {"runs | doer: Kraken | object: Ink", "is | doer: Ink | object: rollup", "built | object: rollup | on: OP Stack"},
		"Aave raised $20 million from Paradigm on 12 December.":    {"raised | doer: Aave | object: $20 million | from: Paradigm | on: 12 December"},
		"The attacker did not return the funds.":                   {"return not | doer: attacker | object: funds"},
		// A word with a hyphen is one word.
		"Ink uses hash-based proofs.":                         {"uses | doer: Ink | object: hash-based proofs"},
		"Most of it is held by non-participating validators.": {"held | doer: non-participating validators"},
		"A year-long outage hit Ink.":                         {"hit | doer: year-long outage | object: Ink"},
		// The word that is the verb reads as several things too.
		"The attack exploits human address verification.": {"exploits | doer: attack | object: human address verification"},
		// What hangs on the comma put in after a time keeps its place, and its name.
		"Monday John Donovan from Argghhh! has put out a excellent slide show.": {"put out | : John Donovan | from: Argghhh | object: excellent slide show | : Monday"},
		// Nothing is said here.
		"Portfolio Management - Global Liquidity": nil,
	} {
		var got []string
		for _, f := range Facts(text) {
			got = append(got, said(text, f))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s\n got %q\nwant %q", text, got, want)
		}
	}
}

// A question has the shape of the fact that answers it, so what is known already is
// found by its places.
func TestAQuestionIsAFactWithOnePlaceEmpty(t *testing.T) {
	for text, want := range map[string]string{
		"Who runs Ink?":                        "runs | object: Ink | doer: ? who",
		"Who was Ink built by?":                "built | object: Ink | doer: ? who",
		"How much ETH did Aave buy?":           "buy | doer: Aave | object: ? how much ETH",
		"What amount of ETH did Aave buy?":     "buy | doer: Aave | object: ? what amount |. of: ETH",
		"Which protocol raised $20 million?":   "raised | object: $20 million | doer: ? which protocol",
		"What are Aave's fees?":                "is | doer: fees |. of: Aave | object: ? what",
		"When did Aave launch V4?":             "launch | doer: Aave | object: V4 | : ? when",
		"Why did the price of ETH fall?":       "fall | doer: price |. of: ETH | because: ? why",
		"How many validators run on Ethereum?": "run | on: Ethereum | doer: ? how much validators",
		// The verb behind "must" is one that reads as a thing too.
		"Which reports must exchanges publish?":  "publish | doer: exchanges | object: ? which reports",
		"What fee will traders pay?":             "pay | doer: traders | object: ? what fee",
		"How many tokens must a validator lock?": "lock | doer: validator | object: ? how much tokens",
		// What is done to it is asked for, and what the act is for stays.
		"Which bank was hacked?":                     "hacked | object: ? which bank",
		"Which key was used to open the vault?":      "used | object: ? which key | to: open |. : vault",
		"What did the thief use to open the vault?":  "use | doer: thief | object: ? what  | to: open |. : vault",
		"Which quantum-resistant keys does Ink use?": "use | doer: Ink | object: ? which quantum-resistant keys",
		"Did Aave launch V4?":                        "",
		"How does Aave launch V4 without a council?": "",
	} {
		f, ok := Ask(text)
		if got := said(text, f); got != want || ok != (want != "") {
			t.Errorf("%s\n got %q\nwant %q", text, got, want)
		}
	}
}

// A capital inside a sentence speaks for a name and a word without one against it, but
// only in a text that has them.
func TestCapitalsAreWeighedAndNoRuleOfTheirOwn(t *testing.T) {
	name := func(text, word string) float64 {
		for _, x := range Things(text) {
			for _, w := range x.Words {
				if w.Text == word {
					return w.Name
				}
			}
		}
		t.Fatalf("%q is in no thing of %q", word, text)
		return 0
	}
	if with, without, silent := name("Kraken moved the funds from Ink on Monday.", "Ink"), name("Kraken moved the funds from ink on Monday.", "ink"), name("kraken moved the funds from ink on monday.", "ink"); with < 0.7 || without >= silent || silent >= with {
		t.Errorf("Ink is a name by %.2f with its capital, %.2f where only others have one and %.2f where none has", with, without, silent)
	}
	if got := name("Aave launched in December.", "December"); got != 0 {
		t.Errorf("a month is a name by %.2f", got)
	}
	if w := (Word{Name: 0.5}); w.With(1) <= 0.5 || w.With(-1) >= 0.5 {
		t.Errorf("weighing more in gives %.2f and %.2f", w.With(1), w.With(-1))
	}
}

// A question is known already when it asks for the same place of the same fact, and
// people ask for one thing in many ways.
func TestAQuestionInOtherWordsAsksForTheSameKind(t *testing.T) {
	asks := func(k Kinds) string {
		kind, top := "", 0.5
		for name, p := range map[string]float64{"amount": k.Amount, "day": k.Day, "name": k.Name, "thing": k.Thing} {
			if p > top {
				kind, top = name, p
			}
		}
		return kind
	}
	for kind, questions := range map[string][]string{
		"amount": {"How much ETH did Aave buy?", "What amount of ETH did Aave buy?", "Aave bought what amount of ETH?", "What percentage of ETH did Aave buy?", "How low did ETH fall?"},
		"day":    {"When did Aave launch V4?", "On what date did Aave launch V4?", "In which month did Aave launch V4?"},
		"name":   {"Who runs Ink?", "Which company runs Ink?", "What is the name of Kraken's layer 2?"},
		"thing":  {"What did the new patch add to the client?"},
	} {
		for _, q := range questions {
			f, ok := Ask(q)
			i := slices.IndexFunc(f.Places, func(p Place) bool { return p.Asked != "" })
			if !ok || asks(f.Places[i].Kinds) != kind {
				t.Errorf("%s asks for %+v, not for one %s", q, f.Places, kind)
			}
		}
	}
	for _, q := range []string{"How much ETH did Aave buy?", "What amount of ETH did Aave buy?"} {
		if f, _ := Ask(q); !strings.Contains(said(q, f), " ETH") {
			t.Errorf("%s: %s", q, said(q, f))
		}
	}
	for text, want := range map[string]Kinds{"Aave paid $20 million.": {Amount: 1}, "Aave launched V4 in December.": {Day: 1}} {
		places := Facts(text)[0].Places
		if got := places[len(places)-1].Kinds; got.Same(want) != 1 {
			t.Errorf("%s: the last place is %+v", text, got)
		}
	}
}

func TestANotReachesWhatItDenies(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"Kraken hasn't named a buyer or set a date.", "not named: Kraken, buyer. not set: Kraken, date"},
		{"The bridge was never audited, tested or reviewed.", "not audited: bridge. not tested: bridge. not reviewed: bridge"},
		{"Morpho hasn't slept and shipped a new vault.", "not slept: Morpho. shipped: Morpho, new vault"},
		{"The token comes on March 3, not on May 4.", "comes: token, March 3"},
		{"Aave bought ETH, not BTC.", "bought: Aave, ETH"},
	} {
		var got []string
		for _, f := range Facts(c.text) {
			act := f.Act.Word
			if f.Act.Not {
				act = "not " + act
			}
			var places []string
			for _, p := range f.Places {
				places = append(places, c.text[p.Words[0].From:p.Words[len(p.Words)-1].To])
			}
			got = append(got, act+": "+strings.Join(places, ", "))
		}
		if s := strings.Join(got, ". "); s != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.text, s, c.want)
		}
	}
	f := Facts("The bank has named a buyer.")
	if len(f) != 1 || f[0].Places[0].Part != Doer {
		t.Errorf("who has done it is the doer: %+v", f)
	}
}

func TestATimeStandsOnWhatWasThen(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"On May 8th, Morpho announced it is looking at Curve.", "May 8th > announced"},
		{"Bond funds lost $20 million Friday.", "Friday > lost"},
		{"Payments averaged $3 billion from Feb. 2 to Aug. 14, 2025, up from $1 billion in 2024.", "Feb. 2 > averaged, Aug. 14, 2025 > averaged, 2024 > averaged"},
		{"As of March 3, 2025, volume on Curve totaled $40 million in the last 24 hours.", "March 3, 2025 > totaled, last 24 hours > totaled"},
		{"Aave froze the pool after the May 2 exploit.", "May 2 > the exploit"},
		{"Kraken's June report names three banks.", "June > the report"},
		{"Aave froze the pool two weeks ago.", "two weeks ago > froze"},
		{"Morpho shut down at 09:30 UTC on 4 June 2025.", "09:30 UTC on 4 June 2025 > shut"},
		{"Banks may march on.", ""},
	} {
		var got []string
		for _, f := range Facts(c.text) {
			for _, p := range f.Places {
				if !p.When {
					continue
				}
				of := c.text[f.From:f.To]
				if p.On != Whole {
					of = "the " + f.Places[p.On].Words[0].Text
				}
				got = append(got, c.text[p.Words[0].From:p.Words[len(p.Words)-1].To]+" > "+of)
			}
		}
		if s := strings.Join(got, ", "); s != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.text, s, c.want)
		}
	}
	if f := Facts("SEC Rule 40 is set to end on June 2, 2025."); len(f) == 0 || slices.ContainsFunc(f, func(f Fact) bool { return f.Act.Word == "rule" }) {
		t.Errorf("a name is no act: %+v", f)
	}
}

func TestBracketsSayWhatAThingIs(t *testing.T) {
	if f := Facts("ACE (Aave Credit Engine) is a rollup."); len(f) != 2 {
		t.Errorf("%d facts, want what it stands for once and that it is a rollup: %+v", len(f), f)
	}
	for text, want := range map[string]string{
		"ACE (Aave Credit Engine) is a rollup.":                 "ACE is Aave Credit Engine",
		"Morpho bought 20.5M $ARB ($3.1M) in May.":              "20.5M $ARB is $3.1M",
		"The bank (which paid in May) fined Aave (December 6).": "",
		"Two banks issued a record 60 bonds.":                   "",
	} {
		got := ""
		for _, f := range Facts(text) {
			if f.Act.Word != "is" || f.To > 0 {
				continue
			}
			say := func(part string) string {
				for _, p := range f.Places {
					if p.Part == part && p.On == Whole {
						w := slices.Concat(p.Amount, p.Words)
						return text[w[0].From:w[len(w)-1].To]
					}
				}
				return ""
			}
			got = say(Doer) + " is " + say(Object)
		}
		if got != want {
			t.Errorf("%s: %q", text, got)
		}
	}
	for text, want := range map[string]string{"3 banks bought bonds.": "3 banks", "The bank issued a record 60 crypto bonds.": "60 crypto bonds"} {
		found := false
		for _, f := range Facts(text) {
			for _, p := range f.Places {
				found = found || strings.HasSuffix(p.Much(text), want)
			}
		}
		if !found {
			t.Errorf("%s: nothing counts %s", text, want)
		}
	}
}

// "Who operates Ink?" has its answer in "Kraken runs Ink", and "sold" never answers
// "bought", however near the two words lie.
func TestTwoVerbsThatMeanOneActAreTold(t *testing.T) {
	const near, far = 0.8, 0.0
	for _, c := range []struct {
		a, b string
		near float64
		same bool
	}{
		{"operates", "ran", near, true},
		{"operated", "operating", far, true},
		{"took in", "takes in", Unplaced, true},
		{"operates", "ran", far, false},
		{"bought", "sold", near, false},
		{"rose", "fell", near, false},
		{"launched", "sued", far, false},
		{"zapped it", "", Unplaced, false},
	} {
		if p := SameAct(c.a, c.b, c.near); (p > 0.5) != c.same || p != SameAct(c.b, c.a, c.near) {
			t.Errorf("%s and %s, %+v: %.2f", c.a, c.b, c.near, p)
		}
	}
	if p := SameAct("halted", "paused", near); Weigh(p, 2) <= p || Weigh(p, 0) != p {
		t.Error("what the graph knows of two verbs is not weighed in")
	}
}

// The same sentence stands around every verb, so all their points lie close together,
// and only what is left without it tells two of them apart.
func TestVerbsLieWhereTheirSentencesDo(t *testing.T) {
	var s VerbSpace
	put := func(verb string, x, y float32) { s.Put(verb, []float32{x, y, 10}) }
	put("run", 1, 0.1)
	put("operate", 1, -0.1)
	if n := s.Near("ran", "operated"); !math.IsNaN(n) {
		t.Errorf("two verbs alone have no middle yet: %v", n)
	}
	for i, v := range strings.Fields("buy sell pay sue vote mint burn halt build launch hold send take give raise cut join move plan say") {
		put(v, float32(i%2)-0.5, float32(i%3)-1)
	}
	put("runs", -5, -5) // of another model
	s.Put("own", []float32{1})
	if n := s.Near("ran", "operated"); n < 0.8 {
		t.Errorf("run and operate lie %v near", n)
	}
	if n := s.Near("ran", "bought"); n > 0.5 {
		t.Errorf("run and buy lie %v near", n)
	}
	if s.Has("own") || !s.Has("running") || !math.IsNaN(s.Near("own", "run")) {
		t.Error("a verb with a point of another length was placed")
	}
	if got := VerbText("operated"); got != "It will operate them soon." {
		t.Errorf("got %q", got)
	}
}

// "The bug drained the pool, affecting 179 wallets" says who affected them.
func TestWhoDoesWhatFollowsAComma(t *testing.T) {
	doer := ""
	for _, f := range Facts("The supply of GHO rises to $4 billion, overtaking FRAX.") {
		for _, p := range f.Places {
			if f.Act.Word == "overtaking" && p.Part == Doer {
				for _, w := range p.Words {
					doer += w.Text + " "
				}
			}
		}
	}
	if !strings.Contains(doer, "supply") {
		t.Errorf("%q overtakes", doer)
	}
}

func TestADictionaryIsMadeFromItsFiles(t *testing.T) {
	data := "  1 a licence\n" +
		"00000001 41 v 02 run 0 operate 0 001 @ 00000003 v 0000 01 + 02 00 | to keep going\n" +
		"00000002 41 v 01 halt 0 001 ! 00000001 v 0101 00 | to end\n" +
		"00000003 41 v 01 act 0 000 00 | to do\n"
	index := "run v 1 1 @ 1 1 00000001\noperate v 1 1 @ 1 1 00000001\nhalt v 1 1 ! 1 1 00000002\nact v 1 0 1 1 00000003\n"
	b, err := WriteVerbs(data, index, "ran run\nwent go\n")
	if err != nil {
		t.Fatal(err)
	}
	d, err := readVerbs(b)
	if err != nil {
		t.Fatal(err)
	}
	for pair, want := range map[[2]string]tie{{"run", "operate"}: {same: 1}, {"run", "halt"}: {against: 1}, {"operate", "halt"}: {}, {"operate", "act"}: {near: 1 / math.Sqrt(2)}} {
		if got := d.tie(pair[0], pair[1]); got != want {
			t.Errorf("%v: %+v, not %+v", pair, got, want)
		}
	}
	if got := d.lemma("Ran"); got != "run" {
		t.Errorf("ran is %q", got)
	}
	if _, err := readVerbs(b[:len(b)-9]); err == nil {
		t.Error("a file cut short was read")
	}
}

func TestTheKindIsLearnedFromTheAnswers(t *testing.T) {
	var lessons []Answered
	for range 20 {
		for q, x := range map[string][2]string{"What price did it reach?": {"It reached $20 that night.", "$20"}, "What club did it reach?": {"It reached Arsenal that night.", "Arsenal"}} {
			from := strings.Index(x[0], x[1])
			lessons = append(lessons, Answered{Question: q, Sentence: x[0], From: from, To: from + len(x[1])})
		}
	}
	s := (&reader{b: TeachKinds(lessons)}).scorer()
	for q, want := range map[string]int{"What price did it reach?": amountKind, "What club did it reach?": nameKind} {
		tr, r, at := weights().kindAsked(q)
		score := make([]float32, kindCount)
		if s.score(tr.kindCues(r, at), score); best(score) != want {
			t.Errorf("%s: %v", q, score)
		}
	}
}

func FuzzFacts(f *testing.F) {
	for _, s := range []string{"Curve’s pool — on Base — lost “$1.3M”.", "No bank under Law No. 42 voted against barring Aave from lending without being asked.", "Ink, a rollup (fact 3) by Kraken, rose 20% on 12 December", "How much of X's is?", "\xff\u0085x was, and is, $", "What happened to Aave?", "What did Aave do?", "sign extension |", "Built by Aave, Morpho is a rollup network that uses a proof system to compress data.", "Monday afternoon kicked-off with an ice cream social.", "5:30 p.m.-8:30 a.m.", "the a must today As Friday , sold"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		facts := Facts(s)
		if q, ok := Ask(s); ok {
			empty := 0
			for _, p := range q.Places {
				if p.Asked != "" {
					empty++
				}
			}
			if q.Act.Asked != "" {
				empty++
			}
			if empty != 1 {
				t.Fatalf("%q asks for %d places", s, empty)
			}
			facts = append(facts, q)
		}

		for _, x := range facts {
			if x.From > x.To || x.To > len(s) {
				t.Fatalf("the act of %q is at %d to %d", s, x.From, x.To)
			}
			for i, p := range x.Places {
				if p.On != Whole && (p.On < 0 || p.On >= i) || len(p.Words) > 0 && p.Head >= len(p.Words) {
					t.Fatalf("%q: place %d of %+v", s, i, x)
				}
				for _, w := range slices.Concat(p.Amount, p.Words) {
					if w.From >= w.To || w.To > len(s) || w.Name < 0 || w.Name > 1 {
						t.Fatalf("%q: %+v", s, w)
					}
				}
				p.Much(s)
				if all := p.Kinds.Amount + p.Kinds.Day + p.Kinds.Name + p.Kinds.Thing; math.Abs(all-1) > 1e-6 {
					t.Fatalf("%q: the kinds of place %d sum to %f", s, i, all)
				}
			}
		}
	})
}

// broken says what is wrong with a tree, "" for nothing. A word that hangs on itself,
// whatever number of words lie between, is walked without an end, and a stack that runs
// over ends the app and not only the work. All hang on one word in the end, the root.
func (t *tree) broken() string {
	roots := 0
	for i, head := range t.heads {
		if head < 0 {
			if roots++; roots > 1 || t.labels[i] != "root" {
				return fmt.Sprintf("%q hangs on nothing as %q", t.words[i], t.labels[i])
			}
		}
		for h, n := head, 0; h >= 0 && n < len(t.heads); h, n = t.heads[h], n+1 {
			if h == i {
				return fmt.Sprintf("%q hangs on itself", t.words[i])
			}
		}
	}
	return ""
}

// readings are the trees a sentence is read by: the first, and one for each close choice
// of the parser, turned.
func readings(w []string) []*tree {
	k := &taker{}
	out := []*tree{weights().read(w, k)}
	for _, c := range k.close(near, turns) {
		out = append(out, weights().read(w, &taker{turned: c}))
	}
	return out
}

// A time is read as one word, with an "on" or a comma put in beside it, and what the
// parser hung on that word has to find its place in the sentence as it was written.
func TestATimeLeavesTheTreeOfASentenceWhole(t *testing.T) {
	for _, text := range []string{
		"Saturday 12 May League One B Kick-off 12.30pm",
		"5:30 p.m.-8:30 a.m.",
		"Monday afternoon kicked-off with an ice cream social.", // in its second readings
		"Tuesday morning lifted-off with a new upgrade.",
		"Out now yesterday as planned.", // the "on" put in is what all of it hangs on
	} {
		w := plainWords(words(text))
		for _, tr := range readings(w) {
			if wrong := tr.broken(); wrong != "" {
				t.Errorf("%s: %s, %v", text, wrong, tr.heads)
			}
		}
	}
}

// The times of a sentence are put back into whatever tree the parser made of the rest.
// The trees drawn by lot stand for those that weights taught again could make.
func FuzzTimes(f *testing.F) {
	for i, s := range []string{"Saturday 12 May League One B Kick-off 12.30pm", "5:30 p.m.-8:30 a.m.", "In May banks struck, as of March 3, 2025, a deal Friday at 10:15 UTC.", "The May 2 exploit cost Aave $20 million Monday", "Out now yesterday as planned."} {
		f.Add(s, uint64(i))
	}
	f.Fuzz(func(t *testing.T, s string, lot uint64) {
		w := plainWords(words(s))
		for _, tr := range readings(w) {
			if wrong := tr.broken(); wrong != "" {
				t.Fatalf("%q: %s, %v", s, wrong, tr.heads)
			}
		}

		all, k := times(w), &taker{}
		short, from := folded(w, all)
		read, named, draw := weights().parse(short, k), k.named, rand.New(rand.NewPCG(lot, 0))
		for range 20 {
			st := newState(short, read.tags)
			for may := st.valid(); may != [moves]bool{}; may = st.valid() {
				if m := draw.IntN(moves); may[m] {
					st.do(m)
				}
			}
			for i := range short {
				if read.heads[i] = st.h[i]; st.h[i] == len(short) {
					read.heads[i], read.labels[i] = none, "root"
				}
			}
			if wrong := unfolded(grow(read), w, all, from, &taker{named: named}).broken(); wrong != "" {
				t.Fatalf("%q: %s in a tree drawn by lot", s, wrong)
			}
		}
	})
}

func BenchmarkThings(b *testing.B) {
	weights()
	for b.Loop() {
		Things("Swerve Finance, a defunct Curve clone, was targeted in a governance attack in which the attacker made proposals to send the money to their own contract.")
	}
}

func BenchmarkFacts(b *testing.B) {
	weights()
	for b.Loop() {
		Facts("Swerve Finance, a defunct Curve clone, was targeted in a governance attack in which the attacker made proposals to send the money to their own contract.")
	}
}

func BenchmarkApart(b *testing.B) {
	weights()
	for b.Loop() {
		Apart("What are the operational requirements for the smart contracts mentioned by HMRC in the notice?")
	}
}

// BenchmarkRead is what the first question of a run of the app waits for.
func BenchmarkRead(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Read(modelFile); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAQuestionCanAskForTheAct(t *testing.T) {
	for _, text := range []string{"What happened to Aave?", "What did Aave do on Monday?", "What is Lido doing?", "What does Aave do?"} {
		q, ok := Ask(text)
		if !ok || q.Act.Asked != "what" || q.Act.Word != "" || slices.ContainsFunc(q.Places, func(p Place) bool { return p.Asked != "" }) {
			t.Errorf("%s: %+v", text, q)
		}
	}
	for _, text := range []string{"What does Aave sell?", "What bank did Aave do it with?", "Who did the audit of Aave?"} {
		if q, _ := Ask(text); q.Act.Asked != "" {
			t.Errorf("%s asks for no act: %+v", text, q)
		}
	}
}

// Memory keeps every word and mark there is, those the parser passes over too.
func TestTheWordsOfASentenceAreAllOfIt(t *testing.T) {
	for sentence, want := range map[string]string{
		"On Dec. 6 **$ETH** fell, Inc. said (see fact 2).": "On|Dec|.|6|$|ETH|fell|,|Inc|.|said|(|see|fact|2|)|.",
		"R1 Chains grow":              "R1|Chains|grow",
		"3. Law No. 42 wasn’t passed": "3|.|Law|No|.|42|was|n't|passed",
	} {
		if got := strings.Join(Words(sentence), "|"); got != want {
			t.Errorf("%q is %s, want %s", sentence, got, want)
		}
	}
}

func TestAStopBelongsToAShortFormAndASignToItsToken(t *testing.T) {
	w := words("It rose to $5 as of Dec. 6. Then $ETH fell, Inc. said.")
	if got := strings.Join(plainWords(w), "|"); got != "It|rose|to|$|5|as|of|Dec|6|.|Then|ETH|fell|,|Inc|said|." {
		t.Error(got)
	}
}
