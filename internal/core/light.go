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

// Step is one happening told, and what of it to say. Sure is how well it belonged, and Left how much of the lens was not told
// yet.
type Step struct {
	Hap        Hap
	Say        []Part
	Sure, Left float64
}

// lensed is where a word of the lens stands before it is told, and nowhere is for no place and for all of them.
const (
	nowhere Place = math.MaxUint32 - iota
	lensed
)

// Law is what was learned: how well a step belongs, by the spaces that steer the light, and how much a story has to tell.
// What is told uses that up. One number picks the next step and ends the story: it goes on for as long as a step makes it
// better.
type Law struct {
	Spaces
	energy float64
}

// unlearned follows the light alone, and knows no end.
func unlearned() Law { return Law{} }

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
}

func (w *Web) shine() *light {
	s := &light{w: w, in: map[Word][]Hap{}, ties: map[Hap][]Tie{}, rare: make([]float64, len(w.Words)),
		has: make([][]stood, len(w.Haps)), all: make([]float64, len(w.Haps))}
	most := math.Log2(float64(w.lines + 1))
	for u := range w.Words {
		s.rare[u] = float64(w.Says(Word(u))) / most
	}
	for i := range w.Haps {
		h := &w.Haps[i]
		if act, sure := surest(h.Act, earlier); sure > 0 {
			s.has[i] = append(s.has[i], stood{act, itself, float64(sure)})
		}
		for _, p := range slices.Sorted(maps.Keys(h.At)) {
			if t, sure := surest(h.At[p], earlier); sure > 0 {
				for _, u := range w.Things[t] {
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
	// used is how much was told, and right how much of it likely fits and was understood.
	used, right float64
	// opens is how much its texts say where they open.
	opens float64
	// falls is how much light falls on each happening in each round, and first the most of the last round at the start.
	falls [around]falls
	first float64
	// whole is all the light the story began with.
	whole float64
	// untied leaves the ties out, where a text is told again that the web has, since they would give it away.
	untied bool
	// moved is how the light got to what was told, and asked what that told and answered, each dimmer with every step since.
	moved, asked []Lit
}

func (s *light) begin(lens Lens) *walk {
	t := &walk{light: s, lens: lens, lit: map[Word]*lit{}, done: map[Hap]bool{}, toldBy: map[Word][]Hap{}}
	for u, x := range lens {
		if x > 0 {
			t.lit[u] = &lit{x, lensed, 0}
		}
	}
	for _, u := range slices.Sorted(maps.Keys(lens)) {
		t.opens += lens[u] * t.rare[u]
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

// answer is a happening that could be told next, and the step that leads to it.
type answer struct {
	hap  Hap
	step step
	// fits is how well it fits, says how much it says that is new, right how much of that is likely right, and gives how much
	// better the story is with it.
	fits, says, right, gives float64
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

// enters is the step to h: every move the light makes into it and out of it, and what it tells and answers.
func (t *walk) enters(h Hap, by *Spaces) step {
	var out step
	all := max(t.all[h], 1e-9)
	for round := range t.falls {
		f := &t.falls[round]
		by.moved(&out, shines, Place(round), math.Log(f.on[h]/max(f.most, 1e-30)+.003))
	}
	covered := 0.0
	for _, x := range t.has[h] {
		if t.lens[x.word] > 0 {
			covered += x.sure * t.rare[x.word]
		}
	}
	by.moved(&out, covers, nowhere, covered/all)
	by.moved(&out, meets, nowhere, covered)
	met := map[Hap]bool{} // what was told that has a word of it
	for _, x := range t.has[h] {
		l := t.lit[x.word]
		if l == nil {
			continue
		}
		light := l.bright * x.sure * t.rare[x.word] / all
		by.moved(&out, from, nowhere, light)
		by.moved(&out, from, l.at, light)
		by.moved(&out, to, x.at, light)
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
		does := fresh
		if l := t.lit[x.word]; l != nil && l.used > 0 {
			does = again
		} else if filled[x.at] {
			does = another
		}
		by.moved(&out, does, nowhere, much)
		by.moved(&out, does, x.at, much)
		if u, ok := by.asks[x.at]; ok && does != again {
			out.asks = lights(out.asks, u, much)
		}
		if u, ok := by.acts[x.word]; ok && x.at == itself {
			out.asks = lights(out.asks, u, 1)
		}
	}
	if !t.untied {
		for _, tie := range t.ties[h] {
			if other := tie.From + tie.To - h; t.done[other] {
				does := behind
				if other == tie.To {
					does = before
				}
				by.moved(&out, does, nowhere, float64(tie.Sure))
				by.moved(&out, does, t.small(tie.By), float64(tie.Sure))
			}
		}
	}
	by.moved(&out, anyStep, nowhere, 1)
	by.moved(&out, used, nowhere, 1-t.left())
	by.moved(&out, dims, nowhere, math.Log(t.first/max(t.falls[around-1].most, 1e-30)))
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

// answers is the happenings light falls on that were not told, the one that gives most first.
func (t *walk) answers(law Law) []answer {
	t.run()
	var out []answer
	f := &t.falls[around-1]
	for _, h := range f.lit {
		if !t.done[h] && t.untold(h) {
			out = append(out, answer{hap: h, says: t.news(h), fits: f.on[h] / f.most})
		}
	}
	if law.behavior != nil {
		for i := range out {
			out[i].step = t.enters(out[i].hap, &law.Spaces)
		}
		l := t.offers(out)
		law.follow(l)
		for i, x := range law.fits(l) {
			out[i].fits, out[i].step.moves = x, l.moves[i]
		}
	}
	for i := range out {
		a := &out[i]
		a.right = a.says * a.fits * t.w.telling(a.hap, t.lens).kept
		a.gives = t.well(law, a.says, a.right) - t.well(law, 0, 0)
	}
	slices.SortStableFunc(out, func(a, b answer) int { return cmp.Compare(b.gives, a.gives) })
	return out
}

// offers is all steps to these after what was told.
func (t *walk) offers(all []answer) *offer {
	l := &offer{moved: t.moved, asked: t.asked}
	for _, a := range all {
		l.moves, l.asks = append(l.moves, a.step.moves), append(l.asks, a.step.asks)
	}
	return l
}

// untold says h has a word that was not told yet.
func (t *walk) untold(h Hap) bool {
	return slices.ContainsFunc(t.has[h], func(x stood) bool { return t.lit[x.word] == nil || t.lit[x.word].used == 0 })
}

// well is how well the story is likely told once more is said and so much of it is right: what is right of all it said, by that
// and by all it has to tell.
func (t *walk) well(law Law, more, right float64) float64 {
	return (t.right + right) / (t.used + more + law.energy*t.opens)
}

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

// tell tells a. What is said was used once more, shines from where it stands now, and is lit if it was dark.
func (t *walk) tell(a answer) {
	step := Step{Hap: a.hap, Sure: a.fits}
	t.moved, t.asked = since(t.moved, a.step.moves), since(t.asked, a.step.asks)
	t.used, t.right = t.used+a.says, t.right+a.right
	step.Say = t.w.Parts(a.hap, t.lens)
	for _, x := range t.has[a.hap] {
		if !t.w.says(step.Say, x) {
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

// says says x is the act or stands in one of these parts.
func (w *Web) says(parts []Part, x stood) bool {
	return x.at == itself || slices.ContainsFunc(parts, func(p Part) bool { return p.At == x.at && slices.Contains(w.Things[p.By], x.word) })
}

// mostSteps is where a story stops that found no end.
const mostSteps = 40

// Tell tells the story of lens, and nothing where its light falls on nothing the web knows.
func (w *Web) Tell(lens Lens, law Law) []Step { return w.shine().story(lens, law) }

func (s *light) story(lens Lens, law Law) []Step {
	t := s.begin(lens)
	for len(t.told) < mostSteps {
		next := t.answers(law)
		if len(next) == 0 || next[0].gives <= 0 {
			break
		}
		t.tell(next[0])
	}
	return t.told
}
