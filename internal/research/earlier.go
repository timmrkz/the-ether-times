package research

import (
	"cmp"
	"context"
	"iter"
	"slices"
	"strings"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Earlier is a story a brief that went out ran: what its readers were
// told, the wording it went out in and, when it was researched, its
// research file. The briefs are the record of what was said, as Tim
// chose on 15 December 2026, so research reads them first: a fact they
// told is background, and what is actually new is what they did not.
type Earlier struct {
	// Brief is the brief's ID, its day, and Story the story's.
	Brief, Story    string
	Headline, Blurb string
	File            string
}

// KindBrief is the kind of a page that is an earlier brief's story,
// closest of all to what the readers already know.
const KindBrief = "earlier brief"

// earlierScheme starts the link research keeps an earlier brief's story
// under, so a fact from it names the brief and the story.
const earlierScheme = "brief:"

// The most earlier stories a run reads, and the cosine of points from
// which one tells of the same thing, the line the grouping ties themes
// at, see stories.Plan.
const (
	earlierMost = 3
	earlierNear = 0.70
)

// EarlierBriefs is how many briefs that went out research reads for what
// they told about a story, about six weeks of them.
const EarlierBriefs = 30

// EarlierFrom is the stories of the first EarlierBriefs briefs of briefs
// that went out, given newest first: each story the brief ran, in its
// order, in the words it went out in, with its research file.
func EarlierFrom(briefs iter.Seq[store.Brief]) []Earlier {
	var out []Earlier
	read := 0
	for b := range briefs {
		if read == EarlierBriefs {
			break
		}
		if !b.Out() {
			continue
		}
		read++
		for _, st := range b.Stories {
			d, ok := st.Chosen()
			if !ok || !slices.Contains(b.Order, st.ID) {
				continue
			}
			out = append(out, Earlier{Brief: b.ID, Story: st.ID, Headline: d.Headline, Blurb: d.Blurb, File: stories.ResearchFile(st.Research)})
		}
	}
	return out
}

// link is where research keeps e.
func (e Earlier) link() string { return earlierScheme + e.Brief + "/" + e.Story }

// page is e as research reads it.
func (e Earlier) page() Page {
	text := e.Headline + ". " + e.Blurb
	if e.File != "" {
		text += "\n\nWhat research found for it then:\n" + e.File
	}
	return Page{Link: e.link(), Title: "The Ether Times of " + e.Brief + ": " + e.Headline, Text: text}
}

// storyText is what a story is compared to earlier ones by: its headline
// and the titles and first words of its items.
func storyText(s store.Story, items []store.Item) string {
	parts := []string{s.Headline}
	for _, it := range items {
		w := strings.Fields(it.Text)
		parts = append(parts, it.Title, strings.Join(w[:min(len(w), 60)], " "))
	}
	return strings.Join(parts, "\n")
}

// Related is the earlier stories that tell of the same thing as s, the
// closest first, at most three: by meaning, the cosine of their points,
// when embed gives them, or else by the words they share.
func Related(ctx context.Context, embed stories.Embed, s store.Story, items []store.Item, earlier []Earlier) []Earlier {
	if len(earlier) == 0 {
		return nil
	}
	now := storyText(s, items)
	scores := make([]float64, len(earlier))
	near := false
	if embed != nil {
		texts := []string{now}
		for _, e := range earlier {
			texts = append(texts, e.Headline+"\n"+e.Blurb)
		}
		if points, err := embed(ctx, texts); err == nil && len(points) == len(texts) {
			near = true
			for i := range earlier {
				scores[i] = float64(cosine(points[0], points[i+1]))
			}
		}
	}
	if !near {
		for i, e := range earlier {
			scores[i] = shared(now, e.Headline+" "+e.Blurb)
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
	return out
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
		for _, w := range words(s) {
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

// cosine of two points of unit length.
func cosine(a, b []float32) float32 {
	var s float32
	for i := range min(len(a), len(b)) {
		s += a[i] * b[i]
	}
	return s
}
