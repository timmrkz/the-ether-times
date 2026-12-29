package grammar

import (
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
	got := Apart("Does the audit cover smart contract change requests?")
	if !slices.Contains(got.Unsure, "object") || got.Verb != "cover" || got.Object != "smart contract change requests" {
		t.Errorf("it is sure about %+v", got)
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
		{"words that say little", "What specific mechanism does the bridge currently use to hold the ETH of its users on Base?", []string{"What mechanism does the bridge use to hold the ETH of its users on Base?"}},
		{"a word with a hyphen", "Is the exact-match rule of the new Aave market on Base the same as the old one?", same("Is the exact-match rule of the new Aave market on Base the same as the old one?")},
		{"what is asked itself", "How specific is the plan of the new Aave market on Base for the holders of the token?", same("How specific is the plan of the new Aave market on Base for the holders of the token?")},
		{"some of many", "Is the 225% rise of the volume of Uniswap V3 driven by a specific set of wallets?", same("Is the 225% rise of the volume of Uniswap V3 driven by a specific set of wallets?")},
		{"no question", "Devnet 3 has two engineers.", same("Devnet 3 has two engineers.")},
		{"nothing", "", same("")},
	} {
		if got := Short(c.question, 12); !slices.Equal(got, c.want) {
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
		p := Apart(s)
		for _, part := range []string{p.Asked, p.Of, p.Doer, p.Object} {
			for _, w := range strings.Fields(part) {
				if !strings.Contains(plain.Replace(s), strings.TrimLeft(w, "$")) && !strings.Contains(part, "-") {
					t.Errorf("%q is no word of %q", w, s)
				}
			}
		}
		for _, q := range Short(s, 12) {
			if len(q) > len(plain.Replace(s))+1 {
				t.Errorf("%q made longer: %q", s, q)
			}
		}
	})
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
