package core

import (
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"
)

// What a word never taught may be it says by the company it keeps: what stands right before and behind it in all the
// text. "Slides" stands where "slips" and "fell" do, and nobody has to say so.
const (
	beside   = 3000 // the words counted as company, the commonest
	dims     = 80
	leastMet = 3 // a word met less often keeps no company to speak of
	alike    = 30
	leastTau = 5 // how often a word was taught before others lean on it
)

// each runs do for every i below n, on all cores. What goes wrong in one goes wrong where each was called, whose run
// it ends, and not the app.
func each(n int, do func(i int)) {
	var all sync.WaitGroup
	cores := runtime.NumCPU()
	wrong := make([]any, cores)
	for c := range cores {
		all.Go(func() {
			defer func() { wrong[c] = recover() }()
			for i := c; i < n; i += cores {
				do(i)
			}
		})
	}
	all.Wait()
	for _, err := range wrong {
		if err != nil {
			panic(err)
		}
	}
}

type entry struct {
	at int32
	x  float32
}

// company is where each word of lines lies by the company it keeps, and nil for one hardly met.
func company(lines [][]int, words int) [][]float32 {
	use := make([]float64, words)
	for _, l := range lines {
		for _, u := range l {
			use[u]++
		}
	}
	top := make([]int, words)
	for i := range top {
		top[i] = i
	}
	slices.SortStableFunc(top, func(a, b int) int { return int(use[b] - use[a]) })
	top = top[:min(beside, words)]
	pos := make([]int32, words)
	for i := range pos {
		pos[i] = -1
	}
	for i, u := range top {
		pos[u] = int32(i)
	}
	met := make([]map[int32]float32, words)
	put := func(u int, at int32) {
		if met[u] == nil {
			met[u] = map[int32]float32{}
		}
		met[u][at]++
	}
	for _, l := range lines {
		for i := 1; i < len(l); i++ {
			if p := pos[l[i]]; p >= 0 {
				put(l[i-1], int32(len(top))+p)
			}
			if p := pos[l[i-1]]; p >= 0 {
				put(l[i], p)
			}
		}
	}
	var keep []int
	for u := range words {
		if use[u] >= leastMet && len(met[u]) > 0 {
			keep = append(keep, u)
		}
	}
	wide := 2 * len(top)
	row, col, all := make([]float64, len(keep)), make([]float64, wide), 0.0
	for i, u := range keep {
		for at, x := range met[u] {
			row[i] += float64(x)
			col[at] += float64(x)
			all += float64(x)
		}
	}
	// How much more often two stand together than they would by chance.
	m := make([][]entry, len(keep))
	each(len(keep), func(i int) {
		for at, x := range met[keep[i]] {
			if v := math.Log(float64(x) * all / (row[i] * col[at])); v > 0 {
				m[i] = append(m[i], entry{at, float32(v)})
			}
		}
		slices.SortFunc(m[i], func(a, b entry) int { return int(a.at - b.at) })
	})
	places := widest(m, wide)
	out := make([][]float32, words)
	for i, u := range keep {
		out[u] = places[i]
	}
	return out
}

// widest gives each row of m its place in the few directions the rows differ in most, all at length 1.
func widest(m [][]entry, wide int) [][]float32 {
	n, k := len(m), min(dims+20, len(m), wide)
	r := rand.New(rand.NewPCG(1, 1)) //nolint:gosec // the same start every time, or a story is told differently every time
	across := make([][]float32, wide)
	for i := range across {
		across[i] = make([]float32, k)
		for j := range across[i] {
			across[i][j] = float32(r.NormFloat64())
		}
	}
	down := make([][]float32, n)
	onto := func() {
		each(n, func(i int) {
			v := make([]float32, k)
			for _, e := range m[i] {
				for j, x := range across[e.at] {
					v[j] += e.x * x
				}
			}
			down[i] = v
		})
	}
	back := func() {
		// By column, so that no two cores add to one.
		cols := make([][]entry, wide)
		for i := range m {
			for _, e := range m[i] {
				cols[e.at] = append(cols[e.at], entry{int32(i), e.x})
			}
		}
		each(wide, func(c int) {
			v := make([]float32, k)
			for _, e := range cols[c] {
				for j, x := range down[e.at] {
					v[j] += e.x * x
				}
			}
			across[c] = v
		})
	}
	onto()
	for range 3 {
		square(down, k)
		back()
		onto()
	}
	square(down, k)
	back()
	gram := make([][]float64, k)
	for a := range gram {
		gram[a] = make([]float64, k)
	}
	each(k, func(a int) {
		for b := range k {
			for _, v := range across {
				gram[a][b] += float64(v[a]) * float64(v[b])
			}
		}
	})
	size, turn := turned(gram)
	by := make([]int, k)
	for i := range by {
		by[i] = i
	}
	slices.SortStableFunc(by, func(a, b int) int {
		if size[a] > size[b] {
			return -1
		}
		if size[a] < size[b] {
			return 1
		}
		return 0
	})
	by = by[:min(dims, k)]
	out := make([][]float32, n)
	each(n, func(i int) {
		v, long := make([]float32, len(by)), 0.0
		for d, c := range by {
			x := 0.0
			for j := range k {
				x += float64(down[i][j]) * turn[j][c]
			}
			x *= math.Pow(max(size[c], 0), .25)
			v[d] = float32(x)
			long += x * x
		}
		for d := range v {
			v[d] /= float32(math.Sqrt(long) + 1e-9)
		}
		out[i] = v
	})
	return out
}

// square turns the k columns of m so that each is at right angles to all others and of length 1.
func square(m [][]float32, k int) {
	for c := range k {
		for range 2 {
			for b := range c {
				x := 0.0
				for _, v := range m {
					x += float64(v[b]) * float64(v[c])
				}
				for _, v := range m {
					v[c] -= float32(x) * v[b]
				}
			}
		}
		long := 0.0
		for _, v := range m {
			long += float64(v[c]) * float64(v[c])
		}
		long = math.Sqrt(long) + 1e-12
		for _, v := range m {
			v[c] = float32(float64(v[c]) / long)
		}
	}
}

// turned is the sizes of the directions of a, which is the same mirrored, and the directions as its columns.
func turned(a [][]float64) (size []float64, turn [][]float64) {
	n := len(a)
	turn = make([][]float64, n)
	for i := range turn {
		turn[i] = make([]float64, n)
		turn[i][i] = 1
	}
	for range 30 {
		off := 0.0
		for i := range n {
			for j := range i {
				off += a[i][j] * a[i][j]
			}
		}
		if off < 1e-9 {
			break
		}
		for p := range n {
			for q := p + 1; q < n; q++ {
				if math.Abs(a[p][q]) < 1e-12 {
					continue
				}
				t := (a[q][q] - a[p][p]) / (2 * a[p][q])
				t = math.Copysign(1, t) / (math.Abs(t) + math.Sqrt(t*t+1))
				c := 1 / math.Sqrt(t*t+1)
				s := t * c
				for i := range n {
					a[i][p], a[i][q] = c*a[i][p]-s*a[i][q], s*a[i][p]+c*a[i][q]
				}
				for i := range n {
					a[p][i], a[q][i] = c*a[p][i]-s*a[q][i], s*a[p][i]+c*a[q][i]
				}
				for i := range n {
					turn[i][p], turn[i][q] = c*turn[i][p]-s*turn[i][q], s*turn[i][p]+c*turn[i][q]
				}
			}
		}
	}
	size = make([]float64, n)
	for i := range size {
		size[i] = a[i][i]
	}
	return size, turn
}
