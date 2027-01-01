// Package gather lets the words of a web gather into bubbles of every size by themselves, by one law and with no
// list of words, no large letters and no language model.
//
//   - A word is as heavy as articles come back to it, more often than chance would bring it
//     back: "the" weighs nothing, the name an article is about weighs much.
//   - Two words are tied as near as they stand in the same lines, less what chance gives,
//     and between heavy words a tie holds more.
//   - A bubble holds while the ties inside it are dense enough. Asking for less density is zooming
//     out: the bubbles of one zoom gather into those of the next, so small ones lie in
//     bigger ones.
//
// The next evening starts from the bubbles of the evening before, so a word stays where it was until
// its ties pull it elsewhere.
//
// One word lies in many bubbles. Without the word, what stands around it falls into lots that hold
// together by themselves, the hacks around Binance and the airdrop around it. Each lot is a side
// of the word, and it is the sides that gather, so Binance is one word in the bubble of the
// hacks and in that of the airdrop.
package gather

import (
	"cmp"
	"fmt"
	"hash/maphash"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"ethertimes/internal/bubbles"
)

// Zooms is how dense the ties of a bubble have to be, from close up to far out. Further out than the
// last, chance joins things. They were chosen on the news of December 2026.
var Zooms = []float64{.06, .02, .006, .002, .0006}

const (
	// told is in how many texts a word has to stand, and tied in how many two words have to
	// stand near each other, before they count.
	told, tied = 3, 2
	// reach is how many steps apart two words can stand and still be near.
	reach = 4
	// shortest is the words of the shortest line that is read.
	shortest = 3
	// strongest is how many of a word's ties its sides are told from, and loose how dense a side has
	// to be.
	strongest, loose = 80, .0003
	// few is how many texts' worth of what all words do stands in for a word told seldom.
	few = 2
)

// Bubble is the number of a bubble at one zoom, good for one Gathered alone.
type Bubble int32

// None is the bubble of a word that lies in none, told too seldom to be tied.
const None Bubble = -1

// Tree says for each place of a line which place it hangs on, below zero for the one the line
// hangs on. Nil for a line it can't say that of, whose words are then as near as they stand.
// It is asked from several goroutines at once.
type Tree func(bubbles.Telling) []int

// Side is one of the lots that what stands around a word falls into.
type Side struct {
	// Hold is how much the word is tied to what is in it, and In the bubble it lies in at each zoom.
	Hold float64
	In   []Bubble
	// Words is what is in it, the most tied first.
	Words []bubbles.Word
}

// Gathered is the bubbles of one evening. It changes no more, so any number may read it.
type Gathered struct {
	spelled []string
	node    map[bubbles.Word]int32
	word    []bubbles.Word
	weight  []float64
	// near is who each node is tied to, by number, and side the side of it each of them stands on,
	// counted from first, below zero for a tie too weak to say.
	near  [][]tie
	side  [][]int32
	first []int32
	// main is the side each node holds to the most, of the node each side is of, in the bubble of each side at each zoom, and words what
	// lies in each bubble, those its ties hold the most first.
	main  []int32
	of    []int32
	in    [][]Bubble
	words [][][]bubbles.Word
}

// Weight is how heavy w is, from 0, told in passing, to 1.
func (g *Gathered) Weight(w bubbles.Word) float64 {
	if n, ok := g.node[w]; ok {
		return g.weight[n]
	}
	return 0
}

// Sides is every side of w, the one it holds to the most first. None for a word told too
// seldom to be tied.
func (g *Gathered) Sides(w bubbles.Word) []Side {
	n, ok := g.node[w]
	if !ok {
		return nil
	}
	out := make([]Side, g.first[n+1]-g.first[n])
	for i := range out {
		for z := range g.in {
			out[i].In = append(out[i].In, g.in[z][int(g.first[n])+i])
		}
	}
	ts := make([]int, len(g.near[n]))
	for k := range ts {
		ts[k] = k
	}
	slices.SortStableFunc(ts, func(x, y int) int { return cmp.Compare(g.near[n][y].hold, g.near[n][x].hold) })
	for _, k := range ts {
		if s := g.side[n][k]; s >= 0 {
			out[s].Hold += g.near[n][k].hold
			out[s].Words = append(out[s].Words, g.word[g.near[n][k].to])
		}
	}
	slices.SortStableFunc(out, func(x, y Side) int { return cmp.Compare(y.Hold, x.Hold) })
	return out
}

// Toward is the bubble the side of w lies in that from stands on, for light that came from there. None
// where the two are not tied, or too weakly to say.
func (g *Gathered) Toward(w, from bubbles.Word, zoom int) Bubble {
	a, ok := g.node[w]
	b, known := g.node[from]
	if !ok || !known {
		return None
	}
	if s := g.sideOf(a, b); s >= 0 {
		return g.in[zoom][g.first[a]+s]
	}
	return None
}

// Stands is the side of w that the words in with stand on, those tied to it the most first. Below zero
// where none of them is tied to it well enough to say.
func (g *Gathered) Stands(w bubbles.Word, with []bubbles.Word) int {
	a, ok := g.node[w]
	if !ok {
		return -1
	}
	hold := make([]float64, g.first[a+1]-g.first[a])
	best := -1
	for _, x := range with {
		b, known := g.node[x]
		if !known || a == b {
			continue
		}
		k, tied := slices.BinarySearchFunc(g.near[a], b, func(t tie, b int32) int { return cmp.Compare(t.to, b) })
		if !tied || g.side[a][k] < 0 {
			continue
		}
		s := int(g.side[a][k])
		hold[s] += g.near[a][k].hold
		if best < 0 || hold[s] > hold[best] {
			best = s
		}
	}
	return best
}

// Among is the bubble at a zoom that the side of w lies in which the words in with stand on, or the one In gives where
// they don't say.
func (g *Gathered) Among(w bubbles.Word, with []bubbles.Word, zoom int) Bubble {
	if s := g.Stands(w, with); s >= 0 {
		return g.in[zoom][int(g.first[g.node[w]])+s]
	}
	return g.In(w, zoom)
}

// sideOf is the side of a that b stands on, counted from 0, or below zero.
func (g *Gathered) sideOf(a, b int32) int32 {
	k, ok := slices.BinarySearchFunc(g.near[a], b, func(t tie, b int32) int { return cmp.Compare(t.to, b) })
	if !ok {
		return -1
	}
	return g.side[a][k]
}

// In is the bubble w lies in at a zoom, by its place in Zooms, with the side it holds to the most.
func (g *Gathered) In(w bubbles.Word, zoom int) Bubble {
	if n, ok := g.node[w]; ok {
		return g.in[zoom][g.main[n]]
	}
	return None
}

// Words is what lies in a bubble, the words that hold on to it the most first. For reading alone.
func (g *Gathered) Words(zoom int, b Bubble) []bubbles.Word {
	if b < 0 || zoom >= len(g.words) || int(b) >= len(g.words[zoom]) {
		return nil
	}
	return g.words[zoom][b]
}

// Bubbles is how many there are at a zoom, those of a single word too.
func (g *Gathered) Bubbles(zoom int) int { return len(g.words[zoom]) }

// Gather works the bubbles out. Tree may be nil, and before is the evening before, or nil. The same
// web and the same evening before give the same bubbles. Lines known says no to are not in them.
func Gather(s *bubbles.Space, known func(bubbles.Telling) bool, tree Tree, before *Gathered) *Gathered {
	r := read(s, known, tree)
	g := &Gathered{spelled: make([]string, len(r.word)), node: r.node, word: r.word, weight: r.weights()}
	for i, w := range r.word {
		g.spelled[i] = s.Spelled(w)
	}
	g.near = r.ties(g.weight)
	then := g.then(before)
	g.fallApart(then)
	g.gather(then)
	return g
}

// lines is the web as it is read here: every word that counts is a node, and a line is its nodes,
// below zero for what doesn't count, like a comma.
type lines struct {
	node map[bubbles.Word]int32
	word []bubbles.Word
	line [][]int32
	text []int32
	on   [][]int32
	// length is how many nodes stand in each text, and stands where each node stands.
	length []float64
	stands [][]stand
}

type stand struct{ line, at int32 }

func read(s *bubbles.Space, known func(bubbles.Telling) bool, tree Tree) *lines {
	var all []bubbles.Telling
	r := &lines{node: map[bubbles.Word]int32{}}
	// A line another text copies word for word says nothing new.
	seen, seed, number := map[uint64]bool{}, maphash.MakeSeed(), map[string]int32{}
	in, last := map[bubbles.Word]int32{}, map[bubbles.Word]int32{}
	for t := range s.All() {
		if len(t.Places) < shortest || !known(t) {
			continue
		}
		var h maphash.Hash
		h.SetSeed(seed)
		for _, p := range t.Places {
			w := p.Word()
			h.Write([]byte{byte(w), byte(w >> 8), byte(w >> 16), byte(w >> 24)})
		}
		if seen[h.Sum64()] {
			continue
		}
		seen[h.Sum64()] = true
		x, ok := number[t.Of]
		if !ok {
			x = int32(len(number))
			number[t.Of] = x
		}
		all, r.text = append(all, t), append(r.text, x)
		for _, p := range t.Places {
			if w := p.Word(); last[w] != x+1 {
				in[w], last[w] = in[w]+1, x+1
			}
		}
	}
	for w, n := range in {
		if n >= told && strings.ContainsFunc(s.Spelled(w), letter) {
			r.word = append(r.word, w)
		}
	}
	slices.Sort(r.word)
	for i, w := range r.word {
		r.node[w] = int32(i)
	}
	r.line, r.on = make([][]int32, len(all)), make([][]int32, len(all))
	r.length, r.stands = make([]float64, len(number)), make([][]stand, len(r.word))
	for i, t := range all {
		r.line[i] = make([]int32, len(t.Places))
		for k, p := range t.Places {
			n, ok := r.node[p.Word()]
			if !ok {
				r.line[i][k] = -1
				continue
			}
			r.line[i][k] = n
			r.length[r.text[i]]++
			r.stands[n] = append(r.stands[n], stand{int32(i), int32(k)})
		}
	}
	if tree != nil {
		each(len(all), func() func(int) {
			return func(i int) {
				if on := tree(all[i]); len(on) == len(all[i].Places) {
					r.on[i] = make([]int32, len(on))
					for k, o := range on {
						r.on[i][k] = int32(o)
					}
				}
			}
		})
	}
	return r
}

func letter(r rune) bool { return r >= 'a' && r <= 'z' }

// weights is how much more often a text comes back to each word than chance would, at the
// word's rate and the text's length.
func (r *lines) weights() []float64 {
	all := 0.
	for _, l := range r.length {
		all += l
	}
	over, open := make([]float64, len(r.word)), make([]float64, len(r.word))
	sumOver, sumOpen := 0., 0.
	for n, stands := range r.stands {
		texts, back, chance := 0., 0., 0.
		for i := 0; i < len(stands); {
			x, k := r.text[stands[i].line], i
			for i < len(stands) && r.text[stands[i].line] == x {
				i++
			}
			texts++
			if i-k > 1 {
				back++
			}
			u := r.length[x] * float64(len(stands)) / all
			q := math.Exp(-u)
			chance += (1 - q - u*q) / max(1-q, 1e-12)
		}
		over[n], open[n] = max(0, back-chance), texts-chance
		sumOver, sumOpen = sumOver+over[n], sumOpen+open[n]
	}
	usual := sumOver / max(sumOpen, 1e-9)
	for n := range over {
		over[n] = (over[n] + few*usual) / (open[n] + few)
	}
	return over
}

// tie leads to a node, or to a bubble once they have gathered.
type tie struct {
	to   int32
	hold float64
}

// ties is what each node is tied to, the same from both ends.
func (r *lines) ties(weight []float64) [][]tie {
	n := len(r.word)
	near, sum := make([][]tie, n), make([]float64, n)
	each(n, func() func(int) {
		hold, texts, last := make([]float64, n), make([]int32, n), make([]int32, n)
		var met []int32
		var w walk
		return func(a int) {
			met = met[:0]
			for _, st := range r.stands[a] {
				line, x := r.line[st.line], r.text[st.line]+1
				for _, s := range w.from(r.on[st.line], len(line), st.at) {
					b := line[s.at]
					if b < 0 || int(b) == a {
						continue
					}
					if hold[b] == 0 {
						met = append(met, b)
					}
					hold[b] += 1 / float64(s.steps)
					if last[b] != x {
						texts[b], last[b] = texts[b]+1, x
					}
				}
			}
			for _, b := range met {
				sum[a] += hold[b]
				if texts[b] >= tied {
					near[a] = append(near[a], tie{b, hold[b]})
				}
				hold[b], texts[b], last[b] = 0, 0, 0
			}
			slices.SortFunc(near[a], func(x, y tie) int { return cmp.Compare(x.to, y.to) })
		}
	})
	all := 0.
	for _, x := range sum {
		all += x
	}
	each(n, func() func(int) {
		return func(a int) {
			kept := near[a][:0]
			for _, t := range near[a] {
				chance := sum[a] * sum[t.to] / all
				if t.hold <= 2*chance {
					continue
				}
				often := math.Sqrt(float64(len(r.stands[a])) * float64(len(r.stands[t.to])))
				kept = append(kept, tie{t.to, min(1, (t.hold-chance)/often) * math.Sqrt(weight[a]*weight[t.to])})
			}
			near[a] = kept
		}
	})
	return near
}

// walk finds the places near one place of a line.
type walk struct {
	out  []step
	seen []bool
	// below is the places that hang on each place, as a chain.
	first, next []int32
}

type step struct{ at, steps int32 }

// from is every place at most reach steps from at, along what hangs on what, or along the row where
// nobody said.
func (w *walk) from(on []int32, n int, at int32) []step {
	w.out = w.out[:0]
	if on == nil {
		for k := max(0, at-reach); k <= min(int32(n)-1, at+reach); k++ {
			if k != at {
				w.out = append(w.out, step{k, max(k-at, at-k)})
			}
		}
		return w.out
	}
	w.seen = append(w.seen[:0], make([]bool, n)...)
	w.first, w.next = append(w.first[:0], make([]int32, n)...), append(w.next[:0], make([]int32, n)...)
	for k, o := range on {
		if o >= 0 && int(o) < n {
			w.next[k], w.first[o] = w.first[o], int32(k)+1
		}
	}
	w.out, w.seen[at] = append(w.out, step{at, 0}), true
	visit := func(k, steps int32) {
		if k >= 0 && int(k) < n && !w.seen[k] {
			w.seen[k] = true
			w.out = append(w.out, step{k, steps})
		}
	}
	for i := 0; i < len(w.out); i++ {
		s := w.out[i]
		if s.steps == reach {
			break
		}
		visit(on[s.at], s.steps+1)
		for k := w.first[s.at]; k > 0; k = w.next[k-1] {
			visit(k-1, s.steps+1)
		}
	}
	return w.out[1:]
}

// each calls what per makes for 0 to n-1 on every core. Each goroutine has one of its own, and no two get
// the same number.
func each(n int, per func() func(int)) {
	const lot = 64
	var next atomic.Int64
	var wg sync.WaitGroup
	// A fault ends the work of the caller, who knows what to do with it, never the app.
	var fault atomic.Value
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			defer func() {
				if was := recover(); was != nil {
					fault.CompareAndSwap(nil, fmt.Sprint(was))
				}
			}()
			do := per()
			for {
				from := int(next.Add(lot)) - lot
				if from >= n {
					return
				}
				for i := from; i < min(n, from+lot); i++ {
					do(i)
				}
			}
		})
	}
	wg.Wait()
	if was := fault.Load(); was != nil {
		panic(was)
	}
}

// one is each on the goroutine that calls it.
func one(n int, per func() func(int)) {
	do := per()
	for i := range n {
		do(i)
	}
}
