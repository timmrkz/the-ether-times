package lens

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// Open is a question a told word opened: what its Slot is to the word Of, who did it or how many of them. Light is how
// bright it is, from 0 to 1, and Answer what most pages say to it.
type Open struct {
	Slot, Of, Answer string
	Light            float64
}

// Asked is a question that was asked, the brightest then, and what the pages answered: Answer, which Pages of them say,
// and Others, what else some say. Open is every question that stood open then, this one first.
type Asked struct {
	Slot, Of string
	Answer   string
	Light    float64
	Pages    int
	Others   []string
	Open     []Open
	// who says it asks who did it, or more about them.
	who bool
}

// word is one a line tells, and what it has on it by the questions it opened.
type word struct {
	key, slot string
	at        []standing
	// off is how far behind the word it hangs on it stands.
	off  float64
	by   []string
	kids []*word
	who  bool
	// An act has what happened and the form it is told in.
	h    *happening
	form string
}

// question is one that is open. A line is none where one that must be answered is not.
type question struct {
	slot, answer string
	of           *word
	light, off   float64
	at           []standing
	others       []string
	must, small  bool
}

// faint is the light under which a question is not asked any more, and the line is over.
const faint = .3

const (
	// dull is how much a question keeps that the lens does not light the answer of.
	dull = .45
	// mostAsked is how many questions one act is told by, and shownOpen how many open ones are kept to be shown.
	mostAsked = 16
	shownOpen = 6
)

// lit is how much a question keeps by how bright the lens lies on its answer.
func (s *speaker) lit(answer string) float64 {
	return dull + (1-dull)*min(1, s.bright(answer)/.55)
}

// tells is how much a question of a thing keeps: by how bright its answer is, or by how much the word says at all. Which
// of several a thing is, "physical access", is mostly told by a word that is not the story's.
func (s *speaker) tells(answer string) float64 {
	return max(s.lit(answer), dull+(1-dull)*s.own(answer))
}

// own is one thing that happened, in words, and the questions that made the line.
type own struct {
	happening
	act   string
	words []string
	asked []Asked
	open  []Open
	// points is the things it only points to, "the relief", with no word of which.
	points []string
	// who is how many of its words say who does it, at its start.
	who int
	// does is who does it, and last what the line ends with.
	does, last one
}

// ask tells what happened by the questions its words open. The act opens the first, those such an act is mostly told
// with. The brightest is asked next, the pages answer it, each with one voice, and the answer opens its own. Once the
// brightest left is too faint, the line is over.
func (s *speaker) ask(h happening, act, form string) (own, bool) {
	out := own{happening: h, act: act}
	root := &word{key: act, h: &h, form: form}
	open, ok := s.opens(root, 1)
	if !ok {
		return out, false
	}
	said := map[string]bool{act: true}
	for len(open) > 0 && len(out.asked) < mostAsked {
		slices.SortStableFunc(open, func(a, b question) int { return cmp.Compare(b.light, a.light) })
		q := open[0]
		if q.light < s.faint {
			break
		}
		shown := opened(open)
		open = open[1:]
		if said[q.answer] && !q.must && !q.small && (q.slot != "compound" && q.slot != "flat" || q.of.h != nil || !s.proper(q)) {
			continue // the same is not said twice in a line, but "Zen Works' ZEN" has it in two names
		}
		next := s.answer(q)
		var more []question
		if ok = next != nil; ok {
			more, ok = s.opens(next, min(1, q.light))
		}
		if !ok {
			if q.must {
				return out, false
			}
			continue
		}
		q.of.kids = append(q.of.kids, next)
		if !q.small {
			said[q.answer] = true
			out.asked = append(out.asked, Asked{Slot: q.slot, Of: q.of.key, Answer: next.key, Light: min(1, q.light), Pages: s.sites(q.at), Others: q.others, Open: shown, who: next.who})
		}
		open = append(open, more...)
	}
	if slices.ContainsFunc(open, func(q question) bool { return q.must }) {
		return out, false
	}
	out.open = opened(open)
	s.points = nil
	out.words, ok = s.spell(root)
	out.points = s.points
	out.words = commas(out.words)
	if len(out.words) > 0 && strings.Contains(" its their his her our my your whose ", " "+strings.ToLower(out.words[0])+" ") {
		return out, false // whose it is stands in another line
	}
	if slices.ContainsFunc(out.words, func(w string) bool { return strings.EqualFold(w, "whose") }) {
		return out, false // as is who "used whose data"
	}
	if n := len(out.words); n > 0 && hangs[strings.ToLower(out.words[n-1])] {
		return out, false
	}
	for i, one := range out.words[min(1, len(out.words)):] {
		// "$5 billion 809.1 million" is two numbers of a table read as one.
		if was := out.words[i]; digit(one) && (was == "million" || was == "billion" || was == "trillion") {
			return out, false
		}
	}
	for _, k := range root.kids {
		if ok && k.slot == "nsubj" && len(s.slots(root)) > 0 && strings.HasPrefix(s.slots(root)[0], "nsubj") && root.does(s.slots(root)[0]) == k {
			words, _ := s.spell(k)
			if full := s.inFull(words, k.at); len(full) > 0 {
				out.words = slices.Concat(full, out.words[len(words):])
				words = full
			}
			out.who, out.does = len(words), one{words, k.at}
		}
		if slots := s.slots(root); ok && k.h == nil && len(k.at) > 0 && root.does(slots[len(slots)-1]) == k {
			words, _ := s.spell(k)
			if _, by, ok := strings.Cut(k.slot, " "); ok && len(words) > 1 && words[0] == by {
				words = words[1:]
			}
			if n := len(out.words) - len(words); n >= 0 && slices.Equal(out.words[n:], words) {
				out.last = one{words, k.at} // with more behind it, a "which" would go on from that
			}
		}
	}
	return out, ok
}

// hangs are words nothing ends with, since what they lead to was too faint.
var hangs = map[string]bool{"of": true, "to": true, "in": true, "on": true, "at": true, "for": true, "from": true, "with": true, "by": true, "than": true, "more": true, "worth": true, "as": true, "the": true, "a": true, "an": true, "and": true, "or": true, "into": true, "under": true, "over": true, "about": true}

// proper says the answer of q is part of a name.
func (s *speaker) proper(q question) bool {
	return slices.ContainsFunc(q.at, func(a standing) bool { return s.lines[a.line].words[a.at].Kind == "PROPN" })
}

// commas is words with one comma where several came together, none at the end, and no word again that the next has in it,
// "criminal criminal-liability".
func commas(words []string) []string {
	var out []string
	for i, w := range words {
		if i < len(words)-1 && (strings.HasPrefix(words[i+1], w+"-") || len(words[i+1]) > 4 && w != words[i+1] && large(w) && strings.HasPrefix(w, words[i+1])) {
			continue // "criminal criminal-liability", "Russian Russia's"
		}
		if w != "," || i < len(words)-1 && len(out) > 0 && out[len(out)-1] != "," {
			out = append(out, w)
		}
	}
	return out
}

// opened is the brightest of the open questions, as they are shown.
func opened(open []question) []Open {
	var out []Open
	for _, q := range open {
		if !q.small && len(out) < shownOpen {
			out = append(out, Open{q.slot, q.of.key, q.answer, min(1, q.light)})
		}
	}
	return out
}

// sites is how many pages at is on.
func (s *speaker) sites(at []standing) int {
	on := map[string]bool{}
	for _, a := range at {
		on[s.lines[a.line].Of] = true
	}
	return len(on)
}

func (s *speaker) slots(w *word) []string { return strings.Split(w.form, "|") }

// does is the word that fills a slot of the form of an act.
func (w *word) does(slot string) *word {
	as := fill(slot, strings.Contains(w.form, "aux:pass"))
	for _, k := range w.kids {
		if k.slot == as {
			return k
		}
	}
	return nil
}

// answer is the word most voices answer q with, nil where it says nothing by itself.
func (s *speaker) answer(q question) *word {
	if q.slot == "advcl" || q.slot == "acl:relcl" {
		return s.told(q)
	}
	out := &word{key: q.answer, slot: q.slot, at: q.at, off: q.off, who: q.of.who || q.of.h != nil && q.slot == "nsubj"}
	if q.slot == "xcomp" || q.slot == "ccomp" {
		sub := s.happened(q.at)
		a, f, x := s.shape(sub, q.slot == "xcomp")
		if x == 0 && q.slot == "xcomp" {
			a, f, x = s.asItStands(q.at[0], true)
		}
		if x > 0 {
			out.key, out.h, out.form = a, &sub, f
			if by := s.marked(q.at); by != "" {
				out.by = []string{by}
			}
			return out
		}
		if q.slot == "ccomp" {
			return nil // "the chief says reserves" misses what of them
		}
	}
	if q.of.h != nil && s.acted(q.at) {
		return nil
	}
	return s.thing(out, q.of.h != nil && part(q.slot))
}

// loosely is how much a line shares at the least with one that calls a thing by its name.
const loosely = .1

// inFull is what "the team" is called, "the Zenbank team", in the line most connected to this one or to what is said right
// before and after it. It is none where words say more than that by themselves, or no such line does.
func (s *speaker) inFull(words []string, at []standing) []string {
	if len(words) != 2 || !pointing[strings.ToLower(words[0])] || len(at) == 0 || s.named(one{words, at}) {
		return nil
	}
	a := at[0]
	most := 0.0
	var out []string
	for i := range s.lines {
		l := &s.lines[i]
		if i == a.line || !slices.Contains(l.keys, s.lines[a.line].keys[a.at]) {
			continue
		}
		much := s.w.shared(s.lines[a.line].line, l.line)
		for _, x := range s.w.beside(s.lines[a.line].line) {
			much = max(much, s.w.shared(x, l.line))
		}
		if much <= max(most, loosely) {
			continue
		}
		for k := range l.words {
			if l.keys[k] != s.lines[a.line].keys[a.at] {
				continue
			}
			from, name := k, false
			for from > 0 && l.words[from-1].On >= from && l.words[from-1].On <= k && (strings.Contains(" det compound amod nmod:poss flat ", " "+l.words[from-1].As+" ") || strings.HasSuffix(l.words[from-1].Text, "s") && l.words[from-1].As == "case") {
				from--
				name = name || l.words[from].Kind == "PROPN"
			}
			if name && k-from < 6 {
				most, out = much, nil
				for x := from; x <= k; x++ {
					out = append(out, l.plain(x))
				}
			}
		}
	}
	return out
}

// thing has w stand only where all of its voices speak of the same, nil where the word says nothing by itself.
func (s *speaker) thing(w *word, part bool) *word {
	w.at = s.amount(s.listed(w.at))
	for _, a := range w.at {
		l := &s.lines[a.line]
		if l.stands(a.at) || part && l.words[a.at].Kind == "DET" && l.keys[a.at] != "each" || !said(l.keys[a.at]) {
			return nil
		}
	}
	if len(w.at) == 0 {
		return nil
	}
	return w
}

// often is the least share of the voices on a word that have a small word on it for it to be said.
const often = .4

// opens is the questions w opens now that it is told with so much light. It is false where w says nothing without an
// answer nobody has, as "$" does with no number.
func (s *speaker) opens(w *word, light float64) ([]question, bool) {
	var out []question
	at := w.at
	if w.h != nil {
		out = s.opensAct(w, light)
		if !strings.Contains("|"+w.form+"|", "|cop|") {
			return out, true
		}
		if at = s.telling(w); s.thing(&word{at: at}, true) == nil {
			return nil, false
		}
	}
	parts := map[string]*question{}
	of := map[string]map[string]float64{}
	stand := map[string]map[string][]standing{}
	offs := map[string]float64{}
	sums := map[string]float64{}
	sum, key := 0.0, ""
	name := s.name(at)
	// What tells which of several a thing is belongs to it, however far from the act the light came to it.
	which := math.Sqrt(light)
	for _, a := range at {
		l := &s.lines[a.line]
		x := l.light * l.voice
		sum += x
		key = l.keys[a.at]
		for _, k := range l.kids[a.at] {
			as := l.words[k].As
			if as == "case" && strings.Contains(" advmod amod nummod compound ", " "+l.words[a.at].As+" ") {
				as = "fixed" // the "than" of "more than five"
			}
			restricts := l.sortsOut(k)
			if restricts {
				as = "acl:relcl"
			}
			if restricts || as == "acl" && l.sorts(k) || l.words[a.at].As == "acl" && completes(as) {
				// Which of several it is, "wallets sold by Vaultco".
			} else if part(as) || strings.Contains(" punct case cc mark aux parataxis acl acl:relcl advcl dep ", " "+as+" ") || l.stands(k) || l.within[k] || !said(l.keys[k]) || as == "advmod" && l.denies(k) || as == "appos" && k > 0 && slices.ContainsFunc(l.words[:k], func(x grammar.Hung) bool { return x.Text == "(" }) || strings.Contains(l.keys[k], ";") || as == "conj" && !l.several(a.at) ||
				(as == "compound" || as == "flat") && (!name[l.keys[k]] || l.parted(k, a.at)) {
				continue
			}
			slot := l.slot(k)
			if restricts {
				slot = as
			}
			id := slot
			if strings.Contains(" compound flat amod nummod conj ", " "+as+" ") {
				id += "/" + l.keys[k]
			}
			if parts[id] == nil {
				parts[id] = &question{slot: slot, of: w, small: little(slot) || slot == "nmod:poss" && l.words[k].Kind == "PRON" || as == "advmod" && l.words[a.at].As != "advmod" && digit(strings.TrimLeft(l.keys[a.at], "$"))}
				of[id], stand[id] = map[string]float64{}, map[string][]standing{}
			}
			sums[id] += x
			offs[id] += x * float64(k-a.at)
			of[id][l.keys[k]] += x
			stand[id][l.keys[k]] = append(stand[id][l.keys[k]], standing{a.line, k})
		}
	}
	had := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(parts)) {
		q := parts[id]
		answers := most(of[id], len(of[id]))
		q.answer, q.others = answers[0], answers[1:min(3, len(answers))]
		q.at, q.off = stand[id][q.answer], offs[id]/sums[id]
		share := of[id][q.answer] / sum
		as := strings.Fields(q.slot)[0]
		switch {
		case q.small && share >= often:
			q.light = 1
		case q.small:
		case as == "conj" && len(at) == 1:
			q.light = max(s.faint, which*share) // a part of a list is no list, and its sum is of them all
		case as == "compound" || as == "flat" || as == "nummod" || as == "conj" || digit(q.answer):
			q.light = which * share * max(.8, s.tells(q.answer))
		default:
			q.light = which * share * s.tells(q.answer) * .85
		}
		if needs := s.forms.needs(key, q.slot); needs > .4 && !q.small {
			q.light, q.must = max(s.faint, q.light), needs > .7
		}
		if as == "amod" && strings.Contains(" first second third last only next ", " "+q.answer+" ") && q.light > 0 {
			q.light, q.must = max(s.faint, q.light), true // "the network" is not "the first network"
		}
		if q.slot == "acl:relcl" && share > .5 {
			q.light, q.must = max(s.faint, q.light), true // "firms can't trade" is not "firms that lack a licence can't trade"
			q.at = q.at[:1]
		}
		if q.slot == "nmod of" && share > .5 {
			q.light, q.must = max(s.faint, q.light), true // nor does "a total" say of what
		}
		if as == "nmod" && (strings.HasPrefix(key, "$") || key == "million" || key == "billion") && share > .3 {
			q.light, q.must = max(s.faint, q.light), true // nor does "promised $5,000" say of what
		}
		if as == "nummod" && share > .5 {
			q.light, q.must = max(s.faint, q.light), true // nor are "rubles" 3.5 million rubles
		}
		if w.slot == "acl" && completes(as) && slices.ContainsFunc(q.at, func(a standing) bool { return s.lines[a.line].completed(s.lines[a.line].words[a.at].On) == a.at }) {
			q.light, q.must = max(s.faint, q.light), true // nor does "wallets sold" say which
		}
		had[q.slot] = true
		out = append(out, *q)
	}
	for slot := range s.forms.with[key] {
		if s.forms.needs(key, slot) > .7 && !monthly(key) && !had[slot] && !small(slot) && slot != "punct" && slot != "case" && slot != "det" {
			return nil, false
		}
	}
	return out, true
}

// parted says an "and" or a "rather than" stands between the words at a and b, which are no one name then.
func (l *hung) parted(a, b int) bool {
	return slices.ContainsFunc(l.words[min(a, b):max(a, b)], func(x grammar.Hung) bool { return x.As == "cc" })
}

// sorts says the word at k tells which of several the thing before it is, by what was done to it or what it does: it
// follows with no comma, and something completes it.
func (l *hung) sorts(k int) bool {
	on := l.words[k].On
	return l.words[k].Kind == "VERB" && on < k && l.completed(k) >= 0 && !slices.ContainsFunc(l.words[on:k], func(x grammar.Hung) bool { return x.Kind == "PUNCT" }) &&
		!slices.ContainsFunc(l.kids[k], func(x int) bool { return x < k || l.denies(x) })
}

// completes says a word on an act in that slot completes what it says.
func completes(as string) bool { return as == "obj" || strings.HasPrefix(as, "obl") }

// completed is the first word that completes what the one at k says, below zero for none.
func (l *hung) completed(k int) int {
	for _, x := range l.kids[k] {
		if completes(l.words[x].As) && said(l.keys[x]) && !l.stands(x) {
			return x
		}
	}
	return -1
}

// name is the words of its name a thing has where the most light calls it by one. Put together from several names it
// would be nobody's.
func (s *speaker) name(at []standing) map[string]bool {
	of, words := map[string]float64{}, map[string][]string{}
	for _, a := range at {
		l := &s.lines[a.line]
		var with []string
		for _, k := range l.kids[a.at] {
			if as := l.words[k].As; as == "compound" || as == "flat" {
				with = append(with, l.keys[k])
			}
		}
		id := strings.Join(with, " ")
		of[id] += l.light * l.voice
		words[id] = with
	}
	out := map[string]bool{}
	for _, word := range words[heaviest(of)] {
		out[word] = true
	}
	return out
}

// opensAct is the questions an act opens: what the form it is told in has a place for must be answered, and what else
// some lines have with it stays open.
func (s *speaker) opensAct(w *word, light float64) []question {
	passive := strings.Contains(w.form, "aux:pass")
	in := map[string]bool{}
	var out []question
	for _, slot := range s.slots(w) {
		if !small(slot) {
			in[fill(slot, passive)] = true
		}
	}
	frame := s.frame(*w.h, w.key, s.slots(w), passive)
	for _, as := range slices.Sorted(maps.Keys(w.h.fills)) {
		answers := most(w.h.fills[as], len(w.h.fills[as]))
		if with := frame[as]; in[as] && with != "" {
			answers = append([]string{with}, slices.DeleteFunc(answers, func(a string) bool { return a == with })...)
		}
		q := question{slot: as, of: w, answer: answers[0], others: answers[1:min(3, len(answers))], must: in[as]}
		q.light = light * min(1, w.h.fills[as][q.answer]/w.h.light) * s.lit(q.answer)
		if in[as] {
			q.light = max(s.faint, q.light)
		} else {
			q.light = min(.99*s.faint, q.light) // such an act is mostly not told with it
			if with := frame[as]; with != "" && strings.HasPrefix(as, "obl") {
				// But when, where, for how much and for whom are said by the very line that tells the rest of it.
				q.answer = with
				lit := s.lit(with)
				if digit(strings.TrimLeft(with, "$")) || with == "$" || months[with] {
					lit = max(.8, lit)
				}
				q.light = light * lit * math.Sqrt(w.h.fills[as][with]/w.h.light)
			}
		}
		for _, x := range w.h.in {
			l := &s.lines[x.line]
			for _, k := range l.kids[x.at] {
				if l.keys[k] == q.answer && l.does(k) == as {
					q.off = float64(k - x.at)
					q.at = append(q.at, standing{x.line, k})
				}
			}
		}
		if as == "obl of" && q.off < 0 && !q.must {
			continue // the grammar hung it on the wrong word, "tripled of all 2025"
		}
		out = append(out, q)
	}
	return append(out, s.clauses(w, light)...)
}

// telling is the places the act of w stands at.
func (s *speaker) telling(w *word) []standing {
	return slices.DeleteFunc(slices.Clone(w.h.in), func(at standing) bool { return s.lines[at.line].keys[at.at] != w.key })
}

// spell is w and all it has on it, in the order such words stand in.
func (s *speaker) spell(w *word) ([]string, bool) {
	if w.h != nil {
		return s.spellAct(w)
	}
	return append(slices.Clone(w.by), s.spellThing(w, w.at)...), true
}

// spellThing is a thing with what is said of it, called as most voices at at call it.
func (s *speaker) spellThing(w *word, at []standing) []string {
	texts := map[string]float64{}
	for _, a := range at {
		l := &s.lines[a.line]
		texts[l.plain(a.at)] += l.light * l.voice
	}
	kids := slices.DeleteFunc(slices.Clone(w.kids), func(k *word) bool {
		return strings.Contains(strings.ToLower(heaviest(texts)), k.key+"-") || w.slot != "acl" && part(strings.Fields(k.slot)[0]) ||
			// "A record $9 billion", and no "a $9 billion".
			k.slot == "det" && strings.HasPrefix(w.key, "$") && !slices.ContainsFunc(w.kids, func(o *word) bool { return o.slot == "amod" }) ||
			k.slot == "det" && slices.ContainsFunc(w.kids, func(o *word) bool { return o.slot == "nmod:poss" })
	})
	slices.SortStableFunc(kids, func(a, b *word) int {
		if a.off < 0 && b.off < 0 && math.Abs(a.off-b.off) < .5 && (a.slot == "amod" && b.slot == "compound" || a.slot == "compound" && b.slot == "amod") {
			return strings.Compare(a.slot, b.slot) // "Russian State Duma", also where two lines tell it
		}
		return cmp.Compare(a.off, b.off)
	})
	var out []string
	put := false
	for _, k := range kids {
		if k.off > 0 && !put {
			out, put = append(out, heaviest(texts)), true
		}
		if _, by, ok := strings.Cut(k.slot, " "); ok {
			out = append(out, by)
		} else if k.slot == "obl:agent" {
			out = append(out, "by")
		}
		if k.slot == "conj" {
			out = append(out, s.joins(k.at)...)
		}
		was := len(s.points)
		words, _ := s.spell(k)
		if k.slot == "appos" && len(s.points) > was {
			s.points = s.points[:was]
			continue // "its quorum, the rule" says no more than "its quorum"
		}
		if k.slot == "appos" && len(words) > 1 {
			words = slices.Concat([]string{","}, words, []string{","})
		}
		out = append(out, words...)
		if k.slot == "nmod:poss" && !slices.Contains([]string{"'s", "’s", "'", "’"}, out[len(out)-1]) && !strings.Contains(" its their his her our my your whose ", " "+k.key+" ") {
			if strings.HasSuffix(out[len(out)-1], "s") {
				out = append(out, "'")
			} else {
				out = append(out, "'s")
			}
		}
	}
	if !put {
		out = append(out, heaviest(texts))
	}
	if len(out) != 2 || !pointing[strings.ToLower(out[0])] || times[w.key] || s.lines[at[0].line].words[at[0].at].Kind != "NOUN" {
		return out
	}
	// Which one? Its page said so before, or the line can only be told after another one that has it.
	if full := s.inFull(out, at); len(full) > 0 {
		return full
	}
	s.points = append(s.points, w.key)
	return out
}

// pointing are words that say the one meant was told of before, and times are things nobody has to ask that of.
var (
	pointing = map[string]bool{"the": true, "this": true, "that": true, "these": true, "those": true, "both": true}
	times    = map[string]bool{"day": true, "week": true, "month": true, "quarter": true, "year": true, "time": true, "moment": true, "world": true, "internet": true, "market": true, "weekend": true, "morning": true}
)

// doubts are words that say a thing is only said to be so, or not quite, which no line may lose.
var doubts = map[string]bool{"reportedly": true, "allegedly": true, "apparently": true, "supposedly": true, "possibly": true, "probably": true, "potentially": true, "likely": true, "nearly": true, "almost": true, "partly": true, "partially": true}

// doubt is that word where most of what tells an act at by has one.
func (s *speaker) doubt(by []standing) []string {
	of := map[string]float64{}
	for _, at := range by {
		l := &s.lines[at.line]
		word := ""
		for _, x := range l.kids[at.at] {
			if doubts[l.keys[x]] {
				word = l.keys[x]
			}
		}
		of[word] += l.light * l.voice
	}
	return strings.Fields(heaviest(of))
}

// elsewhere are words that stand for a time, a place or a reason another line tells of.
var elsewhere = map[string]bool{"there": true, "here": true, "then": true, "so": true, "therefore": true, "instead": true, "too": true, "also": true, "however": true, "respectively": true, "now": true, "today": true, "alone": true, "when": true, "where": true, "how": true, "why": true}

// ending is the small word behind the act told at by that belongs to it, "away" of "put its wallet away", and whether it
// stands right behind it.
func (s *speaker) ending(by []standing) (word string, close bool) {
	of, next := map[string]float64{}, map[string]bool{}
	for _, at := range by {
		l := &s.lines[at.line]
		word := ""
		for _, x := range l.kids[at.at] {
			if as := l.words[x].As; x > at.at && (as == "advmod" || as == "compound:prt") && len(l.kids[x]) == 0 && !elsewhere[l.keys[x]] && !doubts[l.keys[x]] && l.words[x-1].Kind != "PUNCT" && s.forms.ends(l.keys[x]) {
				word = l.keys[x]
				next[word] = x == at.at+1
			}
		}
		of[word] += l.light * l.voice
	}
	word = heaviest(of)
	return word, next[word]
}

// spellAct is an act in its form.
func (s *speaker) spellAct(w *word) ([]string, bool) {
	out := slices.Clone(w.by)
	slots := s.slots(w)
	passive, is := slices.Contains(slots, "aux:pass"), slices.Contains(slots, "cop")
	by := s.telling(w)
	end, close := "", false
	if !is && !slices.Contains(slots, "compound:prt") {
		end, close = s.ending(by)
	}
	little := func(as string) []string {
		count := map[string]float64{}
		for _, at := range by {
			l := &s.lines[at.line]
			no := slices.ContainsFunc(l.kids[at.at], l.denies)
			var run []string
			for _, x := range l.kids[at.at] {
				// What a no is about goes with it: "does not immediately replace".
				if l.words[x].As == as && !l.stands(x) || as == "aux" && no && l.words[x].As == "advmod" {
					from, to := l.reach(x)
					run = append(run, l.keys[from:to+1]...)
				}
			}
			count[strings.Join(run, " ")] += l.light * l.voice
		}
		return strings.Fields(heaviest(count))
	}
	if !is && !passive && strings.HasSuffix(w.key, "ing") && len(little("aux")) == 0 && !s.led(*w.h) && w.slot != "advcl" {
		return nil, false // "the token reaching" is no line yet
	}
	// "The sum halved" is one, however often it has halved.
	past := strings.HasSuffix(w.key, "ed") && s.forms.passive(w.key) < .3
	if !is && !passive && !past && w.slot != "advcl" && len(little("aux")) == 0 && s.forms.helped[w.key] > .7*s.forms.of[w.key] {
		return nil, false // nor is "the coins taken"
	}
	for _, slot := range slots {
		switch slot {
		case here:
			if is {
				out = append(out, s.spellThing(w, by)...)
				continue
			}
			if !passive {
				out = append(out, little("aux")...)
			}
			out = append(append(out, s.doubt(by)...), w.key)
			if close && end != "" {
				out, end = append(out, end), ""
			}
		case "aux:pass", "cop":
			will, be := little("aux"), little(slot)
			if len(will) > 0 && strings.HasPrefix(will[0], "n") { // "was not", but "will not be"
				will, be = be, will
			}
			if len(w.by) == 0 && len(will) == 0 && len(be) > 0 && be[0] == "be" {
				return nil, false // "requires the app be installed" tells of no app that was
			}
			out = append(append(out, will...), be...)
		case "expl", "compound:prt":
			out = append(out, little(slot)...)
		default:
			if _, by, ok := strings.Cut(slot, " "); ok {
				out = append(out, by)
			}
			k := w.does(slot)
			if k == nil {
				return nil, false
			}
			words, ok := s.spell(k)
			if !ok {
				return nil, false
			}
			out = append(out, words...)
		}
	}
	if end != "" {
		out = append(out, end)
	}
	// What the line has beside its form stands behind it, in the order it is said in.
	var more []*word
	for _, k := range w.kids {
		if (k.slot == "advcl" || strings.HasPrefix(k.slot, "obl")) && !slices.ContainsFunc(slots, func(slot string) bool { return w.does(slot) == k }) {
			more = append(more, k)
		}
	}
	slices.SortStableFunc(more, func(a, b *word) int { return cmp.Compare(a.off, b.off) })
	for _, k := range more {
		words, ok := s.spell(k)
		if !ok {
			continue
		}
		if _, by, ok := strings.Cut(k.slot, " "); ok {
			out = append(out, by)
		}
		out = append(out, words...)
	}
	return out, true
}
