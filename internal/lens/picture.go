package lens

import (
	"cmp"
	"maps"
	"math"
	"math/rand/v2"
	"slices"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/gather"
)

// Picture is a part of one of the two spaces as light goes through it, for the window to draw: its
// words, each at its place, the nearer the more they are told together, and how bright each is at
// each step. The first step is the lens, before anything is told.
type Picture struct {
	Words []Spot `json:"words"`
	// Ties join words that are told together, by their places in Words, and say how strongly, to 1.
	Ties []Tie `json:"ties"`
	// Bubbles are the bubbles words of the picture lie in together, the largest first. One may lie inside
	// another or cross it.
	Bubbles [][]int `json:"bubbles"`
	// Glow is how bright each word is at each step, from 0 to 100.
	Glow [][]int `json:"glow"`
}

// Spot is a word at its place, from -1 to 1 each way. Own says it is the story's.
type Spot struct {
	Word string  `json:"word"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Own  bool    `json:"own,omitempty"`
}

// Tie joins two words.
type Tie struct {
	A      int     `json:"a"`
	B      int     `json:"b"`
	Strong float64 `json:"strong"`
}

// drawn is how many words a picture has at the most, and tied how many ties for each.
const (
	drawn = 110
	tied  = 2
)

// Draw is the information space round a story that was told in steps, each the words it said.
func (w *Web) Draw(lens Lens, steps [][]bubbles.Place) Picture {
	light := map[uint32]float64{}
	add := func(u uint32, x float64) {
		if !w.small[u] && w.says[u] > 0 && spoken(w.space.Spelled(bubbles.Word(u))) {
			light[u] = max(light[u], x*math.Sqrt(float64(w.says[u])))
		}
	}
	for u, x := range lens {
		if int(u) < len(w.says) {
			add(u, float64(x))
		}
	}
	// What the light finds round the story is there too, darker.
	t := w.begin(lens, &Behavior{})
	for _, l := range t.open {
		for _, u := range w.lines[l].words {
			add(u, .5*float64(t.light[l]))
		}
	}
	for _, s := range steps {
		for _, p := range s {
			add(uint32(p.Word()), 2)
		}
	}
	words := most(light, drawn)
	pic := Picture{Words: []Spot{}, Ties: []Tie{}, Bubbles: [][]int{}, Glow: make([][]int, len(steps)+1)}
	top := 0.0
	for _, u := range words {
		top = max(top, math.Sqrt(float64(w.says[u])))
	}
	at := map[uint32]int{}
	for i, u := range words {
		at[u] = i
		pic.Words = append(pic.Words, Spot{Word: w.space.Spelled(bubbles.Word(u)), Own: lens[u] > 0})
	}
	// The light a word has: the lens, until it is told, which spends it, and bright while it is told.
	spentAt := map[uint32]int{}
	for k := range pic.Glow {
		now := map[uint32]bool{}
		if k > 0 {
			for _, p := range steps[k-1] {
				now[uint32(p.Word())] = true
			}
		}
		pic.Glow[k] = make([]int, len(words))
		for i, u := range words {
			x := .75 * float64(lens[u]) * math.Sqrt(float64(w.says[u])) / top
			if was, ok := spentAt[u]; ok {
				x *= math.Pow(.5, float64(k-was))
			}
			if now[u] {
				x = 1
				spentAt[u] = k
			}
			pic.Glow[k][i] = int(math.Round(100 * x))
		}
	}
	near := make([][]float64, len(words))
	for i := range near {
		near[i] = make([]float64, len(words))
	}
	for i, u := range words {
		for _, l := range w.in[u] {
			for _, v := range w.lines[l].words {
				if j, ok := at[v]; ok && j != i {
					near[i][j]++
				}
			}
		}
	}
	for i, u := range words {
		for j, v := range words {
			near[i][j] /= math.Sqrt(float64(len(w.in[u]) * len(w.in[v])))
		}
	}
	pic.Bubbles = w.round(words)
	for _, b := range pic.Bubbles {
		for _, i := range b {
			for _, j := range b {
				if i != j {
					near[i][j] += holds / float64(len(b))
				}
			}
		}
	}
	pic.lay(near, func(i int) float64 { return float64(lens[words[i]]) })
	return pic
}

// holds is how strongly a bubble draws its words together, shared among them.
const holds = 6

// round is the bubbles at every zoom that hold words of the picture, by their places in it. One that holds two
// of them or nearly all says nothing, nor does one that holds the same as a closer one.
func (w *Web) round(words []uint32) [][]int {
	with := make([]bubbles.Word, len(words))
	for i, u := range words {
		with[i] = bubbles.Word(u)
	}
	out := [][]int{}
	for z := range gather.Zooms {
		in := map[gather.Bubble][]int{}
		for i, u := range with {
			if b := w.gathered.Among(u, with, z); b != gather.None {
				in[b] = append(in[b], i)
			}
		}
		for _, b := range slices.Sorted(maps.Keys(in)) {
			if held := in[b]; len(held) >= 3 && len(held) <= len(words)*2/3 && !slices.ContainsFunc(out, func(was []int) bool { return slices.Equal(was, held) }) {
				out = append(out, held)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b []int) int { return cmp.Compare(len(b), len(a)) })
	return out
}

// Draw is the space of behavior as the steps went through it: what each did, and what leads to what.
func (by Weights) Draw(w *Web, steps [][]bubbles.Place) Picture {
	b := by.behavior
	light := map[string]float64{}
	for k := range b.at {
		for u, n := range b.at[k] {
			light[u] = max(light[u], n/(b.steps[k]+1))
		}
	}
	does := make([][]string, len(steps))
	for i, s := range steps {
		for _, p := range s {
			u := uint32(p.Word())
			spelled := w.space.Spelled(p.Word())
			if digit(spelled) {
				spelled = number
			} else if int(u) >= len(w.small) || !w.small[u] {
				continue
			}
			does[i] = append(does[i], spelled)
			light[spelled] = max(light[spelled], 1)
		}
	}
	for u := range light {
		if !spoken(u) {
			delete(light, u)
		}
	}
	words := most(light, 60)
	pic := Picture{Words: []Spot{}, Ties: []Tie{}, Bubbles: [][]int{}, Glow: make([][]int, len(steps)+1)}
	for _, u := range words {
		if u == number {
			u = "a number"
		}
		pic.Words = append(pic.Words, Spot{Word: u})
	}
	for k := range pic.Glow {
		pic.Glow[k] = make([]int, len(words))
		for i, u := range words {
			x := 0.0
			for back := 0; back < 3 && k-1-back >= 0; back++ {
				if slices.Contains(does[k-1-back], u) {
					x = math.Pow(.4, float64(back))
					break
				}
			}
			pic.Glow[k][i] = int(math.Round(100 * x))
		}
	}
	near := make([][]float64, len(words))
	for i, u := range words {
		near[i] = make([]float64, len(words))
		for j, v := range words {
			if i != j {
				near[i][j] = (b.after[u][v] + b.after[v][u]) / math.Sqrt((b.froms[u]+5)*(b.froms[v]+5))
			}
		}
	}
	pic.lay(near, func(int) float64 { return .5 })
	return pic
}

// most is the n of light with the most, the brightest first.
func most[K cmp.Ordered](light map[K]float64, n int) []K {
	out := make([]K, 0, len(light))
	for u := range light {
		out = append(out, u)
	}
	slices.SortFunc(out, func(a, b K) int { return cmp.Or(cmp.Compare(light[b], light[a]), cmp.Compare(a, b)) })
	return out[:min(n, len(out))]
}

// lay gives each word its place: words near each other pull, all push, and those of the story, which
// inside says from 0 to 1, go to the middle. The same words always lie the same.
func (p *Picture) lay(near [][]float64, inside func(int) float64) {
	n := len(p.Words)
	r := rand.New(rand.NewPCG(4, 4)) //nolint:gosec // where a word starts, no secret.
	x, y, sum := make([]float64, n), make([]float64, n), make([]float64, n)
	pull := make([][]float64, n)
	for i := range pull {
		pull[i] = make([]float64, n)
		top := slices.Max(append([]float64{1e-9}, near[i]...))
		for j := range pull[i] {
			pull[i][j] = near[i][j] / top
		}
	}
	for i := range pull {
		for j := range i {
			both := max(pull[i][j], pull[j][i])
			pull[i][j], pull[j][i] = both, both
		}
		at, far := r.Float64()*2*math.Pi, 1-.6*inside(i)
		x[i], y[i] = far*math.Cos(at), far*math.Sin(at)
	}
	for i := range pull {
		for j := range pull[i] {
			sum[i] += pull[i][j]
		}
	}
	const turns = 260
	for turn := range turns {
		dx, dy := make([]float64, n), make([]float64, n)
		for i := range n {
			for j := range n {
				if i == j {
					continue
				}
				ax, ay := x[i]-x[j], y[i]-y[j]
				push := .25 / float64(n) / (ax*ax + ay*ay + 1e-4)
				in := .035 * pull[i][j] / math.Sqrt(sum[i]+1)
				dx[i] += ax * (push - in)
				dy[i] += ay * (push - in)
			}
			far := math.Hypot(x[i], y[i]) + 1e-6
			out := .1 * (1.03 - .75*inside(i) - far) / far
			dx[i] += x[i] * out
			dy[i] += y[i] * out
		}
		slow := 1 - .7*float64(turn)/turns
		for i := range n {
			x[i] += slow * max(-.06, min(.06, dx[i]))
			y[i] += slow * max(-.06, min(.06, dy[i]))
		}
	}
	far := 1e-9
	for i := range n {
		far = max(far, math.Abs(x[i]), math.Abs(y[i]))
	}
	for i := range n {
		p.Words[i].X, p.Words[i].Y = math.Round(1000*x[i]/far)/1000, math.Round(1000*y[i]/far)/1000
	}
	p.Ties = []Tie{}
	for i := range n {
		for j := range i {
			if pull[i][j] > .25 {
				p.Ties = append(p.Ties, Tie{i, j, math.Round(100*pull[i][j]) / 100})
			}
		}
	}
	slices.SortStableFunc(p.Ties, func(a, b Tie) int { return cmp.Compare(b.Strong, a.Strong) })
	p.Ties = p.Ties[:min(len(p.Ties), tied*n)]
}
