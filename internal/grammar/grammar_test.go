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
	got := Apart("Will the vote fund audit work for bridge design changes?")
	if !slices.Contains(got.Unsure, "object") || got.Verb != "fund" || got.Object != "audit work" {
		t.Errorf("it is sure about %+v", got)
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
		// What an office confirms is in the clause under it.
	} {
		if got := Things(c.sentence); len(got) == 0 || got[0].Act != c.want {
			t.Errorf("%s: got %+v, want %+v", c.sentence, got, c.want)
		}
	}
}

// Memory shows the sentence with its answer marked, so the answer is the concrete
// words and not what stands around them, at its very place.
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

func TestTheAnswerIsCutOutOfItsSentence(t *testing.T) {
	for _, c := range []struct{ question, sentence, want string }{
		{"How much did the attacker take?", "The attacker took $39.3 million from the bridge’s pool on Monday.", "$39.3 million"},
		{"Who built the rollup?", "The rollup — live since May — was built by Kraken.", "Kraken"},
		{"When did the malware reach the exchange?", "The malware reached the exchange in late October, its report says.", "late October"},
	} {
		got, ok := AnswerIn(c.question, c.sentence)
		if !ok || !strings.HasSuffix(got.Text, c.want) || got.Chance < Sure || c.sentence[got.From:got.To] != got.Text {
			t.Errorf("%s: got %+v, want %q", c.question, got, c.want)
		}
	}
	if got, ok := AnswerIn("Did the vote pass?", "The vote passed on Monday."); ok {
		t.Errorf("a question for yes or no was answered with %q", got.Text)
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

// The user can mark the answer themselves one day, and what they mark is a lesson.
func TestTheCutterLearnsWhichWordsAreTheAnswer(t *testing.T) {
	sentence := "The fund paid Lena a fee of 40 dollars in Oslo."
	at := func(answer string) Answered {
		from := strings.Index(sentence, answer)
		return Answered{Question: "What did the fund pay?", Sentence: sentence, From: from, To: from + len(answer)}
	}
	for _, want := range []string{"Oslo", "Lena"} {
		c, err := readCutter(TeachAnswers([]AnswerLot{{Cases: []Answered{at(want)}, Rounds: 30, Rate: 0.1}}))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := weights().answerIn(c, at(want).Question, sentence); got.Text != want {
			t.Errorf("taught %q, it cuts out %q", want, got.Text)
		}
	}
	if _, err := readCutter(answersBin[1:]); err == nil {
		t.Error("a file cut short was read")
	}
}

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
		for _, q := range Short(s, 12) {
			if len(q) > len(read)+1 {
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
				if w.From < end || w.To > len(s) || strings.TrimSpace(oneForm(s[w.From:w.To])) != w.Text && !strings.Contains(oneForm(s[w.From:w.To]), "\uFFFD") {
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

func FuzzAnswerIn(f *testing.F) {
	f.Add("How much did it take?", "It took “$39.3 million” — on Monday.")
	f.Add("?", "é’s % - $")
	f.Fuzz(func(t *testing.T, question, sentence string) {
		a, ok := AnswerIn(question, sentence)
		if ok && (a.From < 0 || a.From >= a.To || a.To > len(sentence) || sentence[a.From:a.To] != a.Text || !(a.Chance > 0 && a.Chance <= 1)) {
			t.Errorf("%q in %q: %+v", question, sentence, a)
		}
	})
}

func BenchmarkAnswerIn(b *testing.B) {
	weights()
	answering()
	for b.Loop() {
		AnswerIn("How much did the attacker take?", "The attacker took $39.3 million from the bridge’s pool on Monday, a fifth of what it held.")
	}
}

func BenchmarkThings(b *testing.B) {
	weights()
	for b.Loop() {
		Things("Swerve Finance, a defunct Curve clone, was targeted in a governance attack in which the attacker made proposals to send the money to their own contract.")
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
