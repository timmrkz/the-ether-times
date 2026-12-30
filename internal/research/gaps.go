package research

import (
	"cmp"
	"context"
	"math"
	"regexp"
	"slices"
	"strings"

	"ethertimes/internal/grammar"
	"ethertimes/internal/graph"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A story raises questions from the gaps in what it tells, with no language model: a
// fact has places, who did it, which one of several, how many, and where one says nothing
// the question that asks for just that is made of the fact's own words, see graph.Gaps. "How can a question be odd or broad that way if the
// question is designed to just point at the gap itself?", the user, on 30 December 2026.
// They stand beside the plan's in one choice, see Run.ask and Run.raise. See
// docs/decisions/2026-12-30-a-question-is-made-of-a-gap.md.

const (
	// gapNear is how close in meaning a gap has to lie to the news to be asked, and
	// gapsAlike from where two ask nearly the same. Chosen on stories of December 2026.
	gapNear, gapsAlike = 0.5, 0.85
	// newsLines is how many sentences of the story's own items are looked at.
	newsLines = 12
	// gapsKept is how many gaps are put in order for each there is room for.
	gapsKept = raisedFor
	// oneIn is in one of how many texts of the archive a name stands with a capital from
	// where a reader is taken to know it, and knownTexts how many texts it takes to say so
	// at all. A name of plain words, World Chain, is known from knownFacts facts on.
	oneIn, knownTexts, knownFacts = 250, 1000, 4
	// personLeast is how much nearer a name lies to names of people than to those of
	// companies and apps to be asked for with "who". Of 20 names tried it had 19 right.
	personLeast = 0.06
)

// people and makers are what a name is held against to tell a person from a company, an
// app, a token or a law.
var (
	people = []string{"the name of a person", "a man", "a woman", "John Smith", "Maria Garcia", "David Chen"}
	makers = []string{"the name of a company", "a crypto protocol", "a token", "a law", "Acme Labs", "a software project"}
)

// gaps is the questions made of what the story leaves open, the closest to its news
// first, as many as gapsKept has them. Without the embedding model, which says how close,
// there are none, and the plan's questions stand alone, see state.gapsFailed.
func (r Run) gaps(ctx context.Context, st *state) []raisedOne {
	if r.Embed == nil {
		return nil
	}
	made, err := r.gapsOf(ctx, st, gapsKept*(ownOpen-st.ownOpen()))
	if err != nil {
		st.gapsFailed++
	}
	return made
}

func (r Run) gapsOf(ctx context.Context, st *state, room int) ([]raisedOne, error) {
	if room <= 0 {
		return nil, nil
	}
	var facts []graph.Fact
	var told []store.Fact // whose words they are, with no ID for the story's own
	add := func(f store.Fact) {
		if words := f.Words(); words != "" && !slices.ContainsFunc(facts, func(o graph.Fact) bool { return o.Words == words }) {
			facts, told = append(facts, graph.Fact{Words: words, Given: f.Given}), append(told, f)
		}
	}
	for _, line := range firstOf(stories.Sentences(st.said), newsLines) {
		add(store.Fact{Quote: line})
	}
	for _, f := range st.res.Facts {
		if !f.Apart {
			add(f)
		}
	}
	open := graph.Gaps(graph.TakeAll(facts), r.now(), func(name string) bool { return r.Archive.knowsName(name) })
	if len(open) == 0 {
		return nil, nil
	}
	var names []string
	for _, g := range open {
		if g.Name != "" {
			names = append(names, g.Name)
		}
	}
	news := st.news()
	if err := st.point(ctx, r.Embed, slices.Concat([]string{news}, names, people, makers)); err != nil {
		return nil, err
	}
	for i, g := range open {
		if g.Name != "" && st.amid(g.Name, people)-st.amid(g.Name, makers) > personLeast {
			open[i].Asks = "Who is " + g.Name + "?"
		}
	}
	asks := make([]string, len(open))
	for i, g := range open {
		asks[i] = g.Asks
	}
	if err := st.point(ctx, r.Embed, asks); err != nil {
		return nil, err
	}
	near := func(g graph.Gap) float64 { return float64(stories.Dot(st.points[g.Asks], st.points[news])) }
	slices.SortStableFunc(open, func(a, b graph.Gap) int { return cmp.Compare(near(b), near(a)) })
	var out []raisedOne
	for _, g := range open {
		if len(out) == room || near(g) < gapNear {
			break
		}
		if st.asked(g.Asks) || slices.ContainsFunc(out, func(o raisedOne) bool {
			return float64(stories.Dot(st.points[o.Text], st.points[g.Asks])) >= gapsAlike
		}) {
			continue
		}
		from, kind := told[g.From], store.GapPlace
		if g.Name != "" {
			kind = store.GapName
		}
		out = append(out, raisedOne{Question: store.Question{
			Text: g.Asks, Serves: 1, Own: true, Gap: kind, From: from.ID, Grew: from.Sentence(), State: store.QuestionOpen,
		}, place: len(out)})
	}
	return out, nil
}

// amid is how close text lies to others, all of them placed, on average.
func (st *state) amid(text string, others []string) float64 {
	sum := 0.0
	for _, o := range others {
		sum += float64(stories.Dot(st.points[text], st.points[o]))
	}
	return sum / math.Max(1, float64(len(others)))
}

func firstOf(lines []string, most int) []string {
	out := make([]string, 0, most)
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" && len(out) < most {
			out = append(out, l)
		}
	}
	return out
}

// knowsName says that the news of other days names name so often that a reader knows it, and
// so of every name while the app holds too little to tell.
func (a *Archive) knowsName(name string) bool {
	if a.Len() < knownTexts {
		return true
	}
	plain := true
	for word := range strings.FieldsSeq(name) {
		w := a.usage(strings.ToLower(word))
		if usage(a.usage).everyday(strings.ToLower(word)) {
			continue
		}
		plain = false
		if int(w.capital) > a.Len()/oneIn {
			return true
		}
	}
	return plain && a.Knows().Told(name) >= knownFacts
}

// whyNear is how many words of the news a sentence of its posts has to share for its fact
// to be taken for the news.
const whyNear = 2

// newsWhy asks why the news happened, in the words of its own fact, whose empty place is
// the cause: "Why did Metis retire its sequencer?" The headline says it first, else the
// first sentence of the story's posts that tells the same. Empty where none can be asked
// about cleanly. A fact the parser is in doubt of is asked about only where no other gives a
// question: it is right more often than not, and a question in the news' own words finds
// pages where "Why did this happen?" shares none with any.
func (st *state) newsWhy() string {
	news := stories.Terms(st.news())
	doubted := ""
	for i, line := range slices.Concat([]string{st.news(), st.headline}, firstOf(stories.Sentences(st.said), newsLines)) {
		facts := grammar.Facts(line)
		over := map[string]bool{}
		for _, f := range facts {
			over[f.Act.Under] = true
		}
		for _, f := range facts {
			gap, open := f.Why()
			// Of "the agency said that it moved" the news is what moved.
			if !open || over[f.Act.Word] {
				continue
			}
			asks := grammar.Pose(line, f, gap)
			if asks == "" || i > 1 && len(slices.DeleteFunc(stories.Terms(asks), func(w string) bool { return !slices.Contains(news, w) })) < whyNear {
				continue
			}
			if !f.Unsure() {
				return asks
			}
			doubted = cmp.Or(doubted, asks)
		}
	}
	return doubted
}

// ownNumber is how the app itself begins the text of a finding: "Value secured by Unichain
// was $122 million", "bopAMM: $6.57 million in the last 30 days".
var ownNumber = regexp.MustCompile(`(?m)^(.{3,90}?)(?: was |: )\$?\d`)

// numberMoved is whose number a data story tells, in the app's own words for it.
func (st *state) numberMoved() string {
	if m := ownNumber.FindStringSubmatch(st.said); m != nil {
		return m[1]
	}
	return "the number"
}
