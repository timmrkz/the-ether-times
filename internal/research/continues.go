package research

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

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
// Two stories are one going on when they share a name and lie close in
// meaning. Tried on the 148 stories of the briefs of 10 to 27 December 2026,
// see docs/decisions/2026-12-27-a-story-goes-on.md: a name alone tied Swarm
// the storage to Swarm the meeting protocol, and closeness alone stories on
// post-quantum keys that told of other work.

// continuesFrom is how close two stories lie from where one goes on from the
// other, each seen from the middle of all the stories told, see MarkApart,
// which has the same middle. continuesLeast is how many earlier stories make a
// middle: that of a few is about what those few are about.
const continuesFrom, continuesLeast = 0.50, 16

// Continues is the stories of earlier that the story told as told goes on
// from, the newest brief first as earlier has them. None with no embedding
// model or too few earlier stories to say.
func Continues(ctx context.Context, embed stories.Embed, told store.Draft, earlier []Earlier) ([]store.Continued, error) {
	if embed == nil || len(earlier) < continuesLeast {
		return nil, nil
	}
	written := howWritten(told, earlier)
	names := written.names(told.Headline, told.Blurb)
	if len(names) == 0 {
		return nil, nil
	}
	texts := []string{stories.SameEvent(told.Headline + "\n" + told.Blurb)}
	for _, e := range earlier {
		texts = append(texts, stories.SameEvent(e.Headline+"\n"+e.Blurb))
	}
	points, err := embed(ctx, texts)
	if err != nil {
		return nil, err
	}
	if len(points) != len(texts) {
		return nil, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	near := stories.FromTheMiddle(points)
	var out []store.Continued
	for i, e := range earlier {
		if near(0, i+1) >= continuesFrom && slices.ContainsFunc(written.names(e.Headline, e.Blurb), func(n string) bool { return slices.Contains(names, n) }) {
			out = append(out, store.Continued{Brief: e.Brief, Story: e.Story, Headline: e.Headline, Sent: e.Sent})
		}
	}
	return out, nil
}

// smallIn is in how many of the stories told each word is written in small
// letters.
type smallIn map[string]int

func howWritten(told store.Draft, earlier []Earlier) smallIn {
	out := smallIn{}
	count := func(text string) {
		seen := map[string]bool{}
		for w := range strings.FieldsSeq(text) {
			if w = bareWord(w); w != "" && w == strings.ToLower(w) && !seen[w] {
				seen[w] = true
				out[w]++
			}
		}
	}
	count(told.Blurb)
	for _, e := range earlier {
		count(e.Blurb)
	}
	return out
}

// names is who and what a story is about, in small letters: the words its
// headline and the first sentence of its blurb write with a capital, but for
// the general ones and those other stories write small.
func (s smallIn) names(headline, blurb string) []string {
	first, _, _ := strings.Cut(blurb, ". ")
	var out []string
	for w := range strings.FieldsSeq(headline + " " + first) {
		w = bareWord(w)
		low := strings.ToLower(w)
		if utf8.RuneCountInString(w) >= shortest && strings.ContainsFunc(w, unicode.IsUpper) && specific(w) && s[low] < seldom {
			out = append(out, low)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
