package core

import (
	"cmp"
	"context"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
)

// Space is one space of the memory, as the user asked on 2 January 2027: information, behavior and causation are "just
// the same thing ... one implementation ... 3 instances next to one another". They differ only in what is poured in:
// sentences for information, the steps the light took for behavior, the questions it asked for causation.
//
// A space has nodes, one for each thing poured in, and three ways they hang together:
//   - where each stands, learned by filling in what was hidden, see Memory. What can stand in for each other lies near.
//   - connections, how often one came right before another.
//   - bubbles, around nodes that lie near each other. A node may be in more than one, and bubbles gather into bigger
//     bubbles, level by level, up to one around all. So light can zoom out to a kind and back in to others of it.
//
// Light goes along all three, see Light, and Expect says what belongs where something is missing.
type Space struct {
	*Memory
	// Levels are the bubbles, the smallest first. A bubble of the first level holds nodes, one of a higher level holds the
	// bubbles of the level below it.
	Levels [][]Bubble
	// up is which bubbles of the level above each node or bubble is in, and how much.
	up [][][]member
	// after and before are the connections, the nodes that came right after each and right before it, and how often of all
	// the times it came.
	after, before [][]member
	// loose is how a lit node around points when nobody says where it stands, see Fit.
	loose place
}

// Lit is a node and how brightly it is lit.
type Lit struct {
	Word
	Much float64
}

// Bubble is some nodes, or some bubbles, that lie near each other, and how much each is of it.
type Bubble struct {
	Of  []member
	mid place
}

type member struct {
	at   int
	much float32
}

// Pour makes a space of what is poured in, a line for each sequence, and practises as often as rounds says.
func Pour(ctx context.Context, texts []Text, rounds int) *Space {
	s := &Space{Memory: Practise(ctx, texts, rounds)}
	for k := range s.loose {
		s.loose[k] = 1
	}
	s.Settle()
	return s
}

// More pours texts into a space that has some already, as many rounds as rounds says: their words become nodes where they
// are new, the connections grow, the nodes move by filling in what was hidden of the new lines, and the bubbles are drawn
// again around where the nodes stand now. Nothing of the texts is kept but that.
func (s *Space) More(ctx context.Context, texts []Text, rounds int) {
	var lines [][]Word
	for _, t := range texts {
		for _, said := range t {
			line := s.hear(said)
			for _, u := range line {
				s.At(s.Words[u])
			}
			for i := 1; i < len(line); i++ {
				s.beside[[2]Word{line[i-1], line[i]}]++
			}
			if len(line) > 1 {
				lines = append(lines, line)
			}
		}
	}
	s.practise(ctx, lines, rounds, rand.New(rand.NewPCG(uint64(len(s.Words)), 6))) //nolint:gosec // which are hidden, and no secret
	s.mid = place{}
	for _, x := range s.at {
		x.stretch(1)
		s.mid.toward(&x, 1/float32(len(s.at)))
	}
	s.Settle()
}

// Settle draws the connections and the bubbles again from where the nodes stand now, as Told moved them.
func (s *Space) Settle() {
	s.connect()
	s.gather()
}

// At is the node of a thing, made where there is none. A new node stands nowhere yet and is in no bubble until Settle.
func (s *Space) At(spelled string) Word {
	u := s.Vocabulary.At(spelled)
	for int(u) >= len(s.at) {
		r := rand.New(rand.NewPCG(uint64(len(s.at)), 5)) //nolint:gosec // where a node begins, and no secret
		var p place
		for k := range p {
			p[k] = (r.Float32() - .5) / wide * 2
		}
		s.at, s.ready = append(s.at, p), append(s.ready, 0)
		s.after, s.before = append(s.after, nil), append(s.before, nil)
		if len(s.up) > 0 {
			s.up[0] = append(s.up[0], nil)
		}
	}
	return u
}

// points is where the lit nodes around point together.
func (s *Space) points(around []Lit) place {
	var p place
	for _, l := range around {
		if int(l.Word) < len(s.at) {
			for k, x := range &s.at[l.Word] {
				p[k] += float32(l.Much) * x * s.loose[k]
			}
		}
	}
	return p
}

// Fit is how well each of offered fits among around, as log odds, so that what two spaces say of the same can be added. An
// offered one may be several nodes, each lit as much as it counts in it.
func (s *Space) Fit(around []Lit, offered [][]Lit) []float64 {
	p := s.points(around)
	out := make([]float64, len(offered))
	for i, o := range offered {
		for _, l := range o {
			if int(l.Word) < len(s.at) {
				out[i] += l.Much * float64(s.ready[l.Word]+s.at[l.Word].along(&p))
			}
		}
	}
	return out
}

// Told moves the space by how wrong it was of each of offered among around: how right it was less how sure Fit made it,
// from -1 to 1. What was offered moves toward where around points, or away from it, and what is around so that it points
// better. However much is lit at once, it moves no further than sets that right.
// Told is not to be called from two goroutines at once.
func (s *Space) Told(around []Lit, offered [][]Lit, wrong []float64) {
	p := s.points(around)
	size := 0.0
	for _, o := range offered {
		for _, l := range o {
			size += l.Much * l.Much
		}
	}
	step := float32(1 / (1 + size*float64(1+p.along(&p))))
	var should place
	for i, o := range offered {
		for _, l := range o {
			if int(l.Word) >= len(s.at) {
				continue
			}
			by := step * float32(wrong[i]*l.Much)
			s.ready[l.Word] += by
			should.toward(&s.at[l.Word], by)
			s.at[l.Word].toward(&p, by)
		}
	}
	for _, l := range around {
		if int(l.Word) >= len(s.at) {
			continue
		}
		at := &s.at[l.Word]
		for k, x := range &should {
			x *= float32(l.Much)
			at[k], s.loose[k] = at[k]+x*s.loose[k], s.loose[k]+x*at[k]/float32(len(around))
		}
	}
}

func (s *Space) connect() {
	s.after, s.before = make([][]member, len(s.Words)), make([][]member, len(s.Words))
	for _, pair := range slices.SortedFunc(maps.Keys(s.beside), func(a, b [2]Word) int {
		return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1]))
	}) {
		n := s.beside[pair]
		a, b := pair[0], pair[1]
		s.after[a] = append(s.after[a], member{int(b), n / max(1, s.Heard[a])})
		s.before[b] = append(s.before[b], member{int(a), n / max(1, s.Heard[b])})
	}
}

// gather draws the bubbles. How many a level has is the square root of what it gathers, so a space of 10,000 words has
// about 100 bubbles of them, 10 around those, and one around all. A node is in the bubble it lies nearest to, and in any
// other that is nearly as near.
func (s *Space) gather() {
	r := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // where bubbles begin, and no secret
	points := s.faces()
	// A node heard once says nothing of where it belongs, so it is in a bubble only by where it lies, with little weight.
	weight := make([]float32, len(points))
	for i := range weight {
		weight[i] = float32(math.Log1p(float64(s.Heard[i])))
	}
	s.Levels, s.up = nil, nil
	for len(points) > 1 {
		k := max(1, int(math.Sqrt(float64(len(points)))))
		if k == len(points) {
			k = len(points) / 2
		}
		mids := clusters(points, weight, k, r)
		level := make([]Bubble, len(mids))
		up := make([][]member, len(points))
		for i, p := range points {
			for _, m := range nearest(p, mids) {
				level[m.at].Of = append(level[m.at].Of, member{i, m.much})
				up[i] = append(up[i], m)
			}
		}
		next, nextWeight := []place{}, []float32{}
		kept := []Bubble{}
		renamed := make([]int, len(level))
		for b := range level {
			if len(level[b].Of) == 0 {
				renamed[b] = -1
				continue
			}
			renamed[b] = len(kept)
			level[b].mid = mids[b]
			kept = append(kept, level[b])
			next = append(next, mids[b])
			w := float32(0)
			for _, m := range level[b].Of {
				w += weight[m.at] * m.much
			}
			nextWeight = append(nextWeight, w)
		}
		for i := range up {
			for j := range up[i] {
				up[i][j].at = renamed[up[i][j].at]
			}
		}
		s.Levels, s.up = append(s.Levels, kept), append(s.up, up)
		if len(kept) == len(points) {
			break
		}
		points, weight = next, nextWeight
	}
}

// nearly is how near a bubble must lie, of the nearest, for a node to be in it too.
const nearly = .9

// nearest is the bubbles p is in: the nearest, and those nearly as near, each by how near it is, all together one.
func nearest(p place, mids []place) []member {
	best, most := 0, float32(-2)
	near := make([]float32, len(mids))
	for b := range mids {
		near[b] = p.along(&mids[b])
		if near[b] > most {
			best, most = b, near[b]
		}
	}
	out := []member{{best, max(most, 1e-3)}}
	for b := range mids {
		if b != best && most > 0 && near[b] >= nearly*most {
			out = append(out, member{b, near[b]})
		}
	}
	all := float32(0)
	for _, m := range out {
		all += m.much
	}
	for i := range out {
		out[i].much /= all
	}
	return out
}

// clusters is k middles of points, each as heavy as weight says, found by going back and forth between which points are
// nearest each middle and where their middle is.
func clusters(points []place, weight []float32, k int, r *rand.Rand) []place {
	mids := make([]place, k)
	// The heaviest points begin, one of every len/k, so the first middles are spread over all.
	order := make([]int, len(points))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(weight[b], weight[a]) })
	for b := range mids {
		mids[b] = points[order[(b*len(order))/k]]
	}
	near := make([]int, len(points))
	for range 10 {
		each(len(points), func(i int) {
			best, most := 0, float32(-2)
			for b := range mids {
				if x := points[i].along(&mids[b]); x > most {
					best, most = b, x
				}
			}
			near[i] = best
		})
		sums := make([]place, k)
		for i, b := range near {
			sums[b].toward(&points[i], weight[i]+1e-3)
		}
		for b := range mids {
			if sums[b].along(&sums[b]) == 0 {
				mids[b] = points[r.IntN(len(points))] // an empty one begins again somewhere
				continue
			}
			sums[b].stretch(1)
			mids[b] = sums[b]
		}
	}
	return mids
}

// In is the bubbles of the first level a node is in, and how much.
func (s *Space) In(u Word) []Bubble {
	if len(s.up) == 0 || int(u) >= len(s.up[0]) {
		return nil
	}
	var out []Bubble
	for _, m := range s.up[0][u] {
		out = append(out, s.Levels[0][m.at])
	}
	return out
}

// How much of the light goes each way in a round. What stays is what was lit.
const (
	// alongShare goes along the connections, to what came after and before.
	alongShare = .3
	// outShare goes out to the bubbles a node is in, and from there back in to the others of them.
	outShare = .3
)

// Light is how bright each node is once light from these has gone around the space so many times: along the connections,
// and out into the bubbles and back in to the other nodes of them. Out and in it goes up one level more each round, so a
// second round reaches the kind of the kind. What is lit first stays lit. All light together stays as much as it began.
func (s *Space) Light(from map[Word]float64, rounds int) map[Word]float64 {
	lit := maps.Clone(from)
	all := 0.0
	for _, x := range from {
		all += x
	}
	for round := range rounds {
		next := map[Word]float64{}
		for _, u := range slices.Sorted(maps.Keys(lit)) {
			x := lit[u]
			if int(u) >= len(s.after) {
				continue
			}
			next[u] += x * (1 - alongShare - outShare)
			ways := len(s.after[u]) + len(s.before[u])
			for _, m := range s.after[u] {
				next[Word(m.at)] += x * alongShare / float64(ways)
			}
			for _, m := range s.before[u] {
				next[Word(m.at)] += x * alongShare / float64(ways)
			}
			if ways == 0 {
				next[u] += x * alongShare
			}
			s.zoom(u, x*outShare, min(round, len(s.Levels)-1), next)
		}
		sum := 0.0
		for _, x := range next {
			sum += x
		}
		for u := range next {
			next[u] *= all / max(sum, 1e-30)
		}
		lit = next
	}
	return lit
}

// zoom takes x from node u out to its bubbles, up as many levels as high says, and back in to the nodes they hold, by how
// much each is of them.
func (s *Space) zoom(u Word, x float64, high int, into map[Word]float64) {
	if len(s.Levels) == 0 || high < 0 {
		into[u] += x
		return
	}
	// Up: which bubbles of each level the node is in, and how much.
	if int(u) >= len(s.up[0]) || len(s.up[0][u]) == 0 {
		into[u] += x
		return
	}
	in := map[int]float64{}
	for _, m := range s.up[0][u] {
		in[m.at] += float64(m.much)
	}
	for level := 1; level <= high; level++ {
		next := map[int]float64{}
		for b, much := range in {
			for _, m := range s.up[level][b] {
				next[m.at] += much * float64(m.much)
			}
		}
		in = next
	}
	// Down: each bubble shares what it got among what it holds, back to the nodes.
	for level := high; level >= 0; level-- {
		next := map[int]float64{}
		for _, b := range slices.Sorted(maps.Keys(in)) {
			of := s.Levels[level][b].Of
			all := float32(0)
			for _, m := range of {
				all += m.much
			}
			for _, m := range of {
				next[m.at] += in[b] * float64(m.much/all)
			}
		}
		in = next
	}
	for at, much := range in {
		into[Word(at)] += x * much
	}
}

// Brightest is the n brightest of lit, the brightest first.
func (s *Space) Brightest(lit map[Word]float64, n int) []Guess {
	out := make([]Guess, 0, len(lit))
	all := 0.0
	for _, x := range lit {
		all += x
	}
	for _, u := range slices.Sorted(maps.Keys(lit)) {
		out = append(out, Guess{s.Words[u], float32(lit[u] / max(all, 1e-30))})
	}
	return surestOf(out, n)
}
