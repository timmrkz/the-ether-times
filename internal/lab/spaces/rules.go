package spaces

import (
	"math"
	"math/rand/v2"
	"slices"
)

// Rules is the learner of rules, a Tsetlin Machine as the papers of 2024 to
// 2026 have it. Each pool holds rules, and a rule is a few bits that have to
// hold together. It starts empty and takes up bits as it is corrected, as in
// the sparse machine of arXiv 2405.02375. Every rule has a weight for every
// word guessed, as in the coalesced machine of arXiv 2108.07594, and both the
// rules and the weights are taught by one loss, as in arXiv 2611.26114. Where
// that paper works out how the loss would change if a rule gave the other
// answer, this takes its first-order share, the gradient times the rule's
// weights, which costs a few dozen steps where the whole would cost a few
// thousand.
//
// The words a rule votes for most are its bubble, kept in the space. Once a
// level has learned, its bubbles become bits of the next: the bubbles of the
// words beside the gap, and those that light up at the gap. Those are the
// bits of causation.
type Rules struct {
	sizes Sizes
	// words is the word of each word guessed.
	words []int32
	pools []*pool
	// levels are the bubbles of the levels learned so far, the space.
	levels []*Level
	// bias is how common each word is, learned like a weight of a rule that
	// always fires, so no rule has to stay empty to carry it.
	bias  []float32
	r     *rand.Rand
	stamp []uint32
	now   uint32
}

// Level is the bubbles one level of learning drew, as they were when it
// ended. Bubble b is the words guessed that the rule b of the pools of that
// level voted for most, and Of says which bubbles each word is in, by its id.
type Level struct {
	rules   [][]uint32
	Bubbles [][]int32
	Of      map[int32][]int32
	base    uint32
}

// pool is a set of rules that read some of the views, the same code for
// every space.
type pool struct {
	reads  [views]bool
	rules  []rule
	weight [][]float32
	// fired is how often each rule fired in the window, as it would when
	// guessing.
	fired  []int
	recent []uint32
	grow   grower
}

// rule is the bits it holds and the state of each: from 1 the bit is part of
// the rule, at 0 and under only a candidate, and under least it is let go.
type rule struct {
	bits  []uint32
	state []int8
}

// The settings of the rules. They are as the papers have them, not tuned on
// the texts judged.
const (
	firstRules = 16
	mostRules  = 512
	mostBits   = 8
	least      = -3
	most       = 8
	// specific is the papers' s: how much a correction favours what the
	// rule already holds.
	specific = 4.0
	// feedback is λ, how sure a rule's share of the loss has to be before it
	// is changed, and rate how fast the weights move.
	feedback = 5.0
	rate     = 0.05
	// members is how many words the bubble of a rule holds at most.
	members = 16
)

// NewRules is a learner of rules with a pool for each set of views, which
// starts with first rules.
func NewRules(sizes Sizes, words []int32, pools [][views]bool, first int, seed uint64) *Rules {
	l := &Rules{sizes: sizes, words: words, bias: make([]float32, sizes.Guessed), r: rand.New(rand.NewPCG(seed, 5)), stamp: make([]uint32, int(sizes.causation())+4*places*bubbleRoom)}
	for _, reads := range pools {
		p := &pool{reads: reads}
		l.add(p, first)
		l.pools = append(l.pools, p)
	}
	return l
}

// Size is how many rules there are.
func (l *Rules) Size() int {
	n := 0
	for _, p := range l.pools {
		n += len(p.rules)
	}
	return n
}

// held is how many rules hold a bit, and how many bits each of those holds.
func (l *Rules) held() (rules int, bits float64) {
	n := 0
	for _, p := range l.pools {
		for _, r := range p.rules {
			if h := len(r.holds()); h > 0 {
				rules++
				n += h
			}
		}
	}
	return rules, float64(n) / float64(max(1, rules))
}

func (l *Rules) add(p *pool, n int) {
	for range n {
		p.rules = append(p.rules, rule{})
		p.weight = append(p.weight, l.fresh())
		p.fired = append(p.fired, 0)
	}
}

// fresh is the weights of a new rule: none yet. It learns them while it
// holds nothing and fires always, so a rule votes only for what it learned,
// and its bubble holds no word by chance.
func (l *Rules) fresh() []float32 { return make([]float32, l.sizes.Guessed) }

// mark makes the bits of b the ones that are on, with those of causation the
// levels give.
func (l *Rules) mark(b *Bits) {
	l.now++
	if l.now == 0 {
		clear(l.stamp)
		l.now = 1
	}
	b[Causation] = b[Causation][:0]
	for _, bits := range b[:Causation] {
		for _, f := range bits {
			l.stamp[f] = l.now
		}
	}
	for _, lv := range l.levels {
		var add []uint32
		for slot := range 2 * far {
			d := slot - far
			if d >= 0 {
				d++
			}
			if d < -2 || d > 2 {
				continue
			}
			w := l.wordAt(*b, slot)
			place := d + 2
			if d > 0 {
				place--
			}
			for _, bb := range lv.Of[w] {
				add = append(add, lv.base+uint32(place)*bubbleRoom+uint32(bb))
			}
		}
		for i, bits := range lv.rules {
			if fires(bits, l.stamp, l.now) {
				add = append(add, lv.base+4*bubbleRoom+uint32(i))
			}
		}
		for _, f := range add {
			l.stamp[f] = l.now
		}
		b[Causation] = append(b[Causation], add...)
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

// fires says whether a rule of bits holds: every bit of it is on.
func fires(bits []uint32, stamp []uint32, now uint32) bool {
	for _, f := range bits {
		if stamp[f] != now {
			return false
		}
	}
	return true
}

// holds is the bits a rule is made of.
func (r rule) holds() []uint32 {
	var out []uint32
	for i, f := range r.bits {
		if r.state[i] > 0 {
			out = append(out, f)
		}
	}
	return out
}

// A rule that holds no bit yet fires always, while learning and while
// guessing alike, so what it learned, how common each word is, counts in
// both. The first machine of 2018 let it fire only while learning, and its
// weights then counted for nothing once it guessed.
func (r rule) fires(stamp []uint32, now uint32) bool {
	for i, f := range r.bits {
		if r.state[i] > 0 && stamp[f] != now {
			return false
		}
	}
	return true
}

// Expect adds the weights of every rule that holds to the score of each word.
func (l *Rules) Expect(b Bits, scores []float32) {
	l.mark(&b)
	for w, x := range l.bias {
		scores[w] += x
	}
	scale := l.scale()
	for _, p := range l.pools {
		for k, r := range p.rules {
			if r.fires(l.stamp, l.now) {
				for w, x := range p.weight[k] {
					scores[w] += x * scale
				}
			}
		}
	}
}

// scale is what a vote counts: as in arXiv 2611.26114, the votes are summed
// over half the rules there are, so how many there are does not change how
// sure the learner is.
func (l *Rules) scale() float32 { return 2 / float32(max(1, l.Size())) }

// Correct is one correction: every rule learns whether it helped, and the
// weights of those that fired move down the loss.
func (l *Rules) Correct(b Bits, truth int32, against []int32) float64 {
	l.mark(&b)
	ws := append([]int32{truth}, against...)
	z := make([]float64, len(ws))
	for i, w := range ws {
		z[i] = float64(l.bias[w])
	}
	on := make([][]bool, len(l.pools))
	scale := float64(l.scale())
	for pi, p := range l.pools {
		on[pi] = make([]bool, len(p.rules))
		for k, r := range p.rules {
			if r.fires(l.stamp, l.now) {
				on[pi][k] = true
				for i, w := range ws {
					z[i] += scale * float64(p.weight[k][w])
				}
			}
			if on[pi][k] {
				p.fired[k]++
			}
		}
	}
	loss := softmax(z)
	g := z
	g[0]--
	for i, w := range ws {
		l.bias[w] -= float32(rate * g[i])
	}
	fired := 0
	for _, o := range on {
		for _, x := range o {
			if x {
				fired++
			}
		}
	}
	// Every rule that fired moves its weights alike, so that the votes
	// together move by rate, however many fired.
	step := rate / (scale * float64(max(1, fired)))
	for pi, p := range l.pools {
		l.remember(p, b)
		for k := range p.rules {
			share := 0.0
			for i, w := range ws {
				share += g[i] * float64(p.weight[k][w])
			}
			share *= scale
			// The loss falls by share if the rule stops firing, and rises
			// by it if it starts.
			fired := on[pi][k]
			if !fired {
				share = -share
			}
			if l.r.Float64() < 1-math.Exp(-feedback*math.Abs(share)) {
				switch {
				case fired && share < 0:
					l.recognise(p, k, b)
				case fired && share > 0:
					l.reject(p, k, b)
				case !fired && share > 0:
					l.erase(p, k)
				}
			}
			if fired {
				for i, w := range ws {
					p.weight[k][w] -= float32(step * g[i])
				}
			}
		}
		if grow, ended := p.grow.tick(loss); ended {
			l.renew(p)
			if grow && len(p.rules) < mostRules {
				l.add(p, min(mostRules-len(p.rules), max(firstRules, len(p.rules)/2)))
			}
		}
	}
	return loss
}

// read is whether p reads the view of the bit f.
func (l *Rules) read(p *pool, f uint32) bool {
	switch {
	case f < l.sizes.behavior():
		return p.reads[Information]
	case f < l.sizes.causation():
		return p.reads[Behavior]
	}
	return p.reads[Causation]
}

// remember keeps a few of the bits of b that p reads, where a rule that fires
// where it should not finds a bit to hold that is missing there.
func (l *Rules) remember(p *pool, b Bits) {
	for v, bits := range b {
		if !p.reads[v] || len(bits) == 0 {
			continue
		}
		f := bits[l.r.IntN(len(bits))]
		if len(p.recent) < 256 {
			p.recent = append(p.recent, f)
		} else {
			p.recent[l.r.IntN(len(p.recent))] = f
		}
	}
}

// recognise is the papers' Type Ia: the rule fired and that helped, so what
// it holds that is on grows surer, and what is off less sure. A rule with
// room takes up the bits that are on as candidates, at random while there are
// more than room, so a rule starts as one case and is worn down to what its
// cases share, as in the first machine of 2018.
func (l *Rules) recognise(p *pool, k int, b Bits) {
	r := &p.rules[k]
	for i, f := range r.bits {
		if l.stamp[f] == l.now {
			if r.state[i] < most && l.r.Float64() < (specific-1)/specific {
				r.state[i]++
			}
		} else if l.r.Float64() < 1/specific {
			r.state[i]--
		}
	}
	if room := mostBits - len(r.bits); room > 0 {
		var can []uint32
		for v, bits := range b {
			if p.reads[v] {
				for _, f := range bits {
					if !slices.Contains(r.bits, f) {
						can = append(can, f)
					}
				}
			}
		}
		l.r.Shuffle(len(can), func(i, j int) { can[i], can[j] = can[j], can[i] })
		for _, f := range can[:min(room, len(can))] {
			r.bits = append(r.bits, f)
			r.state = append(r.state, 0)
		}
	}
	r.drop()
}

// reject is Type II: the rule fired and should not have, so it holds a bit
// that is off here, one it had as a candidate or one seen before.
func (l *Rules) reject(p *pool, k int, _ Bits) {
	r := &p.rules[k]
	for i, f := range r.bits {
		if l.stamp[f] != l.now && r.state[i] <= 0 {
			r.state[i] = 1
			return
		}
	}
	if len(r.bits) >= mostBits || len(p.recent) == 0 {
		return
	}
	f := p.recent[l.r.IntN(len(p.recent))]
	if l.stamp[f] != l.now && l.read(p, f) && !slices.Contains(r.bits, f) {
		r.bits = append(r.bits, f)
		r.state = append(r.state, 1)
	}
}

// erase is Type Ib: the rule did not fire and firing would have helped, so
// every bit it holds grows less sure.
func (l *Rules) erase(p *pool, k int) {
	r := &p.rules[k]
	for i := range r.state {
		if l.r.Float64() < 1/specific {
			r.state[i]--
		}
	}
	r.drop()
}

// drop lets go of the bits whose state fell under least.
func (r *rule) drop() {
	j := 0
	for i := range r.bits {
		if r.state[i] >= least {
			r.bits[j], r.state[j] = r.bits[i], r.state[i]
			j++
		}
	}
	r.bits, r.state = r.bits[:j], r.state[:j]
}

// renew starts again, at the end of a window, every rule that holds bits but
// never fired in it: it is used again for something else.
func (l *Rules) renew(p *pool) {
	for k, r := range p.rules {
		if p.fired[k] == 0 && len(r.holds()) > 0 {
			p.rules[k] = rule{}
			p.weight[k] = l.fresh()
		}
		p.fired[k] = 0
	}
}

// Draw ends a level: the bubbles of its rules are kept in the space, and from
// now on they are bits of causation.
func (l *Rules) Draw() *Level {
	lv := &Level{Of: map[int32][]int32{}, base: l.sizes.causation() + uint32(len(l.levels))*places*bubbleRoom}
	for _, p := range l.pools {
		for k, r := range p.rules {
			bits := r.holds()
			if len(bits) == 0 || len(lv.rules) >= bubbleRoom {
				continue
			}
			b := int32(len(lv.rules))
			lv.rules = append(lv.rules, slices.Clone(bits))
			lv.Bubbles = append(lv.Bubbles, top(p.weight[k], members))
			for _, w := range lv.Bubbles[b] {
				lv.Of[l.words[w]] = append(lv.Of[l.words[w]], b)
			}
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
	slices.SortFunc(out, func(a, b int32) int {
		switch {
		case w[a] > w[b]:
			return -1
		case w[a] < w[b]:
			return 1
		}
		return int(a - b)
	})
	return out[:min(n, len(out))]
}
