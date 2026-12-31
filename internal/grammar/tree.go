package grammar

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// sentence is words with their kinds, what each hangs on and as what. A head of
// -1 is the root's.
type sentence struct {
	words  []string
	tags   []string
	heads  []int
	labels []string
	// past says of each verb that it stands in its past form, "stole", "stolen".
	past []bool
}

// past is the class of a verb in its past form, the other one that of any other.
const (
	past   = 1
	tenses = 2
)

// The moves of an arc-hybrid parser: the next word goes on the stack, or the top
// of the stack is hung on the one under it, a word to its left, or on the next
// word, one to its right.
const (
	shift = iota
	right
	left
	moves
)

// state is a sentence half parsed: the words from n0 on wait, those of st are
// on the stack, h is what each hangs on, lc and rc what hangs on each from its
// left and its right.
type state struct {
	w, t   []string
	n0     int
	st     []int
	h      []int
	lc, rc [][]int
}

func newState(w, t []string) *state {
	n := len(w)
	s := &state{w: w, t: t, h: make([]int, n+1), lc: make([][]int, n+1), rc: make([][]int, n+1)}
	for i := range s.h {
		s.h[i] = -1
	}
	return s
}

// The root stands behind the last word, at len(w), so arc hybrid can hang the
// last word on the stack on it.
func (s *state) add(h, c int) {
	s.h[c] = h
	if c < h {
		s.lc[h] = append(s.lc[h], c)
	} else {
		s.rc[h] = append(s.rc[h], c)
	}
}

func (s *state) valid() (v [moves]bool) {
	n := len(s.w)
	v[shift] = s.n0 < n
	v[right] = len(s.st) >= 2
	v[left] = len(s.st) >= 1 && (s.n0 < n || len(s.st) == 1)
	return
}

func (s *state) do(m int) {
	switch m {
	case shift:
		s.st = append(s.st, s.n0)
		s.n0++
	case right:
		k := len(s.st)
		s.add(s.st[k-2], s.st[k-1])
		s.st = s.st[:k-1]
	case left:
		k := len(s.st)
		s.add(s.n0, s.st[k-1])
		s.st = s.st[:k-1]
	}
}

func (s *state) word(i int) string {
	if i < 0 {
		return "<n>"
	}
	if i >= len(s.w) {
		return "<r>"
	}
	return s.w[i]
}

func (s *state) tag(i int) string {
	if i < 0 {
		return "<n>"
	}
	if i >= len(s.w) {
		return "<r>"
	}
	return s.t[i]
}

func nth(x []int, k int) int {
	if len(x) > k {
		return x[len(x)-1-k]
	}
	return -1
}

var small = []string{"0", "1", "2", "3", "4", "5+"}

func num(n int) string { return small[min(n, 5)] }

func (s *state) hints(f []uint64) []uint64 {
	k := len(s.st)
	s0, s1, s2 := -1, -1, -1
	if k > 0 {
		s0 = s.st[k-1]
	}
	if k > 1 {
		s1 = s.st[k-2]
	}
	if k > 2 {
		s2 = s.st[k-3]
	}
	n0 := s.n0
	W, T := s.word, s.tag
	ws0, ts0, wn0, tn0 := W(s0), T(s0), W(n0), T(n0)
	ws1, ts1, ts2 := W(s1), T(s1), T(s2)
	wn1, tn1, wn2, tn2 := W(n0+1), T(n0+1), W(n0+2), T(n0+2)
	var l0a, l0b, r0a, r0b, l1a, r1a, ln, ln2 = -1, -1, -1, -1, -1, -1, -1, -1
	var nl0, nr0, nln, nr1 int
	if s0 >= 0 {
		l0a, l0b, r0a, r0b = nth(s.lc[s0], 0), nth(s.lc[s0], 1), nth(s.rc[s0], 0), nth(s.rc[s0], 1)
		nl0, nr0 = len(s.lc[s0]), len(s.rc[s0])
	}
	if s1 >= 0 {
		l1a, r1a = nth(s.lc[s1], 0), nth(s.rc[s1], 0)
		nr1 = len(s.rc[s1])
	}
	ln, ln2 = nth(s.lc[min(n0, len(s.w))], 0), nth(s.lc[min(n0, len(s.w))], 1)
	nln = len(s.lc[min(n0, len(s.w))])
	d := "0"
	if s0 >= 0 {
		d = num(n0 - s0)
	}
	d1 := "0"
	if s1 >= 0 {
		d1 = num(s0 - s1)
	}
	first := W(0)
	return append(f[:0],
		1, h1(2, ws0), h1(3, ts0), h2(4, ws0, ts0), h1(5, wn0), h1(6, tn0), h2(7, wn0, tn0), h1(8, wn1), h1(9, tn1), h2(10, wn1, tn1), h1(11, wn2), h1(12, tn2),
		h1(13, ws1), h1(14, ts1), h2(15, ws1, ts1),
		h2(16, ws0, wn0), h3(17, ws0, ts0, tn0), h3(18, ts0, wn0, tn0), h2(19, ts0, tn0), h4(20, ws0, ts0, wn0, tn0), h2(21, tn0, tn1), h3(22, ts0, tn0, tn1), h3(23, tn0, tn1, tn2),
		h2(24, ws1, ws0), h2(25, ts1, ts0), h3(26, ts1, ts0, tn0), h3(27, ts2, ts1, ts0), h3(28, ws1, ts0, tn0), h3(29, ts1, ws0, tn0), h3(30, ts1, ts0, wn0), h4(31, ts1, ts0, tn0, tn1),
		h2(32, W(l0a), ws0), h3(33, T(l0a), T(l0b), ts0), h2(34, W(r0a), ws0), h3(35, T(r0a), T(r0b), ts0), h3(36, ts0, T(l0a), tn0), h3(37, ts0, T(r0a), tn0), h3(38, ts0, tn0, T(ln)), h3(39, T(ln), T(ln2), tn0), h2(40, W(ln), wn0), h3(41, ts1, T(r1a), ts0), h3(42, ts1, T(l1a), ts0), h3(43, ts1, ts0, T(r0a)), h3(44, ts1, ts0, T(l0a)), h3(45, ws1, W(l0a), ws0), h3(46, ts1, W(l0a), ts0),
		h3(47, ws0, num(nl0), num(nr0)), h3(48, ts0, num(nl0), num(nr0)), h2(49, wn0, num(nln)), h2(50, tn0, num(nln)), h3(51, ts1, num(nr1), ts0), h3(52, ts0, tn0, d), h3(53, ts1, ts0, d1), h3(54, ws0, wn0, d), h2(55, ws0, d), h2(56, wn0, d),
		h3(57, first, ts0, tn0), h4(58, first, ts1, ts0, tn0), h3(59, first, ws0, tn0), h3(60, ws1, W(l0a), ts0), h4(61, ts1, W(l0a), ts0, tn0), h3(62, ws1, wn0, ts0), h4(63, ts0, tn0, T(ln), tn1), h4(64, ts2, ts1, ts0, tn0),
	)
}

func labelHints(f []uint64, lw, t []string, h []int, i int) []uint64 {
	p := h[i]
	hw, ht, hh := "<r>", "<r>", "<r>"
	if p >= 0 && p < len(lw) {
		hw, ht = lw[p], t[p]
		if q := h[p]; q >= 0 && q < len(lw) {
			hh = t[q]
		}
	}
	w, tt := lw[i], t[i]
	dir := "r"
	if i < p {
		dir = "l"
	}
	dist := num(max(i-p, p-i))
	// the first child of i that is a preposition or a mark, the sisters before and after
	cs, before, after, bw := "-", "-", "-", "-"
	nb, core := 0, 0
	for j := range lw {
		if h[j] == i && j < i && cs == "-" && (t[j] == "ADP" || t[j] == "SCONJ" || t[j] == "PART" || t[j] == "ADV" || t[j] == "AUX") {
			cs = lw[j]
		}
		if h[j] == p && j != i {
			if j < i {
				before, bw = t[j], lw[j]
				nb++
			} else if after == "-" {
				after = t[j]
			}
			if (j < p) == (i < p) && (t[j] == "NOUN" || t[j] == "PROPN" || t[j] == "PRON") {
				core++
			}
		}
	}
	return append(f[:0], 1, h1(2, w), h1(3, tt), h1(4, hw), h1(5, ht), h3(6, tt, ht, dir), h3(7, w, ht, dir), h3(8, tt, hw, dir), h2(9, w, hw), h4(10, tt, ht, cs, dir), h3(11, cs, hw, tt), h4(12, tt, ht, before, after), h4(13, tt, ht, num(nb), dir), h4(14, tt, ht, num(core), dir), h4(15, tt, ht, dist, dir), h4(16, tt, ht, bw, dir), h3(17, tt, ht, hh), h3(18, lw[0], tt, ht), h4(19, w, tt, ht, cs), h3(20, end(w, 3), ht, dir), h3(21, end(hw, 3), tt, dir), h4(22, at(t, i-1), tt, at(t, i+1), ht), h3(23, at(lw, i-1), tt, ht), h3(24, at(lw, i+1), tt, ht), h4(25, w, hw, cs, dir))
}

func tagHints(f []uint64, lw, sh []string, i int, p1, p2 string) []uint64 {
	w := lw[i]
	pw, nw := at(lw, i-1), at(lw, i+1)
	first := "n"
	if i == 0 {
		first = "y"
	}
	return append(f[:0],
		1, h1(2, w), h1(3, end(w, 3)), h1(4, end(w, 2)), h2(5, sh[i], first), h1(6, p1), h2(7, p1, p2), h2(8, p1, w),
		h1(9, pw), h1(10, nw), h1(11, at(lw, i+2)), h1(12, at(lw, i-2)), h1(13, end(nw, 3)), h1(14, end(pw, 3)),
		h2(15, w, nw), h2(16, pw, w), h2(17, end(w, 3), p1), h2(18, at(sh, i+1), sh[i]), h3(19, p1, end(w, 3), end(nw, 2)),
		h2(20, w, at(lw, 0)), h1(21, end(w, 4)))
}

// choice is one place where the parser chose: the kind of a word, a move or
// what a word is to another, and how far what it took lay over the next best.
type choice struct {
	what  int
	at    int
	ahead float32
}

const (
	ofNone = iota
	ofTag
	ofMove
	ofLabel
)

// take is the best class, or the second best where this choice is the one turned.
type taker struct {
	turned choice
	made   []choice
	// verb is a word that has to be a verb, counted from 1, and lag how far
	// each word was from being one.
	verb int
	lag  []float32
	// named is how far each word lies over the next kind for a name, below 0
	// where it was taken for another.
	named []float32
}

func (k *taker) take(what, at int, score []float32, may func(int) bool) int {
	best, next := -1, -1
	for i, x := range score {
		switch {
		case may != nil && !may(i):
		case best < 0 || x > score[best]:
			best, next = i, best
		case next < 0 || x > score[next]:
			next = i
		}
	}
	if next < 0 {
		return best
	}
	k.made = append(k.made, choice{what, at, score[best] - score[next]})
	if k.turned.what == what && k.turned.at == at {
		return next
	}
	return best
}

// close is the choices that were nearly taken the other way, the closest first,
// at most that many.
func (k *taker) close(within float32, most int) []choice {
	c := slices.DeleteFunc(slices.Clone(k.made), func(c choice) bool { return c.ahead >= within })
	slices.SortStableFunc(c, func(a, b choice) int { return cmp.Compare(a.ahead, b.ahead) })
	return c[:min(most, len(c))]
}

var (
	verbTag = slices.Index(Tags, "VERB")
	nameTag = slices.Index(Tags, "PROPN")
)

// over is how far the class i lies over the best of the others.
func over(score []float32, i int) float32 {
	best := float32(math.Inf(-1))
	for j, s := range score {
		if j != i {
			best = max(best, s)
		}
	}
	return score[i] - best
}

// read parses a text, each time in it as one word, see times.
func (m *Model) read(w []string, k *taker) *tree {
	all := times(w)
	if len(all) == 0 {
		return m.readPlain(w, k)
	}
	short, from := folded(w, all)
	return unfolded(m.readPlain(short, k), w, all, from, k)
}

// readPlain parses words with no time among them. A question that opens with "does" has
// a verb, and a short one ends in a word that is a thing as often: "What does the merger
// change". Where none was found, the word nearest to being one is it. A sentence with no verb at all has
// mostly lost it to a word that reads as several things too, "The attack exploits
// human checks", so there it is the nearest such word, if one was near.
func (m *Model) readPlain(w []string, k *taker) *tree {
	turned, own := k.turned, w
	parse := func() *tree {
		t := grow(m.parse(w, k))
		t.words = own
		return t
	}
	t := parse()
	if at := t.lost(); at >= 0 {
		w = slices.Clone(w)
		w[at] = "did"
		*k = taker{turned: turned}
		t = parse()
	}
	does := slices.IndexFunc(w[:min(len(w), 4)], func(x string) bool { return is(x, "do", "does", "did") })
	verb := none
	switch {
	case does >= 0 && does+2 < len(w):
		if slices.Contains(t.tags[does+1:], "VERB") {
			return t
		}
		verb = does + 2
		for i := verb; i < len(w); i++ {
			if k.lag[i] < k.lag[verb] {
				verb = i
			}
		}
	case !slices.Contains(t.tags, "VERB") && !slices.Contains(t.tags, "AUX"):
		for i := 1; i+1 < len(w); i++ {
			x := strings.ToLower(w[i])
			if k.lag[i] < missedVerb && strings.HasSuffix(x, "s") && !strings.HasSuffix(x, "ss") && (verb < 0 || k.lag[i] < k.lag[verb]) {
				verb = i
			}
		}
	}
	if verb < 0 {
		return t
	}
	*k = taker{turned: turned, verb: verb + 1}
	return parse()
}

// lost is the place of the "must" or "will" of a question that found no verb for it, the
// "must" of "Which reports must banks file?" with "banks" for one, and -1 where none did.
// Behind it stands who does it and then the plain verb, as behind "did". Of the public
// questions the parser learned on 7 times as many ask with "do" or "did", so it is read as
// one there.
func (t *tree) lost() int {
	q := t.question()
	if len(t.words) == 0 || t.words[len(t.words)-1] != "?" {
		return none
	}
	at := t.opens(q)
	if at < 0 || !modal(t.words[at]) {
		return none
	}
	if v := t.heads[at]; v >= 0 && t.tags[v] == "VERB" && verbs().senses[strings.ToLower(t.words[v])] != nil {
		return none
	}
	for i := at + 1; i < len(t.words); i++ {
		if is(t.words[i], "be", "have") && !is(t.words[i-1], "to") {
			return none // "When will it be sold?" can't be asked with "did"
		}
	}
	return at
}

// missedVerb is how near a word has to be to a verb to be taken for the one a sentence
// without any has lost. Of 511 sentences of posts and pages 4 had such a word, and it
// was the verb in all 4.
const missedVerb = 6

// parse finds the kinds of the words and hangs each on its head. k says which
// choice to turn, and hears of every one made.
func (m *Model) parse(w []string, k *taker) sentence {
	s := sentence{words: w, tags: make([]string, len(w)), labels: make([]string, len(w)), past: make([]bool, len(w))}
	low, shapes := make([]string, len(w)), make([]string, len(w))
	for i, x := range w {
		low[i], shapes[i] = same(x), shape(x)
	}
	says := capitals(w)
	var f []uint64
	before, last := "<s>", "<s>"
	score := make([]float32, max(m.Tags.Classes, m.Labels.Classes))
	for i := range w {
		f = tagHints(f, low, shapes, i, last, before)
		m.Tags.score(f, score[:m.Tags.Classes])
		k.lag = append(k.lag, slices.Max(score[:m.Tags.Classes])-score[verbTag])
		k.named = append(k.named, over(score[:m.Tags.Classes], nameTag))
		if says[i] == capital {
			score[verbTag] -= capitalVerb
		}
		if k.verb == i+1 {
			score[verbTag] += 2 * k.lag[i]
		}
		s.tags[i] = Tags[k.take(ofTag, i, score[:m.Tags.Classes], nil)]
		before, last = last, s.tags[i]
	}
	for i, kind := range s.tags {
		if kind == "VERB" {
			f = tagHints(f, low, shapes, i, at(s.tags, i-1), at(s.tags, i-2))
			m.Pasts.score(f, score[:tenses])
			s.past[i] = score[past] > score[0]
		}
	}
	st := newState(low, s.tags)
	for n := 0; ; n++ {
		may := st.valid()
		if may == [moves]bool{} {
			break
		}
		f = st.hints(f)
		m.Moves.score(f, score[:moves])
		st.do(k.take(ofMove, n, score[:moves], func(i int) bool { return may[i] }))
	}
	s.heads = st.h[:len(w)]
	for i, h := range s.heads {
		if h == len(w) {
			s.heads[i] = -1
		}
	}
	for i := range w {
		if s.heads[i] < 0 {
			s.labels[i] = "root"
			continue
		}
		f = labelHints(f, low, s.tags, s.heads, i)
		m.Labels.score(f, score[:m.Labels.Classes])
		s.labels[i] = m.Names[k.take(ofLabel, i, score[:m.Labels.Classes], nil)]
	}
	return s
}

// capitalVerb is how much a capital inside a sentence speaks against a verb, "SEC Rule
// 40". Of 0 to 100 it is the one the kinds of 46,324 words of the treebank's held out
// part come out best with, and 6 of its 4,839 such words are taken for verbs, 27 without.
const capitalVerb = 6
