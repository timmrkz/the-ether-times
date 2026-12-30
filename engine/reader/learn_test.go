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
			states[a.start+j][against(&shipped.from)] = 30
		}
		if p.to == from+len(words[at]) {
			states[a.start+j][against(&shipped.to)] = 30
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

// Marks that agree teach the last step what the maker's takes for a no, and from then on it
// marks that in sentences it never saw. How sure it is stays the maker's to say. Lessons
// that say nothing in common teach nothing, and too few aren't tried.
func TestTheLastStepLearnsFromMarks(t *testing.T) {
	t.Parallel()
	var alike, mixed []Lesson
	for i := range 40 {
		_, _, l, _ := lessonOn(t, i, 3+i%5)
		alike = append(alike, l)
		m := l
		m.from = i * 7 % len(l.states)
		m.to = m.from
		mixed = append(mixed, m)
	}
	by, trial := Learn(alike)
	if by == nil || trial.Tried != 32 || trial.Right <= trial.Start {
		t.Fatalf("40 marks alike came to %+v", trial)
	}
	a, states, _, want := lessonOn(t, 99, 9)
	got, err := a.Mark(states, by)
	if err != nil {
		t.Fatal(err)
	}
	const sentence = "On day 99 the vault of Aave paid nine users back"
	if words := got.Words(sentence); words != want {
		t.Errorf("taught it marks %q, want %q", words, want)
	}
	before, err := a.Mark(states, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sure > before.Sure {
		t.Errorf("taught it is sure %v, the maker's step is of its own best words %v", got.Sure, before.Sure)
	}
	if by, trial := Learn(mixed); by != nil {
		t.Errorf("marks with nothing in common came to %+v", trial)
	}
	if by, trial := Learn(alike[:Needed-1]); by != nil || trial.Won() {
		t.Errorf("%d marks came to %+v", Needed-1, trial)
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

func BenchmarkLearn(b *testing.B) {
	var lessons []Lesson
	for i := range 320 {
		states := make([][]float64, 40)
		for j := range states {
			states[j] = make([]float64, wide)
			states[j][(i+j)%wide] = 1
		}
		lessons = append(lessons, Lesson{states, i % 40, i % 40})
	}
	for b.Loop() {
		Learn(lessons)
	}
}
