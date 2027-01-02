package core

import (
	"context"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"ethertimes/internal/grammar"
)

// Reader says what each word of a line is for what happens in it. It learned that from a teacher, the grammar, which
// reads whole sentences and never a headline, and went on by itself: a word it was never taught leans on those that can
// stand in for it, as its Memory has them, and headlines taught it how they are built with nobody saying who does what in them.
type Reader struct {
	// Space is the information space, whose memory of where words stand it reads with.
	*Space
	// leads is how often what a small word behind a thing leads to is that thing's, of 1, before the act and after one.
	leads map[bool]map[string]float64
	// back is how likely what is one more of something stands so many things behind it, as a logarithm.
	back [6]float64
	// said is how much more often each label is said with each word than by chance, by label and word.
	said [nLabels][]float64
	// plain is how one state follows another in sentences, and heads in headlines.
	plain, heads steps
}

// owns says what a small word leads to belongs to the thing before it, "the price of gold", with an act told before or not.
func (r *Reader) owns(word string, acted bool) bool {
	return r.leads[acted][strings.ToLower(word)] >= own
}

// steps is how the states of a line follow each other.
type steps struct {
	first [nStates]float64
	next  [nStates][nStates]float64
	last  [nStates]float64
}

// counts is what was counted of labels and words, and of the states that follow each other.
type counts struct {
	said        [nLabels][]float64
	next        [nStates][nStates]float64
	first, last [nStates]float64
}

func newCounts(words int) *counts {
	c := &counts{}
	for l := range c.said {
		c.said[l] = make([]float64, words)
	}
	return c
}

func (c *counts) add(o *counts, much, steps float64) {
	for l := range c.said {
		for u, x := range o.said[l] {
			c.said[l][u] += much * x
		}
	}
	for s := range nStates {
		for t := range nStates {
			c.next[s][t] += steps * o.next[s][t]
		}
		c.first[s] += steps * o.first[s]
		c.last[s] += steps * o.last[s]
	}
}

const (
	// rounds is how often it reads all the headlines again with what the reading before taught it. More of them find an
	// act in headlines that have none.
	rounds = 8
	// lessons is how much the order of words in sentences counts for the order in headlines.
	lessons = .05
	// leans is how many tellings it is worth what the words near a word are. So many are asked, and each was taught so often.
	leans    = 30
	alike    = 30
	leastTau = 5
	// practice is how often it fills in every text before it reads, and more often where there are few, until it filled in
	// so many lines.
	practice = 6
	filled   = 20000
	// longest is how many words a line to learn from has at the most.
	longest = 45
)

// Learn reads all of texts and comes back able to say who does what in lines like theirs. Once ctx ends it stops, and
// what it gives is of no use.
func Learn(ctx context.Context, texts []Text) *Reader {
	lines := 1
	for _, t := range texts {
		lines += len(t)
	}
	r := &Reader{Space: Pour(ctx, texts, max(practice, filled/lines)), leads: map[bool]map[string]float64{}}
	type line struct {
		words  []string
		at     []int
		taught []label
		backs  []int
		leads  []leading
	}
	var all []line
	var heads [][]int
	had := map[string]bool{}
	for _, t := range texts {
		for _, said := range t {
			words := grammar.Words(said)
			if len(words) < 3 || len(words) > longest || had[said] {
				continue // a line said word for word again teaches nothing new
			}
			had[said] = true
			l := line{words: words, at: make([]int, len(words))}
			for k, word := range words {
				l.at[k] = int(r.At(word))
			}
			if short(said) {
				heads = append(heads, l.at)
			} else {
				l.taught = []label{}
			}
			all = append(all, l)
		}
	}
	each(len(all), func(i int) {
		if all[i].taught == nil || ctx.Err() != nil {
			return
		}
		all[i].taught, all[i].backs, all[i].leads = lesson(all[i].words)
	})
	words := len(r.at) + 1 // the last is any word never met
	base := newCounts(words)
	for _, l := range all {
		if len(l.taught) != len(l.at) {
			continue
		}
		at, was := 0, -1
		for k, x := range l.taught {
			at = stageAfter(x, at)
			s := int(x)*stages + at
			base.said[x][l.at[k]]++
			if was < 0 {
				base.first[s]++
			} else {
				base.next[was][s]++
			}
			was = s
		}
		base.last[was]++
	}
	backs, far := [len(r.back)]float64{}, 1.0
	for _, l := range all {
		for _, n := range l.backs {
			backs[min(n, len(backs)-1)]++
			far++
		}
	}
	for n, x := range backs {
		r.back[n] = math.Log((x + 1/float64(len(backs))) / far)
	}
	for _, acted := range []bool{false, true} {
		stands := map[string]float64{}
		r.leads[acted] = map[string]float64{}
		for _, l := range all {
			for _, x := range l.leads {
				if x.acted != acted {
					continue
				}
				stands[x.word]++
				if x.things {
					r.leads[acted][x.word]++
				}
			}
		}
		for word := range r.leads[acted] {
			r.leads[acted][word] /= stands[word] + 1 // once says nothing
		}
	}
	may := r.may(base, words)
	r.settle(base, may)
	r.plain = base.steps()
	r.heads = r.plain
	for range rounds {
		if ctx.Err() != nil {
			return r
		}
		found := r.expect(heads, &r.heads, words)
		found.add(base, 1, lessons)
		r.settle(found, may)
		r.heads = found.steps()
	}
	return r
}

// lesson is what the teacher says of a line, if its words are the reader's, how far back what stands twice does, and how
// its small words lead on.
func lesson(words []string) ([]label, []int, []leading) {
	var said string
	for i, word := range words {
		if i > 0 {
			said += " "
		}
		said += word
	}
	hung := hang(said)
	if len(hung) != len(words) {
		return nil, nil, nil
	}
	out := taught(hung)
	// What happens is taught by whole sentences, and that nothing does by any line.
	if last := words[len(words)-1]; last != "." && last != "!" && last != "?" && (slices.Contains(out, act) || slices.Contains(out, actDone)) {
		return nil, nil, nil
	}
	if out == nil {
		return nil, nil, nil
	}
	return out, backs(hung, out), leadings(hung, out)
}

// hang asks the teacher. One line it falls over teaches nothing.
func hang(line string) (words []grammar.Hung) {
	defer func() {
		if recover() != nil {
			words = nil
		}
	}()
	return grammar.Hang(line)
}

// may is what each word may be before it was taught: what those are that stand nearest to it, and for one never met what
// words met for the first time mostly are.
func (r *Reader) may(c *counts, words int) *[nLabels][]float64 {
	lies := r.faces()
	use, fresh, all := make([]float64, words), [nLabels]float64{}, 0.0
	for l := range nLabels {
		for u, x := range c.said[l] {
			use[u] += x
		}
	}
	for l := range nLabels {
		for u, x := range c.said[l] {
			if use[u] <= 1 {
				fresh[l] += x
				all += x
			}
		}
	}
	var known []int
	for u := range lies {
		if use[u] >= leastTau {
			known = append(known, u)
		}
	}
	out := &[nLabels][]float64{}
	for l := range nLabels {
		fresh[l] /= max(all, 1)
		out[l] = make([]float64, words)
		for u := range out[l] {
			out[l][u] = fresh[l]
		}
	}
	each(len(lies), func(u int) {
		type near struct {
			u int
			x float32
		}
		var best []near
		for _, v := range known {
			if v == u {
				continue
			}
			x := lies[u].along(&lies[v])
			if len(best) == alike && x <= best[alike-1].x {
				continue
			}
			at := len(best)
			for at > 0 && best[at-1].x < x {
				at--
			}
			best = slices.Insert(best, at, near{v, x})
			best = best[:min(alike, len(best))]
		}
		// They count as far as they are near, and together as much as a word never met where all lie close.
		sum, mix := 0.0, [nLabels]float64{}
		for _, b := range best {
			weighs := math.Pow(float64(max(b.x, 0)), 4)
			sum += weighs
			for l := range nLabels {
				mix[l] += weighs * c.said[l][b.u] / use[b.u]
			}
		}
		for l := range nLabels {
			out[l][u] = (mix[l] + fresh[l]) / (sum + 1)
		}
	})
	return out
}

// settle says how much each word speaks for each label, by what was counted and what it may be.
func (r *Reader) settle(c *counts, may *[nLabels][]float64) {
	var of [nLabels]float64
	all, words := 0.0, len(c.said[0])
	use := make([]float64, words)
	for l := range nLabels {
		for u, x := range c.said[l] {
			of[l] += x
			use[u] += x
		}
		all += of[l]
	}
	for l := range nLabels {
		out := make([]float64, words)
		for u := range out {
			out[u] = (c.said[l][u] + leans*may[l][u]) / (use[u] + leans) / max(of[l]/max(all, 1), 1e-9)
		}
		r.said[l] = out
	}
}

// steps is what was counted as chances.
func (c *counts) steps() (out steps) {
	const little = .1
	sum := 0.0
	for _, s := range after[0] {
		out.first[s] = c.first[s] + little
		sum += out.first[s]
	}
	for _, s := range after[0] {
		out.first[s] /= sum
	}
	for s := range nStates {
		sum, all := 0.0, c.last[s]
		for _, t := range after[s%stages] {
			sum += c.next[s][t] + little
			all += c.next[s][t]
		}
		out.last[s] = (c.last[s] + little) / (all + 1)
		for _, t := range after[s%stages] {
			out.next[s][t] = (c.next[s][t] + little) / sum * (1 - out.last[s])
		}
	}
	return out
}

// passes is how likely each word of a line is in each state, and with much, how often each state followed each.
func (r *Reader) passes(line []int, by *steps, much *counts) [][nStates]float64 {
	n := len(line)
	on, back, size := make([][nStates]float64, n), make([][nStates]float64, n), make([]float64, n)
	speaks := func(k, s int) float64 { return r.said[s/stages][line[k]] }
	for k := range n {
		if k == 0 {
			for _, s := range after[0] {
				on[0][s] = by.first[s] * speaks(0, s)
			}
		} else {
			for s, x := range on[k-1] {
				if x == 0 {
					continue
				}
				for _, t := range after[s%stages] {
					on[k][t] += x * by.next[s][t]
				}
			}
			for t := range on[k] {
				if on[k][t] > 0 {
					on[k][t] *= speaks(k, t)
				}
			}
		}
		for _, x := range on[k] {
			size[k] += x
		}
		size[k] += 1e-300
		for s := range on[k] {
			on[k][s] /= size[k]
		}
	}
	back[n-1] = by.last
	for k := n - 2; k >= 0; k-- {
		var ahead [nStates]float64
		for t := range nStates {
			if on[k+1][t] > 0 {
				ahead[t] = back[k+1][t] * speaks(k+1, t) / size[k+1]
			}
		}
		for s := range nStates {
			if on[k][s] == 0 {
				continue
			}
			for _, t := range after[s%stages] {
				back[k][s] += by.next[s][t] * ahead[t]
			}
		}
		if much != nil {
			sum := 1e-300
			for s, x := range on[k] {
				sum += x * back[k][s]
			}
			for s, x := range on[k] {
				if x == 0 {
					continue
				}
				for _, t := range after[s%stages] {
					much.next[s][t] += x * by.next[s][t] * ahead[t] / sum
				}
			}
		}
	}
	out := make([][nStates]float64, n)
	for k := range n {
		sum := 1e-300
		for s := range nStates {
			out[k][s] = on[k][s] * back[k][s]
			sum += out[k][s]
		}
		for s := range nStates {
			out[k][s] /= sum
			if much != nil {
				much.said[s/stages][line[k]] += out[k][s]
			}
		}
	}
	if much != nil {
		for s := range nStates {
			much.first[s] += out[0][s]
			much.last[s] += out[n-1][s]
		}
	}
	return out
}

// expect reads lines and counts what it takes each word for, as surely as it does.
func (r *Reader) expect(lines [][]int, by *steps, words int) *counts {
	// The same lots on every machine, or the sums differ in their last digits.
	const lots = 16
	part := make([]*counts, lots)
	each(lots, func(i int) {
		part[i] = newCounts(words)
		for k := i; k < len(lines); k += lots {
			r.passes(lines[k], by, part[i])
		}
	})
	out := newCounts(words)
	for _, p := range part {
		out.add(p, 1, 1)
	}
	return out
}

// Read says what each word of a line is, and how sure that is. Title says it is a headline.
func (r *Reader) read(words []string, title bool) ([]label, []float64) {
	if len(words) == 0 {
		return nil, nil
	}
	line := make([]int, len(words))
	for k, word := range words {
		line[k] = len(r.at)
		if u, ok := r.Find(word); ok && int(u) < len(r.at) {
			line[k] = int(u)
		}
	}
	by := &r.plain
	if title {
		by = &r.heads
	}
	likely := r.passes(line, by, nil)
	// The likeliest way through the whole line, so that no two words each take the same part.
	best, from := make([]float64, nStates), make([][nStates]int, len(line))
	for s := range best {
		best[s] = math.Log(by.first[s]+1e-300) + math.Log(r.said[s/stages][line[0]]+1e-300)
	}
	for k := 1; k < len(line); k++ {
		next := make([]float64, nStates)
		for t := range next {
			next[t] = math.Inf(-1)
		}
		for s, x := range best {
			for _, t := range after[s%stages] {
				if y := x + math.Log(by.next[s][t]+1e-300); y > next[t] {
					next[t], from[k][t] = y, s
				}
			}
		}
		for t := range next {
			next[t] += math.Log(r.said[t/stages][line[k]] + 1e-300)
		}
		best = next
	}
	at := 0
	for s := range best {
		best[s] += math.Log(by.last[s] + 1e-300)
		if best[s] > best[at] {
			at = s
		}
	}
	out, sure := make([]label, len(line)), make([]float64, len(line))
	for k := len(line) - 1; k >= 0; k-- {
		out[k] = label(at / stages)
		for g := range stages {
			sure[k] += likely[k][at/stages*stages+g]
		}
		at = from[k][at]
	}
	return out, sure
}

// each runs do for every i below n, on all cores. What goes wrong in one goes wrong where each was called, whose run
// it ends, and not the app.
func each(n int, do func(i int)) {
	var all sync.WaitGroup
	cores := runtime.NumCPU()
	wrong := make([]any, cores)
	var next atomic.Int64
	for c := range cores {
		all.Go(func() {
			defer func() { wrong[c] = recover() }()
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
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
