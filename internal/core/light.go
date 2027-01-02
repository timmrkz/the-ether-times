package core

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
)

// A story is told by its light. Its lens lights words, and a lit word lights what happened with it. Where several lit
// words come together in one happening that is brightest, and from there light goes on, along the ties to what was told
// beside it and back into words, a few times around the web. The brightest happening is told. What was told is used up in
// the lens, the light runs again from what is left, and the story is over when a step would cost more than it gives.
//
// What light is worth on its way is learned: how well it goes on from a word said at one place to where the word stands
// now, whether what it finds was missing so far or known already, what to ask for after what, which places are said, and
// the end. A question is a place light goes out at. No list of questions is kept anywhere, and no sentence is.
//
// It is learned by hiding, see Train: a text is hidden, the light tells it again from the rest, and the ways it took are
// made stronger or weaker by how right that was. How often it runs around, and how much of it goes along the ties and comes
// home each time, are still numbers set by hand, see around.

// Lens is how bright a story's own words are, from 0 to 1.
type Lens map[Word]float64

// A step of the behavior space is small: ask for what is missing at a place, or darken what is known there, for that
// moment only, and ask for it as if it was missing. Nothing says which to take when. What a step is worth, and which goes
// well after which, comes out of learning.

// Step is one happening told: the places of it to say, and the way the light came that gave the most, from the word Of,
// said at From before, to where it stands now, At. Asked is the place that light went out at, which is what was asked.
// Dark says something was known there and was darkened to ask. Sure is how likely this was the one to tell, among all, and
// Left how much of the lens was not told yet.
type Step struct {
	Hap             Hap
	Say             []Place
	Of              Word
	From, At, Asked Place
	Dark            bool
	Sure, Left      float64
}

// lensed is where a word of the lens stands before it is told, and nowhere is for no place and for all of them.
const (
	nowhere Place = math.MaxUint32 - iota
	lensed
)

// way is something the light can do that is worth more or less: what, and between which places.
type way struct {
	what     what
	from, to Place
	// dark is for what goes after what: whether the step before, which asked for from, darkened it.
	dark bool
}

func on(what what, from, to Place) way { return way{what, from, to, false} }

type what uint8

const (
	shines     what = iota // light falls on a happening in the round from
	share                  // light goes on from a word said at from to where it stands now, to, as a share of all that says
	missed                 // what stands at to is new, and nothing stood there in what was told of the same words
	known                  // what stands at to is new, and something else stood there
	again                  // what stands at to was told already
	thenAsk                // a step asks for what is missing at to after one that asked for from
	thenDarken             // a step darkens what stands at to after one that asked for from
	tied                   // what was told is tied to it, by from
	leads                  // it is tied to what was told, by from, and stood before it
	covers                 // how much of what it says the story's own words say, as a share
	meets                  // the same, all together, so that one word of a story is less than four
	pays                   // a step is worth its energy
	unlit                  // the same, by how much of the lens was told
	dimmer                 // by how much less light falls on anything than at its start
	likely                 // by how likely it was among all
	voiced                 // what stands at to is said
	voicedNew              // and was not told yet
	voicedLit              // and the lens lights it
	whats                  // how many there are
)

// went is a way taken, and how much light took it.
type went struct {
	way
	much float64
}

// worths is what every way is worth.
type worths struct {
	of []float64
	// moved is how much each was changed so far, since what changed often has settled and moves less.
	moved []float64
}

// Law is what was learned: by what ways one step is better than another, and by what ways a step belongs to the story at
// all. These differ, since the best of many steps may still be of something else.
type Law struct {
	worths
	belongs worths
	// energy is how much a story has to tell. What is told uses it up, and what was right of it gives some back, so the
	// story is over when the next step is likely to give less for what it uses than the steps so far.
	energy float64
}

// mostPlaces is how many places a law tells apart, those that are none in particular among them.
const mostPlaces = 256

// number is that of a way in a law. Places met after the first two hundred and fifty or so share one.
func (w way) number() int {
	n := int(w.what) * 2
	if w.dark {
		n++
	}
	for _, p := range [2]Place{w.from, w.to} {
		switch {
		case p == nowhere:
			p = mostPlaces - 1
		case p == lensed:
			p = mostPlaces - 2
		case p == itself:
			p = mostPlaces - 3
		case p > mostPlaces-4:
			p = mostPlaces - 4
		}
		n = n*mostPlaces + int(p)
	}
	return n
}

// unlearned follows the light, all ways worth the same, and knows no end.
func unlearned() Law {
	n := 2 * int(whats) * mostPlaces * mostPlaces
	l := Law{worths: worths{make([]float64, n), make([]float64, n)}, belongs: worths{make([]float64, n), make([]float64, n)}}
	l.of[on(shines, around-1, nowhere).number()] = 1
	return l
}

func (l worths) worth(w way) float64 { return l.of[w.number()] }

func (l worths) sum(all []went) float64 {
	sum := 0.0
	for _, w := range all {
		sum += l.worth(w.way) * w.much
	}
	return sum
}

// stood is a word of a happening: at which place, and how sure the web is of it.
type stood struct {
	word Word
	at   Place
	sure float64
}

// earlier takes the one that came first of those as sure.
func earlier[T cmp.Ordered](a, b T) bool { return a < b }

// light is a web made ready to be lit.
type light struct {
	w    *Web
	in   map[Word][]Hap
	ties map[Hap][]Tie
	// rare is how much a word says, by how seldom it is heard.
	rare []float64
	// has is what stands in a happening, what happens at itself, and all how much that says together.
	has [][]stood
	all []float64
	// alone says a happening stands as a line of its own, see Whole.
	alone []bool
}

func (w *Web) shine() *light {
	s := &light{w: w, in: map[Word][]Hap{}, ties: map[Hap][]Tie{}, rare: make([]float64, len(w.Words)),
		has: make([][]stood, len(w.Haps)), all: make([]float64, len(w.Haps)), alone: make([]bool, len(w.Haps))}
	heard := 1.0
	for _, n := range w.Heard {
		heard += float64(n)
	}
	for u, n := range w.Heard {
		s.rare[u] = math.Pow(math.Log(heard/(1+float64(n)))/math.Log(heard), 2)
	}
	for i := range w.Haps {
		h := &w.Haps[i]
		s.alone[i] = w.Whole(Hap(i)) >= .5
		if act, sure := surest(h.Act, earlier); sure > 0 {
			s.has[i] = append(s.has[i], stood{act, itself, float64(sure)})
		}
		for _, p := range slices.Sorted(maps.Keys(h.At)) {
			if t, sure := surest(h.At[p], earlier); sure > 0 {
				for _, u := range w.Lights(t) {
					s.has[i] = append(s.has[i], stood{u, p, float64(sure)})
				}
			}
		}
		for _, x := range s.has[i] {
			s.all[i] += x.sure * s.rare[x.word]
			if in := s.in[x.word]; len(in) == 0 || in[len(in)-1] != Hap(i) {
				s.in[x.word] = append(in, Hap(i))
			}
		}
	}
	for _, t := range w.Ties {
		s.ties[t.From] = append(s.ties[t.From], t)
		s.ties[t.To] = append(s.ties[t.To], t)
	}
	return s
}

// lit is a word light comes from: how bright it is, where it was said last, and how often.
type lit struct {
	bright float64
	at     Place
	used   int
}

// walk is a story being told.
type walk struct {
	*light
	lens Lens
	lit  map[Word]*lit
	done map[Hap]bool
	// toldBy is what was told with each word in it.
	toldBy map[Word][]Hap
	told   []Step
	// used is how much was told, and right how much of it likely belongs to the story.
	used, right float64
	// falls is how much light falls on each happening in each round, and first the most of the last round at the start.
	falls [around]falls
	first float64
	// whole is all the light the story began with.
	whole float64
	// untied leaves the ties out, where a text is told again that the web has, since they would give it away.
	untied bool
	// moves is how the law should change by what was compared so far.
	moves, belongs []went
	// ends is how well it was told before each step.
	ends []ended
}

func (s *light) begin(lens Lens) *walk {
	t := &walk{light: s, lens: lens, lit: map[Word]*lit{}, done: map[Hap]bool{}, toldBy: map[Word][]Hap{}}
	for u, x := range lens {
		if x > 0 {
			t.lit[u] = &lit{x, lensed, 0}
		}
	}
	return t
}

// left is how much of the lens was not told yet.
func (t *walk) left() float64 {
	left, all := 0.0, 1e-9
	for _, u := range slices.Sorted(maps.Keys(t.lens)) {
		x := t.lens[u] * t.rare[u]
		all += x
		if t.lit[u] != nil && t.lit[u].used == 0 {
			left += x
		}
	}
	return left / all
}

// answer is a happening that could be told next, and the ways light took into it and out of it.
type answer struct {
	hap  Hap
	ways []went
	// light is what all of them are worth.
	light float64
}

// falls is how much light falls on each happening, and on which.
type falls struct {
	on   []float64
	lit  []Hap
	most float64
}

func (f *falls) add(h Hap, x float64) {
	if f.on[h] == 0 {
		f.lit = append(f.lit, h)
	}
	f.on[h] += x
}

// fell keeps the brightest, and none that is next to nothing beside them.
func (f *falls) fell(keep int) {
	most := 0.0
	for _, h := range f.lit {
		most = max(most, f.on[h])
	}
	f.lit = slices.DeleteFunc(f.lit, func(h Hap) bool {
		if f.on[h] >= most*.01 {
			return false
		}
		f.on[h] = 0
		return true
	})
	slices.SortFunc(f.lit, func(a, b Hap) int { return cmp.Or(cmp.Compare(f.on[b], f.on[a]), cmp.Compare(a, b)) })
	for _, h := range f.lit[min(keep, len(f.lit)):] {
		f.on[h] = 0
	}
	f.lit = f.lit[:min(keep, len(f.lit))]
	if f.most = 0; len(f.lit) > 0 {
		f.most = f.on[f.lit[0]]
	}
}

const (
	// around is how often light runs around the web for a step: from words into what happened, along the ties, and back
	// into words.
	around = 3
	// reach is how many happenings it goes on from, the brightest.
	reach = 300
	// along is how much of the light goes on along the ties, and home how much of it comes from the story again each round.
	along, home = .5, .5
	// faint is how little light a word may bring into each happening, held against the word that brings most, for it to be
	// followed there. A word of tens of thousands of happenings brings hardly any, and following it takes most of the time.
	faint = .005
	// dark is what keeps a happening that says hardly anything from being the brightest.
	dark = .5
	// afterglow is how bright a word is that was told and is not the story's own.
	afterglow = .25
)

// source is where the light of the story comes from now. A word of the lens that was told is used up, a bit more each time,
// and what was told beside it glows a little. So there
// is less of it with every step: energy is what is left of the light the story began with.
func (t *walk) source() (lit map[Word]float64, energy float64) {
	out, all := map[Word]float64{}, 0.0
	for _, u := range slices.Sorted(maps.Keys(t.lit)) {
		l := t.lit[u]
		x := l.bright
		if t.lens[u] == 0 {
			x = afterglow
		}
		x *= t.rare[u] / float64(1+l.used*l.used)
		out[u] = x
		all += x
	}
	if t.whole == 0 {
		t.whole = max(all, 1e-9)
	}
	for u := range out {
		out[u] /= t.whole
	}
	return out, all / t.whole
}

// run lets the light run around the web. Where several lit words come together in one happening it is far brighter than
// several with one each: the light that comes in is squared, and shared by all it says.
func (t *walk) run() {
	from, energy := t.source()
	lit := from
	for round := range t.falls {
		f := &t.falls[round]
		if f.on == nil {
			f.on = make([]float64, len(t.has))
		}
		for _, h := range f.lit {
			f.on[h] = 0
		}
		f.lit = f.lit[:0]
		words := slices.Sorted(maps.Keys(lit))
		most := 0.0
		for _, u := range words {
			most = max(most, lit[u]/math.Sqrt(float64(len(t.in[u])+1)))
		}
		for _, u := range words {
			x := lit[u] / math.Sqrt(float64(len(t.in[u])))
			if x < most*faint {
				continue
			}
			for _, h := range t.in[u] {
				f.add(h, x)
			}
		}
		for _, h := range f.lit {
			f.on[h] *= f.on[h] / (t.all[h] + dark)
		}
		f.fell(reach)
		if !t.untied {
			for i, n := 0, len(f.lit); i < n; i++ {
				h := f.lit[i]
				x := along * f.on[h] / float64(max(1, len(t.ties[h])))
				for _, tie := range t.ties[h] {
					f.add(tie.From+tie.To-h, x*float64(tie.Sure))
				}
			}
			f.fell(reach)
		}
		if round == around-1 {
			break
		}
		next, all := map[Word]float64{}, 0.0
		for _, h := range f.lit {
			for _, x := range t.has[h] {
				y := f.on[h] * x.sure * t.rare[x.word] / (t.all[h] + dark)
				next[x.word] += y
				all += y
			}
		}
		for u := range next {
			next[u] *= (1 - home) * energy / max(all, 1e-30)
		}
		for u, x := range from {
			next[u] += home * x
		}
		lit = next
	}
	if t.first == 0 {
		t.first = t.falls[around-1].most
	}
}

// enters is every way light takes into h and out of it.
func (t *walk) enters(h Hap) []went {
	var out []went
	all := max(t.all[h], 1e-9)
	for round := range t.falls {
		f := &t.falls[round]
		out = append(out, went{on(shines, Place(round), nowhere), math.Log(f.on[h]/max(f.most, 1e-30) + .003)})
	}
	covered := 0.0
	for _, x := range t.has[h] {
		if t.lens[x.word] > 0 {
			covered += x.sure * t.rare[x.word]
		}
	}
	out = append(out, went{on(covers, nowhere, nowhere), covered / all}, went{on(meets, nowhere, nowhere), covered})
	met := map[Hap]bool{} // what was told that has a word of it
	for _, x := range t.has[h] {
		l := t.lit[x.word]
		if l == nil {
			continue
		}
		light := l.bright * x.sure * t.rare[x.word] / all
		out = append(out, went{on(share, nowhere, nowhere), light}, went{on(share, l.at, x.at), light})
		for _, g := range t.toldBy[x.word] {
			met[g] = true
		}
	}
	filled := map[Place]bool{}
	for _, g := range slices.Sorted(maps.Keys(met)) {
		for _, x := range t.has[g] {
			filled[x.at] = true
		}
	}
	for _, x := range t.has[h] {
		much := x.sure * t.rare[x.word] / all
		kind := missed
		if l := t.lit[x.word]; l != nil && l.used > 0 {
			kind = again
		} else if filled[x.at] {
			kind = known
		}
		out = append(out, went{on(kind, nowhere, nowhere), much}, went{on(kind, nowhere, x.at), much})
		if n := len(t.told); n > 0 {
			then, before := thenDarken, t.told[n-1]
			if kind == missed {
				then = thenAsk
			}
			out = append(out, went{way{then, before.Asked, x.at, before.Dark}, much})
		}
	}
	if !t.untied {
		for _, tie := range t.ties[h] {
			if other := tie.From + tie.To - h; t.done[other] {
				before := tied
				if other == tie.To {
					before = leads
				}
				out = append(out, went{on(before, nowhere, nowhere), float64(tie.Sure)}, went{on(before, t.small(tie.By), nowhere), float64(tie.Sure)})
			}
		}
	}
	return out
}

// small is the place a small word leads to, where it leads to one.
func (t *walk) small(u Word) Place {
	if int(u) < len(t.w.Words) {
		if p, ok := t.w.place[strings.ToLower(t.w.Words[u])]; ok {
			return p
		}
	}
	return Place(u) // one of its own, "next"
}

// gives is how much of what the next step would say is likely to be what the story needs, from 0 to 1, and by what.
func (t *walk) gives(a answer, sure float64, law Law) (float64, []went) {
	ways := append(slices.Clone(a.ways), went{on(pays, nowhere, nowhere), 1}, went{on(unlit, nowhere, nowhere), 1 - t.left()},
		went{on(dimmer, nowhere, nowhere), math.Log(t.first / max(t.falls[around-1].most, 1e-30))},
		went{on(likely, nowhere, nowhere), math.Log(sure)})
	return 1 / (1 + math.Exp(-law.belongs.sum(ways))), ways
}

// answers is the happenings light falls on that were not told, the brightest first.
func (t *walk) answers(law Law) []answer {
	t.run()
	var out []answer
	lit := t.falls[around-1].lit
	// A story that lights nothing that stands as a line is told by what it does light, since a line with a hole in it says
	// more than none.
	whole := len(t.told) > 0 || slices.ContainsFunc(lit, func(h Hap) bool { return t.alone[h] })
	for _, h := range lit {
		if !t.done[h] && t.untold(h) && (t.alone[h] || !whole) {
			ways := t.enters(h)
			out = append(out, answer{h, ways, law.sum(ways)})
		}
	}
	slices.SortStableFunc(out, func(a, b answer) int { return cmp.Compare(b.light, a.light) })
	return out
}

// untold says h has a word that was not told yet.
func (t *walk) untold(h Hap) bool {
	return slices.ContainsFunc(t.has[h], func(x stood) bool { return t.lit[x.word] == nil || t.lit[x.word].used == 0 })
}

// chances is how likely each of these is the one to tell, by how bright it is.
func chances(of []answer) []float64 {
	most, sum := math.Inf(-1), 0.0
	for _, a := range of {
		most = max(most, a.light)
	}
	out := make([]float64, len(of))
	for i, a := range of {
		out[i] = math.Exp(a.light - most)
		sum += out[i]
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}

// spot is a place of a happening that could be said.
type spot struct {
	at   Place
	ways []went
}

func (t *walk) parts(h Hap) []spot {
	var out []spot
	for _, x := range t.has[h] {
		if x.at == itself {
			continue
		}
		if len(out) == 0 || out[len(out)-1].at != x.at {
			out = append(out, spot{x.at, []went{{on(voiced, nowhere, nowhere), 1}, {on(voiced, nowhere, x.at), 1}}})
		}
		p := &out[len(out)-1]
		if l := t.lit[x.word]; l == nil || l.used == 0 {
			p.ways = append(p.ways, went{on(voicedNew, nowhere, nowhere), t.rare[x.word]}, went{on(voicedNew, nowhere, x.at), t.rare[x.word]})
		}
		if t.lens[x.word] > 0 {
			p.ways = append(p.ways, went{on(voicedLit, nowhere, nowhere), t.lens[x.word] * t.rare[x.word]})
		}
	}
	return out
}

// unsaid is what a place is worth at the least that is said, about one chance in five that the story needs it: a line with
// one word too many still reads, and one with a hole in it does not.
const unsaid = -1.4

// news is how much of what h says was not told yet.
func (t *walk) news(h Hap) float64 {
	sum := 0.0
	for _, x := range t.has[h] {
		if l := t.lit[x.word]; l == nil || l.used == 0 {
			sum += x.sure * t.rare[x.word]
		}
	}
	return sum
}

// needs is the energy a story has to have for a to be worth its telling after what was told.
func (t *walk) needs(a answer, sure float64, law Law) float64 {
	gives, _ := t.gives(a, sure, law)
	return t.right/max(gives, 1e-9) - t.used
}

// tell tells a. What is said was used once more, shines from where it stands now, and is lit if it was dark.
func (t *walk) tell(a answer, sure float64, law Law) {
	step := Step{Hap: a.hap, Sure: sure, From: nowhere, At: nowhere, Asked: nowhere}
	in, out := 0.0, math.Inf(-1)
	for _, w := range a.ways {
		worth := law.worth(w.way) * w.much
		switch {
		case w.what == share && w.from != nowhere:
			if worth += law.worth(on(share, nowhere, nowhere)) * w.much; worth > in {
				in, step.From, step.At = worth, w.from, w.to
			}
		case (w.what == missed || w.what == known || w.what == again) && w.to != nowhere:
			if worth += law.worth(on(w.what, nowhere, nowhere))*w.much + w.much*1e-6; worth > out {
				out, step.Asked, step.Dark = worth, w.to, w.what != missed
			}
		}
	}
	for _, x := range t.has[a.hap] {
		if l := t.lit[x.word]; l != nil && l.at == step.From && x.at == step.At {
			step.Of = x.word
		}
	}
	gives, _ := t.gives(a, sure, law)
	news := t.news(a.hap)
	t.used += news
	t.right += news * gives
	best := math.Inf(-1)
	var first Place
	for _, p := range t.parts(a.hap) {
		worth := law.sum(p.ways)
		if worth > best {
			best, first = worth, p.at
		}
		if worth >= unsaid || t.w.needs(a.hap, p.at) >= .5 {
			step.Say = append(step.Say, p.at)
		}
	}
	if len(step.Say) == 0 && !math.IsInf(best, -1) {
		step.Say = []Place{first}
	}
	for _, x := range t.has[a.hap] {
		if x.at != itself && !slices.Contains(step.Say, x.at) {
			continue
		}
		l := t.lit[x.word]
		if l == nil {
			l = &lit{bright: 1}
			t.lit[x.word] = l
		}
		l.at = x.at
		l.used++
	}
	for _, x := range t.has[a.hap] {
		t.toldBy[x.word] = append(t.toldBy[x.word], a.hap)
	}
	t.done[a.hap] = true
	step.Left = t.left()
	t.told = append(t.told, step)
}

// mostSteps is where a story stops that found no end.
const mostSteps = 40

// Tell tells the story of lens, and nothing where its light falls on nothing the web knows.
func (w *Web) Tell(lens Lens, law Law) []Step { return w.shine().story(lens, law) }

func (s *light) story(lens Lens, law Law) []Step {
	t := s.begin(lens)
	for len(t.told) < mostSteps {
		next := t.answers(law)
		if len(next) == 0 {
			break
		}
		sure := chances(next)[0]
		if t.needs(next[0], sure, law) > law.energy {
			break
		}
		t.tell(next[0], sure, law)
	}
	return t.told
}
