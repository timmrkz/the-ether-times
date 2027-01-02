package lens

import (
	"context"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/weigh"
)

// Story is a story that was told: the lines it is made of, its title first, and the sentences the
// user sent, in their order.
type Story struct {
	Own  []string
	Sent []string
}

// Example is a story told in lines of the web: the lens it was seen through, which lines it told in
// which order, and whether it ended there.
type Example struct {
	lens  Lens
	told  []uint32
	ended bool
	// sent is the words of what the user sent.
	sent Lens
	// long is how many words the sentences sent have that a line was found for.
	long int
	// words is how many words all they sent of it has.
	words int
	// counts is how many cases each of its steps stands for.
	counts float64
}

// found is how much of a sentence the user sent a line has to say to be the one behind it.
const found = .35

// same is how much two lines share to say the same.
const same = .6

// Sent is how a story the user sent is told in lines of w: for each sentence, the line of the web that says the
// most of it. A sentence no line says is the user's own and teaches nothing. False for a story with no such line.
func (w *Web) Sent(s Story) (Example, bool) {
	e := Example{lens: w.Grind(s.Own), sent: w.Grind(s.Sent), ended: true, counts: 1}
	light := w.through(e.lens)
	// The light tells no titles, so none is what it should have told.
	for _, sentence := range s.Sent {
		e.words += len(strings.Fields(sentence))
		q := w.Grind([]string{sentence})
		mass := float32(0)
		for u := range q {
			mass += w.says[u]
		}
		says, most := map[uint32]float64{}, 0.0
		for l := range w.through(q) {
			if light[l] == 0 || w.title(l) || slices.ContainsFunc(e.told, func(was uint32) bool { return w.shared(l, was) > same }) {
				continue
			}
			both := float32(0)
			for _, u := range w.lines[l].words {
				if q[u] > 0 {
					both += w.says[u]
				}
			}
			// What the line says beside the sentence speaks against it, and little.
			says[l] = float64(both) / (.8*float64(mass) + .2*float64(w.lines[l].mass) + 1e-6)
			most = max(most, says[l])
		}
		// Many pages tell the same, and of those that say it as well it is the brightest.
		best, bright := uint32(0), float32(0)
		for l, x := range says {
			if x > .85*most && (light[l] > bright || light[l] == bright && l < best) {
				best, bright = l, light[l]
			}
		}
		if most >= found {
			e.told = append(e.told, best)
			e.long += len(strings.Fields(sentence))
		}
	}
	return e, len(e.told) > 0
}

// pageSteps is how many lines of a page are learned from: its first say how it is told, and the rest is
// its length.
const pageSteps = 5

// Page is how the text the web knows as page i tells its story, in its first steps. Where it ends
// says nothing of where a brief does.
func (w *Web) Page(i int, counts float64) (Example, bool) {
	p := w.pages[i]
	e := Example{lens: Lens{}, counts: counts}
	for l := p.first; l < p.end; l++ {
		x := float32(.5)
		if l == p.first {
			x = 1
		} else if len(e.told) < pageSteps && len(w.lines[l].words) >= 6 {
			e.told = append(e.told, l)
		}
		for _, u := range w.lines[l].words {
			e.lens[u] = min(1, e.lens[u]+x)
		}
	}
	return e, len(e.told) >= 3
}

// Pages is how many texts w holds.
func (w *Web) Pages() int { return len(w.pages) }

// start is what light goes by before anything was learned, and spread how far each hint lies apart.
func start() weigh.Start {
	of, spread := make([]float64, hints), make([]float64, hints)
	for i := range spread {
		spread[i] = .5
	}
	// A line is told for its light and for what is new in it. All else starts at nothing.
	of[seen], of[fresh], of[over] = 1, 1, 1
	return weigh.Start{Weights: weigh.Weights{Of: of}, Spread: spread, Pull: 4}
}

// folds is how many lots the stories are dealt into, so the behavior a story is weighed by was never
// learned from that story itself.
const folds = 4

// Learn is the weights the stories told teach: first the texts that came in, and held to those, the briefs
// the user sent. Once ctx ends it stops, and what it gives is of no use.
func (w *Web) Learn(ctx context.Context, from []Example) Weights {
	all := &Behavior{}
	others := make([]*Behavior, folds)
	for f := range others {
		others[f] = &Behavior{}
	}
	for i, e := range from {
		all.pour(w, e.told, e.counts)
		for f, b := range others {
			if i%folds != f {
				b.pour(w, e.told, e.counts)
			}
		}
	}
	made := make([][]weigh.Choice, len(from))
	side(ctx, len(from), func(i int) { made[i] = w.cases(from[i], others[i%folds]) })
	var read, sent []weigh.Choice
	for i, e := range from {
		if e.ended {
			sent = append(sent, made[i]...)
		} else {
			read = append(read, made[i]...)
		}
	}
	st := start()
	st.Weights = st.LearnChoices(read)
	return Weights{Weights: st.LearnChoices(sent), behavior: all, enough: w.enough(ctx, from)}
}

// side does work for 0 to n-1 on all cores, until ctx ends. One that faults teaches nothing, and the others do.
func side(ctx context.Context, n int, work func(i int)) {
	var wait sync.WaitGroup
	var next atomic.Int64
	for range min(n, runtime.GOMAXPROCS(0)) {
		wait.Go(func() {
			defer func() { _ = recover() }()
			for i := next.Add(1) - 1; i < int64(n) && ctx.Err() == nil; i = next.Add(1) - 1 {
				work(int(i))
			}
		})
	}
	wait.Wait()
}

// LearnCuts has by learn what is left out of a line once it is told: from holds the stories sent, and
// written gives a line as it was written.
func (w *Web) LearnCuts(by *Weights, from []Example, written func(bubbles.Telling) string) {
	type line struct {
		said string
		on   onWord
	}
	var cases []weigh.Case
	var lines []line
	long := 0
	for _, e := range from {
		had := map[uint32]bool{}
		for _, l := range e.told {
			at := line{written(w.lines[l].Telling), w.on(e.lens, maps.Clone(had))}
			lines = append(lines, at)
			cases = append(cases, w.kept(at.said, e.sent, at.on)...)
			for _, u := range w.lines[l].words {
				had[u] = true
			}
		}
		long += e.long
	}
	by.cuts = cutStart().Learn(cases)
	// The user says much in words of their own, which looks as if they had left it out. So how much goes is
	// learned from how long what they sent is, beside the lines it was told from.
	by.least = 0
	for least := .05; least < .7; least += .05 {
		words := 0
		for _, l := range lines {
			words += len(strings.Fields(cut(l.said, l.on, by.cuts, least)))
		}
		if words < long {
			break
		}
		by.least = least
	}
}

// cases is each step of e as the choice it was.
func (w *Web) cases(e Example, b *Behavior) []weigh.Choice {
	t := w.begin(e.lens, b)
	var out []weigh.Choice
	for i := 0; i <= len(e.told); i++ {
		lines, of := t.choice()
		if i == len(e.told) {
			if e.ended {
				out = append(out, weigh.Choice{Of: of, Taken: len(of) - 1, Counts: e.counts})
			}
			break
		}
		if !e.ended {
			of = of[:len(of)-1]
			// A page tells itself from its top down, which says nothing of a story made of many.
			for _, h := range of {
				h[opens], h[goes], h[company] = 0, 0, 0
			}
		}
		// One the light never offers is no choice it can learn from.
		if taken := slices.Index(lines, e.told[i]); taken >= 0 {
			out = append(out, weigh.Choice{Of: of, Taken: taken, Counts: e.counts})
		}
		t.tell(e.told[i])
	}
	return out
}
