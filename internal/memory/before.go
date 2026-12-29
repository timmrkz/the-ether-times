package memory

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// What came before a story is looked for once its research ended and before it is
// written, on every story one way. The model says which of the six closest
// earlier stories it goes on from, or none, and that is a link. So nobody has to
// press anything, and each story told makes the next one easier to place. Then,
// out of all that was found for its storyline, the sentence its reader needs is
// picked, see stories.NeededOf.

// Before is what came before a story: From, the earlier ones it is linked to, the
// newest first, Line, all of its storyline, and Known, what of theirs its reader
// needs, nil for nothing.
type Before struct {
	From, Line []store.Told
	Known      *store.Known
	// Asked says the model was asked what it goes on from, and Of how many facts
	// Known was picked.
	Asked bool
	Of    int
}

// goesOnWay counts the ways the hints of a store.ChoiceGoesOn were worked out: how
// close the two lie, whether Today's rule ties them, and whether research read a
// page of the one for the other. knownWay is that of a store.ChoiceKnown, how
// close the sentence lies to the story.
const goesOnWay, knownWay = 1, 1

const (
	// lineRead is how many earlier stories of a storyline are read for what was
	// known, the newest, and knownWords how many words a sentence needs.
	lineRead, knownWords = 5, 6
)

// Before is what came before now, a story its brief has not told yet, in the
// words it has. embed gives the points and model the answers. A story is asked of
// once, and what it was linked to stays.
func (m *Memory) Before(ctx context.Context, embed stories.Embed, model stories.Model, now store.Told, at func() time.Time) (Before, error) {
	var out Before
	sp, read, err := m.around(ctx, embed, now)
	if err != nil || sp == nil || model == nil {
		return out, err
	}
	if beside := sp.beside(0); len(beside) > 0 && !slices.ContainsFunc(read, func(r Reading) bool { return r.Story == now.Story }) {
		r, err := m.link(ctx, model, sp, beside, now, at)
		if err != nil {
			return out, err
		}
		if r.Story != "" {
			out.Asked = true
			sp.take(append(read, r))
		}
	}
	out.From, out.Line = m.line(sp)
	out.Known, out.Of, err = m.known(ctx, embed, model, now, out.Line, at)
	return out, err
}

// From is the earlier stories now goes on from, the newest first, by the links
// there are and the words it is told in, with nobody asked.
func (m *Memory) From(ctx context.Context, embed stories.Embed, now store.Told) ([]store.Told, error) {
	sp, _, err := m.around(ctx, embed, now)
	if err != nil || sp == nil {
		return nil, err
	}
	from, _ := m.line(sp)
	return from, nil
}

// around is now, at 0, among the stories told before it, with every link the model
// made, nil where there is nothing to place or too few to say.
func (m *Memory) around(ctx context.Context, embed stories.Embed, now store.Told) (*space, []Reading, error) {
	if embed == nil || strings.TrimSpace(now.Headline+now.Blurb) == "" {
		return nil, nil, nil
	}
	told, err := m.told()
	if err != nil {
		return nil, nil, err
	}
	told = slices.DeleteFunc(told, func(t store.Told) bool {
		return t.Brief >= now.Brief || t.Story == now.Story || slices.Contains(now.Merged, t.Story)
	})
	sp, err := m.placed(ctx, embed, append([]store.Told{now}, told[:min(newest, len(told))]...))
	if err != nil || sp.close == nil {
		return nil, nil, err
	}
	read, err := m.readings()
	if err != nil {
		return nil, nil, err
	}
	sp.take(read)
	return sp, read, nil
}

// line is the storyline of the first story of sp, and from the ones it is linked
// to itself, the newest first.
func (m *Memory) line(sp *space) (from, line []store.Told) {
	l := sp.linked(m.judged()).goOn()
	of := slices.Clone(l.of[l.in[0]])
	slices.Sort(of)
	for _, i := range of {
		if i == 0 {
			continue
		}
		line = append(line, sp.told[i])
		pair := [2]int{0, i}
		if slices.Contains(sp.ties, pair) || slices.Contains(sp.read, pair) || slices.Contains(sp.took, pair) {
			from = append(from, sp.told[i])
		}
	}
	return from, line
}

// link has the model say which of beside now goes on from, and keeps it. An
// answer that does not fit links nothing, and the story is asked of again.
func (m *Memory) link(ctx context.Context, model stories.Model, sp *space, beside []int, now store.Told, at func() time.Time) (Reading, error) {
	r := Reading{Story: now.Story}
	c := store.Choice{Kind: store.ChoiceGoesOn, About: now.Story, Way: goesOnWay, By: store.ChosenByModel}
	var earlier []stories.Chapter
	for _, j := range beside {
		pair := [2]int{0, j}
		r.Of, earlier = append(r.Of, sp.told[j].Story), append(earlier, chapterOf(sp.told[j]))
		c.Hints = append(c.Hints, []float64{sp.close[0][j], one(slices.Contains(sp.ties, pair)), one(slices.Contains(sp.read, pair))})
	}
	pick, sure, err := stories.GoesOnFrom(ctx, model, chapterOf(now), earlier)
	if errors.Is(err, stories.ErrNoFit) {
		return Reading{}, nil
	}
	if err != nil {
		return Reading{}, err
	}
	if pick >= 0 {
		r.On = r.Of[pick]
	}
	c.Of, c.Best, c.Sure, c.At = r.Of, pick+1, sure, at()
	return r, m.Store.AddChoices(now.Brief, []store.Choice{c})
}

func one(is bool) float64 {
	if is {
		return 1
	}
	return 0
}

// readings is every link the model made, each a choice of the brief it was made
// for, and those the Laboratory made on 29 December 2026, before links were
// choices, which its file still has.
func (m *Memory) readings() ([]Reading, error) {
	out, err := m.laboratory()
	if err != nil {
		return nil, err
	}
	ids, err := m.Store.Briefs()
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		chosen, err := m.Store.Choices(id)
		if err != nil {
			return nil, err
		}
		for _, c := range chosen {
			if c.Kind != store.ChoiceGoesOn {
				continue
			}
			r := Reading{Story: c.About, Of: c.Of}
			if c.Best > 0 && c.Best <= len(c.Of) {
				r.On = c.Of[c.Best-1]
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// laboratory is the links its file still has.
func (m *Memory) laboratory() ([]Reading, error) {
	body, err := m.Store.Memory()
	if err != nil {
		return nil, fmt.Errorf("what the app linked cannot be read: %w", err)
	}
	var held struct {
		Read []Reading `json:"read"`
	}
	if len(body) > 0 && json.Unmarshal(body, &held) != nil {
		return nil, nil //nolint:nilerr // Damaged, and never written again.
	}
	return held.Read, nil
}

// known is what the reader of now needs of what research found for the stories of
// line, and out of how many facts it was picked. Only a fact of its own story, on
// a page that names whom it is about, stands alone.
func (m *Memory) known(ctx context.Context, embed stories.Embed, model stories.Model, now store.Told, line []store.Told, at func() time.Time) (*store.Known, int, error) {
	var facts []store.Known
	texts := []string{research.Compared(now.Headline, now.Blurb)}
	// What the drafts get anyway. What research read of an earlier brief is none of
	// that, see stories.Nearest.
	pages := slices.DeleteFunc(m.Store.PagesOf(now.Story), func(p store.ResearchPage) bool { return !strings.HasPrefix(p.Link, "https://") })
	for _, t := range line[:min(lineRead, len(line))] {
		b, err := m.Store.Brief(t.Brief)
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		at := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == t.Story })
		if at < 0 || b.Stories[at].Found() == nil {
			continue
		}
		found := b.Stories[at].Found()
		for _, f := range found.Facts {
			if found.LeftOut(f) || len(f.Unnamed) > 0 || f.Beside != "" || !strings.HasPrefix(f.Page, "https://") || len(strings.Fields(f.Quote)) < knownWords ||
				slices.ContainsFunc(pages, func(p store.ResearchPage) bool { return strings.Contains(p.Text, f.Quote) }) ||
				slices.ContainsFunc(facts, func(k store.Known) bool { return k.Quote == f.Quote }) {
				continue
			}
			facts = append(facts, store.Known{Brief: t.Brief, Story: t.Story, Fact: f.ID, Quote: f.Quote, Page: f.Page})
			texts = append(texts, stories.SameEvent(f.Quote))
		}
	}
	if len(facts) == 0 {
		return nil, 0, nil
	}
	points, err := embed(ctx, texts)
	if err != nil {
		return nil, 0, err
	}
	if len(points) != len(texts) {
		return nil, 0, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	closest := make([]int, len(facts))
	near := make([]float64, len(facts))
	for i := range facts {
		closest[i], near[i] = i, float64(stories.Dot(points[0], points[i+1]))
	}
	slices.SortStableFunc(closest, func(a, b int) int { return cmp.Compare(near[b], near[a]) })
	closest = closest[:min(stories.KnownMost, len(closest))]
	c := store.Choice{Kind: store.ChoiceKnown, About: now.Story, Way: knownWay, By: store.ChosenByModel}
	var said []string
	for _, i := range closest {
		c.Of, c.Hints, said = append(c.Of, facts[i].ID()), append(c.Hints, []float64{near[i]}), append(said, facts[i].Quote)
	}
	pick, sure, err := stories.NeededOf(ctx, model, now.Headline+". "+now.Blurb, said)
	if errors.Is(err, stories.ErrNoFit) {
		return nil, len(facts), nil
	}
	if err != nil {
		return nil, len(facts), err
	}
	c.Best, c.Sure, c.At = pick+1, sure, at()
	if err := m.Store.AddChoices(now.Brief, []store.Choice{c}); err != nil || pick < 0 {
		return nil, len(facts), err
	}
	k := facts[closest[pick]]
	k.Day = m.dayOf(k)
	return &k, len(facts), nil
}

// dayOf is when the page of k was published, or else the day of its brief.
func (m *Memory) dayOf(k store.Known) time.Time {
	for _, p := range m.Store.Pages(k.Brief, k.Story) {
		if p.Link == k.Page && !p.Day.IsZero() {
			return p.Day
		}
	}
	return chapterOf(store.Told{Brief: k.Brief}).Day
}
