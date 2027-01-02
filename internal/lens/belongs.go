package lens

import "math"

// A told line stands in a bubble: its words, and those of what is told right around it, fainter with every step. A story
// is a bubble too, of its own words, each as bright as it is rare. Where the two shine on each other the line is of the
// story, and what only one of them has dims that, so a theft with another name at its middle stays dark.
const (
	// touch is how much of the light goes on from one told line to the next, and touched how many it goes along.
	touch   = .95
	touched = 40
)

// belonging is how bright the bubble of lens and that of a line shine on each other, from 0 to 1, for any line of w.
func (w *Web) belonging(lens Lens) func(l uint32) float64 {
	story := 0.0
	for u, x := range lens {
		story += math.Pow(float64(x)*float64(w.says[u]), 2)
	}
	known := map[uint32]float64{}
	return func(l uint32) float64 {
		if x, ok := known[l]; ok {
			return x
		}
		bubble := map[uint32]float64{}
		p := w.pages[w.lines[l].page]
		for x := max(int(p.first), int(l)-touched); x < min(int(p.end), int(l)+touched+1); x++ {
			much := math.Pow(touch, math.Abs(float64(x-int(l))))
			for _, u := range w.lines[x].words {
				bubble[u] += much * float64(w.says[u])
			}
		}
		both, all := 0.0, 0.0
		for u, x := range bubble {
			both += x * float64(lens[u]) * float64(w.says[u])
			all += x * x
		}
		known[l] = both / (math.Sqrt(all*story) + 1e-9)
		return known[l]
	}
}
