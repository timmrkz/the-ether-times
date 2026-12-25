package prompts

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Pick is the stories to test a prompt on, up to n of them, from the newest
// briefs that went out. The same folder gives the same stories every time.
//
// For the judge a third of them were sent. The rest the user left out, half
// of those scored 4 or 5 on the day, which stood in their way, and half
// scored lower, where a new prompt could bring back what the old one kept
// away. Which of a brief's many are taken is chance, by a hash and not by the
// score, or a set made of the old prompt's worst mistakes would let any
// other prompt look better.
//
// For Write they are stories that went out, up to writeADay of a brief, so one
// day's news does not decide it.
func (f *Folder) Pick(prompt string, n int) (Set, error) {
	set := Set{Prompt: prompt}
	for _, b := range f.sent() {
		if len(set.Stories) >= n {
			break
		}
		if prompt == Write {
			set.Stories = append(set.Stories, chance(ran(b), writeADay)...)
			continue
		}
		var sent, good, low []Story
		for _, s := range judged(b) {
			switch {
			case s.Sent:
				sent = append(sent, s)
			case s.Good:
				good = append(good, s)
			default:
				low = append(low, s)
			}
		}
		// Each brief gives as many of each, so its stories can be compared
		// with one another.
		sent = chance(sent, judgeADay)
		for _, some := range [][]Story{sent, chance(good, len(sent)), chance(low, len(sent))} {
			set.Stories = append(set.Stories, some...)
		}
	}
	if len(set.Stories) == 0 {
		return Set{}, fmt.Errorf("no brief that went out holds a story to test the prompt %s on", prompt)
	}
	return set, nil
}

// writeADay is how many stories of a brief Write is tested on, and judgeADay
// how many sent stories of one the judge is, with twice as many left out.
const (
	writeADay = 3
	judgeADay = 5
)

// chance is up to n of all, picked by the hash of their IDs.
func chance(all []Story, n int) []Story {
	slices.SortFunc(all, func(a, b Story) int { return strings.Compare(hash(a.Brief, a.ID), hash(b.Brief, b.ID)) })
	return all[:min(n, len(all))]
}

// ran is the stories b sent whose words the model wrote first: not one of
// the user's own, whose links would have to be read again.
func ran(b store.Brief) []Story {
	var out []Story
	for _, s := range b.Ran() {
		if d, ok := s.Chosen(); ok && !s.Own() && d.Blurb != "" {
			out = append(out, Story{Brief: b.ID, ID: s.ID, Sent: true, Words: store.Words{Headline: d.Headline, Blurb: d.Blurb}})
		}
	}
	return out
}

// judged is the stories of b the judge can be asked about. One that tells old
// news again is left out: the user leaves it out because it was told, not
// because it is no news.
func judged(b store.Brief) []Story {
	items := stories.Items(&b)
	went := map[string]bool{}
	for _, s := range b.Ran() {
		went[s.ID] = true
	}
	var out []Story
	for _, s := range b.Stories {
		forgotten := slices.ContainsFunc(s.Items, func(id string) bool { return items[id].Forgotten() })
		if s.Judged == "" || s.Own() || s.Again != nil || s.Aside || forgotten || stories.DataStory(s, items) || stories.Code(s, items) || stories.ManyItems(s, items) {
			continue
		}
		out = append(out, Story{Brief: b.ID, ID: s.ID, Sent: went[s.ID], Good: s.Score >= 4})
	}
	return out
}

// hash is a fingerprint of parts.
func hash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
