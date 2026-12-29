package learning

import (
	"hash/fnv"

	"ethertimes/internal/quality"
)

// Trial is how much of the blurbs that went out the user changed, of the stories
// whose drafts a layer wrote and of the others of the same briefs, which the model
// wrote as it came. A layer is measured on briefs it never saw before it is used at
// all, but how close it comes to the user's words is not whether they like it
// better, and a draft it wrote is close to what they send because it wrote it. This
// is, and it needs nobody: the user only makes the brief.
type Trial struct {
	With           int     `json:"with"`
	Without        int     `json:"without"`
	ChangedWith    float64 `json:"changed_with"`
	ChangedWithout float64 `json:"changed_without"`
}

const (
	// trialBriefs is how many of the last briefs a trial counts, and trialLeast how
	// many stories each side needs before it says anything.
	trialBriefs, trialLeast = 8, 12
)

// quarters is how many of four stories are written with a layer: half while the
// trial goes on, all but one of four once the user changes less in those, and none
// where they change as much or more, until these briefs are long past and it is
// tried again with what it learned since.
func (t Trial) quarters() uint32 {
	switch {
	case t.With < trialLeast || t.Without < trialLeast:
		return 2
	case t.ChangedWith < t.ChangedWithout:
		return 3
	}
	return 0
}

// Writes says whether the drafts of a story are written with the layer in use. A
// story stays on its side however often it is written, and lot puts it there.
func (f Folder) Writes() func(story string) bool {
	had, err := f.Read()
	if err != nil || had.Layer == "" {
		return nil
	}
	quarters := had.Trial.quarters()
	return func(story string) bool {
		lot := fnv.New32a()
		_, _ = lot.Write([]byte(story))
		return lot.Sum32()%4 < quarters
	}
}

// trial counts it in the briefs of, those that went out, the newest first. A brief
// from before the first layer has only one side and counts for nothing.
func (p *Preparer) trial(of []string) Trial {
	var t Trial
	for _, id := range of[:min(len(of), trialBriefs)] {
		b, err := p.Store.Brief(id)
		if err != nil {
			continue
		}
		learned := map[string]bool{}
		for _, s := range b.Ran() {
			for _, i := range s.Shown() {
				if s.Drafts[i].Learned != "" {
					learned[s.ID] = true
				}
			}
		}
		if len(learned) == 0 {
			continue
		}
		for _, s := range quality.Of(&b, func(int64) bool { return false }).Stories {
			if s.Edit == nil || s.Edit.Words == 0 {
				continue
			}
			changed := float64(s.Edit.Changed) / float64(s.Edit.Words)
			if learned[s.ID] {
				t.With, t.ChangedWith = t.With+1, t.ChangedWith+changed
			} else {
				t.Without, t.ChangedWithout = t.Without+1, t.ChangedWithout+changed
			}
		}
	}
	t.ChangedWith /= float64(max(t.With, 1))
	t.ChangedWithout /= float64(max(t.Without, 1))
	return t
}
