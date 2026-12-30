package grammar

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// Answer is the words of a sentence that answer a question, the concrete answer and
// not the sentence around it: "$39.3 million". From and To are the bytes of the
// sentence it stands at, and Chance how likely these words are the answer if the
// sentence has one, from 0 to 1.
type Answer struct {
	Text     string
	From, To int
	Chance   float64
}

// Sure is the chance from which on an answer is worth showing: of the public questions
// it never learned from, two of three it is that sure of are right.
const Sure = 0.3

// AnswerIn is the words of sentence that answer question best. It does not know
// whether the sentence answers it at all: most that name the same things do not, and
// the grammar cannot tell. So it is asked of a sentence that something else chose. It
// says false for a question of yes or no, whose answer is in no words, and for a
// sentence with nothing to choose from.
func AnswerIn(question, sentence string) (Answer, bool) {
	return Shipped().AnswerIn(question, sentence)
}

// AnswerIn is AnswerIn by the weights of c.
func (c *Cutter) AnswerIn(question, sentence string) (Answer, bool) {
	m := weights()
	q := m.ask(question)
	w := words(sentence)
	if q == nil || q.Kind == "yes" || len(w) == 0 || len(w) > MostWords {
		return Answer{}, false
	}
	k := &taker{}
	t := m.read(plainWords(w), k)
	t.names = nameChances(w, k)
	if q.act != nil {
		if p, chance := q.done(t); chance > 0 {
			from, to := w[p.from].from, w[p.to-1].to
			return Answer{Text: sentence[from:to], From: from, To: to, Chance: chance}, true
		}
	}
	pieces := t.pieces()
	best, chance := c.choose(q.cues(t, k.named, pieces))
	if best < 0 {
		return Answer{}, false
	}
	from, to := w[pieces[best].from].from, w[q.unit(t, pieces[best])-1].to
	return Answer{Text: sentence[from:to], From: from, To: to, Chance: chance}, true
}

// Cutter is what each cue is worth for a piece that is the answer, at the place its
// hash gives it.
type Cutter struct{ weight []float32 }

//go:embed answers.bin
var answersBin []byte

// Shipped is the cutter in the program. It was taught on SQuAD 2.0, whose answers people
// marked, and then on 81 questions of research.
var Shipped = sync.OnceValue(func() *Cutter {
	c, err := readCutter(answersBin)
	if err != nil {
		panic("grammar: answers.bin: " + err.Error()) // It is in the program, so a test finds it.
	}
	return c
})

// cueSlots is how many weights a cutter has.
const cueSlots = 1 << 18

func readCutter(b []byte) (*Cutter, error) {
	if len(b) != 4+cueSlots {
		return nil, errors.New("it has not the size of one")
	}
	step, c := math.Float32frombits(binary.LittleEndian.Uint32(b)), &Cutter{weight: make([]float32, cueSlots)}
	for i, w := range b[4:] {
		c.weight[i] = float32(int8(w)) * step
	}
	return c, nil
}

// choose is the piece the cues speak for most, -1 for none, and its chance among
// them all.
func (c *Cutter) choose(cues [][]uint32) (best int, chance float64) {
	best = -1
	sums := make([]float64, len(cues))
	for i, f := range cues {
		for _, x := range f {
			sums[i] += float64(c.weight[x])
		}
		if best < 0 || sums[i] > sums[best] {
			best = i
		}
	}
	all := 0.0
	for _, s := range sums {
		all += math.Exp(s - sums[best])
	}
	return best, 1 / all
}

// piece is the words from one to before another that hang on the one at head.
type piece struct{ from, to, head int }

// longest is the most words a piece has.
const longest = 12

// pieces are the parts of a sentence that could be an answer: each thing alone, with
// what it is of, and with all that hangs on it, each act with its own, and each
// run of names and of numbers.
func (t *tree) pieces() []piece {
	n := len(t.words)
	seen := map[[2]int]bool{}
	var out []piece
	add := func(from, to, head int) {
		for from > 1 && t.words[from-1] == "-" {
			from -= 2 // the "chain" of "off-chain" is no word
		}
		for to+1 < n && t.words[to] == "-" {
			to += 2
		}
		for from < to && slices.Contains([]string{"DET", "PUNCT", "CCONJ"}, t.tags[from]) {
			from++
		}
		for to > from && t.tags[to-1] == "PUNCT" && t.words[to-1] != "%" && t.words[to-1] != ")" {
			to--
		}
		if from < to && to-from <= longest && !seen[[2]int{from, to}] {
			seen[[2]int{from, to}] = true
			out = append(out, piece{from, to, head})
		}
	}
	// The first and last word of what hangs on each.
	low, high := make([]int, n), make([]int, n)
	for i := range n {
		low[i], high[i] = i, i
	}
	for i := range n {
		for j, steps := t.heads[i], 0; j >= 0 && steps < n; j, steps = t.heads[j], steps+1 {
			low[j], high[j] = min(low[j], i), max(high[j], i)
		}
	}
	for i := range n {
		if !slices.Contains([]string{"NOUN", "PROPN", "X", "NUM", "SYM", "ADJ", "VERB"}, t.tags[i]) {
			continue
		}
		own := t.span(i)
		from, to := own[0], own[len(own)-1]+1
		add(from, to, i)
		add(low[i], high[i]+1, i)
		if t.tags[i] == "VERB" {
			continue
		}
		for _, c := range t.kids[i] {
			if t.labels[c] == "nmod" && c > i && t.preposition(c) == "of" {
				of := t.span(c)
				to = max(to, of[len(of)-1]+1)
			}
		}
		add(from, to, i)
	}
	for _, x := range t.times {
		add(x.from, x.to, x.head)
	}
	for _, l := range t.lists() {
		add(l.from, l.to, l.head)
	}
	for i, open := 0, none; i < n; i++ {
		switch {
		case is(t.words[i], "(", "\"") && open < 0:
			open = i
		case is(t.words[i], ")", "\"") && open >= 0:
			if i > open+1 {
				add(open+1, i, t.top(open+1, i)) // "ACE (Aave Credit Engine)"
			}
			open = none
		}
	}
	name := func(i int) bool { return t.tags[i] == "PROPN" }
	amount := func(i int) bool {
		return t.tags[i] == "NUM" || is(t.words[i], "%", "$", "€", "£", "percent", "million", "billion", "trillion")
	}
	for i := 0; i < n; i++ {
		to := i
		for to < n && (name(to) || to > i && t.words[to] == "-") {
			to++
		}
		if to > i {
			add(i, to, to-1)
		}
		to = i
		for to < n && amount(to) {
			to++
		}
		if to > i {
			add(i, to, to-1)
			if of := t.heads[to-1]; of >= to && of-to < 3 && t.head(of) {
				add(i, of+1, of) // "6,109,405 ETH"
			}
			if to+1 < n && is(t.words[to], "to", "-") && amount(to+1) {
				end := to + 1
				for end < n && amount(end) {
					end++
				}
				if end < n && t.head(end) {
					end++
				}
				add(i, end, end-1) // "1.1 to 1.4 TB"
			}
			i = to - 1
		}
	}
	return out
}

// lists are the runs of names with commas between them and an "and" before the last,
// "Gnosis, Optimism, Base and Scroll", however the parser joins them, which it does
// wrongly in many a long one.
func (t *tree) lists() []piece {
	var out []piece
	n := len(t.words)
	name := func(i int) bool { return i < n && (t.tags[i] == "PROPN" || t.names[i] >= 0.5) }
	for i := 0; i < n; i++ {
		if !name(i) {
			continue
		}
		to, last, head := i, false, none
		for name(to) && !last {
			for name(to) {
				to++
			}
			if head < 0 {
				head = to - 1
			}
			next := to
			if next < n && t.words[next] == "," {
				next++
			}
			if next < n && is(t.words[next], "and", "or", "&") {
				last = true
				next++
			}
			if next == to || !name(next) {
				last = false
				break
			}
			if to = next; last {
				for name(to) {
					to++
				}
			}
		}
		if last {
			out = append(out, piece{i, to, head})
		}
		i = to
	}
	return out
}

// unit is where the piece p ends with what it is an amount of, the XRP of "12.5 million
// XRP" where the question asks how much XRP. How many is answered by the number alone.
func (q *asking) unit(t *tree, p piece) int {
	if !q.many && q.of != "" && t.tags[p.to-1] == "NUM" && p.to < len(t.words) && stem(t.words[p.to]) == q.of {
		return p.to + 1
	}
	return p.to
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

// asking is a question as the pieces of a sentence are held to it.
type asking struct {
	Parts
	// stems are its words that say something, thing the one asked for and verb
	// what is done.
	stems       map[string]bool
	thing, verb string
	// kind is the kind of thing asked for, as far as the question says, of what it is
	// an amount of, and many says that it asks for more than one.
	// Its place in the act is part, and the act itself is does.
	kind, of, part, does string
	many                 bool
	// act is what the question names where it asks for the act, "What happened to
	// Aave?", by its stems, and nil for every other question.
	act map[string]bool
}

// done is the act that befell or was done by what the question names, with what it was
// done to or who did it: "was exploited" is "exploited", "Attackers drained Aave" is
// "Attackers drained" and "Aave paused withdrawals" is "paused withdrawals". The chance
// is shared by the acts that fit as well, and 0 where none does.
// About half of 15 public ones it was sure of are right, counted by hand.
func (q *asking) done(t *tree) (best piece, chance float64) {
	most, alike := 0, 0
	for _, c := range t.claims() {
		if c.verb < 0 || c.act.Word == isAct {
			continue
		}
		from, to, about, fits := c.verb, c.verb+1, false, 0
		for _, p := range c.places {
			own := slices.Concat(p.amount, p.span)
			if len(own) == 0 {
				continue
			}
			met := 0
			for _, i := range own {
				if q.stems[stem(t.words[i])] {
					met++
				}
			}
			fits += met
			if p.on != Whole || p.part != Doer && p.part != Object {
				continue
			}
			if met > 0 && slices.ContainsFunc(own, func(i int) bool { return q.act[stem(t.words[i])] }) {
				about = true
				continue
			}
			from, to = min(from, slices.Min(own)), max(to, slices.Max(own)+1)
		}
		switch {
		case !about || to-from > longest || fits < most:
		case fits > most:
			best, most, alike = piece{from, to, c.verb}, fits, 1
		default:
			alike++
		}
	}
	if alike == 0 {
		return piece{}, 0
	}
	return best, 0.5 / float64(alike)
}

// ask reads a question, nil for one without words or with too many.
func (m *Model) ask(question string) *asking {
	w := words(question)
	if len(w) == 0 || len(w) > MostWords {
		return nil
	}
	k := &taker{}
	t := m.read(plainWords(w), k)
	t.names = nameChances(w, k)
	r := t.apart()
	q := &asking{Parts: r.Parts, stems: map[string]bool{}}
	for i, x := range t.words {
		if t.says(i) {
			q.stems[stem(x)] = true
		}
	}
	if i := r.heads[0]; i >= 0 {
		q.thing = stem(t.words[i])
		q.many = strings.HasSuffix(t.words[i], "s") && !strings.HasSuffix(t.words[i], "ss")
	}
	for _, c := range t.asked() {
		if c.act.Asked != "" {
			q.act = map[string]bool{}
			for _, p := range c.places {
				if p.on == Whole && (p.part == "" || p.part == Doer) {
					for _, i := range p.span {
						q.act[stem(t.words[i])] = true
					}
				}
			}
		}
		for _, p := range c.places {
			if p.asked == "" {
				continue
			}
			q.kind, q.part, q.does = p.kinds.most(), p.part, c.act.Word
			if len(p.span) > 0 {
				q.of = stem(t.words[p.head])
			}
		}
	}
	if i := r.heads[2]; i >= 0 {
		q.verb = stem(t.words[i])
	}
	return q
}

// says is whether the word at i says something by itself, unlike "the" and "of".
func (t *tree) says(i int) bool {
	return slices.Contains([]string{"NOUN", "PROPN", "VERB", "ADJ", "NUM", "X", "ADV"}, t.tags[i]) && wh(t.words[i]) == "" &&
		strings.ContainsFunc(t.words[i], func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// stem is a word without its end, so "closed" and "closes" are one.
func stem(w string) string {
	w = strings.ToLower(w)
	for _, end := range []string{"ies", "ied", "ing", "ed", "es", "s", "ion", "e", "y"} {
		if len(w) > len(end)+2 && strings.HasSuffix(w, end) {
			return strings.TrimSuffix(w, end)
		}
	}
	return w
}

// year says a word can be one of ours, 1900 to 2099.
func year(w string) bool {
	return len(w) == 4 && (w[:2] == "19" || w[:2] == "20") && strings.Trim(w, "0123456789") == ""
}

// when says a word tells a day or a time.
func when(w string) bool {
	switch strings.ToLower(w) {
	case "january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december",
		"jan", "feb", "mar", "apr", "jun", "jul", "aug", "sep", "sept", "oct", "nov", "dec",
		"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday", "today", "yesterday", "tomorrow",
		"day", "week", "month", "quarter", "year", "decade", "century":
		return true
	}
	return year(w)
}

// likeName is how much like a name a word is by the parser alone, as the weights of the
// cutting were learned with it.
func likeName(over float32) float64 { return chance(0.17*float64(over) + 0.4) }

// cues are what is known of each piece when it is held to the question: what it is,
// what stands around it, what part it has in the sentence and how near it hangs to
// the words the question has too. What each is worth was learned, so none of them
// decides. Their numbers and their order are those the weights were taught with.
func (q *asking) cues(t *tree, named []float32, pieces []piece) [][]uint32 {
	n := len(t.words)
	low, stems, both := make([]string, n), make([]string, n), make([]bool, n)
	met := map[string]bool{}
	for i, x := range t.words {
		low[i], stems[i] = same(x), stem(x)
		if t.says(i) && q.stems[stems[i]] {
			both[i], met[stems[i]] = true, true
		}
	}
	all := math.Max(1, float64(len(q.stems)))
	covered := share(float64(len(met))/all, 5)
	places, lists := t.places(), t.lists()
	missing := "-"
	if q.Doer == "" {
		missing = "d"
	} else if q.Object == "" {
		missing = "o"
	}
	out := make([][]uint32, 0, len(pieces))
	for _, p := range pieces {
		near := t.near(p, both)
		hangs := near.sum / all
		inside, number, name, date := 0, false, 0.0, false
		var tags strings.Builder
		for i := p.from; i < p.to; i++ {
			if both[i] {
				inside++
			}
			number = number || t.tags[i] == "NUM"
			date = date || when(t.words[i])
			name = math.Max(name, likeName(named[i]))
			if i-p.from < 4 {
				tags.WriteString(t.tags[i])
			}
		}
		kind := "t"
		switch {
		case date:
			kind = "date"
		case number:
			kind = "num"
		case name > 0.5:
			kind = "name"
		}
		size := num(p.to - p.from)
		if p.to-p.from > 7 {
			size = "8"
		}
		act, on := "", ""
		if i := places[p.head].on; i >= 0 {
			on, act = stems[i], "other"
			if on == q.verb {
				act = "verb"
			} else if q.stems[on] {
				act = "word"
			}
			if q.does != "" && act != "verb" {
				if SameAct(q.does, t.words[i], Unplaced) > 0.3 {
					act = "alike"
				}
			}
		}
		beside, unit := "n", "n"
		if q.thing != "" {
			if slices.Contains(stems[max(0, p.from-3):min(n, p.to+3)], q.thing) {
				beside = "y"
			}
			if stems[p.head] == q.thing {
				unit = "y"
			}
		}
		label, tag := "-", "-"
		if near.at >= 0 && near.steps <= 3 {
			label, tag = t.labels[near.at], t.tags[near.at]
		}
		head, part := stems[p.head], places[p.head].part
		before, after := at(low, p.from-1), at(low, p.to)
		list := "one"
		for _, l := range lists {
			switch {
			case p.from <= l.from && p.to >= l.to:
				list = "whole"
			case p.from < l.to && p.to > l.from:
				list = "cut"
			}
		}
		of := "-"
		if q.of != "" {
			of = "n"
			if slices.Contains(stems[p.from:p.to], q.of) {
				of = "y"
			} else if slices.Contains(stems[p.to:min(n, p.to+2)], q.of) {
				of = "cut"
			}
		}
		many := strconv.FormatBool(q.many)
		out = append(out, numbered([][]string{
			{q.Kind},
			{q.Kind, kind},
			{q.Kind, q.thing, kind},
			{q.Kind, t.tags[p.head]},
			{q.Kind, head},
			{q.thing, head},
			{q.Kind, low[p.from]},
			{q.Kind, before},
			{q.thing, before, kind},
			{q.Kind, before, kind},
			{q.Kind, at(low, p.from-2), before},
			{q.Kind, after},
			{q.Kind, at(t.tags, p.from-1), at(t.tags, p.to)},
			{q.Kind, part, act},
			{q.Kind, part, act, missing},
			{missing, part, act, kind},
			{on, q.verb},
			{on, q.verb, part},
			{q.Kind, num(near.steps), kind},
			{q.Kind, num(near.steps), label, t.labels[p.head]},
			{num(near.steps), label, tag},
			{q.Kind, num(near.words)},
			{num(near.words), num(near.steps)},
			{q.Kind, share(hangs, 5)},
			{q.Kind, share(hangs, 5), covered},
			{share(hangs, 10)},
			{q.Kind, num(near.close)},
			{num(inside), size},
			{q.Kind, num(inside), num(p.to - p.from - inside)},
			{q.Kind, size},
			{q.Kind, size, kind},
			{q.Kind, share(name, 4)},
			{q.Kind, unit, kind},
			{q.Kind, unit, size},
			{q.Kind, beside, kind},
			{q.Kind, tags.String()},
			{q.Kind, t.labels[p.head]},
			{t.labels[p.head], size, at(t.tags, p.to)},
			{q.Kind, shape(t.words[p.from])},
			{share(float64(p.from)/float64(n), 5)},
			{q.Kind, q.thing, head},
			{many, list},
			{many, list, q.kind},
			{q.kind, kind},
			{q.kind, kind, of},
			{q.kind, tags.String()},
			{q.kind, of, size},
			{q.kind, part, act},
			{q.part, part, act},
			{q.part, part, act, kind},
			{q.kind, kind, share(hangs, 5)},
		}))
	}
	return out
}

// share is how many of so many parts of one x is.
func share(x float64, parts int) string { return num(int(x * float64(parts))) }

// firstCue is the number of the first cue, apart from those of the parser's hints.
const firstCue = 201

// numbered is the places of the cues, each by its number and its words.
func numbered(cues [][]string) []uint32 {
	out := make([]uint32, len(cues))
	for i, words := range cues {
		h := h1(firstCue+uint64(i), "")
		for _, w := range words {
			h = hash(h, w)
		}
		out[i] = uint32((h ^ h>>29) % cueSlots)
	}
	return out
}

// nearness is how a piece hangs together with the words the question has too:
// the nearest of them at the word at, so many steps away in the tree and so many
// words in the line, how many are close, and the sum of one over the steps to each.
type nearness struct {
	at, steps, words, close int
	sum                     float64
}

// away is the steps and words a word that is far away counts as.
const away = 9

func (t *tree) near(p piece, both []bool) nearness {
	steps := t.steps(p)
	out := nearness{at: none, steps: away, words: away}
	for i, b := range both {
		if !b || i >= p.from && i < p.to {
			continue
		}
		s := away
		if steps[i] >= 0 {
			s = min(away, steps[i])
		}
		out.sum += 1 / float64(s)
		if s <= 2 {
			out.close++
		}
		if s < out.steps {
			out.steps, out.at = s, i
		}
		out.words = min(out.words, max(p.from-i, i-p.to+1))
	}
	return out
}

// steps is how far each word is from the piece in the tree, -1 where no way leads.
func (t *tree) steps(p piece) []int {
	out := make([]int, len(t.words))
	line := make([]int, 0, len(t.words))
	for i := range out {
		out[i] = none
		if i >= p.from && i < p.to {
			out[i] = 0
			line = append(line, i)
		}
	}
	for k := 0; k < len(line); k++ {
		i := line[k]
		step := func(j int) {
			if j >= 0 && out[j] < 0 {
				out[j] = out[i] + 1
				line = append(line, j)
			}
		}
		step(t.heads[i])
		for _, j := range t.kids[i] {
			step(j)
		}
	}
	return out
}
