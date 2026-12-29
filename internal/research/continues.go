package research

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Which stories of earlier briefs a story goes on from, so that the user
// sees whether they talked about it yesterday or last week, as they asked on
// 27 December 2026, and the stories of different days are one inside the app.
// What research read in earlier briefs does not say it: of the 36 stories it
// read for those of eight briefs about half told of another matter, SynFutures
// for a story on Panoptic.
//
// It is not the news of a recent brief come back, see stories.markAgain, which
// brings nothing new, nor somebody told of before, see quality.Told.
//
// Two stories are one going on when they share a name and lie close in
// meaning. Tried on the 148 stories of the briefs of 10 to 27 December 2026,
// see docs/decisions/2026-12-27-a-story-goes-on.md: a name alone tied Swarm
// the storage to Swarm the meeting protocol, and closeness alone stories on
// post-quantum keys that told of other work.

// ContinuesFrom is how close two stories lie from where one goes on from the
// other, each seen from the middle of all the stories told, see MarkApart,
// which has the same middle. ContinuesLeast is how many earlier stories make a
// middle: that of a few is about what those few are about. It is where the memory
// starts from, which goes by the links it has as well, see internal/memory.
const ContinuesFrom, ContinuesLeast = 0.50, 16

// Compared is a story told as headline and blurb in the words whose points are
// compared.
func Compared(headline, blurb string) string { return stories.SameEvent(headline + "\n" + blurb) }

// GoesOn says one story goes on from the other, by how close they lie and the
// names of each, see NamesOf.
func GoesOn(lie float64, a, b []string) bool { return lie >= ContinuesFrom && shareName(a, b) }

func shareName(a, b []string) bool {
	return slices.ContainsFunc(a, func(n string) bool { return slices.Contains(b, n) })
}

// nearest is how many of the closest earlier stories are kept for the user to
// connect one the app missed. Of 24 a reader of those 148 stories would have
// connected and the rule did not, 17 were among the two closest.
const nearest = 10

// Closest is the stories of earlier closest to the story told as told, the closest
// first. None with no embedding model or too few earlier stories to say. Which of
// them it goes on from is the memory's to say, see memory.Before.
func Closest(ctx context.Context, embed stories.Embed, told store.Draft, earlier []Earlier) ([]store.Near, error) {
	if embed == nil || len(earlier) < ContinuesLeast {
		return nil, nil
	}
	names := NamesOf(told.Headline, told.Blurb)
	texts := []string{Compared(told.Headline, told.Blurb)}
	for _, e := range earlier {
		texts = append(texts, Compared(e.Headline, e.Blurb))
	}
	points, err := embed(ctx, texts)
	if err != nil {
		return nil, err
	}
	if len(points) != len(texts) {
		return nil, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	lie := stories.FromTheMiddle(points)
	var near []store.Near
	for i, e := range earlier {
		near = append(near, store.Near{
			Continued: store.Continued{Brief: e.Brief, Story: e.Story, Headline: e.Headline, Sent: e.Sent},
			Close:     math.Round(lie(0, i+1)*100) / 100,
			Named:     shareName(names, NamesOf(e.Headline, e.Blurb)),
		})
	}
	slices.SortStableFunc(near, func(a, b store.Near) int { return cmp.Compare(b.Close, a.Close) })
	return near[:min(len(near), nearest)], nil
}

// NamesOf is who and what a story is about, in small letters, as its
// headline and the first sentence of its blurb name them, see Names. The first
// word of a sentence is a name only where the headline starts with it, since a
// sentence starts with Most or After as often.
func NamesOf(headline, blurb string) []string {
	text := headline + "\n" + blurb
	sentence, _, _ := strings.Cut(blurb, ". ")
	names, first := Names(headline, text, false)
	told, _ := Names(sentence, text, false)
	if names = append(names, told...); first != "" {
		names = append(names, first)
	}
	for i, n := range names {
		names[i] = strings.ToLower(n)
	}
	return names
}

// NamesAll says text, a page's, names whom a story told as headline and blurb is
// about, as store.Fact.Unnamed counts it. False where nothing says whom that is.
func NamesAll(text, headline, blurb string) bool {
	told := headline + "\n" + blurb
	about := subjectOf(headline, told, false, nil)
	if about.none() {
		// A headline's first word may be the name, Acme's token up 63 %.
		if _, first := Names(headline, told, false); first != "" {
			return mentioned(text, first) > 0
		}
		// Or a post names it by its account, NEWS: @aave DAO has approved.
		if about = subjectOfPost(store.Item{Text: told}, told, nil); about.none() {
			return false
		}
	}
	return about.named(text) && len(about.missing(text, told)) == 0
}
