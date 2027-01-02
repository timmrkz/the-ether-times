package core

import "ethertimes/internal/grammar"

// opening is how many lines of a text its story is lit by.
const opening = 5

// Lens is how bright the words of a story shine that has these texts: in full where a line opens one, by half in its
// second line, by a third in the third, and brighter the more of them say it.
func (w *Web) Lens(of ...Text) Lens {
	out := Lens{}
	for _, t := range of {
		for i, line := range t[:min(opening, len(t))] {
			had := map[Word]bool{}
			for _, word := range grammar.Words(line) {
				if u, ok := w.Find(word); ok && !had[u] {
					had[u] = true
					out[u] += 1 / float64((i+1)*len(of))
				}
			}
		}
	}
	return out
}
