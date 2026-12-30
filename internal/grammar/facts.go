package grammar

import (
	"regexp"
	"slices"
	"strings"
)

// Fact is one thing a sentence says: an act, or a way to be, with the places around
// it filled. "Aave raised $20 million from Paradigm" is raised, with a doer, an object
// and a "from". What fills a place is one to three words and maybe an amount, and
// that, with what fills the others, is what a question asks for.
//
// It has no page and no day of telling: those belong to who said it.
type Fact struct {
	// Act is what is done, as it stands in the sentence in small letters, "operated",
	// "took in", or "is" for what says what a thing is, also where the sentence leaves
	// the verb out: "Ink, a rollup".
	Act Act
	// From and To are the bytes of the verb in the text, both 0 where none stands there.
	From, To int
	// Places are what stands around the act, in the order of the sentence, but for
	// one that belongs to another, which stands behind it.
	Places []Place
}

// Place is one place of a fact.
type Place struct {
	// Part is what it is: Doer, Object, or the small word it hangs by, "from", "on",
	// "of", and empty where it has none. "Kraken runs Ink" and "Ink is run by Kraken"
	// both have Kraken as the doer. Of the act "is" the doer is the thing and the
	// object what it is.
	Part string
	// On is the place this one belongs to, by its index in Places, or Whole for the
	// act: in "Aave's fees rose" Aave is "of" the place of the fees, and in "after the
	// May 2 exploit" the day is on the place of the exploit.
	On int
	// Words are the words of the thing without its amount, the ETH of "4,000 ETH", and
	// Head the one the others belong to. None for a bare amount.
	Words []Word
	Head  int
	// Amount is the words of how much or how many, "$", "20" and "million".
	Amount []Word
	// When says that it is a time.
	When bool
	// Back says that it only points at a thing named elsewhere, "it", "they".
	Back bool
	// Unsure says that the parser nearly read this place otherwise.
	Unsure bool
	// Asked is how a question asks for this place, "who", "how much", and empty for
	// one that is filled. Words is then what it asks for one of, the protocol of "which
	// protocol", or how much of, the XRP of "how much XRP", or nothing.
	Asked string
	// Kinds is what kind of thing fills it, or is asked for.
	Kinds Kinds
}

// Much is the amount of the place as the text has it, with what it is an amount of,
// "4,000 ETH" or "$20 million", and empty where it has none.
func (p Place) Much(text string) string {
	if len(p.Amount) == 0 {
		return ""
	}
	from, to := p.Amount[0].From, p.Amount[len(p.Amount)-1].To
	if len(p.Words) > 0 {
		to = max(to, p.Words[len(p.Words)-1].To)
	}
	return text[from:to]
}

// Whole is the On of a place that belongs to the act itself.
const Whole = -1

// isAct is the act of a fact that says what a thing is.
const isAct = "is"

// deep is how far a place's own places are followed: the fees of the pools of Aave.
const deep = 2

// Facts are what a sentence says, taken apart, each with a doer or an object at
// least. What the parser can't take apart gives none. A text of more than MostWords
// words is read in pieces.
func Facts(sentence string) []Fact { return weights().Facts(sentence) }

// Ask is a question as the fact that answers it, with the place it asks for left
// empty, the one whose Asked is set: "Who runs Ink?" is runs, with Ink as the object
// and nobody as the doer. "What happened to Ink?" asks for the act, so its Act.Asked is
// set, no place is empty, and Ink stands in a place without a Part, since it may be the
// one who did it or the one it was done to. "What key was used to open the vault?" has a
// place "to" with the verb open, and the vault on it. It is false for one that asks for no place of a fact, for
// yes or no or how, and for one the parser can't take apart.
func Ask(question string) (Fact, bool) { return weights().Ask(question) }

// Facts are what a sentence says by the weights of m.
func (m *Model) Facts(sentence string) []Fact {
	var out []Fact
	for w := range slices.Chunk(words(sentence), MostWords) {
		out = append(out, m.facts(w, (*tree).claims)...)
	}
	return out
}

// Ask is a question as a fact by the weights of m, the first where a text joins two.
func (m *Model) Ask(question string) (Fact, bool) {
	all := words(question)
	if len(all) == 0 || len(all) > MostWords {
		return Fact{}, false
	}
	halves, _ := m.halves(all)
	f := m.facts(halves[0], (*tree).asked)
	if len(f) == 0 {
		return Fact{}, false
	}
	return f[0], true
}

// claim is a fact by the places of its words in the sentence.
type claim struct {
	act    Act
	verb   int // none where the sentence leaves it out
	places []filled
}

// filled is one place of a claim: the word it hangs by, and the words of the thing and
// of its amount.
type filled struct {
	part         string
	on           int
	head         int
	span, amount []int
	when, back   bool
	asked        string
	kinds        Kinds // of one asked for
}

// spot is a place by the words that decide it, to find it again in another reading.
type spot struct {
	verb, head, on int
	part           string
}

func (c claim) spots() []spot {
	out := make([]spot, len(c.places))
	for i, p := range c.places {
		out[i] = spot{c.verb, p.head, Whole, p.part}
		if p.on != Whole {
			out[i].on = c.places[p.on].head
		}
	}
	return out
}

// nameChances is how likely each word is part of a name.
func nameChances(w []word, k *taker) []float64 {
	names := make([]float64, len(w))
	for i, says := range capitals(plainWords(w)) {
		names[i] = nameChance(w[i].text, k.named[i], says)
	}
	return names
}

// facts are the claims of read with the words of the text. A place is in doubt where
// turning a close choice of the parser gives no such place.
func (m *Model) facts(w []word, read func(*tree) []claim) []Fact {
	k, plain := &taker{}, plainWords(w)
	t := m.read(plain, k)
	names := nameChances(w, k)
	t.names = names
	claims := read(t)
	if len(claims) == 0 {
		return nil
	}
	missed := map[spot]bool{}
	for _, c := range k.close(near, turns) {
		found := map[spot]bool{}
		turned := m.read(plain, &taker{turned: c})
		turned.names = names
		for _, other := range read(turned) {
			for _, s := range other.spots() {
				found[s] = true
			}
		}
		for _, x := range claims {
			for _, s := range x.spots() {
				missed[s] = missed[s] || !found[s]
			}
		}
	}
	text := func(at []int) []Word {
		var out []Word
		for _, j := range at {
			out = append(out, Word{Text: w[j].text, From: w[j].from, To: w[j].to, Name: names[j], Compares: t.compares(j)})
		}
		return out
	}
	out := make([]Fact, len(claims))
	for i, c := range claims {
		f := Fact{Act: c.act}
		if c.verb != none {
			f.From, f.To = w[c.verb].from, w[c.verb].to
		}
		for j, s := range c.spots() {
			p := c.places[j]
			f.Places = append(f.Places, Place{
				Part: p.part, On: p.on, Words: text(p.span), Head: max(slices.Index(p.span, p.head), 0),
				Amount: text(p.amount), When: p.when, Back: p.back, Unsure: missed[s], Asked: p.asked,
				Kinds: p.kind(names),
			})
		}
		out[i] = f
	}
	return out
}

// kind is what kind of thing fills the place, by what it is in the sentence.
func (p filled) kind(names []float64) Kinds {
	switch {
	case p.asked != "":
		return p.kinds
	case p.when:
		return Kinds{Day: 1}
	case len(p.amount) > 0:
		return Kinds{Amount: 1}
	}
	return Kinds{Name: names[p.head], Thing: 1 - names[p.head]}
}

// claims are what the sentence says: what each of its verbs tells, and what it says
// a thing is.
func (t *tree) claims() []claim {
	var out []claim
	t.later = true
	add := func(c claim) {
		if c.verb == none && slices.ContainsFunc(out, func(o claim) bool { return slices.Equal(o.spots(), c.spots()) }) {
			return // the brackets and the parser both say it
		}
		if slices.ContainsFunc(c.places, func(p filled) bool { return p.on == Whole && (p.part == Doer || p.part == Object) }) {
			out = append(out, c)
		}
	}
	for i := range t.words {
		switch {
		case t.kid(i, "cop") >= 0:
			add(t.being(i))
		case t.deed(i):
			add(t.doing(i))
			if who := t.subject(i, len(t.words)); t.twins(who) {
				add(t.called(who[0], who[1]))
			} else if o := t.beside(i, who); o >= 0 {
				add(t.called(o, who[0]))
			}
		}
		if t.words[i] == "(" {
			add(t.bracketed(i))
		}
		if !t.head(i) {
			continue
		}
		for _, c := range t.kids[i] {
			if t.labels[c] == "appos" && (c == 0 || t.words[c-1] != "(") && t.head(c) && !t.day(c) {
				add(t.called(i, c))
			}
		}
		if _, kind := t.name(i); len(kind) > 0 {
			c := claim{act: Act{Word: isAct, Time: Now}, verb: none}
			t.put(&c, Doer, i)
			c.places = append(c.places, filled{part: Object, on: Whole, head: kind[len(kind)-1], span: kind})
			add(c)
		}
	}
	t.dated(out)
	return out
}

// aside says that the verb at v stands in a clause that only tells which thing is meant, or
// is joined to one that does: "users who lost funds and left". One set off by a comma tells
// something of its own, "the plan, which ends the reward".
func (t *tree) aside(v int) bool {
	for range t.words {
		if t.labels[v] != "conj" || t.heads[v] < 0 {
			break
		}
		v = t.heads[v]
	}
	from := t.start(v)
	return t.labels[v] == "acl" && (from == 0 || t.words[from-1] != ",")
}

// start is the first word of all that hangs on the one at i.
func (t *tree) start(i int) int {
	from := i
	for _, k := range t.kids[i] {
		if k < i {
			from = min(from, t.start(k))
		}
	}
	return from
}

// deed says that the word at i is a verb that tells something, and not one that only
// describes a thing, the "missing" of "the missing items".
func (t *tree) deed(i int) bool {
	return t.tags[i] == "VERB" && !is(t.labels[i], "amod", "compound", "case", "mark", "fixed", "flat", "cc", "aux", "aux:pass", "nmod", "obl")
}

// doing is what the verb at v tells.
func (t *tree) doing(v int) claim {
	c := claim{act: t.told(v), verb: v}
	c.act.Aside = t.aside(v)
	if x := v + 1; x < len(t.words) && t.heads[x] == v && t.labels[x] == "compound" && !t.dateBehind(x) {
		c.act.Word += " " + strings.ToLower(t.words[x]) // "took in"
	}
	part := Doer
	who := t.subject(v, len(t.words))
	if t.passive(v) || t.beside(v, who) >= 0 {
		part = Object
	}
	if t.twins(who) {
		// "Ink, a rollup, has": both hang on the verb.
		if t.names[who[1]] > t.names[who[0]] {
			who = who[1:]
		} else {
			who = who[:1]
		}
	}
	for _, i := range who {
		t.put(&c, part, i)
	}
	for _, i := range t.kids[v] {
		switch by := t.preposition(i); t.labels[i] {
		case "obj":
			t.put(&c, Object, i)
		case "iobj":
			t.put(&c, "to", i)
		case "obl:agent":
			t.put(&c, Doer, i)
		case "obl":
			switch {
			case by == "by" && t.participle(v) && !t.day(i) && !t.amount(i):
				by = Doer
			case by == "" && t.amount(i):
				by = "by" // "rose 20 %"
			}
			if on := c.last(i); by == "of" && on >= 0 && t.preposition(i) == "of" && t.kid(i, "case") != v+1 {
				t.fill(&c, by, on, i, deep-1) // "of" says whose the thing before it is
				continue
			}
			t.put(&c, by, i)
		}
	}
	return c
}

// last is the place of c nearest before the word at i, -1 for none.
func (c *claim) last(i int) int {
	out := none
	for j, p := range c.places {
		if p.head < i && (out < 0 || p.head > c.places[out].head) {
			out = j
		}
	}
	return out
}

// being is what the sentence says the word at i is, "a rollup" or "open".
func (t *tree) being(i int) claim {
	cop := t.kid(i, "cop")
	c := claim{act: t.told(i), verb: cop}
	thing := t.head(i) || t.amount(i)
	if thing {
		c.act = t.told(cop)
		c.act.Word = isAct
	} else {
		c.verb = i
	}
	for _, j := range t.subject(i, len(t.words)) {
		t.put(&c, Doer, j)
	}
	if thing {
		t.put(&c, Object, i)
		return c
	}
	for _, j := range t.kids[i] {
		if t.labels[j] == "obl" {
			t.put(&c, t.preposition(j), j)
		}
	}
	return c
}

// called is "Ink, a rollup": the thing at a said beside the one at i to be what it is.
// The one that is a name is what the other says something of.
func (t *tree) called(i, a int) claim {
	c := claim{act: Act{Word: isAct, Time: Now}, verb: none}
	if t.names[a] > t.names[i] {
		i, a = a, i
	}
	t.put(&c, Doer, i)
	t.put(&c, Object, a)
	return c
}

// bracketed is what the brackets that open at i say the thing before them is, "BOB (Build
// on Bitcoin)", "74.56 million ARB ($7.9 million)". Nothing where they hold a day, a
// sentence or more than a few words.
func (t *tree) bracketed(i int) claim {
	const few = 6
	to := i + 1
	for to < len(t.words) && t.words[to] != ")" {
		to++
	}
	if i == 0 || to == len(t.words) || to == i+1 || to-i-1 > few || !t.head(i-1) || when(t.words[i-1]) {
		return claim{}
	}
	in := make([]int, 0, few)
	for j := i + 1; j < to; j++ {
		if t.tags[j] == "VERB" || when(t.words[j]) || t.words[j] == "," {
			return claim{}
		}
		in = append(in, j)
	}
	p := filled{part: Object, on: Whole, head: t.top(i+1, to)}
	switch {
	case t.amount(p.head):
		p.amount = in
	case t.head(p.head):
		p.span = in
	default:
		return claim{}
	}
	c := claim{act: Act{Word: isAct, Time: Now}, verb: none}
	of := i - 1
	for h := t.heads[of]; h >= 0 && h < i && slices.Contains(t.span(h), of); h = t.heads[of] {
		of = h
	}
	t.put(&c, Doer, of)
	c.places = append(c.places, p)
	return c
}

// twins says that two things that both hang on one verb as who does it are one said
// twice, "Ink, a rollup, has": only a comma and an "a" may stand between them.
func (t *tree) twins(who []int) bool {
	return len(who) == 2 && t.before(who[1]) == who[0]
}

// before is the word before the thing at i, and before its "a" and a comma.
func (t *tree) before(i int) int {
	from := t.span(i)[0] - 1
	for from >= 0 && (t.tags[from] == "DET" || t.words[from] == ",") {
		from--
	}
	return from
}

// beside is the thing that who of the verb at v only says more of, -1 for none: in
// "Kraken runs Ink, a rollup built on" the parser joins the two verbs, and the rollup
// is Ink and builds nothing.
func (t *tree) beside(v int, who []int) int {
	if len(who) != 1 || t.labels[v] != "conj" || t.heads[who[0]] != v || t.kid(v, "cc", "aux", "obj") >= 0 || !t.past[v] {
		return none
	}
	i := t.before(who[0])
	if i < 0 || t.words[i+1] != "," || !t.head(i) || !is(t.labels[i], "obj", "obl", "nmod", "conj") {
		return none
	}
	return i
}

// passive says that the verb at v is done to its subject.
func (t *tree) passive(v int) bool {
	if t.has(v, "has", "have", "had", "'ve") && !t.has(v, "been", "being", "be") {
		return false // "the bank has not named a buyer"
	}
	switch {
	case t.kid(v, "obj") >= 0:
		return t.kid(v, "nsubj:pass") >= 0
	case t.kid(v, "nsubj:pass", "aux:pass", "obl:agent") >= 0:
		return true
	case !t.past[v] && !t.participle(v):
		return false
	case t.labels[v] == "acl":
		return t.kid(v, "nsubj") < 0
	case t.labels[v] == "conj" && t.kid(v, "nsubj") < 0:
		return t.tags[t.heads[v]] == "VERB" && t.passive(t.heads[v])
	}
	return t.kid(v, "aux") < 0 && t.agent(v) >= 0 // "Aave drained by a bug"
}

// has says that one of the small words w hangs at the word at i.
func (t *tree) has(i int, w ...string) bool {
	return slices.ContainsFunc(t.kids[i], func(c int) bool { return is(t.words[c], w...) })
}

// subject is who the act at v is told of: its own, or the one of the act it is joined
// to, or the thing it describes, "a rollup built on". most ends a circle.
func (t *tree) subject(v, most int) []int {
	var own []int
	for _, i := range t.kids[v] {
		if !is(t.labels[i], "nsubj", "nsubj:pass", "csubj") {
			continue
		}
		if t.tags[i] == "PRON" && is(t.words[i], "which", "that", "who") && t.labels[v] == "acl" {
			return []int{t.heads[v]}
		}
		own = append(own, i)
	}
	h := t.heads[v]
	if len(own) > 0 || h < 0 || most == 0 {
		return own
	}
	switch t.labels[v] {
	case "acl":
		if up := t.heads[h]; v > 0 && t.words[v-1] == "," && strings.HasSuffix(strings.ToLower(t.words[v]), "ing") && up >= 0 && t.tags[up] == "VERB" && is(t.labels[h], "obj", "obl") {
			return t.subject(up, most-1) // "The bug drained the pool, affecting 179 wallets"
		}
		return []int{h}
	case "xcomp":
		if o := t.kid(h, "obj"); o >= 0 && t.tags[h] == "VERB" {
			return []int{o} // "asked the court to rule"
		}
		return t.subject(h, most-1)
	case "conj", "advcl":
		if t.tags[h] == "VERB" || t.kid(h, "cop") >= 0 {
			return t.subject(h, most-1)
		}
	}
	return nil
}

// amount says that the word at i is how much or how many of what stands by itself.
func (t *tree) amount(i int) bool {
	return is(t.tags[i], "NUM", "SYM") && !is(t.labels[i], "nummod", "compound", "flat", "fixed") &&
		(!year(t.words[i]) || t.kid(i, "nmod") > i || i+1 < len(t.words) && t.heads[i] == i+1)
}

// put puts the thing at i into the place part of c, with those joined to it, "Aave and
// Morpho", and what belongs to each.
func (t *tree) put(c *claim, part string, i int) {
	t.fill(c, part, Whole, i, deep)
	for _, k := range t.kids[i] {
		if t.labels[k] == "conj" && (t.head(k) || t.amount(k)) && t.kid(k, "nsubj") < 0 {
			t.fill(c, part, Whole, k, deep)
		}
	}
}

// fill adds the thing at i to c, and what belongs to it as far as most.
func (t *tree) fill(c *claim, part string, on, i, most int) {
	if slices.ContainsFunc(c.places, func(p filled) bool { return p.head == i }) {
		return
	}
	p := filled{part: part, on: on, head: i}
	of := i // the word whose own places these are
	if t.has(i, "not") && t.kid(i, "cop") < 0 {
		return // "bought ETH, not BTC", and not "is not a security"
	}
	if x, ok := t.timeWith(i); ok {
		if !t.later && !slices.ContainsFunc(c.places, func(p filled) bool { return p.head == x.head }) {
			c.places = append(c.places, filled{part: part, on: on, head: x.head, span: x.words(), when: true})
		}
		return
	}
	switch {
	case t.amount(i):
		p.amount = t.span(i)
		for _, k := range t.kids[i] {
			if _, day := t.timeWith(k); !day && t.labels[k] == "nmod" && t.preposition(k) == "" && t.head(k) && k > i {
				p.head, p.span, of = k, t.span(k), k // "10,000 ETH", hung on its number
				break
			}
		}
	case t.head(i):
		p.span, _ = t.name(i)
		p.when = when(t.words[i])
		if p.when {
			break
		}
		for len(p.span) > 1 && is(t.tags[p.span[0]], "NUM", "SYM") {
			p.amount, p.span = append(p.amount, p.span[0]), p.span[1:]
		}
		if len(p.amount) == 0 {
			p.amount, p.span = t.counted(p.span)
		}
	case t.tags[i] == "PRON" && wh(t.words[i]) == "":
		p.span, p.back = []int{i}, !is(t.words[i], "nobody", "nothing", "none", "anyone", "anybody", "anything", "everyone", "everybody", "everything", "someone", "somebody", "something")
	default:
		return
	}
	at := len(c.places)
	c.places = append(c.places, p)
	if most == 0 || p.when {
		return
	}
	for _, j := range slices.Compact([]int{i, of}) {
		for _, k := range t.kids[j] {
			by := t.preposition(k)
			switch {
			case k == of || !is(t.labels[k], "nmod", "nmod:poss") || k > j && slices.Contains(t.words[j:k], "("):
			case t.labels[k] == "nmod:poss":
				t.fill(c, "of", at, k, most-1)
			case by == "":
			case c.verb != none && on == Whole && (t.amount(k) && is(by, "by", "to", "from") || len(p.span) == 0 && len(p.amount) > 0 && !is(by, "of", "in")):
				t.fill(c, by, Whole, k, most-1) // "raised fees by 20 %" raised by it, and "$20 million from Paradigm" raised from
			default:
				t.fill(c, by, at, k, most-1)
			}
		}
	}
}

// numeral is a number as a page has it, "4,500", "~4", "20.5M", also where the parser
// takes it for a name.
var numeral = regexp.MustCompile(`^~?\d[\d.,]*(?:[kKmMbBtT]|[mMbB]n)?$`)

// counted is the number of the thing with the words of span that stands before it or
// among them, "3 banks", "a record 60 bonds", however the parser hangs it, and
// the words without it. The number of a name, "Rule 611", is none.
func (t *tree) counted(span []int) (amount, words []int) {
	number := func(i int) bool {
		return (t.tags[i] == "NUM" || numeral.MatchString(t.words[i])) && !year(t.words[i])
	}
	small := func(i int) bool { return strings.ToLower(t.words[i]) == t.words[i] }
	if i := span[0] - 1; i >= 0 && number(i) && (t.heads[i] < 0 || t.heads[i] > i) {
		return []int{i}, span
	}
	if len(span) > 1 && numeral.MatchString(t.words[span[0]]) && !year(t.words[span[0]]) {
		return span[:1], span[1:]
	}
	for k := 1; k+1 < len(span); k++ {
		if i := span[k]; number(i) && small(i-1) && t.words[i+1] != "-" && t.words[i-1] != "-" {
			return []int{i}, slices.Delete(slices.Clone(span), k, k+1)
		}
	}
	return nil, span
}

// name is the words of the thing at i, and where it is a name with what it is before
// it, "crypto exchange Kraken", the two apart.
func (t *tree) name(i int) (span, kind []int) {
	span = slices.DeleteFunc(t.span(i), func(j int) bool { _, ok := t.timeWith(j); return ok && j != i }) // the revision of "the 2 May revision"
	from := slices.Index(span, i)
	if t.names[i] < 0.5 {
		return span, nil
	}
	for from > 0 && t.names[span[from-1]] >= 0.5 {
		from--
	}
	if from == 0 || t.tags[span[from-1]] != "NOUN" || t.names[span[from-1]] > 0.3 {
		return span, nil
	}
	return span[from:], span[:from]
}

// anyAct is the place a question leaves empty when its verb at v stands for any act and
// what it asks for is the act: the doer of "What happened?", the object of "What did
// Aave do?". Empty for every other verb.
func (t *tree) anyAct(v int) string {
	switch {
	case v < 0:
		return ""
	case is(t.words[v], "happen", "happens", "happened", "happening"):
		return Doer
	case is(t.words[v], "do", "does", "did", "done", "doing"):
		return Object
	}
	return ""
}

// asked is the question of the tree as the one fact that answers it, nil where it
// asks for no place of one.
func (t *tree) asked() []claim {
	r, q := t.apart(), t.question()
	if q < 0 || r.Kind == "yes" || r.Kind == "how" && !t.degree(q) {
		return nil
	}
	asked, verb, doer, object := r.heads[0], r.heads[2], r.heads[3], r.heads[4]
	c := claim{act: Act{Word: isAct, Time: Now}, verb: verb}
	being := verb < 0 || t.tags[verb] == "AUX"
	if verb >= 0 {
		c.act = t.told(verb)
		if being {
			c.act.Word = isAct
		}
	}
	kind := asked >= 0 && (t.heads[q] == asked || r.Kind == "how much") && t.labels[q] != "cop"
	if asked >= 0 && being && t.labels[q] != "det" && t.labels[q] != "nmod:poss" && (r.Kind != "how much" || t.labels[asked] == "nsubj" && asked > q+2) {
		kind = false
	}
	want := filled{on: Whole, head: q, asked: r.Kind, kinds: t.kindOf(r, q)}
	if kind {
		want.head, want.span = asked, slices.DeleteFunc(t.span(asked), func(j int) bool {
			return wh(t.words[j]) != "" || is(t.words[j], "much", "many")
		})
	} else if asked >= 0 && doer < 0 {
		doer = asked // "What is the fee of Aave": the fee is known, and not what it is
	}
	if doer >= 0 {
		t.put(&c, Doer, doer)
	}
	if by := ""; object >= 0 {
		if is(t.labels[object], "obl", "nmod") {
			by = t.preposition(object) // "run on Ethereum": on, as a sentence says it
		}
		if by == "" {
			by = Object
		}
		t.put(&c, by, object)
	}
	switch r.Kind {
	case "when":
		want.when = true
	case "where":
		want.part = "in"
	case "why":
		want.part = "because"
	case "whose":
		if !kind {
			return nil
		}
		part := Object
		if doer < 0 && object >= 0 {
			part = Doer
		}
		owned := len(c.places)
		c.places = append(c.places, filled{part: part, on: Whole, head: asked, span: want.span})
		want = filled{part: "of", on: owned, head: q, asked: r.Kind, kinds: want.kinds}
	default:
		by := t.preposition(want.head)
		switch {
		case by != "" && t.labels[want.head] == "obl":
			want.part = by
		case doer < 0 && (verb < 0 || !t.passive(verb) || slices.ContainsFunc(c.places, func(p filled) bool { return p.part == Object })):
			want.part = Doer // "Who runs Ink?", and "Who was Ink built by?"
		default:
			want.part = Object
		}
	}
	at := len(c.places)
	if open := t.anyAct(verb); open != "" && !kind && r.Kind == "what" && want.part == open && (open == Doer || doer >= 0) {
		c.act = Act{Asked: r.Kind, Time: c.act.Time, Not: c.act.Not}
		for i := range c.places {
			if open == Doer && c.places[i].on == Whole && is(c.places[i].part, "to", "with") {
				c.places[i].part = ""
			}
		}
	} else {
		c.places = append(c.places, want)
	}
	if kind && r.Kind != "whose" {
		for _, k := range t.kids[asked] {
			if is(t.labels[k], "nmod", "nmod:poss") && k != q {
				by := t.preposition(k)
				if t.labels[k] == "nmod:poss" {
					by = "of"
				}
				t.fill(&c, by, at, k, 1)
			}
		}
	}
	for i := range t.words {
		if t.labels[i] == "obl" && t.stands(i) && i != asked {
			t.fill(&c, t.preposition(i), Whole, i, 1)
		}
	}
	t.aim(&c)
	return []claim{c}
}

// aim adds what the act of a question is for, "What key was used to open the vault?":
// that it is to open, and that the vault belongs there. A sentence tells that as an act
// of its own, and a question is one fact.
func (t *tree) aim(c *claim) {
	if c.verb < 0 {
		return
	}
	for _, v := range t.kids[c.verb] {
		if v < c.verb || t.tags[v] != "VERB" || !is(t.labels[v], "advcl", "xcomp") || !t.has(v, "to") {
			continue
		}
		at := len(c.places)
		c.places = append(c.places, filled{part: "to", on: Whole, head: v, span: []int{v}})
		if o := t.kid(v, "obj"); o >= 0 && o != t.question() {
			t.fill(c, "", at, o, 1)
		}
	}
}

// top is the word from one to before another that the others there hang on.
func (t *tree) top(from, to int) int {
	for i := from; i < to; i++ {
		if h := t.heads[i]; h < from || h >= to {
			return i
		}
	}
	return from
}
