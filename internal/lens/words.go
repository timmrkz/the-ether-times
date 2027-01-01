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
	// Parts is what of the line stands like that in which text.
	Parts []Part
	// Ways is how the light went to tell it, the act first, and Acts how it lay on the acts the line could have hung
	// on, the brightest 1.
	Ways []Way
	Acts []Act
}

// Way is a connection light went over, to Word from the one that many ways on, -1 for the act, which it
// fell on. Light is how much of it arrived, and where the connection didn't hold, Held is false and nothing was told.
type Way struct {
	Word  string
	On    int
	Light float64
	Held  bool
}

// named is a word that says of whom or what a line is, and whom says it is one who did it or whom it was done to.
type named struct {
	word string
	whom bool
}

// Act is one a line can hang on, and the light on it.
type Act struct {
	Word  string
	Light float64
	Told  bool
}

// evidence is how many of the brightest lines lend their connections to a story.
const evidence = 300

// hung is a line of the web with its words hung on each other.
type hung struct {
	bubbles.Telling
	line  uint32
	light float64
	// voice is how much the line is one of its own, from 1 down to one of however many that say the same.
	voice float64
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
	named [][]named
	// ways are those the light went to tell the line being told.
	ways []Way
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

// voice is how the light goes from word to word.
type voice struct {
	// carry is how rare a word is that carries the light whole into another line, and glow how much more goes to a
	// word the brighter the lens lies on it.
	carry, glow float64
	// doubt is how much is left of a line that has another word where one was told.
	doubt float64
	// lone is how many voices have to say two words together for half the light to go from one to the other, and
	// holds the least light a connection holds with. Under it the light is gone.
	lone, holds float64
}

// alike is how steeply lines that say the same count as one voice: two that share half are two, copies are one.
const alike = 4

// plain is the voice every story is told in, set by hand.
var plain = voice{carry: 40, glow: 2, doubt: .4, lone: 2, holds: .12}

// Speak tells each step from the words: the light falls on a line, takes the act it hangs on, and
// goes on from there over the connections of all lines the story lit, as long as enough
// of it is left. sent are sentences the user sent, which say how words are put in order.
func (w *Web) Speak(lens Lens, steps []Step, by Weights, sent []string, written func(bubbles.Telling) string) ([]Said, Actions) {
	s := w.speaker(lens, by, written)
	for _, one := range sent {
		words := grammar.Hang(one)
		s.order.learn(words, kidsOf(words), 5)
	}
	return s.tell(len(steps), plain), s.actions()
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
	for i := range s.lines {
		all := 0.0
		for j := range s.lines {
			all += math.Pow(w.shared(s.lines[i].line, s.lines[j].line), alike)
		}
		s.lines[i].voice = 1 / max(all, 1)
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
		var ways []Way
		var lay []Act
		best := 0.0
		acts := s.acts()
		for _, act := range most(acts, actsTried) {
			s.gave, s.against, s.used, s.named = map[int]float64{}, map[int]float64{}, map[string]bool{}, nil
			s.ways = []Way{{Word: act, On: -1, Light: 1, Held: true}}
			tried := s.grow(act, "", "", s.brightest(act), path{light: 1})
			x := 0.0
			tried.each(func(word string) {
				if u, ok := w.find(word); ok && !t.said[uint32(u)] {
					x += s.bright(strings.ToLower(word))
				}
			})
			x *= acts[act]
			lay = append(lay, Act{Word: act, Light: x})
			if x > best {
				best, grown, gave, ways = x, tried, s.gave, s.ways
			}
		}
		s.gave = gave
		if len(grown.kids) == 0 {
			continue
		}
		for i := range lay {
			lay[i].Light /= best
			lay[i].Told = lay[i].Word == ways[0].Word
		}
		said := Said{Line: s.say(grown), Ways: ways, Acts: lay}
		said.Parts = w.Parts(said.Line)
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

// path is how the light came to a word: over the words above it, as much as it still is, by the way at.
type path struct {
	above []string
	light float64
	at    int
}

// faintest is how many of the connections of a word that didn't hold are kept, for who draws them.
const faintest = 3

// grow is the word key, which is as to the word on, with all that most of its light goes on to. from is the
// line the light fell on.
func (s *speaker) grow(key, on, as string, from int, by path) limb {
	var all []glimmer
	own := s.own(key)
	slotted := as
	as, _, _ = strings.Cut(as, " ")
	for _, at := range s.in[key] {
		l := &s.lines[at.line]
		h := l.words[at.at]
		x := l.light * l.light * l.voice
		fits := h.On < 0 && on == "" || h.On >= 0 && on != "" && l.keys[h.On] == on && l.slot(at.at) == slotted
		if !fits {
			x *= own * own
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
	by.above = append(slices.Clone(by.above), key)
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
		s.named[n-1] = append(s.named[n-1], named{key, core(as) || strings.HasPrefix(as, "nsubj")})
	}
	had := map[string]bool{}
	var frame []string
	first := slices.Clone(all)
	for len(by.above) < 9 {
		// First what the word asks for, who or how many, and then the brightest that fills it.
		sum, slots, kids := 0.0, map[string]float64{}, map[string]map[string]float64{}
		for _, a := range all {
			sum += a.light
			l := &s.lines[a.line]
			here := map[string]bool{}
			for _, k := range l.kids[a.at] {
				slot := l.slot(k)
				if l.words[k].As == "punct" || had[slot+" "+l.keys[k]] || slices.Contains(by.above, l.keys[k]) || s.used[l.keys[k]] || strings.HasPrefix(l.keys[k], "http") || strings.Contains(l.keys[k], ";") {
					continue
				}
				if !a.fits && (little(l.words[k].As) || near(l.words[k].As)) {
					continue
				}
				if a.line != from && l.denies(k) {
					continue
				}
				// What "it" is stands in its own line, so nothing with one goes into another.
				if a.line != from && l.points(k) {
					continue
				}
				if core(slot) && !l.frames(a.at, frame) {
					continue
				}
				light := a.light
				if a.fits {
					// A line that tells of others by the same act tells little of these.
					light *= .2 + .8*s.names(l, a.at, true)
				}
				if l.counts(k) {
					// A number is of one thing that one did: it comes from no line that tells of others.
					if !a.fits {
						continue
					}
					light *= s.names(l, a.at, false)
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
		var faint []Way
		for _, x := range most(slots, len(slots)) {
			k := heaviest(kids[x])
			if strings.HasPrefix(x, "nsubj") && (slots[x]/sum >= s.holds || s.has(all, from, x, k)) {
				// Who did it comes first, since what they did, and how much, is theirs alone. The line the light came
				// by says it, though others tell of the same act by somebody else.
				slot, kid, odds = x, k, 1
				break
			}
			if strings.HasPrefix(x, "advmod") || x == "det" {
				if at, no := s.denied(all, from); no != "" && x == s.lines[from].slot(at) && !had[x+" "+no] {
					slot, kid, odds = x, no, 1
					break
				}
			}
			o := slots[x] / sum * (1 + s.glow*s.bright(k))
			if loose(x) && !s.list(x, k) {
				o = by.light * min(1, o) * s.backing(key, k)
				faint = append(faint, Way{Word: k, On: by.at, Light: o})
			}
			if o > odds {
				slot, kid, odds = x, k, o
			}
		}
		if odds < s.holds {
			slices.SortStableFunc(faint, func(a, b Way) int { return cmp.Compare(b.Light, a.Light) })
			s.ways = append(s.ways, faint[:min(faintest, len(faint))]...)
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
			}
		}
		on := by
		if loose(slot) && !s.list(slot, kid) {
			on.light = odds
		}
		if !little(slot) {
			on.at = len(s.ways)
			s.ways = append(s.ways, Way{Word: kid, On: by.at, Light: on.light, Held: true})
		}
		went := len(s.ways)
		grown := s.grow(kid, key, slot, line, on)
		if alone := s.nearest(first, kid, slot); alone >= 0 && s.lacks(grown, kid) {
			// The lines don't agree on the number, so this part is told by the nearest of them alone.
			had := s.against
			line = alone
			s.against = map[int]float64{}
			for i := range s.lines {
				s.against[i] = 1
			}
			s.against[line] = 0
			s.ways = s.ways[:went]
			grown = s.grow(kid, key, slot, line, on)
			s.against = had
		}
		if s.lacks(grown, kid) || s.lost(grown, line, key, kid, slot) {
			// It says nothing by itself, so the light went there in vain.
			s.ways = s.ways[:went]
			if on.at != by.at {
				s.ways[on.at].Held = false
			}
		} else {
			if core(slot) {
				frame = append(frame, slot)
			}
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
	if slices.ContainsFunc(out.kids, func(k limb) bool { return k.as == "nmod:poss" }) {
		out.kids = slices.DeleteFunc(out.kids, func(k limb) bool { return k.as == "det" })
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

func loose(slot string) bool {
	as := strings.Fields(slot)[0]
	return slices.Contains([]string{"nmod", "obl", "advcl", "acl", "acl:relcl", "conj", "appos", "parataxis", "amod", "advmod", "nmod:npmod", "obl:npmod", "obl:tmod", "dep"}, as)
}

// denied is the word that says no to the one being told in the line from, and that line's word for it, if it has one.
func (s *speaker) denied(all []glimmer, from int) (int, string) {
	l := &s.lines[from]
	for _, a := range all {
		if a.line == from {
			for _, k := range l.kids[a.at] {
				if l.denies(k) {
					return k, l.keys[k]
				}
			}
		}
	}
	return 0, ""
}

// denies says the word at k turns what it hangs on into its opposite: "not", or "no longer".
func (l *hung) denies(k int) bool {
	return slices.Contains([]string{"not", "n't", "n’t", "never", "no", "neither", "nor", "without", "hardly", "nobody", "none"}, l.keys[k]) ||
		l.keys[k] == "longer" && slices.ContainsFunc(l.kids[k], l.denies)
}

// core says what hangs on an act in that slot is part of what the act is, as whom it was done to is.
func core(slot string) bool {
	return slices.Contains([]string{"obj", "iobj", "ccomp", "xcomp"}, slot)
}

// frames says what hangs on the word at k fills every one of slots.
func (l *hung) frames(k int, slots []string) bool {
	return !slices.ContainsFunc(slots, func(slot string) bool {
		return !slices.ContainsFunc(l.kids[k], func(x int) bool { return l.slot(x) == slot })
	})
}

// little says a word of that role only says how its head stands there.
func little(as string) bool {
	return strings.Contains(" case det mark cop aux aux:pass cc expl fixed ", " "+as+" ")
}

// near says a word of that role is its head's alone: a part of its name, whose it is, or what stands beside it.
func near(as string) bool {
	return strings.Contains(" flat compound conj nmod:poss ", " "+as+" ")
}

// list says key is one of several things in a row, which stay together: a list with one left out says something else.
func (s *speaker) list(slot, key string) bool {
	return slot == "conj" && !slices.ContainsFunc(s.in[key], func(at standing) bool { return s.lines[at.line].words[at.at].Kind == "VERB" })
}

// backing is how much the lines that hold both words say it in words of their own, from 0 to 1.
func (s *speaker) backing(a, b string) float64 {
	n, was := 0.0, -1
	for _, at := range s.in[b] {
		if at.line != was && slices.Contains(s.lines[at.line].keys, a) {
			n += s.lines[at.line].voice
		}
		was = at.line
	}
	return n / (n + s.lone)
}

// has says the line from, one of all, has kid in slot.
func (s *speaker) has(all []glimmer, from int, slot, kid string) bool {
	l := &s.lines[from]
	return slices.ContainsFunc(all, func(a glimmer) bool {
		return a.line == from && slices.ContainsFunc(l.kids[a.at], func(k int) bool { return l.keys[k] == kid && l.slot(k) == slot })
	})
}

// names is how much of the names told so far of this act stand with the act the word at k of l belongs to, from 0
// to 1. An act with no name yet goes by those of the act it hangs on. With whom only those count who did it or whom
// it was done to, since where and when are left out by many that tell of the same.
func (s *speaker) names(l *hung, k int, whom bool) float64 {
	var told []named
	for i := len(s.named) - 1; i >= 0 && len(told) == 0; i-- {
		told = s.named[i]
	}
	has, all := 0.0, 0.0
	here := l.clause(k)
	for _, n := range told {
		name := n.word
		if whom && !n.whom {
			continue
		}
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
		if x := s.names(l, a.at, false); x > .4 && x*l.light > best {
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
			if kind := h.words[at.at].Kind; (kind == "VERB" || kind == "ADV" && h.words[at.at].As != "advmod" || kind == "ADP") && slices.ContainsFunc(h.kids[at.at], func(k int) bool { return !strings.Contains("punct aux mark case", h.words[k].As) }) {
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

// lost says an act lost who did it or whom it was done to on the way, which its line says: "once the enters judgment".
func (s *speaker) lost(grown limb, line int, head, key, slot string) bool {
	l := &s.lines[line]
	for _, at := range s.in[key] {
		if h := l; at.line != line || h.words[at.at].Kind != "VERB" || h.words[at.at].On < 0 || h.keys[h.words[at.at].On] != head || h.slot(at.at) != slot {
			continue
		}
		return slices.ContainsFunc(l.kids[at.at], func(k int) bool {
			as := l.words[k].As
			return (core(as) || strings.HasPrefix(as, "nsubj")) && !slices.ContainsFunc(grown.kids, func(g limb) bool { return g.as == as })
		})
	}
	return false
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
	// A limb nobody has a word for is an empty one.
	words := slices.DeleteFunc(s.words(l), func(word string) bool { return word == "" })
	for i, word := range words[:max(len(words)-1, 0)] {
		if word == "a" || word == "an" {
			words[i] = "a"
			if strings.ContainsAny(words[i+1][:1], "aeioAEIO") {
				words[i] = "an"
			}
		}
	}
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
	return strings.ToUpper(string(r[:1])) + strings.TrimRight(string(r[1:]), ",:; ") + "."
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
