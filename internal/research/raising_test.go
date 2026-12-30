package research

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
	"ethertimes/internal/weigh"
)

// planned is an answer of the plan that raises questions, each with a guess at its
// answer after a bar.
func planned(questions ...string) string {
	var own []map[string]any
	for _, q := range questions {
		text, guess, _ := strings.Cut(q, "|")
		own = append(own, map[string]any{"lacks": "what nobody told", "text": text, "serves": 1, "from": 1, "guess": guess, "links": []int{}})
	}
	raw, _ := json.Marshal(map[string]any{"open": []any{}, "own": own})
	return string(raw)
}

// askingOf runs one plan of a story about a theft and gives what is asked, what was
// passed over and the choices kept.
func askingOf(t *testing.T, res *store.Research, raising Raising, questions ...string) ([]string, []string, []store.Choice) {
	t.Helper()
	if res.Questions == nil {
		res.Questions = []store.Question{{ID: 1, Text: "What exactly happened?", State: store.QuestionOpen}}
		res.Facts = []store.Fact{{ID: 1, Quote: "A thief drained Gondi of $3 million.", Page: "https://news.example/gondi"}}
	}
	items := []store.Item{{ID: "i", Title: "Gondi drained", Text: "A thief drained the lending market Gondi of $3 million through a forged signature.", URL: "https://news.example/gondi"}}
	st := newState(res, store.Story{ID: "s", Headline: "Gondi drained", Items: []string{"i"}}, items, []string{"What exactly happened?"}, nil)
	m := func(context.Context, stories.Ask) (string, error) { return planned(questions...), nil }
	if _, err := (Run{Model: m, Raising: raising}).ask(t.Context(), st); err != nil {
		t.Fatal(err)
	}
	texts := func(all []store.Question) (out []string) {
		for _, q := range all {
			if q.Own {
				out = append(out, q.Text)
			}
		}
		return out
	}
	return texts(res.Questions), texts(res.Passed), st.chose
}

// Of what a story raises the best three are asked: a forecast and an opinion stand
// last, and so does one whose guess at the answer the story states already. What was
// passed over and the whole choice are kept, in the order the plan raised them.
func TestTheBestOfWhatAStoryRaisesIsAsked(t *testing.T) {
	t.Parallel()
	res := &store.Research{}
	own, passed, chose := askingOf(t, res, Raising{},
		"Will lenders ever trust Gondi again?|",
		"How did the thief enter?|through a forged signature",
		"Which auditor checked Gondi?|Trail of Bits",
		"How much insurance did Gondi hold?|nothing",
		"Who runs Gondi's vault?|a team from Berlin",
		"How does this affect other markets?|")
	if want := []string{"Which auditor checked Gondi?", "How much insurance did Gondi hold?", "Who runs Gondi's vault?"}; !slices.Equal(own, want) {
		t.Errorf("asked %q, want %q", own, want)
	}
	if len(passed) != 3 || len(chose) != 1 {
		t.Fatalf("passed %q, and %d choices are kept", passed, len(chose))
	}
	c := chose[0]
	if c.Kind != store.ChoiceWorth || c.About != "s" || !slices.Equal(c.Took, []int{3, 4, 5}) || c.Best != 3 || c.Way != raisingWay || len(c.Of) != 6 || len(c.Hints) != 6 {
		t.Errorf("the choice is %+v", c)
	}
	names := map[string]string{}
	for _, q := range slices.Concat(res.Questions, res.Passed) {
		names[store.AskedOf("s", q)] = q.Text
	}
	if len(names) != 7 || names[c.Of[0]] != "Will lenders ever trust Gondi again?" || names[c.Of[4]] != "Who runs Gondi's vault?" {
		t.Errorf("the choice names %q of %q", c.Of, names)
	}
}

// A number the story states is an answer it gives, however short.
func TestANumberTheStoryStatesIsNotAskedFirst(t *testing.T) {
	t.Parallel()
	_, passed, _ := askingOf(t, &store.Research{}, Raising{},
		"How many millions did Gondi lose?|3",
		"Which auditor checked Gondi?|Trail of Bits",
		"How many lenders did Gondi have?|41",
		"Who runs Gondi's vault?|a team from Berlin")
	if want := []string{"How many millions did Gondi lose?"}; !slices.Equal(passed, want) {
		t.Errorf("passed over %q, want %q", passed, want)
	}
}

// No sign throws a question away: with room for it, a forecast is asked.
func TestAForecastIsAskedWhereThereIsRoom(t *testing.T) {
	t.Parallel()
	own, passed, chose := askingOf(t, &store.Research{}, Raising{}, "Will lenders ever trust Gondi again?|", "Which auditor checked Gondi?|Trail of Bits")
	if want := []string{"Which auditor checked Gondi?", "Will lenders ever trust Gondi again?"}; !slices.Equal(own, want) || len(passed) != 0 {
		t.Errorf("asked %q and passed %q", own, passed)
	}
	if len(chose) != 1 || !slices.Equal(chose[0].Took, []int{2, 1}) {
		t.Errorf("chose %+v", chose)
	}
}

// What was learned decides once it is in use, and a sign that says nothing at the
// start can come to decide: here questions of a kind that pays off are asked first.
func TestWhatWasLearnedDecidesWhatIsAsked(t *testing.T) {
	t.Parallel()
	questions := []string{"Which auditor checked Gondi?|", "Who runs Gondi's vault?|", "Which wallet took Gondi's loan?|", "How much insurance did Gondi hold?|"}
	raising := Raising{Weights: weigh.Weights{Of: []float64{0, 0, 0, 0, 0, 0, 0, 1}}, kinds: map[string]paidOff{"how much": {20, 20}, "who": {10, 20}, "which": {1, 20}}}
	for learned, want := range map[bool][]string{
		false: {"Which auditor checked Gondi?", "Who runs Gondi's vault?", "Which wallet took Gondi's loan?"},
		true:  {"How much insurance did Gondi hold?", "Who runs Gondi's vault?", "Which auditor checked Gondi?"},
	} {
		raising.Learned = learned
		if own, _, _ := askingOf(t, &store.Research{}, raising, questions...); !slices.Equal(own, want) {
			t.Errorf("learned %v: asked %q, want %q", learned, own, want)
		}
	}
}

// A question like one asked anyway stands behind the others.
func TestARepeatIsNotAskedFirst(t *testing.T) {
	t.Parallel()
	_, passed, _ := askingOf(t, &store.Research{}, Raising{}, "Which auditor checked Gondi?|", "Who runs Gondi's vault?|", "What did the thief do next?|", "How much insurance did Gondi hold?|")
	if want := []string{"What did the thief do next?"}; !slices.Equal(passed, want) {
		t.Errorf("passed over %q, want %q", passed, want)
	}
}

// What the story answers already stands last, by a fact that holds the part asked for
// or a guess the sentence it grew from states, though the plan's guess says nothing.
func TestWhatTheStoryAnswersIsNotAskedFirst(t *testing.T) {
	t.Parallel()
	others := []string{"Which auditor checked Gondi?|", "How much insurance did Gondi hold?|", "When did Gondi deploy its contract?|"}
	for asked, fact := range map[string]string{
		"Who bought Deribit?|":                            "Coinbase bought Deribit for $2.9 billion.",
		"Where does Gondi keep its loans?|vault contract": "Every vault is a contract of its own.",
	} {
		res := &store.Research{Questions: []store.Question{{ID: 1, Text: "What exactly happened?", State: store.QuestionOpen}}, Facts: []store.Fact{{ID: 1, Quote: fact, Page: "https://news.example/other"}}}
		_, passed, _ := askingOf(t, res, Raising{}, append([]string{asked}, others...)...)
		if want, _, _ := strings.Cut(asked, "|"); !slices.Equal(passed, []string{want}) {
			t.Errorf("with %q known it passed over %q, want %q", fact, passed, want)
		}
	}
}

// A question asked keeps the links the plan gave it and which facts there were, one
// passed over gives its links to nobody, and a story copied keeps its own.
func TestAQuestionAskedKeepsItsLinks(t *testing.T) {
	t.Parallel()
	const first, second = "https://a.example/1", "https://a.example/2"
	res := &store.Research{Facts: []store.Fact{{ID: 7}}, Frontier: []store.Lead{{Link: first}, {Link: second}}}
	st := newState(res, store.Story{ID: "s", Headline: "The vault lost its insurance"}, nil, nil, nil)
	link := func(n int) (string, bool) { return []string{first, second}[n-1], true }
	asks := func(text string, links ...int) raisedOne {
		return raisedOne{Question: store.Question{Text: text, Own: true, State: store.QuestionOpen}, links: links}
	}
	Run{}.raise(st, []raisedOne{asks("Will anybody trust the vault?", 2), asks("Who runs the vault?", 1), asks("Which auditor checked the vault?"), asks("When did they open the vault?")}, link)
	if len(res.Questions) != 3 || res.Questions[0].Had != 7 || !slices.Equal(res.Frontier[0].For, []int{res.Questions[0].ID}) || len(res.Frontier[1].For) != 0 {
		t.Errorf("asked %+v, with the links %+v", res.Questions, res.Frontier)
	}
	if copied := clone(*res); len(copied.Passed) != 1 || &copied.Passed[0] == &res.Passed[0] {
		t.Errorf("a copy has %+v", copied.Passed)
	}
	// With no room nothing is chosen, and what was raised is kept all the same.
	Run{}.raise(st, []raisedOne{asks("How much insurance did the vault hold?")}, link)
	if len(st.chose) != 1 || len(res.Passed) != 2 {
		t.Errorf("%d choices, passed over %+v", len(st.chose), res.Passed)
	}
}

// One passed over can be raised again and then be asked, under the name it had.
func TestAQuestionPassedOverCanStillBeAsked(t *testing.T) {
	t.Parallel()
	res := &store.Research{}
	_, passed, first := askingOf(t, res, Raising{}, "Which auditor checked Gondi?|", "Who runs Gondi's vault?|", "How much insurance did Gondi hold?|", "When did Gondi deploy its contract?|")
	if !slices.Equal(passed, []string{"When did Gondi deploy its contract?"}) {
		t.Fatalf("passed %q", passed)
	}
	for i := range res.Questions {
		res.Questions[i].State = store.QuestionAnswered
	}
	own, passed, second := askingOf(t, res, Raising{}, "When did Gondi deploy its contract?|")
	if own[len(own)-1] != "When did Gondi deploy its contract?" || len(passed) != 0 {
		t.Errorf("asked %q, passed %q", own, passed)
	}
	if first[0].Of[3] != second[0].Of[0] {
		t.Errorf("it is %s in one choice and %s in the next", first[0].Of[3], second[0].Of[0])
	}
}

// The plan's own words are never trusted: whatever it answers, no more than three
// are open and no number is given twice.
func FuzzWhatAStoryRaises(f *testing.F) {
	f.Add(planned("Who runs it?|a", "Who runs it?|b", "Will it last?|", "How much?|x", "When?|", "Why?|", "What is it?|", "Which one?|"))
	f.Add(`{"open":[],"own":[{"text":"Who? and who?","serves":-1,"from":9,"guess":"","links":[-4]}]}`)
	f.Fuzz(func(t *testing.T, answer string) {
		var got asked
		if json.Unmarshal([]byte(answer), &got) != nil {
			return
		}
		res := &store.Research{Facts: []store.Fact{{ID: 1, Quote: "A thief drained Gondi."}}, Questions: []store.Question{{ID: 1, Text: "What happened?", State: store.QuestionOpen}}}
		st := &state{res: res, id: "s"}
		for range 3 {
			(Run{}).raise(st, st.raisedOf(got, st.res.Facts, 1), func(int) (string, bool) { return "", false })
		}
		seen := map[int]bool{}
		for _, q := range slices.Concat(res.Questions, res.Passed) {
			if seen[q.ID] {
				t.Fatalf("two questions have the number %d", q.ID)
			}
			seen[q.ID] = true
		}
		if st.ownOpen() > ownOpen || len(res.Passed) > passedMost {
			t.Fatalf("%d are open and %d passed over", st.ownOpen(), len(res.Passed))
		}
		for _, c := range st.chose {
			if len(c.Took) == 0 || c.Best != c.Took[0] || len(c.Of) != len(c.Hints) {
				t.Fatalf("the choice is %+v", c)
			}
		}
	})
}

// A question that asks for a day or a number is none for a forecast, whatever its
// words.
func TestWhatAsksForAForecastOrAnOpinion(t *testing.T) {
	t.Parallel()
	for q, want := range map[string]bool{
		"Will the fork ship in January?":                      true,
		"What impact does the fee have on small validators?":  true,
		"How could Gondi repay its lenders?":                  true,
		"Why does the change matter to wallets?":              true,
		"When will the fork go live?":                         false,
		"What is the expected date of the fork?":              false,
		"How many validators could leave at once?":            false,
		"Who will lead the foundation?":                       false,
		"What did the auditor find in the contract?":          false,
		"How does the vault keep the keys?":                   false,
		"What did the court say on the frozen funds in July?": false,
	} {
		if asksToForesee(q) != want {
			t.Errorf("%q asks for a forecast or an opinion: %v", q, !want)
		}
	}
}

// What came of a question: its answer sent, found and not sent, in hand before it was
// asked, or found by nobody. One set aside says nothing.
func TestWhatCameOfAQuestion(t *testing.T) {
	t.Parallel()
	const own, other = "https://news.example/gondi", "https://audits.example/gondi"
	grew := store.Sentence{Words: "Gondi keeps its loans in one contract."}
	b := store.Brief{ID: "b", Order: []string{"s"}, Step: store.StepSent, Items: []store.Item{{ID: "i", Title: "Gondi drained", Text: "A thief drained Gondi of $3 million.", URL: own}}}
	b.Stories = []store.Story{{ID: "s", Headline: "Gondi drained", Items: []string{"i"}, State: store.StateBrief,
		Drafts: []store.Draft{{Headline: "Gondi drained", Blurb: "A thief took $3 million. Trail of Bits had audited 12 contracts in July."}},
		Research: &store.Research{Facts: []store.Fact{
			{ID: 1, Quote: "A thief drained Gondi of $3 million.", Page: own},
			{ID: 2, Quote: "Gondi keeps its loans in one contract.", Page: other},
			{ID: 3, Quote: "Lenders on Gondi set their own rates.", Page: other},
			{ID: 4, Quote: "Trail of Bits audited 12 contracts of Gondi.", Page: other},
			{ID: 5, Quote: "Gondi employs 40 people.", Page: other},
			{ID: 7, Quote: "Coinbase launched a tokenized Nvidia pool on Base.", Page: other},
			{ID: 6, Quote: "A report says Gondi keeps its loans in one contract.", Page: "https://copies.example"},
		}}}}
	kept := &b.Stories[0].Research.Questions
	for i, c := range []struct {
		why  string
		q    store.Question
		want Came
	}{
		{"the brief told it", store.Question{Best: 4, Sure: 1}, Came{Paid: true, Counts: 2}},
		{"found and not told", store.Question{Best: 5, Sure: 1}, Came{Paid: true, Counts: 1}},
		{"found, and hardly sure of it", store.Question{Best: 5, Sure: 0.5}, Came{Paid: true, Counts: 0.5}},
		{"the story says it", store.Question{Best: 1, Sure: 1}, Came{Known: true, Counts: 1}},
		{"it grew from it", store.Question{Best: 2, Sure: 1, From: 2}, Came{Known: true, Counts: 1}},
		{"it was in hand", store.Question{Best: 3, Sure: 1, Had: 3}, Came{Known: true, Counts: 1}},
		{"another page tells again what it grew from", store.Question{Best: 6, Sure: 1, Had: 3, Grew: grew}, Came{Known: true, Counts: 1}},
		{"another page tells that in words of its own", store.Question{Best: 7, Sure: 1, Had: 3, Grew: store.Sentence{Words: "Coinbase has launched a tokenized Nvidia pool on Base."}}, Came{Known: true, Counts: 1}},
		{"nobody had it", store.Question{State: store.QuestionDead}, Came{Nobody: true, Counts: 0.25}},
		{"a page says nobody knows", store.Question{Best: 5, Sure: 1, Unsaid: true}, Came{Nobody: true, Counts: 0.25}},
		{"set aside", store.Question{State: store.QuestionAside}, Came{}},
	} {
		c.q.ID, c.q.Text, c.q.Own, c.want.Kind = i+1, "Who audited the lender?", true, "who"
		*kept = []store.Question{{ID: 90, Text: "What happened?", State: store.QuestionAnswered, Best: 1}, c.q}
		came := CameOf(b)
		got := came[store.AskedOf("s", c.q)]
		got.By = nil
		if len(came) != 1 || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.why, got, c.want)
		}
	}
	// A story the brief did not run teaches as well, but for what a brief told.
	b.Order = nil
	q := store.Question{ID: 1, Text: "Who audited the lender?", Own: true, Best: 4, Sure: 1}
	*kept = []store.Question{q}
	if got := CameOf(b)[store.AskedOf("s", q)]; !got.Paid || got.Counts != 1 {
		t.Errorf("of a story the brief did not run it is %+v", got)
	}
}

// What the user says on Memory stands over what the app made of a question.
func TestWhatTheUserSaysOfAQuestionStands(t *testing.T) {
	t.Parallel()
	found, known := Came{Paid: true, Counts: 1, By: []string{"a"}}, Came{Known: true, Counts: 1, By: []string{"a"}}
	none := Came{Nobody: true, Counts: 0.25}
	for why, c := range map[string]struct {
		came         Came
		bad          bool
		of           map[string]int
		paid, nobody bool
		counts       float64
	}{
		"nothing said":                  {found, false, nil, true, false, 1},
		"a bad question":                {found, true, map[string]int{"a": store.GradeRight}, false, false, 2},
		"the answer is right":           {found, false, map[string]int{"a": store.GradeRight}, true, false, 2},
		"the answer is wrong":           {found, false, map[string]int{"a": store.GradeWrong}, false, true, 0.25},
		"another sentence is wrong":     {found, false, map[string]int{"b": store.GradeWrong}, true, false, 1},
		"another sentence holds it":     {none, false, map[string]int{"b": store.GradeCloser}, true, false, 2},
		"right, and the story had it":   {known, false, map[string]int{"a": store.GradeRight}, false, false, 2},
		"left alone, and the story had": {known, false, map[string]int{"a": store.GradeLeft}, false, false, 1},
	} {
		if got := c.came.Said(c.bad, c.of); got.Paid != c.paid || got.Nobody != c.nobody || got.Counts != c.counts {
			t.Errorf("%s: %+v", why, got)
		}
	}
}

// taughtRaising is briefs of ten stories each, three questions asked of each, and what came
// of them: paid says it by the question's hints.
func taughtRaising(briefs int, paid func(brief int, hints []float64) bool) ([][]store.Choice, map[string]Came) {
	dice := rand.New(rand.NewPCG(1, 2))
	var out [][]store.Choice
	came := map[string]Came{}
	for b := range briefs {
		var all []store.Choice
		for s := range 10 {
			c := store.Choice{Kind: store.ChoiceWorth, Way: raisingWay, Took: []int{1, 2, 3}, Best: 1}
			for q := range 6 {
				name := fmt.Sprintf("%d-%d?%d", b, s, q)
				// The first two are made of gaps, and stand first in their own order.
				ofGap := 0.0
				if q < 2 {
					ofGap = 1
				}
				hints := []float64{0, dice.Float64(), dice.Float64() / 2, float64(q), 0, ofGap, 0, 0}
				c.Of, c.Hints = append(c.Of, name), append(c.Hints, hints)
				if q < 3 {
					came[name] = Came{Paid: paid(b, hints), Counts: 1, Kind: "who"}
				}
			}
			all = append(all, c)
		}
		out = append(out, all)
	}
	return out, came
}

// What came of the questions asked teaches which to ask, and is used only once it
// chose better on briefs it had not seen.
func TestTheAppLearnsWhichQuestionsToAsk(t *testing.T) {
	t.Parallel()
	const near = 2
	// Here the questions that repeat another are the ones that pay off, against what
	// the start says.
	turned := func(_ int, h []float64) bool { return h[near] > 0.25 }
	asStarted := func(_ int, h []float64) bool { return raisingStart.Weights.Sum(h) > -1.5 }
	for name, c := range map[string]struct {
		briefs int
		paid   func(int, []float64) bool
		learns bool
	}{
		"nothing yet":            {0, turned, false},
		"too few":                {3, turned, false},
		"the start was wrong":    {12, turned, true},
		"the start was right":    {12, asStarted, false},
		"none of them ever paid": {12, func(int, []float64) bool { return false }, false},
	} {
		r := RaisingOf(taughtRaising(c.briefs, c.paid))
		if r.Learned != c.learns || r.Lessons != 30*c.briefs {
			t.Errorf("%s: %+v", name, r)
		}
		// Of two raised, the second repeats another question more.
		repeats := r.speaks([]float64{0, 0.5, 0.5, 1, 0}) > r.speaks([]float64{0, 0.5, 0, 0, 0})
		if repeats != c.learns {
			t.Errorf("%s: the one that repeats another stands first: %v", name, repeats)
		}
	}
	// Who makes the better questions is learned as everything else is: here the plan's pay
	// off, and those made of a gap do not.
	const gap = 5
	r := RaisingOf(taughtRaising(12, func(_ int, h []float64) bool { return h[gap] == 0 }))
	if made, planned := []float64{0, 0.5, 0, 0, 0, 1, 0, 0}, []float64{0, 0.5, 0, 0, 0, 0, 0, 0}; !r.Learned || r.speaks(made) >= r.speaks(planned) {
		t.Errorf("a question made of a gap still stands first: %+v", r.Weights)
	}
	briefs, came := taughtRaising(12, turned)
	for b := range briefs {
		for i := range briefs[b] {
			briefs[b][i].Way++
		}
	}
	if r := RaisingOf(briefs, came); r.Lessons != 0 {
		t.Errorf("choices of another way teach %d lessons", r.Lessons)
	}
}

// A question two briefs chose teaches once, and a brief is judged by what the others
// taught: here each brief's questions pay off the other way round than the next one's,
// so its own lessons would help it and those of the others cannot.
func TestABriefIsNotJudgedByItsOwnLessons(t *testing.T) {
	t.Parallel()
	briefs, came := taughtRaising(4, func(b int, h []float64) bool { return (h[2] > 0.25) == (b%2 == 0) })
	r := RaisingOf(briefs, came)
	if r.Learned || r.Right > r.Tried/2 {
		t.Errorf("of %v it put %v right, with the start %v", r.Tried, r.Right, r.Start)
	}
	if twice := RaisingOf(append(briefs, briefs[0]), came); twice.Lessons != r.Lessons || twice.Briefs[4] != (RaisedIn{}) {
		t.Errorf("%d lessons, and %d once one is there twice", r.Lessons, twice.Lessons)
	}
}

// Hints that have nothing to do with what came of a question teach nothing, however
// the dice fall.
func TestChanceTeachesNothingOfQuestions(t *testing.T) {
	t.Parallel()
	learned := 0
	for seed := range uint64(40) {
		dice := rand.New(rand.NewPCG(seed, 3))
		if RaisingOf(taughtRaising(10, func(int, []float64) bool { return dice.IntN(2) == 0 })).Learned {
			learned++
		}
	}
	if learned > 4 {
		t.Errorf("chance taught it something in %d of 40 rounds", learned)
	}
}

// Of two questions alike in all else, the one that names whom it is about comes first:
// no search finds a page for the other, and no later story can tell it was asked before.
func TestAQuestionThatNamesNobodyComesLater(t *testing.T) {
	t.Parallel()
	s, items := story()
	st := newState(&store.Research{}, s, items, nil, nil)
	speaks := func(text string) float64 {
		return Raising{}.speaks(st.raisedHints(Run{}, store.Question{Text: text}, 1))
	}
	if named, not := speaks("How much was stolen from Balancer?"), speaks("How much was stolen from them?"); named <= not {
		t.Errorf("the one with a name has %v, the other %v", named, not)
	}
}

// A question the plan and a gap both ask is asked once, in the plan's words, and the
// places of both are counted in turn, so neither kind stands first for being few.
func TestTheQuestionsOfBothStandInTurn(t *testing.T) {
	t.Parallel()
	of := func(gap string, texts ...string) []raisedOne {
		var out []raisedOne
		for i, text := range texts {
			out = append(out, raisedOne{Question: store.Question{Text: text, Gap: gap}, place: i})
		}
		return out
	}
	planned := of("", "Who audited Upshift?", "How much money did Upshift lose in the hack?", "How does the vault pay out?")
	planned[1].Guess = "$40 million"
	var got []string
	for i, o := range together(of(store.GapPlace, "How much did Upshift lose?", "Which bridge did the thief use?"), planned) {
		if o.place != i {
			t.Errorf("%q has the place %d, want %d", o.Text, o.place, i)
		}
		got = append(got, o.Text+"|"+o.Gap+"|"+o.Guess)
	}
	if want := []string{"Who audited Upshift?||", "Which bridge did the thief use?|" + store.GapPlace + "|", "How much money did Upshift lose in the hack?|" + store.GapPlace + "|$40 million", "How does the vault pay out?||"}; !slices.Equal(got, want) {
		t.Errorf("they are %q, want %q", got, want)
	}
}

// The sentence a question was made of lies nearest to it and cannot answer it: "17
// accounts sent the transactions" was taken for which 17 they are. Neither it nor a
// piece of it on another page is held against the question or closes it, and one that
// says more does.
func TestTheSentenceAQuestionWasMadeOfDoesNotAnswerIt(t *testing.T) {
	t.Parallel()
	const page, other, asks = "https://devnet.example/p", "https://news.example/p", "Which 9 validators sent the 400 test blocks to devnet 3?"
	const grew, piece, more = "9 validators sent the 400 test blocks to devnet 3, up from 30 the week before.", "The 9 validators sent 400 test blocks to devnet 3.",
		"The 9 validators that sent 400 test blocks to devnet 3 belong to Lighthouse."
	q := store.Question{ID: 1, Text: asks, Own: true, State: store.QuestionOpen, From: 1, Grew: store.Sentence{Words: grew, Page: page}}
	for name, c := range map[string]struct {
		text string
		want bool
	}{
		"the sentence itself":         {grew, false},
		"a piece of it":               {piece, false},
		"one that says who they were": {more, true},
		"another number":              {"9 validators sent the 700 test blocks to devnet 3.", true},
		"that they did not":           {"9 validators sent not the 400 test blocks to devnet 3.", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := &state{res: &store.Research{Questions: []store.Question{q}, Facts: []store.Fact{{ID: 1, Quote: grew, Page: page}, {ID: 2, Quote: c.text, Page: other}}}}
			if got := st.mayAnswer(q)(again{page: other, words: c.text}); got != c.want {
				t.Errorf("held against the question: %v, want %v", got, c.want)
			}
			st.answer(map[int][]int{1: {1, 2}})
			st.end()
			got := st.res.Questions[0]
			if answered := got.State == store.QuestionAnswered; answered != c.want || slices.Contains(got.Answer, 1) || slices.Contains(got.Answer, 2) != c.want {
				t.Errorf("the plan's own pick left it %q with %v, want an answer: %v", got.State, got.Answer, c.want)
			}
			if len(st.res.Facts) != 2 {
				t.Error("the sentence left the file, and the drafts with it")
			}
		})
	}
}

// A question that names nothing it is about could be asked of any story, so none is
// asked, whoever raised it. A name is enough, and so is a thing the story tells of.
func TestAQuestionThatNamesNothingIsNotAsked(t *testing.T) {
	t.Parallel()
	own, passed, _ := askingOf(t, &store.Research{}, Raising{}, "How much was stolen?|", "Why did this happen?|", "Who forged the signature?|", "When did it happen?|", "What is EIP-8560?|")
	if want := []string{"Who forged the signature?", "What is EIP-8560?"}; !slices.Equal(own, want) || len(passed) != 0 {
		t.Errorf("asked %q and passed over %q, want %q alone", own, passed, want)
	}
}
