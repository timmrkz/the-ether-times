package lens

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"
)

// enough is when a story has more to tell. Light is how bright the bubble of a line and that of the story have to shine on
// each other for the line to be of the story, learned from what came in: how bright the bubble of three lines said after
// each other is on what goes on with them, and on the brightest of other days. Fresh is how much of a line has to be
// untold, and gives how much light it has to bring beside the line that opened the story, both learned from the stories
// the user sent: with less the light of the story is used up, and it is over. Long is how many words a story has that is
// as long as nearly all they sent, and 0 while none says so.
type enough struct {
	light, fresh, gives float64
	long                int
}

// oneIn is how few of the steps of the stories sent say less that is new than what still counts: one in ten, since a
// few of them stand on a line that hardly says what the user wrote.
const oneIn = 10

// leastSteps is how many steps or openings have to be seen before they say what is enough.
const leastSteps = 20

// unlearned is what is enough before anything was learned.
var unlearned = enough{.235, .5, .3, 0}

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
func (w *Web) enough(ctx context.Context, from []Example) enough {
	out := unlearned
	var fresh, gives []float64
	var long []int
	for _, e := range from {
		if !e.ended {
			continue
		}
		long = append(long, e.words)
		t := w.begin(e.lens, &Behavior{})
		for i, l := range e.told {
			if i > 0 {
				fresh = append(fresh, t.fresh(l))
				gives = append(gives, w.gives(e.lens, w.lines[l].words)/(w.gives(e.lens, w.lines[e.told[0]].words)+1e-9))
			}
			t.tell(l)
		}
	}
	if len(fresh) >= leastSteps {
		slices.Sort(fresh)
		slices.Sort(gives)
		slices.Sort(long)
		out.long = long[len(long)-1-len(long)/oneIn]
		out.fresh, out.gives = fresh[len(fresh)/oneIn], gives[len(gives)/oneIn]
	}
	every := max(1, len(w.pages)/lenses)
	own, other := make([]float64, len(w.pages)/every), make([]float64, len(w.pages)/every)
	side(ctx, len(own), func(i int) { own[i], other[i] = w.opened(w.pages[i*every]) })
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
	light, belongs := w.through(lens), w.belonging(lens)
	w.tellable(light)
	day := w.lines[p.first].Day
	n := 0
	for _, l := range brightest(light, openMost) {
		if w.lines[l].Day.Sub(day).Abs() >= apart && n < tried {
			other, n = max(other, belongs(l)), n+1
		}
	}
	every := max(1, int(p.end-p.first-opening)/tried)
	n = 0
	for l := p.first + opening; l < p.end && n < tried; l += uint32(every) {
		own, n = own+belongs(l), n+1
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

// gives is how much of the light of lens lies on words, each as bright as it is rare.
func (w *Web) gives(lens Lens, words []uint32) float64 {
	all := 0.0
	for _, u := range words {
		all += float64(lens[u]) * math.Sqrt(float64(w.says[u]))
	}
	return all
}

// goesOn says o says something not told yet, and brings enough light beside what the line that opened the story did.
func (s *speaker) goesOn(o own, opened float64, by enough) bool {
	return s.unsaid(o.words) >= by.fresh && s.gives(o) >= by.gives*opened
}

// gives is how much of the story's light o brings.
func (s *speaker) gives(o own) float64 {
	var words []uint32
	for _, word := range o.words {
		if u, ok := s.w.find(word); ok {
			words = append(words, uint32(u))
		}
	}
	slices.Sort(words)
	return s.w.gives(s.lens, slices.Compact(words))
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
