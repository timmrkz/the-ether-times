package lens

import (
	"cmp"
	"slices"
	"time"
)

// enough is when a story has more to tell. Light is how much of the lens has to fall on what a line is connected to, beside
// the brightest line, for it to be of the story, learned from what came in: how bright three lines said after each other
// make what goes on with them, and how bright the brightest of other days. A line by itself says little of it, since
// among so many some of other news are bright by chance. Fresh is how much of a line has to be untold, learned from the
// stories the user sent.
type enough struct{ light, fresh float64 }

// oneIn is how few of the steps of the stories sent say less that is new than what still counts: one in ten, since a
// few of them stand on a line that hardly says what the user wrote.
const oneIn = 10

// leastSteps is how many steps or openings have to be seen before they say what is enough.
const leastSteps = 20

// halfOther is how much fainter what a line is connected to may be where the line itself is bright, as among many short news.
const halfOther = .25

// unlearned is what is enough before anything was learned.
var unlearned = enough{.2, .5}

// opening is how many lines of a page stand for a story's own, and apart how far another page is from it to tell
// other news.
const (
	opening = 3
	apart   = 5 * 24 * time.Hour
)

// tried is how many lines of each side are asked about.
const tried = 4

// lenses is how many openings are laid over the web to learn what is of one story.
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
	n := 0
	for _, l := range brightest(light, openMost) {
		if w.lines[l].Day.Sub(day).Abs() >= apart && n < tried {
			other, n = max(other, w.round(light, l)), n+1
		}
	}
	every := max(1, int(p.end-p.first-opening)/tried)
	n = 0
	for l := p.first + opening; l < p.end && n < tried; l += uint32(every) {
		own, n = own+w.round(light, l), n+1
	}
	return own / float64(max(n, 1)), other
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

// A line is connected to those that say the same of the same, wherever they stand, and to those said right before and
// after it: nearby on either side of it, and alikes.
const (
	nearby = 2
	alikes = 8
)

// beside is the lines said right before and after l, in the words of one telling.
func (w *Web) beside(l uint32) []uint32 {
	var out []uint32
	for x := max(int(l)-nearby, 0); x <= min(int(l)+nearby, len(w.lines)-1); x++ {
		if x := uint32(x); x != l && w.lines[x].page == w.lines[l].page {
			out = append(out, x)
		}
	}
	return out
}

// ties is the lines l is connected to. What is nearly the same line, a copy of it, is none.
func (w *Web) ties(l uint32) []uint32 {
	words := slices.Clone(w.lines[l].words)
	slices.SortFunc(words, func(a, b uint32) int { return cmp.Or(cmp.Compare(w.says[b], w.says[a]), cmp.Compare(a, b)) })
	// The words that say the most are in few lines, so the lines that share the most with l are among theirs.
	had := map[uint32]int{}
	seen := 0
	for _, u := range words {
		if seen += len(w.in[u]); seen > within || w.says[u] == 0 {
			break
		}
		for _, x := range w.in[u] {
			had[x]++
		}
	}
	like := map[uint32]float32{}
	for x, words := range had {
		// One word alone joins two lines by chance.
		if words > 1 && x != l && !w.title(x) && !w.lines[x].worn {
			if much := w.shared(l, x); much < copied {
				like[x] = float32(much)
			}
		}
	}
	out := brightest(like, alikes)
	for _, x := range w.beside(l) {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// within is how many places of its words are looked at for the lines like a line.
const within = 2000

// copied is how much two lines share that are one line told twice.
const copied = .8

// round is how bright it is round l: the second and third brightest of the lines it is connected to, since one alone may
// be bright by chance.
func (w *Web) round(light map[uint32]float32, l uint32) float64 {
	var most [3]float32
	for _, l := range w.ties(l) {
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
		l := s.lines[in.line].line
		x, ok := s.rounds[l]
		if !ok {
			x = s.w.round(s.t.light, l)
			s.rounds[l] = x
		}
		return x >= least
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
