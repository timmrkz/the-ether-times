package research

import (
	"cmp"
	"context"
	"iter"
	"math"
	"slices"
	"strings"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Earlier is a story an earlier brief ran on its day: what its readers
// were told, the draft it ran in and, when it was researched,
// its research file. The briefs are the record of what was said, as Tim
// chose on 15 December 2026, and what was in a brief on its day counts
// as told whether or not it was sent, as he said on 19 December 2026. So
// research reads them first: a fact they told is background, and what
// is actually new is what they did not.
type Earlier struct {
	// Brief is the brief's ID, its day, and Story the story's.
	Brief, Story    string
	Headline, Blurb string
	File            string
	// Given are the small facts of its own findings and of the file that the app was
	// given whole.
	Given []store.Given
	// Facts are the facts of its research off pages of the web, which a sentence of the
	// file is traced back to, see state.factOf. A dashboard's number is left out: it was
	// news on its day alone. So is one whose page never names whom that story was about,
	// see itsOwn.
	Facts []store.Known
	// Sent says the brief went out.
	Sent bool
}

// KindBrief is the kind of a page that is an earlier brief's story,
// closest of all to what the readers already know.
const KindBrief = "earlier brief"

// earlierScheme starts the link research keeps an earlier brief's story
// under, so a fact from it names the brief and the story.
const earlierScheme = "brief:"

// The most earlier stories a run reads, and the cosine of points from
// which one tells of the same thing or of its background: under the
// line the grouping ties themes at, 0.70, see stories.Plan, as the user
// asked on 15 December 2026, when no story of 4 found one of 32.
const (
	earlierMost = 3
	earlierNear = 0.65
)

// EarlierBriefs is how many briefs that ran a story research reads for
// what they told about a story, about six weeks of them.
const EarlierBriefs = 30

// EarlierFrom is the stories of the first EarlierBriefs briefs of briefs
// that ran any, given newest first, sent or not: each story the brief
// ran, in its order, in the draft it ran in, with its research file.
func EarlierFrom(briefs iter.Seq[store.Brief]) []Earlier {
	var out []Earlier
	read := 0
	for b := range briefs {
		if read == EarlierBriefs {
			break
		}
		ran := StoriesRan(b)
		if len(ran) == 0 {
			continue
		}
		read++
		out = append(out, ran...)
	}
	return out
}

// StoriesRan is the stories b ran, in its order, each in the draft it
// ran in, see store.Story.Chosen: Tim's pick, his own words for a story
// of his, or the first draft when he picked none. A story with no draft
// told nobody anything.
func StoriesRan(b store.Brief) []Earlier {
	var out []Earlier
	numbers := map[string][]store.Given{}
	for _, it := range b.Items {
		if len(it.Given) > 0 {
			numbers[it.ID] = it.Given
		}
	}
	for _, st := range b.Stories {
		d, ok := st.Chosen()
		if !ok || !slices.Contains(b.Order, st.ID) {
			continue
		}
		e := Earlier{Brief: b.ID, Story: st.ID, Headline: d.Headline, Blurb: d.Blurb, Sent: b.Step == store.StepSent}
		for _, id := range st.Told() {
			e.Given = append(e.Given, numbers[id]...)
		}
		if found := st.Found(); found != nil {
			// A fact of other news stood beside this story, not the next.
			own := found.OwnNews()
			// What its note asked was asked of that story alone.
			own.Questions = nil
			e.File = stories.ResearchFile(&own)
			for _, f := range own.Facts {
				e.Given = append(e.Given, f.Given...)
				if len(f.Given) == 0 && f.Quote != "" && strings.HasPrefix(f.Page, "https://") && itsOwn(f, d) {
					title, day := found.PageOf(f.Page)
					e.Facts = append(e.Facts, store.Known{Brief: b.ID, Story: st.ID, Fact: f.ID, Quote: f.Quote, Before: f.Before, Page: f.Page, Title: title, Day: day})
				}
			}
		}
		out = append(out, e)
	}
	return out
}

// itsOwn says that f, a fact of the story d told, is off a page that names whom that
// story was about. Where nobody looked, before 28 December 2026, the sentence has to name
// them itself. Any other was not the story's own when it was found, and the story that
// kept it names them, so nothing would tell any more.
func itsOwn(f store.Fact, d store.Draft) bool {
	if f.Unnamed == nil {
		return NamesAll(f.Before+" "+f.Quote, d.Headline, d.Blurb)
	}
	return len(f.Unnamed) == 0
}

// link is where research keeps e.
func (e Earlier) link() string { return earlierScheme + e.Brief + "/" + e.Story }

// page is e as research reads it.
func (e Earlier) page() Page {
	text := e.Headline + ". " + e.Blurb
	if e.File != "" {
		text += "\n\nWhat research found for it then:\n" + e.File
	}
	return Page{Link: e.link(), Title: "The Ether Times of " + e.Brief + ": " + e.Headline, Text: text, Given: e.Given}
}

// storyParts are what a story is compared to earlier ones by: its
// headline, and the title and first words of each of its items.
func storyParts(s store.Story, items []store.Item) []string {
	parts := []string{s.Headline}
	for _, it := range items {
		w := strings.Fields(it.Text)
		parts = append(parts, strings.TrimSpace(it.Title+"\n"+strings.Join(w[:min(len(w), 60)], " ")))
	}
	return parts
}

// Related is the earlier stories that tell of the same thing as s, the
// closest first, at most three, and the scores of the three closest of
// all, near the line or not, the best first: by
// meaning, the cosine of their points, when embed gives them, or else by
// the words they share. An earlier story is held to the story's headline
// and to each of its items on its own, and its score is the best of
// them, since one earlier blurb tells of one thing and a story of seven
// items read as one text told of all seven, so nothing came near it,
// report of 15 December 2026.
func Related(ctx context.Context, embed stories.Embed, s store.Story, items []store.Item, earlier []Earlier) ([]Earlier, []float64) {
	if len(earlier) == 0 {
		return nil, nil
	}
	now := storyParts(s, items)
	scores := make([]float64, len(earlier))
	near := false
	if embed != nil {
		var texts []string
		for _, part := range now {
			texts = append(texts, stories.SameEvent(part))
		}
		for _, e := range earlier {
			texts = append(texts, stories.SameEvent(e.Headline+"\n"+e.Blurb))
		}
		if points, err := embed(ctx, texts); err == nil && len(points) == len(texts) {
			near = true
			for i := range earlier {
				for j := range now {
					scores[i] = max(scores[i], float64(stories.Dot(points[j], points[len(now)+i])))
				}
			}
		}
	}
	if !near {
		all := strings.Join(now, "\n")
		for i, e := range earlier {
			scores[i] = shared(all, e.Headline+" "+e.Blurb)
		}
	}
	var at []int
	for i, sc := range scores {
		if (near && sc >= earlierNear) || (!near && sc >= sharedNear) {
			at = append(at, i)
		}
	}
	slices.SortStableFunc(at, func(a, b int) int { return cmp.Compare(scores[b], scores[a]) })
	var out []Earlier
	for _, i := range at[:min(len(at), earlierMost)] {
		out = append(out, earlier[i])
	}
	best := slices.Clone(scores)
	slices.SortFunc(best, func(a, b float64) int { return cmp.Compare(b, a) })
	best = best[:min(len(best), earlierMost)]
	for i := range best {
		best[i] = math.Round(best[i]*100) / 100
	}
	return out, best
}

// sharedNear is the share of words from which two texts tell of the same
// thing, without points: the words of four letters or more they have in
// common, of the shorter one's, and at least three of them.
const sharedNear = 0.4

// shared is the share of the words of four letters or more that a and b
// have in common, of the words of the one with fewer, 0 below three
// words in common.
func shared(a, b string) float64 {
	set := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, w := range stories.Words(s) {
			if len([]rune(w)) >= 4 {
				m[w] = true
			}
		}
		return m
	}
	x, y := set(a), set(b)
	both := 0
	for w := range x {
		if y[w] {
			both++
		}
	}
	if both < 3 {
		return 0
	}
	return float64(both) / float64(min(len(x), len(y)))
}
