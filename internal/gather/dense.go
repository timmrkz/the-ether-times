package gather

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"ethertimes/internal/bubbles"
)

// then is the evening before in the numbers of this one. A word is known by how it is
// spelled, since a web made again numbers its words anew.
type then struct {
	*Gathered
	// at is each node's number there, below zero for a word new since.
	at []int32
}

func (g *Gathered) then(before *Gathered) *then {
	if before == nil || len(before.in) != len(Zooms) {
		return nil
	}
	known := make(map[string]int32, len(before.spelled))
	for i, s := range before.spelled {
		known[s] = int32(i)
	}
	t := &then{before, make([]int32, len(g.spelled))}
	for i, s := range g.spelled {
		t.at[i] = -1
		if k, ok := known[s]; ok {
			t.at[i] = k
		}
	}
	return t
}

// stood is the side of a that b stood on, as the number of the side there, or below zero.
func (t *then) stood(a, b int32) int32 {
	if t.at[a] < 0 || t.at[b] < 0 {
		return -1
	}
	if s := t.sideOf(t.at[a], t.at[b]); s >= 0 {
		return t.first[t.at[a]] + s
	}
	return -1
}

// fallApart finds the sides of every word: it is taken out, and the words it is tied to the most settle
// by the ties among themselves.
func (g *Gathered) fallApart(t *then) {
	n := len(g.word)
	g.side, g.first = make([][]int32, n), make([]int32, n+1)
	sides := make([]int32, n)
	each(n, func() func(int) {
		place := make([]int32, n)
		return func(a int) {
			ts := g.near[a]
			g.side[a] = make([]int32, len(ts))
			top := make([]int32, len(ts))
			for k := range ts {
				g.side[a][k], top[k] = -1, int32(k)
			}
			if len(top) > strongest {
				slices.SortStableFunc(top, func(x, y int32) int { return cmp.Compare(ts[y].hold, ts[x].hold) })
				top = top[:strongest]
				slices.Sort(top)
			}
			if len(top) == 0 {
				// A word tied to nothing is a bubble of its own.
				sides[a] = 1
				return
			}
			web, size := make([][]tie, len(top)), make([]int, len(top))
			for i, k := range top {
				place[ts[k].to], size[i] = int32(i)+1, 1
			}
			for i, k := range top {
				for _, u := range g.near[ts[k].to] {
					if p := place[u.to]; p > 0 {
						web[i] = append(web[i], tie{p - 1, u.hold})
					}
				}
			}
			var start []int32
			if t != nil {
				start = make([]int32, len(top))
				number := map[int32]int32{}
				for i, k := range top {
					start[i] = int32(i)
					if s := t.stood(int32(a), ts[k].to); s >= 0 {
						if _, ok := number[s]; !ok {
							number[s] = int32(i)
						}
						start[i] = number[s]
					}
				}
			}
			now := make([]int32, len(top))
			for i := range now {
				now[i] = int32(i)
			}
			for {
				to, moved := settle(web, size, loose, start)
				start = nil
				if !moved {
					break
				}
				now, web, size = join(now, web, size, to)
			}
			for i, k := range top {
				g.side[a][k], place[ts[k].to] = now[i], 0
			}
			sides[a] = int32(len(size))
		}
	})
	for a, s := range sides {
		g.first[a+1] = g.first[a] + s
		hold := make([]float64, s)
		for range s {
			g.of = append(g.of, int32(a))
		}
		for k, u := range g.near[a] {
			if at := g.side[a][k]; at >= 0 {
				hold[at] += u.hold
			}
		}
		most := 0
		for i, h := range hold {
			if h > hold[most] {
				most = i
			}
		}
		g.main = append(g.main, g.first[a]+int32(most))
	}
}

// gather fills in the bubbles of the sides, zoom by zoom, each from the bubbles of the one before it.
func (g *Gathered) gather(t *then) {
	n := len(g.of)
	// A tie between two words leads from the side of one the other stands on to the side of the
	// other the one stands on.
	ties := make([][]tie, n)
	for a, ts := range g.near {
		for k, u := range ts {
			if s, o := g.side[a][k], g.sideOf(u.to, int32(a)); s >= 0 && o >= 0 {
				from := g.first[a] + s
				ties[from] = append(ties[from], tie{g.first[u.to] + o, u.hold})
			}
		}
	}
	// now is the bubble of each side, and web the ties between those bubbles.
	now, web, size := make([]int32, n), ties, make([]int, n)
	for i := range now {
		now[i], size[i] = int32(i), 1
	}
	was := g.was(t)
	for z, density := range Zooms {
		var start []int32
		if was != nil {
			start = most(now, was[z], len(size))
		}
		for {
			to, moved := settle(web, size, density, start)
			start = nil
			if !moved {
				break
			}
			now, web, size = join(now, web, size, to)
		}
		in := make([]Bubble, n)
		for i, b := range now {
			in[i] = Bubble(b)
		}
		g.in = append(g.in, in)
		g.words = append(g.words, g.held(ties, in, len(size)))
	}
}

// was is where each side lay the evening before at each zoom, by the side most of its words stood
// on then, below zero for a side new since.
func (g *Gathered) was(t *then) [][]int32 {
	if t == nil {
		return nil
	}
	out := make([][]int32, len(Zooms))
	for z := range out {
		out[z] = make([]int32, len(g.of))
	}
	each(len(g.word), func() func(int) {
		return func(a int) {
			first, sides := g.first[a], g.first[a+1]-g.first[a]
			count := make([]map[int32]int, sides)
			for k, u := range g.near[a] {
				s := g.side[a][k]
				if s < 0 {
					continue
				}
				if o := t.stood(int32(a), u.to); o >= 0 {
					if count[s] == nil {
						count[s] = map[int32]int{}
					}
					count[s][o]++
				}
			}
			for s := range sides {
				old := leads(count[s])
				for z := range out {
					out[z][first+s] = -1
					if old >= 0 {
						out[z][first+s] = int32(t.in[z][old])
					}
				}
			}
		}
	})
	return out
}

// leads is what was counted most, the smallest of several, or below zero where nothing was.
func leads(count map[int32]int) int32 {
	best, c := int32(-1), 0
	for w, k := range count {
		if k > c || k == c && w < best {
			best, c = w, k
		}
	}
	return best
}

// most is where most words of each bubble lay before, as numbers settle can start from.
func most(now, was []int32, n int) []int32 {
	count := make([]map[int32]int, n)
	for i, b := range now {
		if was[i] < 0 {
			continue
		}
		if count[b] == nil {
			count[b] = map[int32]int{}
		}
		count[b][was[i]]++
	}
	out, number := make([]int32, n), map[int32]int32{}
	next := int32(0)
	for b := range out {
		if best := leads(count[b]); best >= 0 {
			if at, ok := number[best]; ok {
				out[b] = at
				continue
			}
			number[best] = next
		}
		out[b] = next
		next++
	}
	return out
}

// settle moves one node after the other to the bubble it holds to the most, until none wants to move.
// A bubble costs its density for every two words in it. It says which bubble each node ends in,
// numbered from 0, and whether any two came together.
func settle(web [][]tie, size []int, density float64, start []int32) ([]int32, bool) {
	n := len(web)
	in, full := make([]int32, n), make([]int, n)
	for i := range in {
		in[i] = int32(i)
		if start != nil {
			in[i] = start[i]
		}
		full[in[i]] += size[i]
	}
	var free []int32
	for b, f := range full {
		if f == 0 {
			free = append(free, int32(b))
		}
	}
	// The order is dealt by lot, always the same lot, so no run of words goes first for its numbers.
	queue, waits := make([]int32, 0, 2*n), make([]bool, n)
	for _, i := range rand.New(rand.NewPCG(1, 2)).Perm(n) {
		queue, waits[i] = append(queue, int32(i)), true
	}
	hold := make([]float64, n)
	var near []int32
	// A node that is moved for ever by rounding alone would never end, so the work is counted.
	for work := 0; len(queue) > 0 && work < 50*n; work++ {
		v := queue[0]
		queue, waits[v] = queue[1:], false
		near = near[:0]
		for _, t := range web[v] {
			b := in[t.to]
			if hold[b] == 0 {
				near = append(near, b)
			}
			hold[b] += t.hold
		}
		old, s := in[v], float64(size[v])
		best, most := old, hold[old]-density*s*float64(full[old]-size[v])
		if most < 0 && full[old] > size[v] {
			best, most = -1, 0
		}
		for _, b := range near {
			if gain := hold[b] - density*s*float64(full[b]); b != old && gain > most+1e-12 {
				best, most = b, gain
			}
		}
		for _, b := range near {
			hold[b] = 0
		}
		if best == old {
			continue
		}
		if best < 0 {
			best, free = free[len(free)-1], free[:len(free)-1]
		}
		full[old] -= size[v]
		full[best] += size[v]
		if full[old] == 0 {
			free = append(free, old)
		}
		in[v] = best
		for _, t := range web[v] {
			if in[t.to] != best && !waits[t.to] {
				queue, waits[t.to] = append(queue, t.to), true
			}
		}
	}
	return whole(web, in)
}

// whole numbers the bubbles anew and makes two of one whose nodes no longer hang together, since the
// word that joined them may have left.
func whole(web [][]tie, in []int32) ([]int32, bool) {
	out := make([]int32, len(in))
	for i := range out {
		out[i] = -1
	}
	next := int32(0)
	var todo []int32
	for i := range in {
		if out[i] >= 0 {
			continue
		}
		out[i], todo = next, append(todo[:0], int32(i))
		for len(todo) > 0 {
			v := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			for _, t := range web[v] {
				if out[t.to] < 0 && in[t.to] == in[v] {
					out[t.to], todo = next, append(todo, t.to)
				}
			}
		}
		next++
	}
	return out, int(next) < len(in)
}

// join makes one node of every bubble.
func join(now []int32, web [][]tie, size []int, to []int32) ([]int32, [][]tie, []int) {
	n := int(slices.Max(to)) + 1
	out := make([]int32, len(now))
	for i, b := range now {
		out[i] = to[b]
	}
	of, big := make([][]int32, n), make([]int, n)
	for v, b := range to {
		of[b], big[b] = append(of[b], int32(v)), big[b]+size[v]
	}
	joined, all := make([][]tie, n), each
	if len(to) <= strongest {
		// The sides of a word are worked out on every core already.
		all = one
	}
	all(n, func() func(int) {
		hold := make([]float64, n)
		return func(b int) {
			var ts []tie
			for _, v := range of[b] {
				for _, t := range web[v] {
					c := to[t.to]
					if int(c) == b {
						continue
					}
					if hold[c] == 0 {
						ts = append(ts, tie{to: c})
					}
					hold[c] += t.hold
				}
			}
			for i := range ts {
				ts[i].hold, hold[ts[i].to] = hold[ts[i].to], 0
			}
			joined[b] = ts
		}
	})
	return out, joined, big
}

// held is the words of each bubble, those tied the most to its others first.
func (g *Gathered) held(ties [][]tie, in []Bubble, n int) [][]bubbles.Word {
	hold := make([]float64, len(in))
	for v, ts := range ties {
		for _, t := range ts {
			if in[t.to] == in[v] {
				hold[v] += t.hold
			}
		}
	}
	nodes := make([][]int32, n)
	for v, b := range in {
		nodes[b] = append(nodes[b], int32(v))
	}
	out, last := make([][]bubbles.Word, n), make([]int32, len(g.word))
	for b, vs := range nodes {
		slices.SortStableFunc(vs, func(x, y int32) int { return cmp.Compare(hold[y], hold[x]) })
		for _, v := range vs {
			// Two sides of a word may lie in one bubble, where it is one word.
			if a := g.of[v]; last[a] != int32(b)+1 {
				out[b], last[a] = append(out[b], g.word[a]), int32(b)+1
			}
		}
	}
	return out
}
