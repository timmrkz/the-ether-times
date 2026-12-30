package store

import (
	"slices"
	"time"
)

// Stood is how a question stands: what it is answered by, and how sure that is.
type Stood struct {
	State  string    `json:"state"`
	Answer []int     `json:"answer,omitempty"`
	Best   int       `json:"best,omitempty"`
	Sure   float64   `json:"sure,omitempty"`
	Day    time.Time `json:"day,omitzero"`
	Unsaid bool      `json:"unsaid,omitempty"`
	Short  Short     `json:"short,omitzero"`
	Likely bool      `json:"likely,omitempty"`
}

// Guided is how the app had a question before what the user said on Memory changed
// it, Now how it stands since, and Added the fact that put in the file, 0 for none.
// A question that stands otherwise than Now was changed by research after that.
type Guided struct {
	Stood
	Now   Stood `json:"now"`
	Added int   `json:"added,omitempty"`
}

// Stood is how q stands.
func (q *Question) Stood() Stood {
	return Stood{State: q.State, Answer: slices.Clone(q.Answer), Best: q.Best, Sure: q.Sure, Day: q.Day, Unsaid: q.Unsaid, Short: q.Short, Likely: q.Likely}
}

// Same says s and o answer alike, or that neither is asked. A run that found nothing
// says so in the state, and that is no other answer.
func (s Stood) Same(o Stood) bool {
	return (s.State == QuestionAnswered) == (o.State == QuestionAnswered) && (s.State == QuestionAside) == (o.State == QuestionAside) && slices.Equal(s.Answer, o.Answer) && s.Best == o.Best && s.Sure == o.Sure
}

// LastFact is the highest number a fact of r has or a question of it names. A fact
// cut from a full file may be named by its question still, and one given its number
// would answer that question.
func (r *Research) LastFact() int {
	n := 0
	for _, f := range r.Facts {
		n = max(n, f.ID)
	}
	for _, q := range r.Questions {
		for _, id := range slices.Concat(q.Answer, q.Beside, []int{q.From, q.Short.Fact, q.Best}) {
			n = max(n, id)
		}
	}
	return n
}
