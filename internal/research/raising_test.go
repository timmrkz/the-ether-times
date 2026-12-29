package research

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// planned is an answer of the plan that raises questions, each with a guess at its
// answer after a bar.
func planned(questions ...string) string {
	var own []map[string]any
	for _, q := range questions {
		text, guess, _ := strings.Cut(q, "|")
		own = append(own, map[string]any{"text": text, "serves": 1, "from": 1, "guess": guess, "links": []int{}})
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
		"Who runs the affected vault?|a team from Berlin",
		"How does this affect other markets?|")
	if want := []string{"Which auditor checked Gondi?", "How much insurance did Gondi hold?", "Who runs the affected vault?"}; !slices.Equal(own, want) {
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
	if len(names) != 7 || names[c.Of[0]] != "Will lenders ever trust Gondi again?" || names[c.Of[4]] != "Who runs the affected vault?" {
		t.Errorf("the choice names %q of %q", c.Of, names)
	}
}

// A number the story states is an answer it gives, however short.
func TestANumberTheStoryStatesIsNotAskedFirst(t *testing.T) {
	t.Parallel()
	_, passed, _ := askingOf(t, &store.Research{}, Raising{},
		"How many millions did Gondi lose?|3",
		"Which auditor checked Gondi?|Trail of Bits",
		"How many lenders were hit?|41",
		"Who runs the affected vault?|a team from Berlin")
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

// One passed over can be raised again and then be asked, under the name it had.
func TestAQuestionPassedOverCanStillBeAsked(t *testing.T) {
	t.Parallel()
	res := &store.Research{}
	_, passed, first := askingOf(t, res, Raising{}, "Which auditor checked Gondi?|", "Who runs the affected vault?|", "How much insurance did Gondi hold?|", "When was the contract deployed?|")
	if !slices.Equal(passed, []string{"When was the contract deployed?"}) {
		t.Fatalf("passed %q", passed)
	}
	for i := range res.Questions {
		res.Questions[i].State = store.QuestionAnswered
	}
	own, passed, second := askingOf(t, res, Raising{}, "When was the contract deployed?|")
	if own[len(own)-1] != "When was the contract deployed?" || len(passed) != 0 {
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
			(Run{}).raise(st, st.raisedOf(got, 1), func(int) (string, bool) { return "", false })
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

// What came of a question is told by the brief that ran: its answer sent, found and
// not sent, said by the story from the start, or found by nobody. One set aside says
// nothing, and neither does a brief still being made.
func TestWhatCameOfAQuestion(t *testing.T) {
	t.Parallel()
	const own, other = "https://news.example/gondi", "https://audits.example/gondi"
	b := store.Brief{ID: "b", Order: []string{"s"}, Step: store.StepSent, Items: []store.Item{{ID: "i", Title: "Gondi drained", Text: "A thief drained Gondi of $3 million.", URL: own}}}
	b.Stories = []store.Story{{ID: "s", Headline: "Gondi drained", Items: []string{"i"}, State: store.StateBrief,
		Drafts: []store.Draft{{Headline: "Gondi drained", Blurb: "A thief took $3 million. Trail of Bits had audited 12 contracts in July."}},
		Research: &store.Research{
			Facts: []store.Fact{{ID: 1, Quote: "Trail of Bits audited 12 contracts of Gondi.", Page: other}, {ID: 2, Quote: "Gondi employs 40 people.", Page: other}, {ID: 3, Quote: "A thief drained Gondi of $3 million.", Page: own}},
			Questions: []store.Question{
				{ID: 1, Text: "Who audited Gondi?", Own: true, State: store.QuestionAnswered, Best: 1},
				{ID: 2, Text: "How many people work there?", Own: true, State: store.QuestionAnswered, Best: 2},
				{ID: 3, Text: "How much was taken?", Own: true, State: store.QuestionAnswered, Best: 3},
				{ID: 4, Text: "Who runs the vault?", Own: true, State: store.QuestionDead},
				{ID: 5, Text: "Who is the thief?", Own: true, State: store.QuestionAside},
				{ID: 6, Text: "What happened?", State: store.QuestionAnswered, Best: 3},
			}}}}
	came := CameOf(b)
	if len(came) != 5 {
		t.Errorf("something came of %d questions", len(came))
	}
	for i, want := range []Came{{true, cameTold, "who"}, {true, cameFound, "how much"}, {false, cameKnown, "how much"}, {false, cameNobody, "who"}, {false, 0, "who"}} {
		if got := came[store.AskedOf("s", b.Stories[0].Research.Questions[i])]; got != want {
			t.Errorf("%q: %+v, want %+v", b.Stories[0].Research.Questions[i].Text, got, want)
		}
	}
	b.Step = ""
	if got := CameOf(b); len(got) != 0 {
		t.Errorf("a brief being made teaches %v", got)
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
				hints := []float64{0, dice.Float64(), dice.Float64() / 2, float64(q), 0}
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
