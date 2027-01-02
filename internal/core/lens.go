package core

import (
	"slices"

	"ethertimes/internal/grammar"
)

// opening is how many lines of a text its story is lit by.
const opening = 5

// Lens is how bright the words of a story shine that has these texts: in full where a line opens one, by half in its
// second line, by a third in the third, and brighter the more of them say it.
func (w *Web) Lens(of ...Text) Lens {
	out := Lens{}
	for _, t := range of {
		for i, line := range t[:min(opening, len(t))] {
			for _, u := range w.seen(grammar.Words(line)) {
				out[u] += 1 / float64((i+1)*len(of))
			}
		}
	}
	return out
}

// seen is the nodes these words light, each once: a number only with what stands beside it, as far as the web knows that.
func (w *Web) seen(words []string) []Word {
	var out []Word
	for i, word := range words {
		if node(word) == "#" {
			word = counting(words, i)
		}
		if u, ok := w.Find(word); ok && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}
