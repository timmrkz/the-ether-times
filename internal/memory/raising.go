package memory

import (
	"math"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
)

// Which of the questions a story raises to ask, learned from what came of those asked
// before: whether a sentence was found that answers one and was no part of the story
// yet, whether the brief that went out told it, and what the user said on Memory of the
// question and of its answers. What a question
// is weighed by, and when what was learned is used, are research's, see
// research.RaisingOf.

// Raising is what the briefs teach of it, the newest
// store.ProbationBriefs. A brief is read again only once it was written since.
func (m *Memory) Raising() (research.Raising, error) {
	r, _, err := m.raising()
	return r, err
}

func (m *Memory) raising() (research.Raising, []string, error) {
	ids, err := m.Store.Briefs()
	if err != nil {
		return research.Raising{}, nil, err
	}
	ids = ids[max(0, len(ids)-store.ProbationBriefs):]
	m.came.Keep(ids)
	chosen, any := make([][]store.Choice, len(ids)), false
	came := map[string]research.Came{}
	for i, id := range ids {
		all, err := m.Store.Choices(id)
		if err != nil {
			return research.Raising{}, nil, err
		}
		for _, c := range all {
			if c.Kind == store.ChoiceWorth {
				chosen[i], any = append(chosen[i], c), true
			}
		}
		// A story that waited in Queued has its choice in an earlier brief than the
		// one that ran it, so no brief before the first choice has anything to say.
		if !any {
			continue
		}
		of, err := m.came.Of(m.Store, id, research.CameOf)
		if err != nil {
			continue // A damaged brief teaches nothing.
		}
		for q, c := range of {
			came[q] = c
		}
	}
	if !any {
		return research.Raising{}, ids, nil
	}
	graded, err := m.graded()
	if err != nil {
		return research.Raising{}, nil, err
	}
	of := map[string]map[string]int{}
	for p, grade := range graded {
		if p.Kind == store.ChoiceAnswers {
			if of[p.About] == nil {
				of[p.About] = map[string]int{}
			}
			of[p.About][p.Of] = grade
		}
	}
	for q, c := range came {
		came[q] = c.Said(graded[worthOf(q)] == store.GradeWrong, of[q])
	}
	return research.RaisingOf(chosen, came), ids, nil
}

// learntOfRaising is what became of the questions stories raised, for the tab Memory of
// Performance: of those of a brief that were answered or judged, how many were worth
// it. A press there is Bad question, on a card of Answers.
func (m *Memory) learntOfRaising(graded map[store.Press]int) (Learnt, error) {
	l := Learnt{Kind: store.ChoiceWorth, Judged: []Judged{}, Needs: research.RaisingNeeds}
	for p, grade := range graded {
		if p.Kind == store.ChoiceWorth && grade != store.GradeLeft {
			l.Pressed++
		}
	}
	r, ids, err := m.raising()
	if err != nil {
		return l, err
	}
	for i, b := range r.Briefs {
		if b.Asked > 0 {
			l.Judged = append(l.Judged, Judged{Brief: ids[i], Of: b.Asked, Same: b.Paid})
		}
	}
	l.Lessons, l.Used = r.Lessons, r.Learned
	l.Tried, l.Right, l.Start = int(math.Round(r.Tried)), int(math.Round(r.Right)), int(math.Round(r.Start))
	return l, nil
}
