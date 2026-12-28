package memory

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

var noon = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

// world is a store of briefs, one a day from noon on, with a language model that
// answers what says gives, and points that are close where two texts share
// words.
type world struct {
	*Grower
	t    *testing.T
	days int
	says func(stories.Ask) string
	mu   sync.Mutex
	asks []stories.Ask
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, says: func(a stories.Ask) string {
		if a.Name == names[Stranger] {
			return `{"is":1}`
		}
		return `{"is":"yes"}`
	}}
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return noon.Add(time.Duration(w.days) * 24 * time.Hour) })
	if err != nil {
		t.Fatal(err)
	}
	w.Grower = &Grower{Memory: &Memory{Store: st}, Embed: points, Model: func(_ context.Context, a stories.Ask) (string, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.asks = append(w.asks, a)
		if s := w.says(a); s != "" {
			return s, nil
		}
		return "", errors.New("the server is gone")
	}}
	return w
}

// points has a place for every word, so texts are as close as the words they
// share, leaving out what the embedding model is told before them.
func points(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		text = strings.TrimPrefix(strings.TrimPrefix(text, stories.SameEvent("")), stories.PagesThatAnswer(""))
		words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
		out[i] = make([]float32, 997)
		for _, w := range words {
			out[i][mixed(w)%997] += float32(1 / math.Sqrt(float64(len(words))))
		}
	}
	return out, nil
}

// day tells stories in a brief of the next day, each its ID and its headline,
// and what research asked of it, "?" before one the user asked in its note.
func (w *world) day(told ...[]string) string {
	w.t.Helper()
	at := noon.Add(time.Duration(w.days) * 24 * time.Hour)
	b, err := w.Memory.Store.NewBrief(at, at.Add(-24*time.Hour))
	if err != nil {
		w.t.Fatal(err)
	}
	w.days++
	if err := w.Memory.Store.UpdateBrief(b.ID, func(b *store.Brief) error {
		for _, s := range told {
			research := &store.Research{Questions: []store.Question{{ID: 1, Text: "What is actually new about this?"}}}
			for i, q := range s[2:] {
				text, yours := strings.CutPrefix(q, "?")
				of := store.Question{ID: i + 2, Text: text, Own: !yours, Note: yours}
				if yours {
					of.Words = text
				}
				research.Questions = append(research.Questions, of)
			}
			b.Stories = append(b.Stories, store.Story{ID: s[0], State: store.StateBrief, Research: research, Drafts: []store.Draft{{Headline: s[1], Blurb: "A blurb."}}})
			b.Order = append(b.Order, s[0])
		}
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
	return b.ID
}

func (w *world) grow() {
	w.t.Helper()
	if err := w.Grow(w.t.Context(), func() {}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) shows() Picture {
	w.t.Helper()
	p, err := w.Memory.Shows()
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *world) say(key string, said int) {
	w.t.Helper()
	if err := w.Memory.Say(key, said, func(c Case) error {
		if c.Task != Storyline {
			return nil
		}
		return w.today(c.Stories[0].Story, c.Stories[1].Story, map[int]store.Said{Yes: store.SaidOne, No: store.SaidApart}[said])
	}); err != nil {
		w.t.Fatal(err)
	}
}

// today is a press on Today that says something of two stories.
func (w *world) today(a, b string, said store.Said) error {
	return w.Memory.Store.Update(func(d *store.Data) error { d.Judge(a, b, said); return nil })
}

// asked is what the language model was asked of task since the last call.
func (w *world) asked(task Task) (users []string) {
	for _, a := range w.asks {
		if a.Name == names[task] {
			users = append(users, a.User)
		}
	}
	w.asks = nil
	return users
}

func keys(of []Asked) (out []string) {
	for _, a := range of {
		out = append(out, a.Key)
	}
	return out
}

// asking is the key of a question held against a story.
func asking(task Task, story, question string) string {
	return Case{Task: task, Stories: []Story{{Story: story}}, Question: question}.Key()
}

// week tells two running stories and four others, enough for a stranger.
func (w *world) week() {
	w.day([]string{"vote", "Lender votes on closing its bridge", "When does the bridge vote end?"}, []string{"fork", "Clients test the next fork"}, []string{"gas", "Validators signal for a higher gas limit"})
	w.day([]string{"end", "Lender closes its bridge after the vote", "Who pays for the bridge?"}, []string{"date", "Clients agree when the next fork comes", "?Which fork comes next?"}, []string{"fund", "A bank opens a money market fund"})
	w.day([]string{"back", "Lender pays back users of its bridge"}, []string{"limit", "Validators raise the gas limit"}, []string{"name", "A wallet has a new name"})
}

// Every task has cases ready, made of what the briefs told and research asked,
// and the page is told nothing of what the app said of them.
func TestEveryTaskHasItsCases(t *testing.T) {
	w := newWorld(t)
	w.week()
	w.grow()
	p := w.shows()
	for task, want := range map[Task]string{
		Storyline: "storyline/vote/end",
		Answer:    asking(Answer, "date", "Which fork comes next?"),
		Stranger:  "stranger/back",
	} {
		if got := keys(p.Ready[task]); len(got) == 0 || len(got) > ahead || !slices.Contains(got, want) {
			t.Errorf("%s has %q ready, want %q among up to %d", task, got, want, ahead)
		}
	}
	if got := keys(p.Ready[Answer]); len(got) != 3 || got[0] != asking(Answer, "date", "Which fork comes next?") {
		t.Errorf("asked of %q, want the question of the user's note first, the two research asked of its own, and none that every story is asked", got)
	}
	line := p.Ready[Storyline][slices.Index(keys(p.Ready[Storyline]), "storyline/vote/end")]
	if line.Stories[0].Headline != "Lender votes on closing its bridge" || line.Stories[1].Headline != "Lender closes its bridge after the vote" || line.Stories[1].Blurb != "A blurb." {
		t.Errorf("the page shows %+v, want the earlier story before the later one", line.Stories)
	}
	if four := p.Ready[Stranger][0]; len(four.Stories) != strangers {
		t.Errorf("a stranger is among %d headlines, want %d", len(four.Stories), strangers)
	}
	before := len(w.asks)
	w.grow()
	if len(w.asks) != before {
		t.Errorf("a growth with enough ready asked the model %d times", len(w.asks)-before)
	}
}

// What the user said goes with the next case, the closest first and each answer
// for itself, and the same case is asked without it too, in the same words.
func TestWhatTheUserSaidTeachesTheNextOne(t *testing.T) {
	w := newWorld(t)
	w.week()
	if err := w.today("vote", "end", store.SaidOne); err != nil {
		t.Fatal(err)
	}
	w.grow()
	if got := keys(w.shows().Ready[Storyline]); slices.Contains(got, "storyline/vote/end") {
		t.Errorf("two stories put together on Today are asked of again: %q", got)
	}
	users := w.asked(Storyline)
	if len(users) < 2 || len(users)%2 != 0 {
		t.Fatalf("asked %d times, want each case without what was said and with it", len(users))
	}
	for i := 0; i < len(users); i += 2 {
		if lesson, ok := strings.CutPrefix(users[i+1], users[i]); !ok || lesson != saidBefore+"- “Lender votes on closing its bridge”, then “Lender closes its bridge after the vote”: Yes" {
			t.Errorf("the second ask adds %q", lesson)
		}
	}
	first := w.shows().Ready[Stranger][0]
	w.say(first.Key, 2)
	w.asks = nil
	w.day([]string{"late", "Lender opens a new bridge"})
	w.grow()
	out := w.asked(Stranger)
	if len(out) != 2 || !strings.HasSuffix(out[1], "and “"+first.Stories[1].Headline+"” does not") || strings.Contains(out[0], "does not") {
		t.Errorf("after an answer the next headlines are asked of as %q", out)
	}
}

// Research's own questions come the shortest first, without the number it
// listed them under, and none that speaks of its facts by their numbers.
func TestOnlyQuestionsAPersonCanReadAreAsked(t *testing.T) {
	w := newWorld(t)
	w.day([]string{"vote", "Lender votes on closing its bridge", "R2. How long does the vote on the bridge of the lender still run?", "Who votes?", "Does fact 3 change the vote?"})
	p, err := w.pool(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for c := range p.answers {
		got = append(got, c.Question)
	}
	if want := []string{"Who votes?", "How long does the vote on the bridge of the lender still run?"}; !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
}

// An answer counts for its task, is taken back, and one that is none is
// refused.
func TestAnAnswerIsKeptAndTakenBack(t *testing.T) {
	w := newWorld(t)
	w.week()
	w.grow()
	for _, task := range Tasks() {
		ready := w.shows().Ready[task]
		key := ready[0].Key
		w.say(key, 2)
		p := w.shows()
		if slices.Contains(keys(p.Ready[task]), key) || p.Last[task] == nil || p.Last[task].Key != key || p.Last[task].You != 2 || p.Last[task].App != 1 || len(p.Last[task].Stories) == 0 {
			t.Errorf("%s answered: ready %q, last %+v", task, keys(p.Ready[task]), p.Last[task])
		}
		w.say(key, 0)
		if p := w.shows(); !slices.Contains(keys(p.Ready[task]), key) || p.Last[task] != nil {
			t.Errorf("%s taken back: ready %q, last %+v", task, keys(p.Ready[task]), p.Last[task])
		}
		none := func(Case) error { return nil }
		if w.Memory.Say(key, task.most()+1, none) == nil || w.Memory.Say("gone", 1, none) == nil {
			t.Errorf("%s took an answer that is none", task)
		}
	}
}

// Nothing is said of what the answers prove before enough of them, and then it
// goes by the ones only one of the two ways had right.
func TestWhatTheAnswersProve(t *testing.T) {
	t.Parallel()
	many := func(n, taught, alone int) (out []Case) {
		for range n {
			out = append(out, Case{Task: Answer, Taught: taught, Alone: alone, Said: Yes})
		}
		return out
	}
	for _, c := range []struct {
		won, lost int
		want      string
	}{{19, 0, ""}, {15, 5, Better}, {14, 6, Same}, {5, 15, Worse}, {30, 10, Better}} {
		s := score(slices.Concat(many(c.won, Yes, No), many(c.lost, No, Yes), many(9, Yes, Yes), many(9, No, No)))
		if s.Verdict != c.want || s.Won != c.won || s.Differ != c.won+c.lost {
			t.Errorf("%d won and %d lost: %+v, want %q", c.won, c.lost, s, c.want)
		}
	}
	// The first 20 and those after them never count one twice.
	for _, c := range []struct{ n, first, last int }{{7, 7, 0}, {20, 20, 0}, {27, 20, 7}, {60, 20, 20}} {
		d := score(many(c.n, Yes, No)).Tasks[1]
		if d.Said != c.n || d.First != (Tally{c.first, c.first}) || d.Last != (Tally{c.last, c.last}) || d.Alone != (Tally{0, c.last}) {
			t.Errorf("of %d: %+v", c.n, d)
		}
	}
}

// An answer that says nothing usable costs its case alone, a server that is
// gone ends the growth, and what was answered before stays.
func TestAGrowthThatGoesWrong(t *testing.T) {
	w := newWorld(t)
	w.week()
	fine := w.says
	w.says = func(a stories.Ask) string {
		if strings.Contains(a.User, "Who pays") {
			return "I would say yes"
		}
		return fine(a)
	}
	if err := w.Grow(t.Context(), func() {}); err != nil {
		t.Fatal(err)
	}
	if got := w.shows().Ready; len(got[Answer]) != 2 || len(got[Storyline]) == 0 {
		t.Errorf("one bad answer left %d questions and %d storylines, want 2 and some", len(got[Answer]), len(got[Storyline]))
	}
	w.day([]string{"late", "Lender opens a new bridge", "Why a new bridge?"})
	w.says = func(stories.Ask) string { return "" }
	if err := w.Grow(t.Context(), func() {}); err == nil {
		t.Error("a growth with no server ended well")
	}
	if got := len(w.shows().Ready[Answer]); got != 2 {
		t.Errorf("after it %d questions stand ready, want the two before", got)
	}
	if err := w.Memory.Store.KeepMemory([]byte(`{"looks":[{"new"`)); err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); len(p.Ready[Answer]) != 0 {
		t.Errorf("a damaged file shows %+v", p.Ready)
	}
}

// Answers given while the next cases are made lose none of either.
func TestAnswersWhileItGrows(t *testing.T) {
	w := newWorld(t)
	w.week()
	w.grow()
	ready := w.shows().Ready[Storyline]
	w.day([]string{"late", "Lender opens a new bridge", "Why a new bridge?"})
	var all sync.WaitGroup
	all.Go(func() { w.grow() })
	for _, a := range ready {
		all.Go(func() { w.say(a.Key, No) })
	}
	all.Wait()
	p := w.shows()
	if p.Score.Tasks[0].Said != len(ready) || !slices.Contains(keys(p.Ready[Answer]), asking(Answer, "late", "Why a new bridge?")) {
		t.Errorf("%d of %d answers kept, and ready are %q", p.Score.Tasks[0].Said, len(ready), keys(p.Ready[Answer]))
	}
}

func FuzzAnswer(f *testing.F) {
	for _, s := range []string{`{"is":"yes"}`, `{"is":3}`, `{"is":1.5}`, `{"is":null}`, `yes`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, answer string) {
		for _, task := range Tasks() {
			got, err := task.parse(answer)
			if (err == nil) != (got >= 1 && got <= task.most()) {
				t.Errorf("%s reads %q as %d, %v", task, answer, got, err)
			}
			if err != nil && !errors.Is(err, errNoAnswer) {
				t.Errorf("%s: %v is no errNoAnswer", task, err)
			}
		}
	})
}
