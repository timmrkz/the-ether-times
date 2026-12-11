package review

import (
	"slices"
	"time"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Past is one brief as the Briefs page lists it: the archive of what
// went out, see the spec's Briefs.
type Past struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Day is the day it went out, or goes out when it is scheduled.
	Day time.Time `json:"day"`
	// Step is how far publishing got, see store.Brief.Step, and Link the
	// brief on the web, on Kit's page of past briefs.
	Step string `json:"step"`
	Link string `json:"link"`
	// Headlines are the stories in it, in the order it ran them.
	Headlines []string `json:"headlines"`
	// Had is the share of Tim's picks the default selection had, Kept
	// the share of the default he kept, for this brief alone.
	Had  float64 `json:"had"`
	Kept float64 `json:"kept"`
	// Note is Tim's note on the brief as a whole.
	Note string `json:"note"`
	// Acts are the acts done in it that stand, with their notes, the
	// oldest first.
	Acts []PastAct `json:"acts"`
}

// PastAct is one act done in a brief, as Briefs shows it.
type PastAct struct {
	At       time.Time `json:"at"`
	Act      string    `json:"act"`
	Headline string    `json:"headline"`
	Note     string    `json:"note"`
}

// Past is every brief that went out or waits in Kit as a draft, the
// newest first.
func (r *Review) Past() ([]Past, error) {
	ids, err := r.Store.Briefs()
	if err != nil {
		return nil, err
	}
	all, err := r.Store.Decisions().All()
	if err != nil {
		return nil, err
	}
	out := []Past{}
	for _, id := range slices.Backward(ids) {
		b, err := r.Store.Brief(id)
		if err != nil {
			return nil, err
		}
		if !b.Out() && b.Post == "" {
			continue
		}
		is, err := thebrief.IssueOf(r.Store, &b)
		if err != nil {
			return nil, err
		}
		shown := thebrief.Of(&b, is)
		p := Past{ID: id, Title: shown.Title, Day: is.Day, Step: b.Step, Link: b.Link, Headlines: []string{}, Note: b.Note, Acts: []PastAct{}}
		for _, s := range shown.Stories() {
			p.Headlines = append(p.Headlines, s.Headline)
		}
		if b.Out() {
			a := stories.Agree([]store.Brief{b})
			p.Had, p.Kept = a.Had, a.Kept
		}
		headlines := map[string]string{}
		for _, s := range b.Stories {
			headlines[s.ID] = headlineOf(s)
		}
		done, _ := stacks(all, id)
		for _, d := range done {
			p.Acts = append(p.Acts, PastAct{At: d.At, Act: d.Act, Headline: headlines[d.Story], Note: d.Note})
		}
		out = append(out, p)
	}
	return out, nil
}

// headlineOf is the headline a story goes by: the draft in the brief,
// or the one it was grouped under.
func headlineOf(s store.Story) string {
	if d, ok := s.Chosen(); ok {
		return d.Headline
	}
	return s.Headline
}
