package review

import (
	"reflect"
	"slices"
	"testing"

	"ethertimes/internal/store"
)

const guidedOn = "https://news.example/said"

var (
	builtBy = store.Sentence{Words: "The bridge was built by Acme.", Page: guidedOn}
	paidBy  = store.Sentence{Words: "Acme paid the users back.", Page: guidedOn, Kind: "news", Unnamed: []string{"The Bridge"}, Given: []store.Given{{Of: "Acme", Is: "$2 million"}}}
)

// asked is what research found, with a question held against two sentences, a fact
// that holds the first and one of something else.
func asked(q store.Question) store.Research {
	q.ID, q.Text, q.Own, q.Held = 4, "Who paid the users back?", true, []store.Sentence{builtBy, paidBy}
	return store.Research{
		Facts:     []store.Fact{{ID: 1, Quote: "Records show it. " + builtBy.Words, Page: guidedOn}, {ID: 2, Quote: "It runs on two chains.", Page: guidedOn}},
		Questions: []store.Question{q},
	}
}

// Every way a question may stand, by every press on each of its sentences: Leave it
// changes nothing, one beside the middle only how sure the app is, Right makes the
// sentence the answer, Wrong takes it out, and a press taken back leaves all as it
// was. Said again it changes nothing more.
func TestAQuestionGoesByWhatTheUserSaid(t *testing.T) {
	t.Parallel()
	for name, q := range map[string]store.Question{
		"the app's pick":            {State: store.QuestionAnswered, Answer: []int{1}, Best: 1, Sure: 0.6},
		"closed by the plan alone":  {State: store.QuestionAnswered, Answer: []int{1}},
		"closed by the plan by two": {State: store.QuestionAnswered, Answer: []int{1, 2}, Best: 1, Sure: 0.6},
		"open":                      {State: store.QuestionOpen},
		"nobody knows it yet":       {State: store.QuestionOpen, Unsaid: true},
		"not found":                 {State: store.QuestionUnfound},
		"likely":                    {State: store.QuestionOpen, Answer: []int{1}, Best: 1, Sure: 0.6, Likely: true},
	} {
		for _, of := range []store.Sentence{builtBy, paidBy} {
			for _, grade := range []int{store.GradeWrong, store.GradeFarther, store.GradeLeft, store.GradeCloser, store.GradeRight} {
				found, was := asked(q), asked(q)
				got := &found.Questions[0]
				before := was.Questions[0]
				said := map[string]int{of.ID(): grade}
				answered(&found, got, said)
				answered(&found, got, said)
				picked := q.Best == 1 && of.Words == builtBy.Words
				answers := (q.State == store.QuestionAnswered || q.Likely) && of.Words == builtBy.Words
				switch {
				case grade == store.GradeRight:
					i := slices.IndexFunc(found.Facts, func(f store.Fact) bool { return f.ID == got.Best })
					if got.State != store.QuestionAnswered || got.Sure != 1 || got.Unsaid || got.Likely || i < 0 || !of.In(found.Facts[i]) || !slices.Contains(got.Answer, got.Best) {
						t.Errorf("%s, Right of %q: %+v with %+v", name, of.Words, got, found.Facts)
					} else if of.Words == paidBy.Words && (got.Best != 3 || found.Facts[i].Kind != "news" || !slices.Equal(found.Facts[i].Unnamed, paidBy.Unnamed) || !slices.Equal(found.Facts[i].Given, paidBy.Given)) {
						t.Errorf("%s: the new fact is %+v, want whom its page never names", name, found.Facts[i])
					}
				case grade == store.GradeWrong && answers:
					if got.State != store.QuestionOpen && len(got.Answer) == 0 || got.State != store.QuestionOpen && picked || got.Best != 0 || got.Likely || slices.Contains(got.Answer, 1) {
						t.Errorf("%s, Wrong of %q: %+v, want it an answer no more", name, of.Words, got)
					}
				case picked && grade != store.GradeLeft:
					if want := q.Sure + store.CloserBy*float64(grade); got.State != q.State || got.Best != q.Best || got.Sure != want {
						t.Errorf("%s, %d of %q: %+v, want it as sure as %v", name, grade, of.Words, got, want)
					}
				case !reflect.DeepEqual(found, was):
					t.Errorf("%s, %d of %q changed it to %+v", name, grade, of.Words, got)
				}
				answered(&found, got, nil)
				if !reflect.DeepEqual(found, was) {
					t.Errorf("%s, %d of %q taken back left %+v with %+v, want %+v", name, grade, of.Words, got, found.Facts, before)
				}
			}
		}
	}
}

// A question the user said is a bad one is asked no more, whatever they said of its
// answers, and taken back it stands as it did.
func TestABadQuestionIsSetAside(t *testing.T) {
	t.Parallel()
	for name, q := range map[string]store.Question{
		"answered": {State: store.QuestionAnswered, Answer: []int{1}, Best: 1, Sure: 0.6},
		"open":     {State: store.QuestionOpen},
	} {
		found, was := asked(q), asked(q)
		got := &found.Questions[0]
		answered(&found, got, map[string]int{"": store.GradeWrong, builtBy.ID(): store.GradeRight})
		if got.State != store.QuestionAside {
			t.Errorf("%s: it is %+v", name, got)
		}
		answered(&found, got, nil)
		if !reflect.DeepEqual(found, was) {
			t.Errorf("%s: taken back it is %+v", name, got)
		}
	}
}

// What research found for a question since the user said the app's answer is wrong is
// the app's answer now, and stays once they take that back.
func TestWhatResearchFoundSinceAPressStands(t *testing.T) {
	t.Parallel()
	found := asked(store.Question{State: store.QuestionAnswered, Answer: []int{1}, Best: 1, Sure: 0.6})
	q := &found.Questions[0]
	said := map[string]int{builtBy.ID(): store.GradeWrong}
	answered(&found, q, said)
	q.State, q.Answer, q.Best, q.Sure = store.QuestionAnswered, []int{2}, 2, 0.8
	answered(&found, q, said)
	if q.State != store.QuestionAnswered || q.Best != 2 {
		t.Errorf("with the first one wrong it is %+v, want what research found since", q)
	}
	answered(&found, q, nil)
	if q.State != store.QuestionAnswered || q.Best != 2 || q.Sure != 0.8 {
		t.Errorf("taken back it is %+v, want what research found since", q)
	}
}

// A run that began before a press brings the old answer back, and the press stands.
func TestAPressMadeWhileResearchRanStands(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("s"))
	id := "s"
	found := asked(store.Question{State: store.QuestionAnswered, Answer: []int{1}, Best: 1, Sure: 0.6})
	r.Said = func(about string) map[string]int {
		if about != store.AskedOf(id, found.Questions[0]) {
			return nil
		}
		return map[string]int{builtBy.ID(): store.GradeWrong}
	}
	if err := r.Researched(brief, id, found, false, nil); err != nil {
		t.Fatal(err)
	}
	now, err := r.Store.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	if q := now.Stories[0].Research.Questions[0]; q.State != store.QuestionOpen || q.Best != 0 {
		t.Errorf("the question is %+v, want the answer the user said is wrong gone", q)
	}
}

// Right on a storyline connects as Connect does and Wrong takes out as Take this
// story out does, on a brief that went out too, and each taken back leaves every
// day as it was. b was tied to c by hand, so Wrong of b and a takes a out.
func TestAStorylineGoesByConnectAndTakeOut(t *testing.T) {
	t.Parallel()
	for name, says := range map[string]struct {
		id, other string
		at, in    int
		says      store.Said
		want      string
	}{
		"right of two apart":        {"d", "a", 3, 0, store.SaidOne, "d c b [a] | [d] c b a"},
		"right of two one already":  {"b", "a", 1, 0, store.SaidOne, "c b [a] | [d]"},
		"wrong of two one":          {"c", "a", 2, 0, store.SaidApart, "[a] | [d]"},
		"wrong of two never one":    {"d", "a", 3, 0, store.SaidApart, "c b [a] | [d]"},
		"wrong of one tied by hand": {"b", "a", 1, 0, store.SaidApart, "[a] | [d]"},
	} {
		r, b := days(t, []string{"a"}, []string{"b from a"}, []string{"c"}, []string{"d"})
		must(t, r.Connect(b[2], "c", b[1], "b"))
		shown := func() string { return runShown(t, r, b[0], "a") + " | " + runShown(t, r, b[3], "d") }
		before := shown()
		if before != "c b [a] | [d]" {
			t.Fatal(before)
		}
		seq, err := r.SayGoesOn(b[says.at], says.id, b[says.in], says.other, says.says)
		must(t, err)
		if got := shown(); got != says.want {
			t.Errorf("%s: the days show %s, want %s", name, got, says.want)
		}
		must(t, r.TakeBack(b[says.at], seq))
		if got := shown(); got != before {
			t.Errorf("%s, taken back: the days show %s, want %s", name, got, before)
		}
		// Z on Today took it back already.
		must(t, r.TakeBack(b[says.at], seq))
	}
}

// Two said not to be one stay apart, though a story research finds later goes on
// from both.
func TestTwoSaidApartAreNotJoinedByAThird(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a"}, []string{"b"}, []string{"c"})
	seq, err := r.SayGoesOn(b[1], "b", b[0], "a", store.SaidApart)
	must(t, err)
	if seq == 0 {
		t.Error("two never one were not kept apart")
	}
	must(t, r.Store.UpdateBrief(b[2], func(b *store.Brief) error { b.Stories[0].Research = &store.Research{Runs: 1}; return nil }))
	must(t, r.GoesOn(b[2], "c", []store.Continued{{Story: "b"}, {Story: "a"}}, nil))
	if got := runShown(t, r, b[2], "c"); got != "[c] b" {
		t.Errorf("the third shows %s, want the first of the two alone", got)
	}
}
