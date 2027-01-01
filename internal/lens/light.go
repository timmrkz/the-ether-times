package lens

import (
	"ethertimes/internal/bubbles"
)

// Step is one line the light told.
type Step struct {
	bubbles.Telling
	// Chance is how sure the light was of it, of all lines it could have gone on with, and Left how
	// much light there was before it, against the first.
	Chance, Left float64
}

// longest is the most steps a telling takes, far over what it ever learned, so a mistake in what
// was learned ends too.
const longest = 24

// Shine tells the story of lens: each step is the line the most speaks for, and it is over once it
// is likelier to have ended than not.
func (w *Web) Shine(lens Lens, by Weights) []Step {
	t := w.begin(lens, by.behavior)
	var out []Step
	goes := 1.0
	for len(out) < longest {
		lines, of := t.choice()
		if len(lines) == 0 {
			break
		}
		chances := by.Chances(of)
		goes *= 1 - chances[len(chances)-1]
		if goes < .5 && len(out) > 0 {
			break
		}
		best := 0
		for i := range lines {
			if chances[i] > chances[best] {
				best = i
			}
		}
		out = append(out, Step{Telling: w.lines[lines[best]].Telling, Chance: chances[best], Left: t.left() / (t.first + 1e-9)})
		t.tell(lines[best])
	}
	return out
}

// Blurb is the first blurb: what the light told, in its order, each line with what shines in it and
// without what stays dark.
func (w *Web) Blurb(lens Lens, steps []Step, by Weights, written func(bubbles.Telling) string) []string {
	had := map[uint32]bool{}
	var out []string
	for _, s := range steps {
		if said := cut(written(s.Telling), w.on(lens, had), by.cuts, by.least); said != "" {
			out = append(out, said)
		}
		for _, p := range s.Places {
			had[uint32(p.Word())] = true
		}
	}
	return out
}

// Headline is the name of the page the light told first from, none where that page has none.
func (w *Web) Headline(steps []Step) (bubbles.Telling, bool) {
	for _, s := range steps {
		for _, l := range w.in[s.Places[0].Word()] {
			if at := &w.lines[l]; at.Of == s.Of && at.Line == s.Line {
				if first := w.pages[at.page].first; w.title(first) {
					return w.lines[first].Telling, true
				}
			}
		}
		break
	}
	return bubbles.Telling{}, false
}
