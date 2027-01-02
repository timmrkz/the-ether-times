package spaces

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
)

// Rules is the learner of rules. Each pool holds rules, and a rule is a few
// bits that have to hold together, with a weight for every word guessed, as in
// the coalesced Tsetlin Machine of arXiv 2108.07594, taught by one loss, as in
// arXiv 2611.26114. Which bits a rule holds is not learned the way those papers
// do it, by a small state for each bit, since with a thousand words to guess
// and bits that are seldom on, that took right rules apart faster than it
// built them. Here a rule is born from a mistake: the more surprising the
// truth, the likelier a pool takes up a bit that was on, alone at first, and
// later joined to a rule that fired. Every rule is then held to what it earns,
// how much worse the guesses would have been without it, each counted before
// the rule learns from it. One that earns nothing sure is let go. So a pool
// starts empty and finds its own size: it grows while there is something to
// learn, and no number says how far.
//
// The words a rule votes for most are its bubble, kept in the space. Once a
// level has learned, its bubbles become bits of the next, those of causation:
// the bubbles of the words beside the gap, and those of the words the learner
// expects at the gap itself, first what kind of thing, then which one.
type Rules struct {
	sizes Sizes
	// words is the word of each word guessed.
	words []int32
	pools []*pool
	// levels are the bubbles of the levels learned so far, the space.
	levels []*Level
	// bias is how common each word is, learned like a weight of a rule that
	// always fires.
	bias  []float32
	r     *rand.Rand
	stamp []uint32
	now   uint32
	size  int
}

// Level is the bubbles one level of learning drew. Bubble b is the words that
// the rule it was drawn from voted for most, and Of says which bubbles each
// word is in, by its id.
type Level struct {
	rules   [][]uint32
	Bubbles [][]int32
	Of      map[int32][]int32
	base    uint32
}

// pool is a set of rules that read some of the views, the same code for
// every space.
type pool struct {
	reads [views]bool
	// by holds the rules by their rarest bit, so only those that can fire
	// are looked at, and have says which rules there are.
	by    map[uint32][]*rule
	have  map[string]bool
	ticks int
}

// rule is the bits it holds, sorted, its weights, and what it earned since it
// was last judged.
type rule struct {
	bits []uint32
	// weight is made once it fires again after the case it was born from,
	// since most of what is seen once is never seen again.
	weight []float32
	// moved is the sum of the squares of its steps, so a rule that fires
	// seldom takes large ones and one that fires often small ones.
	moved          float64
	earned, spread float64
	fired, idle    int
	proven         bool
}

// The settings of the rules.

const (
	// mostRules is only what the memory of the Mac has room for, over all
	// the pools.
	mostRules = 16384
	mostBits  = 4
	// rate is how far a first step of a rule goes, and together how far those
	// of all that fired go at most.
	rate     = 0.3
	together = 1.0
	// enough is how often a rule has to fire before it is judged, and idle
	// after how many windows without that it is let go.
	enough   = 8
	mostIdle = 8
	// members is how many words a bubble holds at most, and in how many
	// bubbles a word is at most.
	members = 16
	within  = 8
	// kinds is how many words expected at the gap light up their bubbles.
	kinds = 3
)

// NewRules is a learner of rules with a pool for each set of views.
func NewRules(sizes Sizes, words []int32, pools [][views]bool, seed uint64) *Rules {
	l := &Rules{sizes: sizes, words: words, bias: make([]float32, sizes.Guessed), r: rand.New(rand.NewPCG(seed, 5)), stamp: make([]uint32, int(sizes.causation())+levelsMost*places*bubbleRoom)}
	for _, reads := range pools {
		l.pools = append(l.pools, &pool{reads: reads, by: map[uint32][]*rule{}, have: map[string]bool{}})
	}
	return l
}

// Size is how many rules have proven themselves.
func (l *Rules) Size() int {
	n := 0
	for _, k := range l.Sizes() {
		n += k
	}
	return n
}

// Sizes are the proven rules of each pool.
func (l *Rules) Sizes() []int {
	var out []int
	for _, p := range l.pools {
		out = append(out, len(p.proven()))
	}
	return out
}

// proven are the rules of p that proved themselves, in an order that is the
// same every time.
func (p *pool) proven() []*rule {
	var out []*rule
	for _, rs := range p.by {
		for _, r := range rs {
			if r.proven {
				out = append(out, r)
			}
		}
	}
	slices.SortFunc(out, func(a, b *rule) int { return slices.Compare(a.bits, b.bits) })
	return out
}

// mark makes the bits of b the ones that are on, with the bubbles of the
// words beside the gap and of those expected at it.
func (l *Rules) mark(b *Bits) {
	l.now++
	if l.now == 0 {
		clear(l.stamp)
		l.now = 1
	}
	b[Causation] = nil
	l.set(b[Information])
	l.set(b[Behavior])
	for _, lv := range l.levels {
		for slot := range 2 * far {
			d := slot - far
			if d >= 0 {
				d++
			}
			if d < -2 || d > 2 {
				continue
			}
			place := d + 2
			if d > 0 {
				place--
			}
			l.light(b, lv, place, l.wordAt(*b, slot))
		}
	}
	if len(l.levels) > 0 {
		first := l.first(*b)
		for _, lv := range l.levels {
			for _, w := range first {
				l.light(b, lv, places-1, l.words[w])
			}
		}
	}
	// A bubble that two words share is on once.
	slices.Sort(b[Causation])
	b[Causation] = slices.Compact(b[Causation])
	l.set(b[Causation])
}

func (l *Rules) set(bits []uint32) {
	for _, f := range bits {
		l.stamp[f] = l.now
	}
}

// first are the words expected most at the gap by the rules that hold no
// bubble, so their bubbles say what kind of thing belongs there before which.
func (l *Rules) first(b Bits) []int32 {
	scores := slices.Clone(l.bias)
	b[Causation] = nil
	for _, p := range l.pools {
		for _, r := range l.firing(p, b, nil) {
			for w, x := range r.weight {
				scores[w] += x
			}
		}
	}
	out := make([]int32, 0, kinds)
	for w := range scores {
		i := len(out)
		for i > 0 && scores[w] > scores[out[i-1]] {
			i--
		}
		if i < kinds {
			if len(out) == kinds {
				out = out[:kinds-1]
			}
			out = slices.Insert(out, i, int32(w))
		}
	}
	return out
}

// light adds the bubbles of the word w at a place.
func (l *Rules) light(b *Bits, lv *Level, place int, w int32) {
	for _, bb := range lv.Of[w] {
		b[Causation] = append(b[Causation], lv.base+uint32(place)*bubbleRoom+uint32(bb))
	}
}

// wordAt is the word at the slot of behavior b holds, 0 for none.
func (l *Rules) wordAt(b Bits, slot int) int32 {
	k := uint32(l.sizes.Known + 2)
	for _, f := range b[Behavior] {
		if (f-l.sizes.behavior())/k == uint32(slot) {
			if w := (f - l.sizes.behavior()) % k; int(w) < l.sizes.Known {
				return int32(w)
			}
		}
	}
	return 0
}

// firing are the rules of p whose every bit is on.
func (l *Rules) firing(p *pool, b Bits, into []*rule) []*rule {
	for v, bits := range b {
		if !p.reads[v] {
			continue
		}
		for _, f := range bits {
		rules:
			for _, r := range p.by[f] {
				for _, x := range r.bits {
					if l.stamp[x] != l.now {
						continue rules
					}
				}
				into = append(into, r)
			}
		}
	}
	return into
}

// Expect adds the weights of every rule that fires to the score of each word.
func (l *Rules) Expect(b Bits, scores []float32) {
	l.mark(&b)
	for w, x := range l.bias {
		scores[w] += x
	}
	for _, p := range l.pools {
		for _, r := range l.firing(p, b, nil) {
			for w, x := range r.weight {
				scores[w] += x
			}
		}
	}
}

// Correct is one correction: every rule that fired is told what it earned and
// its weights move down the loss, and a surprise may bring new rules.
func (l *Rules) Correct(b Bits, truth int32, against []int32) float64 {
	l.mark(&b)
	ws := append([]int32{truth}, against...)
	z := make([]float64, len(ws))
	for i, w := range ws {
		z[i] = float64(l.bias[w])
	}
	on := make([][]*rule, len(l.pools))
	for i, p := range l.pools {
		on[i] = l.firing(p, b, nil)
		for _, r := range on[i] {
			if r.weight == nil {
				continue
			}
			for k, w := range ws {
				z[k] += float64(r.weight[w])
			}
		}
	}
	loss := softmax(z)
	surprise := 1 - z[0]
	g := z
	g[0]--
	size := 0.0
	for i, w := range ws {
		l.bias[w] -= float32(0.05 * g[i])
		size += g[i] * g[i]
	}
	// The steps of all that fired together never go further than one whole
	// step, or many rules that say the same would overshoot, each mending what
	// all of them mend.
	all := 0.0
	for _, rs := range on {
		for _, r := range rs {
			if r.weight == nil && l.size < mostRules {
				r.weight = make([]float32, l.sizes.Guessed)
				l.size++
			}
			if r.weight != nil {
				r.moved += size
				all += rate / math.Sqrt(1+r.moved)
			}
		}
	}
	whole := 1 / max(1, all/together)
	for i, p := range l.pools {
		for _, r := range on[i] {
			if r.weight == nil {
				continue
			}
			// What the loss would rise by without the rule, by its slope,
			// which is never more than it would rise by in full.
			gain := 0.0
			step := whole * rate / math.Sqrt(1+r.moved)
			for k, w := range ws {
				gain -= g[k] * float64(r.weight[w])
				r.weight[w] -= float32(step * g[k])
			}
			r.earned += gain
			r.spread += gain * gain
			r.fired++
		}
		if l.r.Float64() < surprise {
			l.bear(p, b, on[i])
		}
		if p.ticks++; p.ticks%window == 0 {
			l.judge(p)
		}
	}
	return loss
}

// bear adds a rule to p from a case it was surprised by: a bit that was on and
// has no rule yet, or else that bit joined to a proven rule that fired.
func (l *Rules) bear(p *pool, b Bits, fired []*rule) {
	var can []uint32
	for v, bits := range b {
		if p.reads[v] {
			can = append(can, bits...)
		}
	}
	if len(can) == 0 {
		return
	}
	f := can[l.r.IntN(len(can))]
	bits := []uint32{f}
	if p.have[key(bits)] {
		// Where no rule has proven itself, no bit says anything alone, so
		// two bits are tried together.
		with := []uint32{can[l.r.IntN(len(can))]}
		if sure := slices.DeleteFunc(fired, func(r *rule) bool { return !r.proven }); len(sure) > 0 {
			with = sure[l.r.IntN(len(sure))].bits
		}
		if len(with) >= mostBits || slices.Contains(with, f) {
			return
		}
		bits = append(bits, with...)
		slices.Sort(bits)
		if p.have[key(bits)] {
			return
		}
	}
	rare := bits[len(bits)-1]
	p.by[rare] = append(p.by[rare], &rule{bits: bits})
	p.have[key(bits)] = true
}

// key names the bits of a rule.
func key(bits []uint32) string {
	out := make([]byte, 0, 4*len(bits))
	for _, f := range bits {
		out = append(out, byte(f), byte(f>>8), byte(f>>16), byte(f>>24))
	}
	return string(out)
}

// judge lets go of every rule of p that fired often enough and earned nothing
// that luck would not bring, and of those that hardly ever fire. What was
// earned before counts for half from then on, so a rule others have taken the
// place of is let go too.
func (l *Rules) judge(p *pool) {
	for f, rs := range p.by {
		kept := slices.DeleteFunc(rs, func(r *rule) bool {
			if r.fired < enough {
				r.idle++
				if r.idle < mostIdle {
					return false
				}
			} else {
				r.idle = 0
				r.proven = r.earned > 2*math.Sqrt(r.spread)
				if r.earned > math.Sqrt(r.spread) {
					r.earned, r.spread, r.fired = r.earned/2, r.spread/2, 0
					return false
				}
			}
			delete(p.have, key(r.bits))
			if r.weight != nil {
				l.size--
			}
			return true
		})
		if len(kept) == 0 {
			delete(p.by, f)
		} else {
			p.by[f] = kept
		}
	}
}

// Draw ends a level: the bubbles of its proven rules are kept in the space,
// and from now on they are bits of causation. A word is kept in the bubbles
// that hold it most.
func (l *Rules) Draw() *Level {
	lv := &Level{Of: map[int32][]int32{}, base: l.sizes.causation() + uint32(len(l.levels))*places*bubbleRoom}
	type seat struct {
		bubble int32
		weight float32
	}
	seats := map[int32][]seat{}
	for _, p := range l.pools {
		for _, r := range p.proven() {
			if len(lv.rules) >= bubbleRoom {
				break
			}
			b := int32(len(lv.rules))
			lv.rules = append(lv.rules, slices.Clone(r.bits))
			lv.Bubbles = append(lv.Bubbles, top(r.weight, members))
			for _, w := range lv.Bubbles[b] {
				seats[w] = append(seats[w], seat{b, r.weight[w]})
			}
		}
	}
	for w, in := range seats {
		slices.SortFunc(in, func(a, b seat) int {
			return cmp.Or(cmp.Compare(b.weight, a.weight), cmp.Compare(a.bubble, b.bubble))
		})
		for _, s := range in[:min(within, len(in))] {
			lv.Of[l.words[w]] = append(lv.Of[l.words[w]], s.bubble)
		}
	}
	l.levels = append(l.levels, lv)
	return lv
}

// top is the words of the n largest weights over nothing.
func top(w []float32, n int) []int32 {
	var out []int32
	for i, x := range w {
		if x > 0 {
			out = append(out, int32(i))
		}
	}
	slices.SortFunc(out, func(a, b int32) int { return cmp.Or(cmp.Compare(w[b], w[a]), cmp.Compare(a, b)) })
	return out[:min(n, len(out))]
}
