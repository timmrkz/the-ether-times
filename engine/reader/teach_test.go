package reader

import (
	"fmt"
	"strings"
	"testing"
)

// lessonOn is a sentence and its states, where the answer is the word at, which the model
// shows on two numbers of its own, both of which the maker's last step takes for a no.
func lessonOn(t *testing.T, i, at int) (Ask, [][]float64, Lesson, string) {
	t.Helper()
	words := strings.Fields(fmt.Sprintf("On day %d the vault of Aave paid nine users back", i))
	sentence := strings.Join(words, " ")
	from := len(strings.Join(words[:at], " ")) + 1
	a := NewAsk("What was it?", sentence)
	states := make([][]float64, len(a.Pieces))
	for j := range states {
		states[j] = make([]float64, wide)
	}
	for j, p := range a.of {
		if p.from == from {
			states[a.start+j][against(&maker.from)] = 30
		}
		if p.to == from+len(words[at]) {
			states[a.start+j][against(&maker.to)] = 30
		}
	}
	l, ok, err := a.Lesson(states, from, from+len(words[at]))
	if err != nil || !ok {
		t.Fatalf("%q in %q is no lesson, %v", words[at], sentence, err)
	}
	return a, states, l, words[at]
}

// against is the number of a state that w holds against a piece the most.
func against(w *[wide]float64) int {
	at := 0
	for i, x := range w {
		if x < w[at] {
			at = i
		}
	}
	return at
}

// Answers that agree teach the last layer what the maker's takes for a no, and from then on
// it finds that in sentences it never saw.
func TestTheLastLayerLearnsFromAnswers(t *testing.T) {
	t.Parallel()
	var lessons []Lesson
	for i := range 320 {
		_, _, l, _ := lessonOn(t, i, 3+i%5)
		lessons = append(lessons, l)
	}
	_, _, l, want := lessonOn(t, 999, 9)
	if from, to := maker.best(l.states); from == l.from && to == l.to {
		t.Fatalf("the maker's finds %q before anything was learned", want)
	}
	raw := Teach(lessons)
	if len(raw) != len(taughtBytes) {
		t.Fatalf("it came to %d bytes, the one shipped has %d", len(raw), len(taughtBytes))
	}
	learned := headOf(raw)
	if from, to := learned.best(l.states); from != l.from || to != l.to {
		t.Errorf("taught it finds the pieces %d to %d, want %q, %d to %d", from, to, want, l.from, l.to)
	}
}

// Words that no piece of the sentence has, and states of another shape, are no lesson.
func TestWhatIsNoLesson(t *testing.T) {
	t.Parallel()
	a := NewAsk("Who?", "Aave did.")
	states := make([][]float64, len(a.Pieces))
	for i := range states {
		states[i] = make([]float64, wide)
	}
	for _, at := range [][2]int{{9, 12}, {5, 5}, {-3, -1}} {
		if l, ok, err := a.Lesson(states, at[0], at[1]); ok || err != nil {
			t.Errorf("bytes %v are the lesson %+v, %v", at, l, err)
		}
	}
	if _, ok, err := a.Lesson(states[1:], 0, 4); ok || err == nil {
		t.Error("states that miss a piece are a lesson")
	}
}
