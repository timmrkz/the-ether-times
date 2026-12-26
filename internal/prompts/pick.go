package prompts

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Pick is the stories to test a prompt on, about n of them, from the newest
// briefs that went out. The same folder gives the same stories every time.
// skip leaves out the days a test of that many stories asks about, so a
// version chosen on those can be tried on others.
//
// For the judge a third of them were sent. The rest the user left out, half
// of those the judge proposed on the day, which stood in their way, and half
// of the others, where a new prompt could bring back what the old one kept
// away. Each then counts for as many of its day as it was drawn from, see
// Story.For, or the old prompt's scores would decide what it is measured on:
// too many it scored low favour it, too many it scored high the new one.
//
// For Write they are stories the user sent in words of their own. One that
// went out as the model wrote it says only that the old prompt wrote it.
//
// For the plan they are stories whose research found facts after its first
// turn, sent or not and of a brief not sent too: it is held to those facts and
// to nothing the user did. A story that waited over several briefs is taken
// from the newest alone.
//
// A report that does not say what Settings says is no test of Write, see
// ErrNoTest.
func (f *Folder) Pick(prompt string, n, skip int) (Set, error) {
	if prompt == Write && f.Bare {
		// Settings of the user's asked for blurbs of 70 words and the app comes
		// with 40, so its drafts were too short to hold much of what they
		// sent, whatever the prompt said.
		return Set{}, fmt.Errorf("%w %s: it does not say how long a blurb Settings asks for, and drafts of another length cannot be held against what you sent, so take a newer one", ErrNoTest, prompt)
	}
	set, kept, skipped := Set{Prompt: prompt}, f.wanted(), 0
	briefs, had := f.sent(), map[string]bool{}
	if prompt == Plan {
		briefs = slices.Clone(f.briefs)
		slices.Reverse(briefs)
	}
	for _, b := range briefs {
		if len(set.Stories) >= n {
			break
		}
		var day []Story
		switch prompt {
		case Write:
			day = chance(f.told(b, own(b)), writeADay)
		case Plan:
			day = chance(f.told(b, planned(b, had)), planADay)
		default:
			day = f.told(b, f.day(b, kept))
		}
		if skipped < skip {
			skipped += len(day)
			continue
		}
		set.Stories = append(set.Stories, day...)
	}
	if len(set.Stories) == 0 {
		return Set{}, fmt.Errorf("%w %s: no brief holds a story to ask about, with %d left out", ErrNoTest, prompt, skipped)
	}
	return set, nil
}

// ErrNoTest is why a prompt is not tested on a report, with what it lacks.
var ErrNoTest = errors.New("this report is no test of the prompt")

// day is the stories of b the judge is tested on. Each brief gives as many of
// each kind, so its stories can be compared with one another.
func (f *Folder) day(b store.Brief, wanted map[string]bool) []Story {
	var sent, good, low []Story
	for _, s := range judged(b, wanted) {
		switch {
		case s.Sent:
			s.Hand = f.log != nil && !f.app[s.ID]
			sent = append(sent, s)
		case s.Good:
			good = append(good, s)
		default:
			low = append(low, s)
		}
	}
	day := chance(sent, judgeADay)
	n := len(day)
	for _, left := range [][]Story{good, low} {
		some := chance(left, n)
		for _, s := range some {
			s.For = float64(len(left)) / float64(len(some))
			day = append(day, s)
		}
	}
	return day
}

// told is the stories of all, of b, that are told from an item given other
// words, see Reword, and all of them where none was.
func (f *Folder) told(b store.Brief, all []Story) []Story {
	if f.reworded == nil {
		return all
	}
	in := map[string]bool{}
	for _, s := range b.Stories {
		in[s.ID] = slices.ContainsFunc(s.Told(), func(id string) bool { return f.reworded[id] })
	}
	return slices.DeleteFunc(all, func(s Story) bool { return !in[s.ID] })
}

// Days is how many days the stories are from.
func (s Set) Days() int {
	days := map[string]bool{}
	for _, x := range s.Stories {
		days[x.Brief] = true
	}
	return len(days)
}

// writeADay is how many stories of a brief Write is tested on, planADay how
// many the plan is, and judgeADay how many sent stories of one the judge is,
// with twice as many left out. Few,
// so a test covers many days: the stories of one share what the prompt says
// of the user's decisions, and rise and fall together.
const (
	writeADay = 2
	planADay  = 5
	judgeADay = 3
)

// chance is up to n of all, picked by the hash of their IDs.
func chance(all []Story, n int) []Story {
	slices.SortFunc(all, func(a, b Story) int { return strings.Compare(hash(a.Brief, a.ID), hash(b.Brief, b.ID)) })
	return all[:min(n, len(all))]
}

// own is the stories b sent in words the user changed, but not one they wrote
// themselves, whose links would have to be read again. A polish is the
// model's, so of polished words it is what they were before that counts.
func own(b store.Brief) []Story {
	var out []Story
	for _, s := range b.Ran() {
		d, ok := s.Chosen()
		typed := d.Blurb
		if d.From != (store.Words{}) {
			typed = d.From.Blurb
		}
		if !ok || s.Own() || d.Blurb == "" || slices.ContainsFunc(s.Drafts, func(m store.Draft) bool { return m.Blurb == typed }) {
			continue
		}
		out = append(out, Story{Brief: b.ID, ID: s.ID, Sent: true, Words: store.Words{Headline: d.Headline, Blurb: d.Blurb}})
	}
	return out
}

// planned is the stories of b whose first turn of research can be planned
// again, without those in had, which it adds them to.
func planned(b store.Brief, had map[string]bool) []Story {
	var out []Story
	for _, s := range b.Stories {
		if !had[s.ID] && research.Replans(s) {
			had[s.ID] = true
			out = append(out, Story{Brief: b.ID, ID: s.ID})
		}
	}
	return out
}

// wanted is every story some brief sent, or held in Queued or in the brief at
// the end, by the user or by the app. Where another brief did not send it, it
// was not left out: it waited.
func (f *Folder) wanted() map[string]bool {
	out := map[string]bool{}
	for _, b := range f.briefs {
		for _, s := range b.Stories {
			if s.State != "" && s.State != store.StateReject || s.QueuedOn != "" || slices.Contains(b.Order, s.ID) {
				out[s.ID] = true
			}
		}
	}
	return out
}

// judged is the stories of b that say something of the judge: those it sent,
// and those it left out for good. One that tells old news again was left out
// because it was told, not because it is no news, and so was one the app left
// out since research found it happened days before, see review.RejectOld. The
// judge is never asked about a dashboard's number or a change to code nobody
// took up.
func judged(b store.Brief, wanted map[string]bool) []Story {
	items := stories.Items(&b)
	went := map[string]bool{}
	for _, s := range b.Ran() {
		went[s.ID] = true
	}
	var out []Story
	for _, s := range b.Stories {
		forgotten := slices.ContainsFunc(s.Items, func(id string) bool { return items[id].Forgotten() })
		stale := !went[s.ID] && !s.HappenedOn().IsZero()
		if stale || s.Judged == "" || s.Own() || s.Again != nil || s.Aside || forgotten || stories.DataStory(s, items) || stories.Code(s, items) || wanted[s.ID] && !went[s.ID] {
			continue
		}
		out = append(out, Story{Brief: b.ID, ID: s.ID, Sent: went[s.ID], Good: stories.Proposed(s)})
	}
	return out
}

// hash is a fingerprint of parts.
func hash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
