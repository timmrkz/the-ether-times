package lens

import (
	"math"
	"strconv"
	"unicode"

	"ethertimes/internal/bubbles"
)

// Behavior is the space of actions: how stories are told, as a web of the same kind as the one of
// what they tell. A text in it is a story that was told, a line one step of it, and the words of a
// step are those that say nothing of what happened, only how it is told: "because", "but", "will",
// "said", a number. So which step follows which is how its lines follow each other, and nobody
// names an action.
type Behavior struct {
	space bubbles.Space
	// at is how often each word stands in the first, second and later steps, and steps how many of
	// each there are. after is how often a word stands in the step after one with another.
	at    [lasting]map[string]float64
	steps [lasting]float64
	after map[string]map[string]float64
	froms map[string]float64
}

// lasting is how many steps are told apart by their place. Every later one counts as the last.
const lasting = 5

// number is what every number is in the space of actions.
const number = "0"

// doing is what the line l does, as words of the space of actions.
func (w *Web) doing(l uint32) []string {
	var out []string
	numbers := false
	for _, u := range w.lines[l].words {
		spelled := w.space.Spelled(bubbles.Word(u))
		if spelled == "" {
			continue
		}
		if unicode.IsDigit(rune(spelled[0])) {
			numbers = true
			continue
		}
		if w.small[u] {
			out = append(out, spelled)
		}
	}
	if numbers {
		out = append(out, number)
	}
	return out
}

// pour puts a story told in, step by step. It counts as many times as counts says.
func (b *Behavior) pour(w *Web, told []uint32, counts float64) {
	if b.after == nil {
		b.after, b.froms = map[string]map[string]float64{}, map[string]float64{}
		for i := range b.at {
			b.at[i] = map[string]float64{}
		}
	}
	text := bubbles.Text{Of: strconv.Itoa(b.space.Size().Texts)}
	var before []string
	for i, l := range told {
		does := w.doing(l)
		text.Lines = append(text.Lines, does)
		k := min(i, lasting-1)
		b.steps[k] += counts
		for _, u := range does {
			b.at[k][u] += counts
			for _, v := range before {
				if b.after[v] == nil {
					b.after[v] = map[string]float64{}
				}
				b.after[v][u] += counts
			}
		}
		for _, v := range before {
			b.froms[v] += counts
		}
		before = does
	}
	b.space.Pour(text)
}

// usual is how many steps a word has to be seen in before it says as much as what is usual of it.
const usual = 8

// fits is how much more often a story does at step k what l does than lines do at all, and how
// much more often after a step that did before, both on the scale of logarithms, 0 for no more.
func (b *Behavior) fits(w *Web, does []string, k int, before []string) (at, after float64) {
	if len(does) == 0 || b.after == nil {
		return 0, 0
	}
	k = min(k, lasting-1)
	pairs := 0.0
	for _, u := range does {
		p := w.often(u)
		at += math.Log((b.at[k][u] + usual*p) / (b.steps[k] + usual) / p)
		for _, v := range before {
			after += math.Log((b.after[v][u] + usual*p) / (b.froms[v] + usual) / p)
			pairs++
		}
	}
	if pairs > 0 {
		after /= pairs
	}
	return at / float64(len(does)), after
}

// often is the share of all lines that a word of the space of actions stands in.
func (w *Web) often(spelled string) float64 {
	if spelled == number {
		return w.numbers
	}
	if u, ok := w.space.Find(spelled); ok && int(u) < len(w.in) {
		return (float64(len(w.in[u])) + 1) / (float64(len(w.lines)) + 1)
	}
	return 1 / (float64(len(w.lines)) + 1)
}
