package memory

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Grower grows the memory.
type Grower struct {
	Store *store.Store
	Model stories.Model
	// Embed gives the points of texts.
	Embed stories.Embed
	// Turn waits for the turn of the next story and gives it back, so the
	// user's own research is held up by one at most. Nil never waits.
	Turn func(ctx context.Context) (func(), error)
}

const (
	// closest is how many of the earlier stories closest in meaning are read:
	// of 24 a reader would have connected and the app had not, 17 were among
	// the two closest. byLinks and byQuestions are how many more the links of
	// those and the open questions bring.
	closest, byLinks, byQuestions = 4, 2, 2
	// farthest is how close an earlier story has to be to be read at all, seen
	// from the middle of them all, which takes middle of them: that of a few is
	// about what those few are about.
	farthest, middle = 0.2, 16
	// back is how far the first growth goes back: a week of briefs, whose
	// stories find the older ones all the same.
	back = 7 * 24 * time.Hour

	// failsMost is how many stories gone wrong end a growth.
	failsMost = 3
)

// waiting is the stories the briefs tell that were never held against earlier
// ones, the oldest first, since a story is read with what was known on its day.
func waiting(h Held, t told, now time.Time) []store.Told {
	from := now.Add(-back).Format(time.DateOnly)
	var out []store.Told
	for _, s := range t.stories {
		if s.Brief >= from && !h.Read[s.Story] {
			out = append(out, s)
		}
	}
	return out
}

// Grow holds every story still waiting against earlier ones and keeps what
// came of each as it ends, so one stopped goes on from there. A story that
// goes wrong costs no other and waits for the next time, but failsMost of them
// end it, since then no other would do better. heard hears each.
func (g *Grower) Grow(ctx context.Context, heard func()) error {
	failed := map[string]bool{}
	var last error
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		h, err := Last(g.Store)
		if err != nil {
			return err
		}
		t, err := toldIn(g.Store)
		if err != nil {
			return err
		}
		left := slices.DeleteFunc(waiting(h, t, g.Store.Now()), func(s store.Told) bool { return failed[s.Story] })
		if len(left) == 0 {
			return last
		}
		if err := g.story(ctx, &h, t, left[0]); err != nil {
			if ctx.Err() != nil {
				continue
			}
			if failed[left[0].Story], last = true, err; len(failed) == failsMost {
				return last
			}
			continue
		}
		heard()
	}
}

func (g *Grower) story(ctx context.Context, h *Held, t told, s store.Told) (err error) {
	if g.Turn != nil {
		give, err := g.Turn(ctx)
		if err != nil {
			return err
		}
		defer give()
	}
	ctx, step := trace.Start(ctx, "remember a story", trace.Word("story", s.Story))
	defer step.EndWith(&err)
	facts := reader{store: g.Store, briefs: map[string]*store.Brief{}}
	newer, err := facts.of(s)
	if err != nil {
		return err
	}
	found, close, err := g.find(ctx, *h, t, s)
	if err != nil {
		return err
	}
	looks := make([]Look, 0, len(found))
	for _, f := range found {
		older, err := facts.of(f.story)
		if err != nil {
			return err
		}
		if len(newer.facts) == 0 || len(older.facts) == 0 {
			continue
		}
		if err := g.open(ctx, h, older); err != nil {
			return err
		}
		l := Look{New: Story{s.Brief, s.Story}, Old: Story{f.story.Brief, f.story.Story}, By: f.by, At: g.Store.Now()}
		l.Said = t.saidOf(l)
		if f.by == ByCloseness {
			if l.Alone, err = g.read(ctx, older, newer, known{}); err != nil {
				return err
			}
		}
		if k := h.known(t, l, close); !k.empty() {
			if l.Known, err = g.read(ctx, older, newer, k); err != nil {
				return err
			}
		}
		looks = append(looks, l)
	}
	if err := g.open(ctx, h, newer); err != nil {
		return err
	}
	h.Looks, h.Read[s.Story] = append(h.Looks, looks...), true
	return h.keep(g.Store)
}

type candidate struct {
	story store.Told
	by    string
}

// find gives the earlier stories s is held against, and how close any story is
// to it.
func (g *Grower) find(ctx context.Context, h Held, t told, s store.Told) ([]candidate, func(id string) float64, error) {
	texts, at := []string{textOf(s)}, map[string]int{}
	var earlier []store.Told
	for _, o := range t.stories {
		if o.Brief < s.Brief && o.Story != s.Story {
			at[o.Story] = len(texts)
			texts = append(texts, textOf(o))
			earlier = append(earlier, o)
		}
	}
	none := func(string) float64 { return 0 }
	if len(earlier) == 0 {
		return nil, none, nil
	}
	type asked struct {
		of int
		at int
	}
	var open []asked
	for i, o := range earlier {
		for _, q := range h.Open[o.Story] {
			open = append(open, asked{i, len(texts)})
			texts = append(texts, stories.SameEvent(q.Text))
		}
	}
	points, err := g.Embed(ctx, texts)
	if err != nil {
		return nil, none, err
	}
	if len(points) != len(texts) {
		return nil, none, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	lie := seen(points[:len(earlier)+1])
	close := func(id string) float64 {
		if i, ok := at[id]; ok {
			return lie(0, i)
		}
		return 0
	}
	var out []candidate
	has := func(id string) bool {
		return slices.ContainsFunc(out, func(c candidate) bool { return c.story.Story == id })
	}
	near := slices.Clone(earlier)
	slices.SortStableFunc(near, func(a, b store.Told) int { return cmp.Compare(close(b.Story), close(a.Story)) })
	for _, o := range near[:min(closest, len(near))] {
		if close(o.Story) >= farthest {
			out = append(out, candidate{o, ByCloseness})
		}
	}
	// What the links of those lead to, on either side.
	left := byLinks
	for _, c := range slices.Clone(out) {
		for _, l := range h.Looks {
			to := l.Old.Story
			if to == c.story.Story {
				to = l.New.Story
			} else if l.New.Story != c.story.Story {
				continue
			}
			if o, ok := t.of(to); ok && at[to] > 0 && left > 0 && !has(to) && t.stands(l) {
				out, left = append(out, candidate{o, ByLink}), left-1
			}
		}
	}
	// And whose open question lies closest to the story, seen from the middle
	// of the questions, since a question is written unlike a story.
	if len(open) > 0 {
		asks := [][]float32{points[0]}
		for _, q := range open {
			asks = append(asks, points[q.at])
		}
		lie, order := seen(asks), make([]int, len(open))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(lie(0, b+1), lie(0, a+1)) })
		left := byQuestions
		for _, i := range order {
			if o := earlier[open[i].of]; left > 0 && !has(o.Story) {
				out, left = append(out, candidate{o, ByQuestion}), left-1
			}
		}
	}
	return out, close, nil
}

// seen is how close two of points lie, from the middle of them where they are
// enough for one.
func seen(points [][]float32) func(i, j int) float64 {
	if len(points) > middle {
		return stories.FromTheMiddle(points)
	}
	return func(i, j int) float64 {
		sum := 0.0
		for k := range points[i] {
			sum += float64(points[i][k]) * float64(points[j][k])
		}
		return sum
	}
}

func textOf(s store.Told) string { return stories.SameEvent(s.Headline + "\n" + s.Blurb) }

// sourced is a story with what the sources say of it, sentence by sentence.
type sourced struct {
	store.Told
	facts []Fact
	// asked is what the user's note asks and no page answered.
	asked []string
}

// reader reads the facts of stories from their briefs, each read once.
type reader struct {
	store  *store.Store
	briefs map[string]*store.Brief
}

const (
	// factsMost is how many sentences of a story are read, factRunes how much
	// of each, and factLeast what is too short to say anything.
	factsMost, factRunes, factLeast = 8, 300, 25
)

// of gives the sentences of the story t: those of its first items, then those
// research kept of its own news. The story's drafts are not among them, since
// nobody but the app wrote those.
func (r reader) of(t store.Told) (sourced, error) {
	b := r.briefs[t.Brief]
	if b == nil {
		read, err := r.store.Brief(t.Brief)
		if err != nil {
			return sourced{}, err
		}
		b = &read
		r.briefs[t.Brief] = b
	}
	out := sourced{Told: t}
	i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == t.Story })
	if i < 0 {
		return out, nil
	}
	s, had := &b.Stories[i], map[string]bool{}
	add := func(words, page string, room int) {
		words = oneLine(words, factRunes)
		if len(words) >= factLeast && !had[words] && len(out.facts) < room {
			had[words] = true
			out.facts = append(out.facts, Fact{Words: words, Page: page})
		}
	}
	items := stories.Items(b)
	found := s.Found()
	// The posts leave room for what research found where there is any.
	room := factsMost
	if found != nil && len(found.Facts) > 0 {
		room = factsMost / 2
	}
	for _, id := range s.Items {
		it := items[id]
		add(it.Title, it.URL, room)
		for _, words := range stories.Sentences(it.Text) {
			add(words, it.URL, room)
		}
	}
	if found == nil {
		return out, nil
	}
	for _, words := range stories.Sentences(found.Who) {
		add(words, "", factsMost)
	}
	own := found.OwnNews()
	for _, f := range own.Facts {
		add(f.Quote, f.Page, factsMost)
	}
	for _, q := range found.Questions {
		if q.Asked() && q.State != store.QuestionAnswered {
			out.asked = append(out.asked, oneLine(q.Text, questionRunes))
		}
	}
	return out, nil
}
