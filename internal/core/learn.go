package core

import (
	"context"
	"maps"
	"math"
	"slices"
)

// Hidden is a text to tell again: the light of what is left of it, and what happens in it, poured alone into a web that
// shares the words of the other. Had says that other web has the text too. Then the light learns from it what belongs
// together, and nothing from the ties, which would give the text away.
type Hidden struct {
	Lens Lens
	Told *Web
	Had  bool
}

const (
	// turns is how often the texts are told again, since what was learned changes where the light goes.
	turns = 3
	// offered is how many of the brightest answers are compared at each step, and mostTaught how many steps of a text.
	offered    = 24
	mostTaught = 12
	// atOnce is how many texts are told by one law before what they teach goes into it.
	atOnce = 16
	// pace is how far one comparison moves a way at first, and fade how much of what it is worth is lost where nothing
	// speaks for it.
	pace, fade = .1, 1e-3
)

// Train is what telling the texts again teaches. Each step is compared with the text: of all answers the light
// reaches, those that stand together in one happening of it should be the brightest. The ways into the right ones become
// worth more, and those into the others less. How much a story has to tell is learned last, as the energy by which the
// hidden texts are told again best, neither too short nor too long.
func (w *Web) Train(ctx context.Context, texts []Hidden) Law {
	law, s := unlearned(), w.shine()
	truths := make([]*light, len(texts))
	each(len(texts), func(i int) { truths[i] = texts[i].Told.shine() })
	var ends []ended
	for turn := range turns {
		for from := 0; from < len(texts); from += atOnce {
			if ctx.Err() != nil {
				return law
			}
			told := make([]*walk, min(atOnce, len(texts)-from))
			each(len(told), func(i int) {
				h := texts[from+i]
				told[i] = s.begin(h.Lens)
				told[i].untied = h.Had
				// At first it is led through the text, and then it goes its own way and learns from where that went wrong.
				told[i].retell(truths[from+i], law, turn == 0, turn == turns-1)
			})
			for _, t := range told {
				law.move(t.moves)
				law.belongs.move(t.belongs)
				ends = append(ends, t.ends...)
			}
		}
	}
	law.energy = best(ends)
	return law
}

// ended is how well a text would be told again if its story ended before a step, and the energy that step needs. First is for the
// first step of a story.
type ended struct {
	needs, rebuilt float64
	first          bool
}

// best is the energy by which the texts are told again best. A story goes on for as long as no step needs more.
func best(ends []ended) float64 {
	sums := make([]float64, energies)
	at := energies
	rest := func(rebuilt float64) {
		for ; at < energies; at++ {
			sums[at] += rebuilt
		}
	}
	was := 0.0
	for _, e := range ends {
		if e.first {
			rest(was)
			at = 0
		}
		for ; at < energies && energy(at) < e.needs; at++ {
			sums[at] += e.rebuilt
		}
		was = e.rebuilt
	}
	rest(was)
	return energy(slices.Index(sums, slices.Max(sums)))
}

// energies is how many are tried, each a quarter more than the one before.
const energies = 40

func energy(at int) float64 { return math.Pow(1.25, float64(at)) }

// retell tells truth again, and keeps what every step teaches, and with ends how well it was told before each.
func (t *walk) retell(truth *light, law Law, led, ends bool) {
	for len(t.told) < mostTaught {
		next := t.answers(law)
		if len(next) == 0 {
			return
		}
		var of []answer
		var good []float64
		goes, sum := 0, 0.0
		for i, a := range next {
			// A right answer teaches however dark it is.
			x := t.good(a.hap, truth)
			if i >= offered && x == 0 {
				continue
			}
			of, good = append(of, a), append(good, x)
			sum += x
			if led && good[len(good)-1] > good[goes] {
				goes = len(good) - 1
			}
		}
		chance := chances(of)
		if sum > 0 {
			for i, a := range of {
				teach(&t.moves, a.ways, good[i]/sum-chance[i])
			}
		}
		gives, ways := t.gives(of[goes], chance[goes], law)
		near, both := t.closest(of[goes].hap, truth)
		teach(&t.belongs, ways, both/max(t.all[of[goes].hap], 1e-9)-gives)
		for _, p := range t.parts(of[goes].hap) {
			if both == 0 {
				break // the text says nothing of it, so it teaches no place
			}
			teach(&t.moves, p.ways, t.said(of[goes].hap, p.at, near, truth)-1/(1+math.Exp(-law.sum(p.ways))))
		}
		if ends {
			t.ends = append(t.ends, ended{t.needs(of[goes], chance[goes], law), t.rebuilt(t.told, truth), len(t.told) == 0})
		}
		t.tell(of[goes], chance[goes], law)
	}
}

// good is how much h says that is new and that one happening of truth says too, less what it says that this one does not.
// So a single right word is worth little, and a whole happening much.
func (t *walk) good(h Hap, truth *light) float64 {
	_, both := t.closest(h, truth)
	return max(0, 2*both-t.all[h])
}

// teach keeps how far what ways led to was from what it should have been.
func teach(moves *[]went, ways []went, by float64) {
	if math.Abs(by) < 1e-4 {
		return
	}
	for _, w := range ways {
		*moves = append(*moves, went{w.way, by * w.much})
	}
}

// move makes each way worth more or less by what was learned of it, and the less the more often it was moved before.
func (l worths) move(moves []went) {
	for _, m := range moves {
		n := m.number()
		slope := m.much - fade*l.of[n]*math.Abs(m.much)
		l.moved[n] += slope * slope
		l.of[n] += pace * slope / math.Sqrt(l.moved[n]+1e-2)
	}
}

// closest is the happening of truth that has the most in common with h, and how much that says of what was not told yet.
func (t *walk) closest(h Hap, truth *light) (Hap, float64) { return t.nearest(t.has[h], truth) }

func (t *walk) nearest(has []stood, truth *light) (Hap, float64) {
	both := map[Hap]float64{}
	met := map[Word]bool{}
	for _, x := range has {
		if l := t.lit[x.word]; met[x.word] || l != nil && l.used > 0 {
			continue
		}
		met[x.word] = true
		for _, h := range truth.in[x.word] {
			both[h] += x.sure * t.rare[x.word]
		}
	}
	best, most := Hap(0), 0.0
	for _, h := range slices.Sorted(maps.Keys(both)) {
		if both[h] > most {
			best, most = h, both[h]
		}
	}
	return best, most
}

// said is how much of what stands at p of h the happening near of truth says too.
func (t *walk) said(h Hap, p Place, near Hap, truth *light) float64 {
	both, all := 0.0, 1e-9
	for _, x := range t.has[h] {
		if x.at != p {
			continue
		}
		all += t.rare[x.word]
		if slices.ContainsFunc(truth.has[near], func(y stood) bool { return y.word == x.word }) {
			both += t.rare[x.word]
		}
	}
	return both / all
}

// rebuilt is how much what was told and the hidden text have in common, from 0 to 1, each happening held against one: it
// falls with what is told and not in the text, and with what the text says and was not told.
func (s *light) rebuilt(told []Step, truth *light) float64 {
	t := s.begin(Lens{})
	both, said, whole := 0.0, 0.0, 0.0
	for _, step := range told {
		var has []stood
		for _, x := range s.has[step.Hap] {
			if x.at == itself || slices.Contains(step.Say, x.at) {
				has = append(has, x)
			}
		}
		_, same := t.nearest(has, truth)
		both += same
		for _, x := range has {
			if t.lit[x.word] == nil { // a name said again is no news, and no mistake
				said += x.sure * s.rare[x.word]
				t.lit[x.word] = &lit{used: 1}
			}
		}
	}
	met := map[Word]bool{}
	for _, has := range truth.has {
		for _, x := range has {
			if !met[x.word] {
				met[x.word] = true
				whole += x.sure * s.rare[x.word]
			}
		}
	}
	return 2 * both / max(said+whole, 1e-9)
}

// one in hides is a text that is kept out of the web to learn from, and shortest how many lines one has to have for that.
// Retold is how many of those the web has are told again beside them.
const (
	hides    = 10
	shortest = 2
	retold   = 400
)

// Train makes a web of texts and what its light goes by. It hides one text in ten and learns by telling those again from
// what the others say, and learns from many that it has what belongs together. Then it pours the hidden ones in as well.
func Train(ctx context.Context, texts []Text) (*Web, Law) {
	w := New(Learn(ctx, texts))
	var kept, hid []Text
	for i, t := range texts {
		if i%hides == hides/2 && len(t) >= shortest {
			hid = append(hid, t)
		} else {
			kept = append(kept, t)
		}
	}
	w.Pour(kept...)
	lessons := w.Hide(hid...)
	for i := 0; i < len(kept); i += 1 + len(kept)/retold {
		if len(kept[i]) >= shortest {
			again := w.Hide(kept[i])
			again[0].Had = true
			lessons = append(lessons, again...)
		}
	}
	law := w.Train(ctx, lessons)
	w.Pour(hid...)
	return w, law
}

// Hide pours each text alone, into a web that shares the words of w, and lights it the way a story is lit.
func (w *Web) Hide(texts ...Text) []Hidden {
	heard := slices.Clone(w.Heard)
	out := make([]Hidden, len(texts))
	for i, t := range texts {
		out[i] = Hidden{Lens: w.Lens(t), Told: w.Empty()}
		out[i].Told.Pour(t)
	}
	// What is hidden was not heard, and one the web has was heard once.
	clear(w.Heard)
	copy(w.Heard, heard)
	return out
}
