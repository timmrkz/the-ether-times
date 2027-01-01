package lens

import (
	"slices"
	"time"
)

// enough is when a story has more to tell. Light is how much of the lens has to fall on a page, beside the brightest
// line, for the page to tell the same story, learned from the pages that came in: how bright the opening of a page
// makes the rest of it, and how bright the brightest page of other days. One line alone says little of it, since among
// so many lines some of other news are bright by chance. Fresh is how much of a line has to be untold, learned from the
// stories the user sent.
type enough struct{ light, fresh float64 }

// oneIn is how few of the steps of the stories sent say less that is new than what still counts: one in ten, since a
// few of them stand on a line that hardly says what the user wrote.
const oneIn = 10

// leastSteps is how many steps or pages have to be seen before they say what is enough.
const leastSteps = 20

// halfOther is how much fainter a page may be where the line itself is bright, as on one of many short news.
const halfOther = .25

// unlearned is what is enough before anything was learned.
var unlearned = enough{.2, .5}

// opening is how many lines of a page stand for a story's own, and apart how far another page is from it to tell
// other news.
const (
	opening = 3
	apart   = 5 * 24 * time.Hour
)

// lenses is how many pages are laid over the web to learn what is of one story.
const lenses = 120

// enough learns it, from the stories sent in from and the pages of w.
func (w *Web) enough(from []Example) enough {
	out := unlearned
	var fresh []float64
	for _, e := range from {
		if !e.ended {
			continue
		}
		t := w.begin(e.lens, &Behavior{})
		for i, l := range e.told {
			if i > 0 {
				fresh = append(fresh, t.fresh(l))
			}
			t.tell(l)
		}
	}
	if len(fresh) >= leastSteps {
		slices.Sort(fresh)
		out.fresh = fresh[len(fresh)/oneIn]
	}
	every := max(1, len(w.pages)/lenses)
	own, other := make([]float64, len(w.pages)/every), make([]float64, len(w.pages)/every)
	side(len(own), func(i int) { own[i], other[i] = w.opened(w.pages[i*every]) })
	// A page with nothing after its opening says nothing of it.
	own, other = slices.DeleteFunc(own, none), slices.DeleteFunc(other, none)
	if len(own) >= leastSteps && len(other) >= leastSteps {
		out.light = between(own, other)
	}
	return out
}

func none(x float64) bool { return x == 0 }

// opened is the light the opening of p throws on the rest of p, and on the brightest page of other days.
func (w *Web) opened(p page) (own, other float64) {
	if p.end < p.first+2*opening {
		return 0, 0
	}
	lens := Lens{}
	for l := p.first; l < p.first+opening; l++ {
		for _, u := range w.lines[l].words {
			if l == p.first {
				lens[u] = 1
			} else {
				lens[u] = min(1, lens[u]+.5)
			}
		}
	}
	light := w.through(lens)
	w.tellable(light)
	scale(light)
	day := w.lines[p.first].Day
	for _, q := range w.pages {
		if w.lines[q.first].Day.Sub(day).Abs() >= apart {
			other = max(other, lightOn(light, q))
		}
	}
	return lightOn(light, page{p.first + opening, p.end}), other
}

// tellable takes the lines out of light that are no step of a story: the name of a page is a headline, and what a site
// says everywhere is no news.
func (w *Web) tellable(light map[uint32]float32) {
	for l := range light {
		if w.title(l) || w.lines[l].worn {
			delete(light, l)
		}
	}
}

// lightOn is how bright p is: its second and third brightest lines, since one alone may be bright by chance, as in a
// page of many short news.
func lightOn(light map[uint32]float32, p page) float64 {
	var most [3]float32
	for l := p.first; l < p.end; l++ {
		x := light[l]
		for i := range most {
			if x > most[i] {
				x, most[i] = most[i], x
			}
		}
	}
	return float64(most[1]+most[2]) / 2
}

// between is the light under which as large a share of own lies as of other lies over it.
func between(own, other []float64) float64 {
	slices.Sort(own)
	slices.Sort(other)
	for i, x := range own {
		under, _ := slices.BinarySearch(other, x)
		if float64(i)/float64(len(own)) >= 1-float64(under)/float64(len(other)) {
			return x
		}
	}
	return own[len(own)-1]
}

// goesOn says o, with that much of the light of the line that opened the story, is of the story and says something not
// told yet. A faint one goes on where its page is of the story, and a brighter one where its page is half of other news.
func (s *speaker) goesOn(o own, light float64, by enough) bool {
	least := by.light
	if light >= faded {
		least *= halfOther
	}
	return s.unsaid(o.words) >= by.fresh && slices.ContainsFunc(o.in, func(in standing) bool {
		return lightOn(s.t.light, s.w.pages[s.w.lines[s.lines[in.line].line].page]) >= least
	})
}

// unsaid is the share of what words say that was not told.
func (s *speaker) unsaid(words []string) float64 {
	left, all := 0.0, 0.0
	for _, u := range words {
		if at, ok := s.w.find(u); ok {
			x := float64(s.w.says[at])
			all += x
			if !s.t.said[uint32(at)] {
				left += x
			}
		}
	}
	return left / (all + 1e-9)
}
