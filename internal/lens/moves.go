package lens

import (
	"math"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/gather"
)

// Beat is one step of a telling: the light fell on the act Answer, where Slot is "", or a question was asked and
// answered. Line is which line it tells. Move is which kind of step through the information it was, by its place in
// Kinds, below zero for the first.
type Beat struct {
	Line int `json:"line"`
	// Asks is the question the whole line answers, where the light fell on its act in the story of a number.
	Asks   string    `json:"asks,omitempty"`
	Slot   string    `json:"slot,omitempty"`
	Of     string    `json:"of,omitempty"`
	Answer string    `json:"answer"`
	Light  int       `json:"light"`
	Pages  int       `json:"pages,omitempty"`
	Others []string  `json:"others,omitempty"`
	Open   []Waiting `json:"open,omitempty"`
	Move   int       `json:"move"`
}

// Waiting is a question that stood open at a beat, the one asked first.
type Waiting struct {
	Slot  string `json:"slot"`
	Of    string `json:"of"`
	Light int    `json:"light"`
}

// Kinds is the behavior space: the few kinds of steps light goes through the information by. They hold no word. They
// were found among the steps of sent briefs by seven numbers each, and named by hand. They only show what kind of step
// was taken, and choose none yet, but for the last, the loop, see goesOn.
var Kinds = []string{"go deeper", "come back", "jump to a new line", "go out", "take a beaten path", "step to the next of its kind", "look again"}

// lookAgain is the kind of laying the lens on what is not told yet, which is no step from a word to another.
const lookAgain = 6

// Follows is how often each kind follows each in sent briefs, in percent.
var Follows = [][]int{{25, 4, 7, 45, 8, 11}, {30, 14, 7, 28, 14, 6}, {39, 12, 0, 41, 4, 3}, {31, 5, 7, 32, 16, 9}, {27, 5, 17, 14, 29, 8}, {18, 6, 16, 31, 12, 17}, {0, 0, 0, 0, 0, 0}}

// The middle of each kind, and the mean and the spread its numbers are measured by: whether the word was told before,
// how alike both words are, how much nearer it is to the story, how much rarer, how many pages join the two, whether
// a line starts, and how deep in it.
var (
	middles = [][7]float64{
		{-.26, -.30, .67, .85, -.40, -.30, -.09}, {3.89, .04, .37, .14, .11, -.30, .20}, {-.10, -.20, -1.07, -.51, -.70, 3.30, -1.61},
		{-.26, -.31, -.43, -.75, -.31, -.30, .08}, {-.26, -.12, .12, .19, 1.86, -.30, .55}, {-.25, 2.23, .02, .16, .32, -.30, .52},
	}
	mean   = [7]float64{.062, .088, -.014, -.034, 1.132, .084, 2.022}
	spread = [7]float64{.241, .161, .171, .289, 1.494, .277, 1.259}
)

// Beats is the steps told was made in, one after another.
func (w *Web) Beats(lens Lens, told []Said) []Beat {
	out := w.beats(told)
	before := map[string]bool{}
	deep := map[string]int{}
	for i := range out {
		b := &out[i]
		if b.Slot == "" {
			b.Move = -1
			if i > 0 {
				b.Move = 2
			}
			if told[b.Line].Again {
				b.Move = lookAgain
			}
			deep = map[string]int{b.Answer: 0}
		} else {
			deep[b.Answer] = deep[b.Of] + 1
			b.Move = w.move(lens, b.Of, b.Answer, before[b.Answer], deep[b.Answer])
		}
		if i+1 < len(out) && out[i+1].Line != b.Line {
			for _, a := range out[:i+1] {
				before[a.Answer] = true
			}
		}
	}
	return out
}

func (w *Web) beats(told []Said) []Beat {
	out := []Beat{}
	for i, s := range told {
		out = append(out, Beat{Line: i, Asks: s.Asks, Answer: s.Act, Light: 100, Pages: pagesOf(s.From)})
		for _, a := range s.Asked {
			b := Beat{Line: i, Slot: a.Slot, Of: a.Of, Answer: a.Answer, Light: percent(a.Light), Pages: a.Pages, Others: a.Others}
			for _, o := range a.Open {
				b.Open = append(b.Open, Waiting{o.Slot, o.Of, percent(o.Light)})
			}
			out = append(out, b)
		}
	}
	return out
}

func pagesOf(from []bubbles.Telling) int {
	on := map[string]bool{}
	for _, t := range from {
		on[t.Of] = true
	}
	return len(on)
}

// move is the kind whose middle a step from one word to another lies nearest to.
func (w *Web) move(lens Lens, from, to string, before bool, deep int) int {
	x := [7]float64{6: float64(min(6, deep))}
	if before {
		x[0] = 1
	}
	u, ok := w.find(from)
	v, has := w.find(to)
	if ok && has {
		// Two words in one of the smallest bubbles are of a kind.
		if b := w.gathered.Among(u, []bubbles.Word{v}, 0); b != gather.None && b == w.gathered.Among(v, []bubbles.Word{u}, 0) {
			x[1] = .45
		}
		x[2] = .5 * (float64(lens[uint32(v)]) - float64(lens[uint32(u)]))
		rarest := 2 * math.Log(float64(len(w.pages)+1))
		x[3] = (math.Sqrt(float64(w.says[v])) - math.Sqrt(float64(w.says[u]))) / rarest * 2
		x[4] = math.Log1p(float64(w.joined(uint32(u), uint32(v))))
	}
	best, near := 0, math.Inf(1)
	for k, m := range middles {
		far := 0.0
		for i := range x {
			d := (x[i]-mean[i])/spread[i] - m[i]
			far += d * d
		}
		if far < near {
			best, near = k, far
		}
	}
	return best
}

// joined is on how many pages u and v stand in one line.
func (w *Web) joined(u, v uint32) int {
	a, b := w.in[u], w.in[v]
	on := map[uint32]bool{}
	for len(a) > 0 && len(b) > 0 {
		switch {
		case a[0] < b[0]:
			a = a[1:]
		case a[0] > b[0]:
			b = b[1:]
		default:
			on[w.lines[a[0]].page] = true
			a, b = a[1:], b[1:]
		}
	}
	return len(on)
}
