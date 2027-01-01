package lens

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
)

// Said is one line told from the words: the light went from the act to who did it, to what, and on
// to what belongs to each, over the connections of every line it lit. So it may be a line nobody
// wrote. From is the lines its connections stand in, the one that gave the most first.
type Said struct {
	Line   string
	Places []bubbles.Place
	From   []bubbles.Telling
}

// evidence is how many of the brightest lines lend their connections to a story.
const evidence = 300

// hung is a line of the web with its words hung on each other.
type hung struct {
	bubbles.Telling
	line  uint32
	light float64
	words []grammar.Hung
	keys  []string
	kids  [][]int
}

// standing is where a word stands in a line.
type standing struct{ line, at int }

// speaker tells from the words of the lines one story lit.
type speaker struct {
	by Weights
	// at is where each line of the web is in lines.
	at map[uint32]int
	voice
	t *telling
	// next are the words that stand one after the other in a line.
	next  map[[2]string]bool
	lens  Lens
	w     *Web
	lines []hung
	in    map[string][]standing
	order order
	gave  map[int]float64
	// against is how much each line speaks against what the line being told says so far.
	against map[int]float64
	// used are the names it says so far, each of which is said once.
	used map[string]bool
	// named are the names said so far of each act being told, and who did it, those of the act it is at last.
	named [][]string
}

// order is what stands before what: how often a word that is a to its head stands before one that
// is b, where "" is the head itself. It is how lines are put in words, learned from lines.
type order map[[2]string]float64

func (o order) learn(words []grammar.Hung, kids [][]int, counts float64) {
	for h, of := range kids {
		for i, a := range of {
			if a < h {
				o[[2]string{words[a].As, ""}] += counts
			} else {
				o[[2]string{"", words[a].As}] += counts
			}
			for _, b := range of[i+1:] {
				if (a < h) == (b < h) && words[a].As != words[b].As {
					o[[2]string{words[a].As, words[b].As}] += counts
				}
			}
		}
	}
}

// before is how much more often a stands before b than behind it, from -1 to 1.
func (o order) before(a, b string) float64 {
	x, y := o[[2]string{a, b}], o[[2]string{b, a}]
	return (x - y) / (x + y + 1)
}

func kidsOf(words []grammar.Hung) [][]int {
	kids := make([][]int, len(words))
	for i, h := range words {
		if h.On >= 0 && h.On != i {
			kids[h.On] = append(kids[h.On], i)
		}
	}
	return kids
}

// Near is the lines whose connections the light of lens may go over.
func (w *Web) Near(lens Lens) []bubbles.Telling {
	var out []bubbles.Telling
	for _, l := range brightest(w.begin(lens, &Behavior{}).light, evidence) {
		out = append(out, w.lines[l].Telling)
	}
	return out
}

// NearOf is the same for a story that was told.
func (w *Web) NearOf(e Example) []bubbles.Telling { return w.Near(e.lens) }

// voice is how the light goes from word to word, learned from the stories the user sent, see LearnVoice.
type voice struct {
	// follow is how much of the light on a word has to go one way for the telling to go there, and
	// glow how much a bright word there makes up for.
	follow, glow float64
	// carry is how rare a word is that carries the light whole into another line, doubt how much is left
	// of a line that has another word where one was told, and lack of one that has none.
	carry, doubt, lack float64
}

// firstVoice is the voice before anything was learned.
var firstVoice = voice{follow: .5, glow: 2, carry: 40, doubt: .4, lack: .5}

// tries are the voices next to v, one thing changed in each.
func (v voice) tries() []voice {
	var out []voice
	for _, by := range []float64{.7, 1.4} {
		for i := range 5 {
			n := v
			of := []*float64{&n.follow, &n.glow, &n.carry, &n.doubt, &n.lack}[i]
			*of *= by
			n.follow, n.doubt, n.lack = min(.9, n.follow), min(1, n.doubt), min(1, n.lack)
			out = append(out, n)
		}
	}
	return out
}

// Speak tells each step from the words: the light falls on a line, takes the act it hangs on, and
// goes on from there over the connections of all lines the story lit, for as long as most of the
// light on a word goes the same way. sent are sentences the user sent, which say how words are put in order.
func (w *Web) Speak(lens Lens, steps []Step, by Weights, sent []string, written func(bubbles.Telling) string) []Said {
	s := w.speaker(lens, by, written)
	for _, one := range sent {
		words := grammar.Hang(one)
		s.order.learn(words, kidsOf(words), 5)
	}
	if by.voice == (voice{}) {
		by.voice = firstVoice
	}
	return s.tell(len(steps), by.voice)
}

// speaker hangs the words of every line lens lights.
func (w *Web) speaker(lens Lens, by Weights, written func(bubbles.Telling) string) *speaker {
	t := w.begin(lens, by.behavior)
	s := &speaker{w: w, by: by, at: map[uint32]int{}, t: t, lens: lens, in: map[string][]standing{}, order: order{}, next: map[[2]string]bool{}}
	for _, l := range brightest(t.light, evidence) {
		h := hung{Telling: w.lines[l].Telling, line: l, light: float64(t.light[l]), words: grammar.Hang(written(w.lines[l].Telling))}
		h.kids = kidsOf(h.words)
		was := ""
		for i, x := range h.words {
			key := strings.ToLower(x.Text)
			h.keys = append(h.keys, key)
			s.in[key] = append(s.in[key], standing{len(s.lines), i})
			s.next[[2]string{was, key}] = true
			was = key
		}
		s.order.learn(h.words, h.kids, 1)
		s.at[l] = len(s.lines)
		s.lines = append(s.lines, h)
	}
	return s
}

// tell is the n lines the light tells by v.
func (s *speaker) tell(n int, v voice) []Said {
	w, t := s.w, s.t
	s.voice = v
	clear(t.said)
	t.told = nil
	var out []Said
	for range n {
		for i := range s.lines {
			l := s.lines[i].line
			s.lines[i].light = float64(t.light[l]) * t.fresh(l) * t.pages[w.lines[l].page]
		}
		// What the light goes on with is learned for lines, and the acts they hang on take it from them all. Of the
		// likeliest it tells the one that says the most that is bright and not told yet.
		var grown limb
		var gave map[int]float64
		best := 0.0
		acts := s.acts()
		for _, act := range most(acts, actsTried) {
			s.gave, s.against, s.used, s.named = map[int]float64{}, map[int]float64{}, map[string]bool{}, nil
			tried := s.grow(act, "", "", s.brightest(act), nil)
			x := 0.0
			tried.each(func(word string) {
				if u, ok := w.find(word); ok && !t.said[uint32(u)] {
					x += s.bright(strings.ToLower(word))
				}
			})
			if x *= acts[act]; x > best {
				best, grown, gave = x, tried, s.gave
			}
		}
		s.gave = gave
		if len(grown.kids) == 0 {
			continue
		}
		said := Said{Line: s.say(grown)}
		grown.each(func(word string) {
			if u, ok := w.find(word); ok {
				t.said[uint32(u)] = true
				said.Places = append(said.Places, bubbles.Place(u))
			}
		})
		from := make([]int, 0, len(s.gave))
		for l := range s.gave {
			from = append(from, l)
		}
		slices.SortFunc(from, func(a, b int) int { return cmp.Or(cmp.Compare(s.gave[b], s.gave[a]), cmp.Compare(a, b)) })
		// The line that gave the most stands for it in what the light told last.
		t.told = append(t.told, s.lines[from[0]].line)
		if _, ok := t.does[t.told[len(t.told)-1]]; !ok {
			t.does[s.lines[from[0]].line] = w.doing(s.lines[from[0]].line)
		}
		for _, l := range from {
			said.From = append(said.From, s.lines[l].Telling)
		}
		out = append(out, said)
	}
	return out
}

// LearnVoice has by learn how the light goes from word to word: the way that tells the stories of from the most
// like the user did, in words that stand next to each other somewhere.
func (w *Web) LearnVoice(by *Weights, from []Example, written func(bubbles.Telling) string) {
	by.voice = firstVoice
	speakers := make([]*speaker, len(from))
	side(len(from), func(i int) { speakers[i] = w.speaker(from[i].lens, *by, written) })
	score := func(v voice) float64 {
		of := make([]float64, len(from))
		side(len(from), func(i int) {
			var lines []string
			for _, s := range speakers[i].tell(len(from[i].told), v) {
				lines = append(lines, s.Line)
			}
			of[i] = speakers[i].like(lines, from[i].sent)
		})
		sum := 0.0
		for _, x := range of {
			sum += x
		}
		return sum
	}
	best := score(by.voice)
	for range rounds {
		better := false
		for _, v := range by.voice.tries() {
			if x := score(v); x > best {
				best, by.voice, better = x, v, true
			}
		}
		if !better {
			return
		}
	}
}

// rounds is how often the learning goes on from the best voice found.
const rounds = 3

// like is how much lines say what was sent and nothing else, times how many of their words stand next to
// each other in some line too, from 0 to 1.
func (s *speaker) like(lines []string, sent Lens) float64 {
	had := map[uint32]bool{}
	both, said, all, near, pairs := 0.0, 0.0, 0.0, 0.0, 0.0
	for _, l := range lines {
		was := ""
		for _, word := range grammar.Words(strings.ToLower(strings.TrimSuffix(l, "."))) {
			pairs++
			if s.next[[2]string{was, word}] {
				near++
			}
			was = word
			u, ok := s.w.find(word)
			if !ok || had[uint32(u)] || int(u) >= len(s.w.says) {
				continue
			}
			had[uint32(u)] = true
			x := math.Sqrt(float64(s.w.says[u]))
			said += x
			if sent[uint32(u)] > 0 {
				both += x
			}
		}
	}
	for u := range sent {
		all += math.Sqrt(float64(s.w.says[u]))
	}
	return 2 * both / (said + all + 1e-9) * near / (pairs + 1e-9)
}

// actsTried is how many acts are told in full to see which says the most.
const actsTried = 8

// acts is how likely the light goes on with each act, by the lines that hang on it and say who does it.
func (s *speaker) acts() map[string]float64 {
	lines, of := s.t.choice()
	chances := s.by.Chances(of)
	type voiced struct {
		act  string
		form uint32
	}
	voices := map[voiced]float64{}
	for i, line := range lines {
		n, ok := s.at[line]
		if !ok {
			continue
		}
		l := &s.lines[n]
		for at, h := range l.words {
			if h.On < 0 && slices.ContainsFunc(l.kids[at], func(k int) bool { return strings.HasPrefix(l.words[k].As, "nsubj") }) {
				one := voiced{l.keys[at], s.w.lines[line].form}
				voices[one] = max(voices[one], chances[i])
			}
		}
	}
	// What one site says of everything in the same words is one voice, and many sites are many.
	acts := map[string]float64{}
	for one, x := range voices {
		acts[one.act] += x
	}
	return acts
}

// brightest is the line with the most light that hangs on act.
func (s *speaker) brightest(act string) int {
	best := -1
	for _, at := range s.in[act] {
		if s.lines[at.line].words[at.at].On < 0 && (best < 0 || s.lines[at.line].light > s.lines[best].light) {
			best = at.line
		}
	}
	return best
}

// bright is how much of the lens lies on a word, from 0 to 1.
func (s *speaker) bright(key string) float64 {
	u, ok := s.w.find(key)
	if !ok {
		return 0
	}
	return float64(s.lens[uint32(u)]) * max(s.own(key), .1)
}

// limb is a word of a line being told and what hangs on it.
type limb struct {
	id, text, as string
	// mark is the comma or colon between it and the rest, where most lines have one there.
	mark string
	kids []limb
	// votes is how much light of the lines that hold both says that one of two kids, or the word
	// itself, which is "", stands before the other.
	votes map[[2]string]float64
}

func (l limb) each(do func(word string)) {
	do(l.text)
	for _, k := range l.kids {
		k.each(do)
	}
}

// own is how much a word is one thing wherever it stands, from 0 to 1: a name is, and carries the light
// into another line, a common word is another thing in each.
func (s *speaker) own(key string) float64 {
	u, ok := s.w.find(key)
	if !ok || int(u) >= len(s.w.says) || digit(key) {
		return 0
	}
	return min(1, float64(s.w.says[u])/s.carry)
}

// slot is what the word at k of l is to the one it hangs on: its role, and the small word that says which
// of several, "obl in".
func (l *hung) slot(k int) string {
	as := l.words[k].As
	if as == "obl" || as == "nmod" || as == "advcl" || as == "acl" {
		for _, x := range l.kids[k] {
			if r := l.words[x].As; r == "case" || r == "mark" {
				return as + " " + l.keys[x]
			}
		}
	}
	return as
}

// glimmer is a word where it stands in a line, and the light on it there.
type glimmer struct {
	standing
	light float64
	// fits says it hangs there on the same word, as the same.
	fits bool
}

// grow is the word key, which is as to the word on, with all that most of its light goes on to. from is the
// line the light fell on.
func (s *speaker) grow(key, on, as string, from int, above []string) limb {
	var all []glimmer
	own := s.own(key)
	for _, at := range s.in[key] {
		l := &s.lines[at.line]
		h := l.words[at.at]
		x := l.light * l.light
		fits := h.On < 0 && on == "" || h.On >= 0 && on != "" && l.keys[h.On] == on && h.As == as
		if !fits {
			x *= own
		}
		if at.line == from {
			x *= 2
		}
		x *= 1 - s.against[at.line]
		if x > 0 {
			all = append(all, glimmer{at, x, fits})
		}
	}
	texts := map[string]float64{}
	for _, a := range all {
		word := s.lines[a.line].words[a.at]
		if word.Kind != "PROPN" && own < .2 && word.Text[1:] == strings.ToLower(word.Text[1:]) {
			word.Text = strings.ToLower(word.Text) // large only where it opened a line
		}
		texts[word.Text] += a.light
	}
	out := limb{id: as + " " + key, text: heaviest(texts), as: as, votes: map[[2]string]float64{}}
	above = append(slices.Clone(above), key)
	act := slices.ContainsFunc(all, func(a glimmer) bool { return a.line == from && s.lines[a.line].words[a.at].Kind == "VERB" })
	if act || on == "" {
		s.named = append(s.named, nil)
		defer func() { s.named = s.named[:len(s.named)-1] }()
	}
	if own > .2 {
		s.used[key] = true
	}
	// Who did it counts as a name whatever they are called.
	if n := len(s.named); n > 0 && (own > .2 || strings.HasPrefix(as, "nsubj")) {
		s.named[n-1] = append(s.named[n-1], key)
	}
	had := map[string]bool{}
	first := slices.Clone(all)
	for len(above) < 9 {
		// First what the word asks for, who or how many, and then the brightest that fills it.
		sum, slots, kids := 0.0, map[string]float64{}, map[string]map[string]float64{}
		for _, a := range all {
			sum += a.light
			l := &s.lines[a.line]
			here := map[string]bool{}
			for _, k := range l.kids[a.at] {
				slot := l.slot(k)
				if l.words[k].As == "punct" || had[slot+" "+l.keys[k]] || slices.Contains(above, l.keys[k]) || s.used[l.keys[k]] || strings.HasPrefix(l.keys[k], "http") {
					continue
				}
				// What "it" is stands in its own line, so nothing with one goes into another.
				if a.line != from && l.points(k) {
					continue
				}
				light := a.light
				if l.counts(k) {
					// A number is of one thing that one did: it comes from no line that tells of others.
					if !a.fits {
						continue
					}
					light *= s.names(l, a.at)
				}
				if !here[slot] {
					slots[slot] += light
					here[slot] = true
				}
				if kids[slot] == nil {
					kids[slot] = map[string]float64{}
				}
				kids[slot][l.keys[k]] += light
			}
		}
		// Most lines on it have that part, or fewer and it is bright.
		slot, kid, odds := "", "", 0.0
		for _, x := range most(slots, len(slots)) {
			k := heaviest(kids[x])
			if strings.HasPrefix(x, "nsubj") && (slots[x]/sum >= s.follow || s.has(all, from, x, k)) {
				// Who did it comes first, since what they did, and how much, is theirs alone. The line the light came
				// by says it, though others tell of the same act by somebody else.
				slot, kid, odds = x, k, 1
				break
			}
			if o := slots[x] / sum * (1 + s.glow*s.bright(k)); o > odds {
				slot, kid, odds = x, k, o
			}
		}
		if odds < s.follow {
			break
		}
		had[slot+" "+kid] = true
		line, top := from, 0.0
		for i, a := range all {
			l := &s.lines[a.line]
			if slices.ContainsFunc(l.kids[a.at], func(k int) bool { return l.keys[k] == kid && l.slot(k) == slot }) {
				s.gave[a.line] += a.light
				if a.light > top {
					line, top = a.line, a.light
				}
			} else if slices.ContainsFunc(l.kids[a.at], func(k int) bool { return l.slot(k) == slot }) {
				// A line with another there tells of something else.
				all[i].light = 0
				if digit(kid) {
					s.against[a.line] = 1
				} else {
					s.against[a.line] = 1 - (1-s.against[a.line])*s.doubt
				}
			} else {
				all[i].light *= s.lack
			}
		}
		role := strings.Fields(slot)[0]
		grown := s.grow(kid, key, role, line, above)
		if alone := s.nearest(first, kid, slot); alone >= 0 && s.lacks(grown, kid) {
			// The lines don't agree on the number, so this part is told by the nearest of them alone.
			was := s.against
			line = alone
			s.against = map[int]float64{}
			for i := range s.lines {
				s.against[i] = 1
			}
			s.against[line] = 0
			grown = s.grow(kid, key, role, line, above)
			s.against = was
		}
		if !s.lacks(grown, kid) {
			out.kids = append(out.kids, grown)
		}
	}
	chosen := map[string]bool{}
	for _, k := range out.kids {
		chosen[k.id] = true
	}
	marks := map[string]map[string]float64{}
	for _, a := range first {
		l := &s.lines[a.line]
		for i, k := range l.kids[a.at] {
			id := l.words[k].As + " " + l.keys[k]
			if !chosen[id] {
				continue
			}
			vote := func(one, two string, before bool) {
				if !before {
					one, two = two, one
				}
				out.votes[[2]string{one, two}] += a.light
			}
			vote(id, "", k < a.at)
			if marks[id] == nil {
				marks[id] = map[string]float64{}
			}
			marks[id][l.mark(k, a.at)] += a.light
			for _, o := range l.kids[a.at][i+1:] {
				if other := l.words[o].As + " " + l.keys[o]; chosen[other] && other != id {
					vote(id, other, k < o)
				}
			}
		}
	}
	for i := range out.kids {
		out.kids[i].mark = heaviest(marks[out.kids[i].id])
	}
	// What stands before a colon is the heading a page gave its line, and no part of the act.
	out.kids = slices.DeleteFunc(out.kids, func(k limb) bool {
		if k.as == "case" && (strings.HasSuffix(k.id, " 's") || strings.HasSuffix(k.id, " ’s")) && as != "nmod:poss" {
			return true // it belongs to where the word owned something
		}
		return act && on == "" && k.mark == ":" && out.votes[[2]string{k.id, ""}] > out.votes[[2]string{"", k.id}]
	})
	return out
}

// has says the line from, one of all, has kid in slot.
func (s *speaker) has(all []glimmer, from int, slot, kid string) bool {
	l := &s.lines[from]
	return slices.ContainsFunc(all, func(a glimmer) bool {
		return a.line == from && slices.ContainsFunc(l.kids[a.at], func(k int) bool { return l.keys[k] == kid && l.slot(k) == slot })
	})
}

// names is how much of the names told so far of this act stand with the act the word at k of l belongs to, from 0
// to 1. An act with no name yet goes by those of the act it hangs on.
func (s *speaker) names(l *hung, k int) float64 {
	var told []string
	for i := len(s.named) - 1; i >= 0 && len(told) == 0; i-- {
		told = s.named[i]
	}
	has, all := 0.0, 0.0
	here := l.clause(k)
	for _, name := range told {
		x := max(s.own(name), .1)
		all += x
		if here[name] {
			has += x
		}
	}
	if all == 0 {
		return 1
	}
	return has / all * has / all
}

// clause is the words that stand with the act the word at k belongs to, without those of other acts. One that names
// nobody who did it, "and sold them", shares those of the act before it.
func (l *hung) clause(k int) map[string]bool {
	out := map[string]bool{}
	var take func(at int)
	take = func(at int) {
		out[l.keys[at]] = true
		for _, x := range l.kids[at] {
			if l.words[x].Kind != "VERB" {
				take(x)
			}
		}
	}
	for range l.words {
		for l.words[k].On >= 0 && l.words[k].Kind != "VERB" {
			k = l.words[k].On
		}
		take(k)
		if l.words[k].On < 0 || slices.ContainsFunc(l.kids[k], func(x int) bool { return strings.HasPrefix(l.words[x].As, "nsubj") }) {
			break
		}
		k = l.words[k].On
	}
	return out
}

// nearest is the line of all with kid in slot that holds the most names told so far, below zero where none
// holds most of them.
func (s *speaker) nearest(all []glimmer, kid, slot string) int {
	line, best := -1, 0.0
	for _, a := range all {
		l := &s.lines[a.line]
		if !a.fits || !slices.ContainsFunc(l.kids[a.at], func(k int) bool { return l.keys[k] == kid && l.slot(k) == slot }) {
			continue
		}
		if x := s.names(l, a.at); x > .4 && x*l.light > best {
			best, line = x*l.light, a.line
		}
	}
	return line
}

// lacks says l is a word that nearly always has a number, and has none: "$ million" says nothing. So does an act
// with nothing on it, where nearly all lines have something, like "cases involving".
func (s *speaker) lacks(l limb, key string) bool {
	if len(l.kids) == 0 {
		acts := 0
		for _, at := range s.in[key] {
			h := &s.lines[at.line]
			if h.words[at.at].Kind == "VERB" && slices.ContainsFunc(h.kids[at.at], func(k int) bool { return !strings.Contains("punct aux mark case", h.words[k].As) }) {
				acts++
			}
		}
		if acts*5 > len(s.in[key])*4 {
			return true
		}
	}
	has := false
	l.each(func(word string) { has = has || digit(strings.TrimLeft(word, "-+$")) })
	if has {
		return false
	}
	with := 0
	for _, at := range s.in[key] {
		if s.lines[at.line].counts(at.at) {
			with++
		}
	}
	return with*5 > len(s.in[key])*4
}

// counts says a number stands at k or under it.
func (l *hung) counts(k int) bool {
	return digit(strings.TrimLeft(l.keys[k], "-+$")) || slices.ContainsFunc(l.kids[k], l.counts)
}

// points says the word at k, or one under it, stands for a thing named elsewhere, "it" or "which".
func (l *hung) points(k int) bool {
	return l.words[k].Kind == "PRON" || slices.ContainsFunc(l.kids[k], l.points)
}

// mark is the comma or colon between what hangs on k and its head, "" where there is none.
func (l *hung) mark(k, head int) string {
	from, to := l.reach(k)
	at := from - 1
	if k < head {
		at = to + 1
	}
	if at >= 0 && at < len(l.words) && strings.Contains(",:;", l.keys[at]) {
		return l.keys[at]
	}
	return ""
}

// reach is the first and the last word of what hangs on k.
func (l *hung) reach(k int) (from, to int) {
	from, to = k, k
	for _, x := range l.kids[k] {
		if l.words[x].As != "punct" {
			a, b := l.reach(x)
			from, to = min(from, a), max(to, b)
		}
	}
	return from, to
}

func heaviest(of map[string]float64) string {
	best := ""
	for t, x := range of {
		if best == "" || x > of[best] || x == of[best] && t < best {
			best = t
		}
	}
	return best
}

// say puts a limb in words, each before or behind its head as such words stand.
func (s *speaker) say(l limb) string {
	words := s.words(l)
	// Two parts may each bring the same small words, "up to up to five".
	for n := 1; n <= 3; n++ {
		for i := 0; i+2*n <= len(words); i++ {
			if slices.Equal(words[i:i+n], words[i+n:i+2*n]) {
				words = slices.Delete(words, i, i+n)
			}
		}
	}
	line := strings.Join(strings.Fields(strings.Join(words, " ")), " ")
	for _, glued := range []string{"'s", "’s", "n't", "n’t", "%"} {
		line = strings.ReplaceAll(line, " "+glued, glued)
	}
	line = strings.ReplaceAll(line, "$ ", "$")
	if line == "" {
		return ""
	}
	r := []rune(line)
	return strings.ToUpper(string(r[:1])) + string(r[1:]) + "."
}

func (s *speaker) words(l limb) []string {
	// before is how sure a stands before b, by the lines that hold both, and else by how such words stand.
	before := func(a, b limb) float64 {
		x, y := l.votes[[2]string{a.id, b.id}], l.votes[[2]string{b.id, a.id}]
		return (x-y)/(x+y+1e-9) + .1*s.order.before(a.as, b.as)
	}
	var left, right []limb
	for _, k := range l.kids {
		if before(k, limb{}) > 0 {
			left = append(left, k)
		} else {
			right = append(right, k)
		}
	}
	for _, side := range [][]limb{left, right} {
		rank := map[string]float64{}
		for _, a := range side {
			for _, b := range side {
				rank[a.id] += before(b, a)
			}
		}
		slices.SortStableFunc(side, func(a, b limb) int { return cmp.Compare(rank[a.id], rank[b.id]) })
	}
	var out []string
	for _, k := range left {
		out = append(out, s.words(k)...)
		out[len(out)-1] += k.mark
	}
	out = append(out, l.text)
	for _, k := range right {
		out[len(out)-1] += k.mark
		out = append(out, s.words(k)...)
	}
	return out
}
