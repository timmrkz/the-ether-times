package reader

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

// saying is states the model could give for a, with its words from the piece one of the
// sentence to the piece other standing ahead of "no answer" by lead.
func saying(a Ask, one, other int, lead float64) [][]float64 {
	states := make([][]float64, len(a.Pieces))
	for i := range states {
		states[i] = make([]float64, wide)
	}
	// A state along a weight answers by that weight alone, and the two are told apart by
	// what each has that the other hasn't.
	var ff, tt, ft float64
	for i := range wide {
		ff, tt, ft = ff+shipped.from[i]*shipped.from[i], tt+shipped.to[i]*shipped.to[i], ft+shipped.from[i]*shipped.to[i]
	}
	only := func(s []float64, by float64, w, not *[wide]float64, ww, nn float64) {
		for i := range wide {
			s[i] += by * (w[i] - ft/nn*not[i]) / (ww - ft*ft/nn)
		}
	}
	only(states[a.start+one], lead/2, &shipped.from, &shipped.to, ff, tt)
	only(states[a.start+other], lead/2, &shipped.to, &shipped.from, tt, ff)
	return states
}

// The words a state points at come back as the bytes of the sentence they stand on, and
// how sure they are grows with how far they stand ahead of "no answer".
func TestTheWordsPointedAtComeBack(t *testing.T) {
	t.Parallel()
	const sentence = "Café Protocol raised $13 billion in Zürich."
	a := NewAsk("How much did Café Protocol raise?", sentence)
	at := func(words string) (from, to int) {
		b := strings.Index(sentence, words)
		from, to = -1, -1
		for i, p := range a.of {
			if p.from == b {
				from = i
			}
			if p.to == b+len(words) {
				to = i
			}
		}
		if from < 0 || to < 0 {
			t.Fatalf("no pieces stand for %q in %+v", words, a.of)
		}
		return from, to
	}
	before := 0.0
	for i, words := range []string{"$13 billion", "Zürich", "Café Protocol"} {
		from, to := at(words)
		m, err := a.Mark(saying(a, from, to, float64(8*(i+1))), nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Words(sentence); got != words {
			t.Errorf("marked %q, want %q", got, words)
		}
		if m.Sure <= before || m.Sure >= 1 {
			t.Errorf("sure %v after %v, want more and under 1", m.Sure, before)
		}
		before = m.Sure
	}
}

// States that aren't one of the right length for each piece, or hold no number, are no
// answer, and a sentence without a word has none.
func TestStatesOfTheWrongShapeAreRefused(t *testing.T) {
	t.Parallel()
	a := NewAsk("Who?", "Aave did.")
	right := func() [][]float64 { return saying(a, 0, 1, 5) }
	for name, states := range map[string][][]float64{
		"none":      nil,
		"one short": right()[1:],
		"narrow":    append(right()[:len(a.Pieces)-1], make([]float64, wide-1)),
		"no number": append(right()[:len(a.Pieces)-1], append(make([]float64, wide-1), math.NaN())),
		"endless":   append(right()[:len(a.Pieces)-1], append(make([]float64, wide-1), math.Inf(1))),
	} {
		if m, err := a.Mark(states, nil); err == nil {
			t.Errorf("%s was read as %+v", name, m)
		}
	}
	empty := NewAsk("Who?", " \n")
	m, err := empty.Mark(make([][]float64, len(empty.Pieces)), nil)
	if err != nil {
		// It has states for the question alone, whose shape is not looked at.
		t.Fatal(err)
	}
	if m != (Mark{}) || m.Words(" \n") != "" {
		t.Errorf("a sentence with no word was marked %+v", m)
	}
}

// Bytes that aren't of the sentence give no words.
func TestNoWordsOutsideTheSentence(t *testing.T) {
	t.Parallel()
	const s = "Zürich pays"
	for _, m := range []Mark{{From: -1, To: 3}, {From: 0, To: len(s) + 1}, {From: 4, To: 4}, {From: 5, To: 2}, {From: 0, To: 2}} {
		if got := m.Words(s); got != "" {
			t.Errorf("%+v gave %q", m, got)
		}
	}
}

// FuzzMark reads any states about any texts: a mark is always whole letters of the very
// sentence, and an ask is never longer than the model takes.
func FuzzMark(f *testing.F) {
	f.Add("How much?", "It raised $13 billion in Zürich.", uint64(3), 1.0)
	f.Add("", "", uint64(0), 0.0)
	f.Add("\xff who", "\xc3 a\u0301\u0301 [SEP] 😀 "+strings.Repeat("word ", 500), uint64(9), 1e308)
	f.Fuzz(func(t *testing.T, question, sentence string, seed uint64, size float64) {
		if len(question)+len(sentence) > 5000 {
			return
		}
		a := NewAsk(question, sentence)
		if len(a.Pieces) > longest {
			t.Fatalf("%d pieces", len(a.Pieces))
		}
		states := make([][]float64, len(a.Pieces))
		for i := range states {
			states[i] = make([]float64, wide)
			seed = seed*6364136223846793005 + 1442695040888963407
			states[i][seed>>32%wide] = size * float64(int64(seed)) / (1 << 62)
		}
		m, err := a.Mark(states, nil)
		if err != nil {
			return
		}
		if m.From < 0 || m.To < m.From || m.To > len(sentence) || math.IsNaN(m.Sure) || m.Sure < 0 || m.Sure > 1 {
			t.Fatalf("marked %+v in %d bytes", m, len(sentence))
		}
		if utf8.ValidString(sentence) && m.To > m.From && m.Words(sentence) == "" {
			t.Fatalf("%+v cuts a letter of %q", m, sentence)
		}
	})
}
