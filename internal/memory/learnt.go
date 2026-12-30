package memory

import (
	"math"
	"slices"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
)

// Learnt is what became of the presses of one kind, for the tab Memory of the
// page Performance: "I'm just doing tasks, and now I don't know what comes of it", as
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
// something, Of, and of how many of those it had been right by itself, Same. Of the
// questions a story raised it is how many of those asked were answered or judged, and
// how many of them were worth it.
type Judged struct {
	Brief string `json:"brief"`
	Of    int    `json:"of"`
	Same  int    `json:"same"`
}

// Learnt is that of every kind, in their order, and last of those that have no card of
// their own: the tools and the marks, a press on a sentence being of them too, and
// which questions to ask, see learntOfRaising.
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
		// Nobody went by a sentence found in all the app holds, so it says nothing
		// of how often the app was right.
		chosen[i] = slices.DeleteFunc(slices.Concat(linked[id], of), research.FromEverywhere)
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
	tools, err := m.learntOfTools(ids, chosen, graded)
	if err != nil {
		return nil, err
	}
	marks, err := m.learntOfMarks(ids, chosen)
	if err != nil {
		return nil, err
	}
	raised, err := m.learntOfRaising(graded)
	return append(out, tools, marks, raised), err
}

// learntOfTools is what became of the presses on what the tools said. chosen is
// the choices of each of ids.
func (m *Memory) learntOfTools(ids []string, chosen [][]store.Choice, graded map[store.Press]int) (Learnt, error) {
	l := Learnt{Kind: store.ChoiceAsks, Judged: []Judged{}, Needs: research.AsksNeeds}
	seen, pressed, all := map[string]bool{}, map[store.Press]bool{}, chosenIn{ids: ids, of: map[string][]store.Choice{}}
	for i, id := range slices.Backward(ids) {
		var said []store.Choice
		for _, c := range chosen[i] {
			as, ok := asAnswers(c)
			if !ok {
				continue
			}
			said = append(said, as)
			all.of[id] = append(all.of[id], settled(c, graded))
			for _, of := range as.Of {
				if p := (store.Press{Kind: as.Kind, About: as.About, Of: of}); graded[p] != store.GradeLeft {
					pressed[p] = true
				}
			}
		}
		if j := judgedOf(store.ChoiceAnswers, said, graded, seen); j.Of > 0 {
			j.Brief = id
			l.Judged = append(l.Judged, j)
		}
	}
	slices.Reverse(l.Judged)
	l.Pressed = len(pressed)
	a, err := research.AsksFrom(all)
	l.Lessons, l.Used, l.Tried, l.Right, l.Start = a.Answers, a.Learned, a.Tried, a.Right, a.Near
	return l, err
}

// chosenIn is choices read before, by their brief, so the log of the presses is
// not read once more for each of them.
type chosenIn struct {
	ids []string
	of  map[string][]store.Choice
}

func (c chosenIn) Briefs() ([]string, error)                 { return c.ids, nil }
func (c chosenIn) Choices(id string) ([]store.Choice, error) { return c.of[id], nil }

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
