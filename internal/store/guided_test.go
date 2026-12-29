package store

import "testing"

// A fact cut from a full file keeps its number for the questions that name it, so
// the next fact never answers one of them.
func TestTheLastFactCountsWhatAQuestionNames(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		q    Question
		want int
	}{
		"nothing named":     {Question{}, 2},
		"its answer":        {Question{Answer: []int{7}}, 7},
		"the one picked":    {Question{Best: 8}, 8},
		"where it is from":  {Question{From: 9}, 9},
		"what fell short":   {Question{Short: Short{Fact: 6}}, 6},
		"what stood beside": {Question{Beside: []int{5}}, 5},
	} {
		r := Research{Facts: []Fact{{ID: 2}, {ID: 1}}, Questions: []Question{c.q}}
		if got := r.LastFact(); got != c.want {
			t.Errorf("%s: the last is %d, want %d", name, got, c.want)
		}
	}
}

// A question of another number or of other words is another question, so no press on
// the one counts for the other.
func TestAQuestionIsAskedByItsWords(t *testing.T) {
	t.Parallel()
	one := AskedOf("s", Question{ID: 1, Text: "Who paid?"})
	if one != AskedOf("s", Question{ID: 1, Text: "Who paid?", State: QuestionAnswered}) {
		t.Error("the same question goes by two names")
	}
	for _, q := range []Question{{ID: 1, Text: "Who runs it?"}, {ID: 2, Text: "Who paid?"}} {
		if AskedOf("s", q) == one {
			t.Errorf("%+v goes by the name of another", q)
		}
	}
}
