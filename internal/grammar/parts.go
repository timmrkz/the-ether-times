package grammar

import (
	"slices"
	"strings"
)

// tree is a sentence with the children of each word.
type tree struct {
	sentence
	kids [][]int
	// names is how likely each word is part of a name, where a caller gave it.
	names []float64
	// times are the times its words name, each hung as a whole. Later says that they
	// are put into the claims once all of them are read, see dated.
	times []stretch
	later bool
}

// oneSubject makes one name of the words side by side that were each read as who does the
// same act. An act has one of them, so the Financial of "World Liberty Financial sold
// tokens" is no second one. With a comma between them they are two, see twins.
func (s *sentence) oneSubject() {
	first := -1
	for i, l := range s.labels {
		if l != "nsubj" && l != "nsubj:pass" {
			continue
		}
		thing := s.tags[i] == "PROPN" || s.tags[i] == "NOUN" || s.tags[i] == "ADJ"
		if first >= 0 && s.tags[first] == "PROPN" && thing && s.heads[first] == s.heads[i] && s.reaches(first, i) {
			s.heads[i], s.labels[i] = first, "flat"
			continue
		}
		first = i
	}
}

// reaches says that every word between a and b hangs on one of the two.
func (s *sentence) reaches(a, b int) bool {
	for i := a + 1; i < b; i++ {
		if s.tags[i] != "PROPN" || s.heads[i] != a && s.heads[i] != b {
			return false
		}
	}
	return true
}

func grow(s sentence) *tree {
	s.oneSubject()
	t := &tree{sentence: s, kids: make([][]int, len(s.words))}
	for i, h := range s.heads {
		if h >= 0 {
			t.kids[h] = append(t.kids[h], i)
		}
	}
	return t
}

func (t *tree) root() int {
	for i, h := range t.heads {
		if h < 0 {
			return i
		}
	}
	return 0
}

func (t *tree) kid(i int, ls ...string) int {
	for _, l := range ls {
		for _, c := range t.kids[i] {
			if t.labels[c] == l {
				return c
			}
		}
	}
	return none
}

func thing(tag string) bool {
	return tag == "NOUN" || tag == "PROPN" || tag == "SYM" || tag == "NUM" || tag == "X" || tag == "PRON"
}

// phrase is the words of the thing at i: what stands before its head and
// belongs to it, and the end of a name.
func (t *tree) phrase(i int) string {
	if i < 0 {
		return ""
	}
	in := make([]bool, len(t.words))
	var take func(int)
	take = func(j int) {
		in[j] = true
		for _, c := range t.kids[j] {
			switch t.labels[c] {
			case "compound", "amod", "nummod", "flat", "fixed", "advmod", "goeswith":
				if t.labels[c] == "amod" && c > j {
					continue // "a percentage relative to"
				}
				if wh(t.words[c]) == "" && !(t.labels[c] == "advmod" && c > j) && !is(t.words[c], "how", "much", "many") {
					take(c)
				}
			case "punct":
				if t.words[c] == "-" || t.words[c] == "/" {
					in[c] = true
				}
			}
		}
	}
	take(i)
	var b strings.Builder
	for j, w := range t.words {
		if !in[j] {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(w)
	}
	return strings.ReplaceAll(strings.ReplaceAll(b.String(), " - ", "-"), "$ ", "$")
}

func wh(w string) string {
	switch l := strings.ToLower(w); l {
	case "what", "which", "who", "whose", "whom", "when", "where", "why", "how":
		return l
	}
	return ""
}

// apart reads the parts off the tree, and the word each hangs on.
func (t *tree) apart() reading {
	r := reading{Parts: Parts{Kind: "yes"}, heads: [five]int{none, none, none, none, none}}
	q := t.question()
	asked, much := none, none
	if q >= 0 {
		r.Kind, asked, much = t.asks(q)
	}
	verb, act, first := t.verb(q)
	if much >= 0 && asked < 0 {
		asked = t.much(much, act)
	}
	doer, object := t.roles(q, act, verb, first)
	if doer == q || doer == much || doer == asked {
		doer = none
	}
	if object == q || object == asked || object >= 0 && is(t.words[object], "much", "many") {
		object = none
	}
	of := none
	if asked >= 0 {
		of = t.belongs(asked)
		if object < 0 && verb >= 0 && (t.tags[act] == "VERB" || t.tags[act] == "ADJ") {
			// "is used for X", "are compatible with X": what the verb or the
			// quality reaches through its preposition
			object = t.reached(act, asked, "to", "with", "for", "from", "into")
		}
	}
	r.heads = [five]int{asked, of, verb, doer, object}
	r.Asked, r.Of, r.Doer, r.Object = t.phrase(asked), t.phrase(of), t.phrase(doer), t.phrase(object)
	r.Verb = t.act(verb)
	for i := range t.words {
		if i != q && !slices.Contains(r.heads[:], i) && t.stands(i) {
			r.Rest = append(r.Rest, t.phrase(i))
		}
	}
	return r
}

// none is no word of the question.
const none = -1

// question is the word that asks, none in a question for yes or no.
func (t *tree) question() int {
	q := slices.IndexFunc(t.words, func(w string) bool { return wh(w) != "" })
	if q > 0 && opener(t.words[0]) {
		return none // "Did it fall in the week when": when asks nothing
	}
	return q
}

// asks is how the question at the word q asks, the word for what it asks for,
// and the "much" or "many" of one that asks how much.
func (t *tree) asks(q int) (kind string, asked, much int) {
	kind, asked, much = wh(t.words[q]), none, none
	h := t.heads[q]
	switch {
	case kind == "how" && q+1 < len(t.words) && is(t.words[q+1], "much", "many"):
		kind, much = "how much", q+1
		if t.tags[much] == "ADV" && much+1 < len(t.words) && t.tags[much+1] == "AUX" {
			break // "How much will X move Y" asks for no thing
		}
		for j := h; j >= 0 && t.tags[j] != "VERB"; j = t.heads[j] {
			if thing(t.tags[j]) {
				asked = j
				break
			}
		}
	case h < 0:
		// What is the X: the X is asked for
		asked = t.kid(q, "nsubj", "nsubj:pass", "csubj")
	case !thing(t.tags[h]):
	case t.labels[q] == "det" || t.labels[q] == "nmod:poss":
		asked = h
	case is(kind, "what", "which", "who", "whom") && t.kid(h, "cop") >= 0:
		asked = h
	}
	return kind, asked, much
}

// much is what a question for how much asks for where the tree does not say,
// from the word behind its "much" on. act is the word the question turns on.
func (t *tree) much(much, act int) int {
	if i := much + 1; i < len(t.words) {
		switch {
		case is(t.words[i], "of"):
			// "How much of the revenue": the revenue is asked for
			for j := i + 1; j < len(t.words) && t.tags[j] != "AUX" && t.tags[j] != "VERB"; j++ {
				if thing(t.tags[j]) && !is(t.labels[j], "compound", "nummod", "nmod:poss") {
					return j
				}
			}
		case t.tags[i] == "AUX" && is(t.words[i], "is", "are", "was", "were") && t.tags[t.root()] != "VERB":
			// "How much is the total value": the value is
			if j := t.kid(act, "nsubj"); j >= 0 {
				return j
			}
		}
	}
	return t.run(much + 1)
}

// verb is the word for what is done, none where there is none, act the word the
// doer and the object hang on, which for "is safe" is safe, and first what
// opens the question where the tree hung it on the wrong verb.
func (t *tree) verb(q int) (verb, act, first int) {
	act, first = t.root(), none
	if v := t.mend(act, q); v >= 0 {
		act = v
		if o := t.opens(q); o >= 0 {
			first = t.run(o + 1)
		}
	}
	if t.tags[act] == "VERB" {
		return act, act, first
	}
	if c := t.kid(act, "cop"); c >= 0 {
		return c, act, first
	}
	// "What is driving": the root may still be a noun or an adjective
	if t.kid(act, "aux", "aux:pass") >= 0 {
		return act, act, first
	}
	// The tree has no verb at its root. The first one after the opening
	// "does" or "is" is the question's.
	aux := slices.Index(t.tags, "AUX")
	for i := max(aux, 0); aux >= 0 && i < len(t.tags); i++ {
		if t.tags[i] == "VERB" && t.labels[i] != "amod" && t.labels[i] != "compound" {
			return i, i, first
		}
	}
	return aux, act, first
}

// roles is who does what is done and what it is done to.
func (t *tree) roles(q, act, verb, first int) (doer, object int) {
	doer, object = t.kid(act, "nsubj", "csubj"), t.kid(act, "obj")
	done := t.kid(act, "nsubj:pass")
	switch {
	case done >= 0:
		object, doer = done, t.agent(act)
	case first >= 0 && doer < 0 && object < 0 && t.participle(act):
		object, doer = first, t.agent(act)
	case first >= 0 && doer < 0 && object < 0:
		doer = first
	}
	if object < 0 && t.tags[act] != "VERB" && act != q && thing(t.tags[act]) {
		return doer, act // "Is X a bank": the bank
	}
	if object < 0 && verb == act && t.tags[act] == "VERB" {
		object = t.reached(act, none, "to", "from", "with", "into", "on", "in", "for")
	}
	return doer, object
}

// agent is who does what is done at i, behind a "by".
func (t *tree) agent(i int) int {
	if c := t.kid(i, "obl:agent"); c >= 0 {
		return c
	}
	if c := t.through(i, "by"); c >= 0 && !t.day(c) && !is(t.words[c], "end") {
		return c
	}
	return none
}

// through is what hangs on the word at i behind it, by one of these prepositions.
func (t *tree) through(i int, by ...string) int {
	for _, c := range t.kids[i] {
		if t.labels[c] == "obl" && c > i && is(t.preposition(c), by...) {
			return c
		}
	}
	return none
}

// reached is what a verb acts on through the preposition right behind it: "leads
// to a shift", "differs from a bridge".
func (t *tree) reached(i, but int, by ...string) int {
	if i+1 >= len(t.words) || !is(t.words[i+1], by...) {
		return none
	}
	for _, c := range t.kids[i] {
		if t.labels[c] == "obl" && c > i && c != but && !t.day(c) && t.kid(c, "case") == i+1 {
			return c
		}
	}
	return none
}

// act is the verb at i as it stands, "re-enabled" whole.
func (t *tree) act(i int) string {
	if i < 0 {
		return ""
	}
	v := strings.ToLower(t.words[i])
	if i > 1 && t.words[i-1] == "-" && is(t.words[i-2], "re", "co", "de", "pre", "un", "self", "over", "under") {
		v = strings.ToLower(t.words[i-2]) + "-" + v
	}
	return v
}

// stands says the word at i names something of its own in the question.
func (t *tree) stands(i int) bool {
	return thing(t.tags[i]) && t.tags[i] != "PRON" && !t.joined(i) && !is(t.words[i], "fact", "facts") &&
		is(t.labels[i], "nmod", "nmod:poss", "obl", "obl:agent", "conj", "obj", "nsubj", "nsubj:pass", "root", "iobj", "appos")
}

func (t *tree) preposition(i int) string {
	if c := t.kid(i, "case"); c >= 0 {
		return strings.ToLower(t.words[c])
	}
	return ""
}

func is(w string, of ...string) bool {
	for _, x := range of {
		if strings.EqualFold(w, x) {
			return true
		}
	}
	return false
}

func opener(w string) bool {
	return modal(w) || is(w, "is", "are", "was", "were", "do", "does", "did", "has", "have", "had")
}

func modal(w string) bool {
	return is(w, "will", "would", "can", "could", "should", "must", "may", "might")
}

// day says that the thing at i is a date, which nothing belongs to.
func (t *tree) day(i int) bool {
	return year(t.words[i]) || is(t.words[i], "January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December", "Jan", "Feb", "Mar", "Apr", "Jun", "Jul", "Aug", "Sep", "Sept", "Oct", "Nov", "Dec")
}

// opens is the place of the "does", "is" or "will" that opens the question
// behind its question word at q, -1 where a thing stands between.
func (t *tree) opens(q int) int {
	for i := max(q, 0); i < len(t.words) && i < q+4; i++ {
		if opener(t.words[i]) {
			return i
		}
		if i > q+2 && i > 0 {
			break
		}
	}
	return none
}

// run is the thing named by the words from i on, up to the first that is no part
// of a thing: the last thing of them, or the sign of money.
func (t *tree) run(i int) int {
	for i < len(t.words) && (t.tags[i] == "DET" || t.words[i] == "'" || t.words[i] == `"`) {
		i++
	}
	last := -1
	for ; i < len(t.words); i++ {
		if t.words[i] == "$" && last < 0 {
			return i
		}
		if thing(t.tags[i]) {
			last = i
		} else if t.tags[i] != "ADJ" && t.words[i] != "-" && t.labels[i] != "amod" {
			break
		}
	}
	return last
}

// participle says that the verb at i can stand behind "is", "held", "hacked": the model
// took it for a past form, or the dictionary has it as one.
func (t *tree) participle(i int) bool {
	return t.past[i] || pastForm(strings.ToLower(t.words[i]))
}

// pastForm says that the dictionary has w as the past form of a verb, "held" of "hold".
func pastForm(w string) bool {
	d := verbs()
	if of, odd := d.odd[w]; odd {
		return of != w && !strings.HasSuffix(w, "ing")
	}
	return strings.HasSuffix(w, "ed") && d.plain(w) != w
}

// mend gives the verb the opening asks for where the one at r can't be it, -1
// where it can: behind "does" and "will" stands the plain form, behind "is" and
// "will be" one that ends in -ed or -ing. "Will the ETH held by X be sold" asks
// after sold.
func (t *tree) mend(r, q int) int {
	o := t.opens(q)
	if o < 0 || r <= o || t.tags[r] != "VERB" {
		return none
	}
	be := is(t.words[o], "is", "are", "was", "were")
	from := r
	if !be && slices.ContainsFunc(t.words[o:r], func(w string) bool { return is(w, "be") }) {
		return none
	}
	if !be && !is(t.words[o], "has", "have", "had") {
		for i := r + 1; i+1 < len(t.words); i++ {
			if is(t.words[i], "be") && t.kid(r, "aux:pass", "aux") != o && (t.participle(r) || strings.HasSuffix(strings.ToLower(t.words[r]), "ing")) {
				be, from = true, i
				break
			}
		}
	}
	fits := func(i int) bool {
		w := strings.ToLower(t.words[i])
		if is(t.words[o], "has", "have", "had") {
			return true
		}
		if be {
			return t.participle(i) || strings.HasSuffix(w, "ing")
		}
		return !strings.HasSuffix(w, "ing") && !pastForm(w)
	}
	if from == r && (fits(r) || t.kid(r, "aux:pass", "cop") >= 0) {
		return none
	}
	for i := from + 1; i < len(t.words); i++ {
		if t.tags[i] == "VERB" && fits(i) && t.labels[i] != "amod" && t.labels[i] != "compound" {
			return i
		}
	}
	return none
}

// belongs is what the thing at h is of: what "of" hangs on it or on one joined to
// it, "the cap and supply of X", then whoever owns it, then the first thing any
// other word hangs on it, then what an act that hangs on it is done to, "the
// timeline for moving X".
func (t *tree) belongs(h int) int {
	joined := []int{h}
	for _, c := range t.kids[h] {
		if t.labels[c] == "conj" {
			joined = append(joined, c)
		}
	}
	for _, j := range joined {
		for _, c := range t.kids[j] {
			if t.labels[c] == "nmod" && t.preposition(c) == "of" && !t.day(c) {
				return c
			}
		}
	}
	if c := t.kid(h, "nmod:poss"); c >= 0 && !t.day(c) {
		return c
	}
	for _, c := range t.kids[h] {
		if t.labels[c] == "nmod" && !t.day(c) && t.preposition(c) != "" && t.preposition(c) != "by" {
			return c
		}
	}
	for _, c := range t.kids[h] {
		if (t.labels[c] == "acl" || t.labels[c] == "advcl") && t.tags[c] == "VERB" && c > h {
			marked := t.kid(c, "mark", "case") >= 0
			if x := t.kid(c, "obj"); x >= 0 && !t.day(x) && marked {
				return x
			}
			if !marked && (!t.participle(c) || t.kid(c, "obl:agent") >= 0) {
				continue
			}
			if x := t.kid(c, "obl"); x >= 0 && !t.day(x) {
				return x
			}
		}
	}
	return none
}
