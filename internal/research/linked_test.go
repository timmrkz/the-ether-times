package research

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

const (
	knownAsk   = "Who runs Ink?"
	knownPage  = "https://kraken.example"
	knownWords = "Kraken operates it."
	unnamedAsk = "Who runs the rollup?"
	laterAsk   = "Which firm is behind Ink's rollup?"
)

// briefWithAnswer is a brief with one story that had knownAsk answered by knownWords,
// which share no word with laterAsk.
func briefWithAnswer(change func(*store.Question)) store.Brief {
	q := store.Question{ID: 1, Text: knownAsk, Own: true, State: store.QuestionAnswered, Best: 2, Answer: []int{1, 2}}
	if change != nil {
		change(&q)
	}
	return store.Brief{ID: "2026-12-01", Stories: []store.Story{{ID: "before", Research: &store.Research{
		Questions: []store.Question{q},
		Trail:     []store.Read{{Link: knownPage, Title: "Kraken in 2026", Day: day}},
		Facts: []store.Fact{
			{ID: 1, Page: "https://ink.example", Quote: "Ink went live in December."},
			{ID: 2, Page: knownPage, Quote: knownWords},
		},
	}}}}
}

// placedAt is an embedding model that has each question so far from laterAsk as lies
// says, in degrees, by what it is about and by what it asks for alike, and every
// other text at one place of its own.
func placedAt(lies map[string]float64) stories.Embed {
	return func(_ context.Context, texts []string) ([][]float32, error) {
		out := make([][]float32, len(texts))
		for i, t := range texts {
			out[i] = []float32{0, 0, 1}
			t = strings.TrimPrefix(t, sameAsk)
			if far, is := lies[t]; is || t == laterAsk {
				out[i] = []float32{float32(math.Cos(far * math.Pi / 180)), float32(math.Sin(far * math.Pi / 180)), 0}
			}
		}
		return out, nil
	}
}

// remembers is what memory says to asked, a question of a later story, and how often
// the language model was asked.
func remembers(t *testing.T, r Run, st *state, asked string) (remembering, int) {
	t.Helper()
	calls := 0
	r.Model = func(_ context.Context, a stories.Ask) (string, error) {
		calls++
		return picked(a.User, ""), nil
	}
	known, stop := r.placeKnown(t.Context(), st.id)
	defer stop()
	st.answered = known
	all := r.toRemember(t.Context(), st, []store.Question{{ID: 9, Text: asked, Own: true, State: store.QuestionOpen}}, 1)
	if len(all) == 0 {
		return remembering{}, 0
	}
	return r.recalling(t.Context(), all[0]), calls
}

// A question asked before gives the answer it had, and nobody searches or asks the
// language model again. That needs an answer somebody picked and nobody called wrong.
func TestAKnownQuestionGivesItsAnswerWithNoModelAsked(t *testing.T) {
	t.Parallel()
	about := store.AskedOf("before", store.Question{ID: 1, Text: knownAsk})
	sentence := store.Sentence{Page: knownPage, Words: knownWords}.ID()
	fact := func(words string, at time.Time) store.Brief {
		return store.Brief{ID: "2026-12-02", Stories: []store.Story{{ID: "later", Research: &store.Research{
			Trail: []store.Read{{Link: "https://news.example/ink", Day: at}}, Facts: []store.Fact{{ID: 1, Page: "https://news.example/ink", Quote: words}}}}}}
	}
	for name, c := range map[string]struct {
		change func(*store.Question)
		words  string
		asked  string
		far    float64
		story  string
		graded map[string]map[string]int
		other  *store.Brief
		want   bool
	}{
		"in other words":                {want: true},
		"in the same words":             {asked: knownAsk, want: true},
		"one of the user's note":        {change: func(q *store.Question) { q.Own, q.Note = false, true }, want: true},
		"not one that lies far":         {far: 40},
		"not of another number":         {asked: "Which firm is behind Ink's rollup since 2024?"},
		"not where none was picked":     {change: func(q *store.Question) { q.Best = 0 }},
		"not where it stayed open":      {change: func(q *store.Question) { q.State = store.QuestionOpen }},
		"not where nobody knew":         {change: func(q *store.Question) { q.Unsaid = true }},
		"not why a story happened":      {change: func(q *store.Question) { q.Reason = true }},
		"not one of Settings":           {change: func(q *store.Question) { q.Own = false }},
		"not when it happened":          {change: func(q *store.Question) { q.Text = stories.WhenQuestion }, asked: stories.WhenQuestion},
		"not where the two name nobody": {change: func(q *store.Question) { q.Text = unnamedAsk }, asked: unnamedAsk},
		"not where only one names whom": {change: func(q *store.Question) { q.Text = unnamedAsk }},
		"not an amount as it is now":    {change: func(q *store.Question) { q.Text = "What is Ink's TVL?" }, asked: "What is Ink's TVL?", words: "Ink holds $40 million."},
		"but an amount that was taken":  {change: func(q *store.Question) { q.Text = "How much was stolen from Ink?" }, asked: "How much was stolen from Ink?", words: "Thieves took $40 million from Ink.", want: true},
		"not whether something is so":   {change: func(q *store.Question) { q.Text = "Is Ink live?" }, asked: "Is Ink live?"},
		"not of the story itself":       {story: "before"},
		"not one said wrong then":       {graded: map[string]map[string]int{about: {sentence: store.GradeWrong}}},
		"not of a bad question":         {graded: map[string]map[string]int{about: {"": store.GradeWrong}}},
		"not one said wrong for this":   {graded: map[string]map[string]int{store.AskedOf("s", store.Question{ID: 9, Text: laterAsk}): {sentence: store.GradeWrong}}},
		"not once a later fact differs": {asked: knownAsk, other: new(fact("Coinbase runs Ink.", day.AddDate(0, 0, 3)))},
		"but an earlier one may differ": {asked: knownAsk, other: new(fact("Coinbase runs Ink.", day.AddDate(0, 0, -3))), want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			asked := c.asked
			if asked == "" {
				asked = laterAsk
			}
			s, items := story()
			if c.story != "" {
				s.ID = c.story
			}
			embed := placedAt(map[string]float64{knownAsk: c.far, unnamedAsk: 0, asked: 0})
			kept := &shelfBriefs{briefs: map[string]store.Brief{}, writes: map[string]uint64{}, read: map[string]int{}}
			before, words := briefWithAnswer(c.change), knownWords
			if c.words != "" {
				words = c.words
				before.Stories[0].Research.Facts[1].Quote = words
			}
			kept.write(before)
			if c.other != nil {
				kept.write(*c.other)
			}
			_, archive, _, err := new(Shelf).For(kept, "2026-12-09", day)
			if err != nil {
				t.Fatal(err)
			}
			run := Run{Embed: embed, Known: embed, Archive: archive, Graded: func(about string) map[string]int { return c.graded[about] }}
			got, calls := remembers(t, run, newState(&store.Research{}, s, items, nil, nil), asked)
			if (got.same != "") != c.want {
				t.Fatalf("it was asked before: %q, want %v, %+v", got.same, c.want, got.of)
			}
			if c.want && (calls != 0 || len(got.of) != 1 || got.pick != 0 || got.of[0].words != words || got.sure < sameSure || !got.of[0].day.Equal(day)) {
				t.Errorf("after %d asks of the model it is %+v", calls, got)
			}
		})
	}
}

// The answers of the known questions that are only like it stand beside the four of the
// search of all the app kept, the likest first, and take no place of theirs.
func TestAnswersOfQuestionsLikeItStandBesideTheSearch(t *testing.T) {
	t.Parallel()
	found := store.Brief{Items: []store.Item{
		{URL: "https://a.example", Text: "The firm Offchain Labs is behind the rollup Arbitrum."},
		{URL: "https://b.example", Text: "A firm said it is behind the rollup named Base."},
		{URL: "https://c.example", Text: "Matter Labs is the firm behind another rollup."},
		{URL: "https://e.example", Text: "Behind the rollup Linea is the firm Consensys."},
		{URL: "https://f.example", Text: "The firm Sony is behind the rollup Soneium."},
	}}
	before := store.Brief{Stories: []store.Story{{ID: "before", Research: &store.Research{}}}}
	lies := map[string]float64{}
	for i, name := range []string{"Farthest", "Nearest", "Second", "Third", "Fourth", "Fifth"} {
		far, ask := []float64{80, 40, 45, 50, 55, 60}[i], "Who built "+name+"?"
		lies[ask] = far
		r := before.Stories[0].Research
		r.Questions = append(r.Questions, store.Question{ID: i + 1, Text: ask, Own: true, State: store.QuestionAnswered, Best: i + 1})
		r.Facts = append(r.Facts, store.Fact{ID: i + 1, Page: "https://" + strings.ToLower(name) + ".example", Quote: name + " Labs made it."})
	}
	for name, c := range map[string]struct {
		known func(context.Context, []string) ([][]float32, error)
		read  string
		want  []string
	}{
		"the two likest":             {known: placedAt(lies), want: []string{"Nearest Labs made it.", "Second Labs made it."}},
		"not of a page it read":      {known: placedAt(lies), read: "https://nearest.example", want: []string{"Second Labs made it.", "Third Labs made it."}},
		"none without the model":     {},
		"none where the model fails": {known: func(context.Context, []string) ([][]float32, error) { return nil, errors.New("gone") }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			st := newState(&store.Research{Trail: []store.Read{{Link: c.read}}}, s, items, nil, nil)
			run := Run{Embed: placedAt(lies), Known: c.known, Archive: ArchiveFrom(slices.Values([]store.Brief{found, before}), nil)}
			got, calls := remembers(t, run, st, laterAsk)
			var known, other []string
			for _, f := range got.of {
				if f.linked {
					known = append(known, f.words)
				} else {
					other = append(other, f.words)
				}
			}
			if (got.same != "") || calls == 0 || !slices.Equal(known, c.want) || len(other) != stories.AnswerMost {
				t.Errorf("after %d asks of the model the known are %q, want %q, beside %q", calls, known, c.want, other)
			}
		})
	}
}

// A sentence both the search and a known question lead to stands there once, as the
// search has it: its page read whole says that it is about the story.
func TestWhatBothFindIsTheSearchs(t *testing.T) {
	t.Parallel()
	sought := found{again: again{page: "p", words: "w", title: "The page", story: true}, hints: make([]float64, answerHints)}
	linked := found{again: again{page: "p", words: "w"}, hints: make([]float64, answerHints), linked: true}
	linked.hints[hintLinked] = 0.6
	got := withLinked([]led{{found: linked}}, []found{sought})
	if len(got) != 1 || !got[0].story || got[0].title != "The page" || got[0].beside || got[0].hints[hintLinked] != 0.6 {
		t.Errorf("it is %+v", got)
	}
}

// The story gets the answer a known question had, Write is handed it, and what was
// chosen is kept as the app's own pick, for the user to say it is wrong.
func TestTheKnownAnswerReachesWrite(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: laterAsk, Own: true, State: store.QuestionOpen}}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` }}
	embed := placedAt(map[string]float64{knownAsk: 0})
	run := Run{Model: m.ask, Read: pages{}.read, Embed: embed, Known: embed, Archive: ArchiveFrom(slices.Values([]store.Brief{briefWithAnswer(nil)}), nil)}
	var chose []store.Choice
	run.Chose = func(c []store.Choice) { chose = append(chose, c...) }
	res, c, err := run.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	q := res.Questions[0]
	if q.State != store.QuestionAnswered || c.Before != 1 || c.Offered != 0 || c.Doubted != 0 {
		t.Fatalf("after %+v the question is %+v", c, q)
	}
	if len(chose) != 1 || chose[0].By != store.ChosenByWeights || chose[0].Doubted || chose[0].Best != 1 {
		t.Errorf("what was chosen is %+v", chose)
	}
	s.Research = &res
	if given := stories.DraftAsk(s, "", "", "", stories.Angles[:1], 60, day, map[string]store.Item{items[0].ID: items[0]}, nil, "", nil); !strings.Contains(given.User, knownWords) {
		t.Errorf("Write was not given it:\n%s", given.User)
	}
}
