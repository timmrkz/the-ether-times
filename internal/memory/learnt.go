package memory

import (
	"math"
	"slices"

	"ethertimes/internal/store"
)

// Learnt is what became of the presses of one kind, for the tab Progress of the
// page Memory: "I'm just doing tasks, and now I don't know what comes of it", as
// the user said on 29 December 2026. It is worked out when asked for and kept
// nowhere.
type Learnt struct {
	Kind string `json:"kind"`
	// Pressed is how many presses stand.
	Pressed int `json:"pressed"`
	// Judged is how often the app was right by itself where the user said something,
	// by brief, the oldest first.
	Judged []Judged `json:"judged"`
	// Lessons is how many cases there are to learn from, and Needs how many it
	// takes. What they taught was tried on the Tried picks of briefs it had not
	// seen, and was right about Right, where the app without it was about Start.
	// Used says the app goes by it.
	Lessons int  `json:"lessons"`
	Needs   int  `json:"needs"`
	Tried   int  `json:"tried"`
	Right   int  `json:"right"`
	Start   int  `json:"start"`
	Used    bool `json:"used"`
}

// Judged is of how many things the app asked itself for a brief the user said
// something, Of, and of how many of those it had been right by itself, Same.
type Judged struct {
	Brief string `json:"brief"`
	Of    int    `json:"of"`
	Same  int    `json:"same"`
}

// Learnt is that of every kind, in their order.
func (m *Memory) Learnt() ([]Learnt, error) {
	graded, err := m.graded()
	if err != nil {
		return nil, err
	}
	told, _, err := m.told()
	if err != nil {
		return nil, err
	}
	linked, err := m.linkedBefore(byStory(told))
	if err != nil {
		return nil, err
	}
	ids, err := m.Store.Briefs()
	if err != nil {
		return nil, err
	}
	chosen := make([][]store.Choice, len(ids))
	for i, id := range ids {
		of, err := m.Store.Choices(id)
		if err != nil {
			return nil, err
		}
		chosen[i] = slices.Concat(linked[id], of)
	}
	out := make([]Learnt, 0, len(Kinds()))
	for _, kind := range Kinds() {
		l := Learnt{Kind: kind, Judged: []Judged{}}
		for p := range graded {
			if p.Kind == kind {
				l.Pressed++
			}
		}
		said, err := m.taught(kind)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for i, id := range slices.Backward(ids) {
			if j := judgedOf(kind, chosen[i], said, seen); j.Of > 0 {
				j.Brief = id
				l.Judged = append(l.Judged, j)
			}
		}
		slices.Reverse(l.Judged)
		if err := m.lessonsIn(&l); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// lessonsIn puts what was learned of the kind of l on it.
func (m *Memory) lessonsIn(l *Learnt) error {
	if l.Kind == store.ChoiceEvent {
		e, err := m.Events()
		l.Lessons, l.Needs, l.Used = e.Answers, eventLeast, e.Learned
		l.Tried, l.Right, l.Start = int(math.Round(e.Tried)), int(math.Round(e.Right)), int(math.Round(e.Start))
		return err
	}
	t, err := m.Trust(l.Kind)
	l.Lessons, l.Needs, l.Used = t.Cases, trustLeast, t.Learned
	l.Tried, l.Right, l.Start = t.Tried, t.Right, t.Start
	return err
}

// judgedOf holds what the app chose against what the user said of it, each thing
// asked once, as it was chosen last.
func judgedOf(kind string, chosen []store.Choice, said map[store.Press]int, seen map[string]bool) Judged {
	var out Judged
	for _, c := range slices.Backward(chosen) {
		if c.Kind != kind || len(c.Of) == 0 {
			continue
		}
		key := asksOf(kind, c.About, c.Of[0])
		if seen[key] {
			continue
		}
		pick, near, any := store.GradeLeft, false, false
		for i, of := range c.Of {
			grade := said[store.Press{Kind: kind, About: c.About, Of: of}]
			if c.Best == i+1 {
				pick = grade
			}
			near, any = near || grade > 0, any || grade != store.GradeLeft
		}
		if !any {
			continue
		}
		seen[key] = true
		out.Of++
		// With nothing said of its pick, it was right as long as nothing else is.
		if pick > 0 || pick == store.GradeLeft && !near {
			out.Same++
		}
	}
	return out
}
