package lens

import (
	"cmp"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/gather"
)

// Picture is a part of one of the two spaces as light goes through it, for the window to draw: its
// words, each at its place, the nearer the more they are told together, and how bright each is at
// each beat. The first is the lens, before anything is told.
type Picture struct {
	Words []Spot `json:"words"`
	// Ties join words that are told together, by their places in Words, and say how strongly, to 1.
	Ties []Tie `json:"ties"`
	// Bubbles are the bubbles words of the picture lie in together, the largest first. One may lie inside
	// another or cross it.
	Bubbles [][]int `json:"bubbles"`
	// Glow is how bright each word is at each beat, from 0 to 100.
	Glow [][]int `json:"glow"`
	// Ways are the connections the light went over at each beat, the first none.
	Ways [][]Went `json:"ways"`
}

// Went is light that went from the word at A to the one at B, by their places in Words. Light is how much of it
// arrived, from 0 to 100, and Held says the connection held, so B was told.
type Went struct {
	A     int  `json:"a"`
	B     int  `json:"b"`
	Light int  `json:"light"`
	Held  bool `json:"held,omitempty"`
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
	drawn = 120
	tied  = 2
)

// percent is a share as a whole number, for the window.
func percent(x float64) int { return int(math.Round(100 * max(0, min(1, x)))) }

// Draw is the information space round a story that was told.
func (w *Web) Draw(lens Lens, told []Said) Picture {
	light := map[uint32]float64{}
	for u, x := range lens {
		if int(u) < len(w.says) && !w.small[u] && spoken(w.space.Spelled(bubbles.Word(u))) {
			light[u] = float64(x) * math.Sqrt(float64(w.says[u]))
		}
	}
	top := 0.0
	for _, x := range light {
		top = max(top, x)
	}
	// What the light finds round the story is there too, darker.
	t := w.begin(lens, &Behavior{})
	for _, l := range t.open {
		for _, u := range w.lines[l].words {
			if !w.small[u] && w.says[u] > 0 {
				light[u] = max(light[u], .5*float64(t.light[l])*math.Sqrt(float64(w.says[u])))
			}
		}
	}
	// And every word the light went to.
	beats := w.beats(told)
	for _, b := range beats {
		if u, ok := w.find(b.Answer); ok {
			light[uint32(u)] += 1000
		}
	}
	words := most(light, drawn)
	pic := Picture{Words: []Spot{}, Ties: []Tie{}, Bubbles: [][]int{}, Glow: make([][]int, len(beats)+1), Ways: make([][]Went, len(beats)+1)}
	at, of := map[string]int{}, map[uint32]int{}
	for i, u := range words {
		of[u] = i
		spelled := w.space.Spelled(bubbles.Word(u))
		at[spelled] = i
		pic.Words = append(pic.Words, Spot{Word: spelled, Own: lens[u] > 0})
	}
	// The light a word has is the lens until its line is over, and what came to it while the line is told.
	spent := make([]bool, len(words))
	now := map[int]int{}
	for k := range pic.Glow {
		pic.Glow[k], pic.Ways[k] = make([]int, len(words)), []Went{}
		if k > 0 {
			b := beats[k-1]
			to, drawn := at[strings.ToLower(b.Answer)]
			switch {
			case b.Slot == "":
				if k > 1 {
					for _, p := range told[beats[k-2].Line].Places {
						if i, ok := at[w.space.Spelled(p.Word())]; ok {
							spent[i] = true
						}
					}
				}
				clear(now)
				if drawn {
					now[to] = 100
				}
			case drawn:
				now[to] = b.Light
				if from, ok := at[b.Of]; ok && from != to {
					pic.Ways[k] = append(pic.Ways[k], Went{from, to, b.Light, true})
				}
			}
			if k == len(beats) || beats[k].Slot == "" {
				// The line is over: what stood open still was too faint for the light to get there.
				for _, o := range told[b.Line].Open {
					from, ok := at[o.Of]
					if to, drawn := at[o.Answer]; ok && drawn && from != to {
						pic.Ways[k] = append(pic.Ways[k], Went{from, to, percent(o.Light), false})
					}
				}
			}
		}
		for i, u := range words {
			if !spent[i] && !w.small[u] {
				pic.Glow[k][i] = percent(.6 * float64(lens[u]) * math.Sqrt(float64(w.says[u])) / (top + 1e-9))
			}
			pic.Glow[k][i] = max(pic.Glow[k][i], now[i])
		}
	}
	near := make([][]float64, len(words))
	for i := range near {
		near[i] = make([]float64, len(words))
	}
	for i, u := range words {
		for _, l := range w.in[u] {
			for _, v := range w.lines[l].words {
				if j, ok := of[v]; ok && j != i {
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
	with := make([]bubbles.Word, len(words))
	for i, u := range words {
		with[i] = bubbles.Word(u)
	}
	pic.Bubbles = round(w.gathered, with)
	pic.hold(near)
	pic.lay(near, func(i int) float64 { return float64(lens[words[i]]) })
	return pic
}

// hold draws the words of each bubble nearer to each other.
func (p *Picture) hold(near [][]float64) {
	for _, b := range p.Bubbles {
		for _, i := range b {
			for _, j := range b {
				if i != j {
					near[i][j] += holds / float64(len(b))
				}
			}
		}
	}
}

// holds is how strongly a bubble draws its words together, shared among them.
const holds = 6

// round is the bubbles at every zoom that hold words of the picture, by their places in it. One that holds two
// of them or nearly all says nothing, nor does one that holds the same as a closer one.
func round(g *gather.Gathered, words []bubbles.Word) [][]int {
	out := [][]int{}
	for z := range gather.Zooms {
		in := map[gather.Bubble][]int{}
		for i, u := range words {
			if b := g.Among(u, words, z); b != gather.None {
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
	strongest := 1e-9
	for i := range near {
		strongest = max(strongest, slices.Max(near[i]))
	}
	for i := range n {
		for j := range i {
			if pull[i][j] > .25 {
				p.Ties = append(p.Ties, Tie{i, j, math.Round(100*max(near[i][j], near[j][i])/strongest) / 100})
			}
		}
	}
	slices.SortStableFunc(p.Ties, func(a, b Tie) int { return cmp.Compare(b.Strong, a.Strong) })
	p.Ties = p.Ties[:min(len(p.Ties), tied*n)]
}
