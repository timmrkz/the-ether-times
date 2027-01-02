package lab

import (
	"cmp"
	"context"
	"hash/fnv"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"ethertimes/internal/core"
	"ethertimes/internal/grammar"
	"ethertimes/internal/memory"
)

// hidden asks the first thing of a memory that learns what words are by itself, as the user put it on 2 January 2027:
// "everything is just a kind of something. And then the model has to learn how those things are arranged". The memory
// practises by filling in hidden words, and nobody tells it what a number is, or a month. What counts as held and as
// failed was written down before it ran, see Verdict.
var hidden = Test{
	Key:     "hidden",
	Tab:     "Hidden words",
	Name:    "Do words that can stand in for each other come together by themselves?",
	Does:    "Hides words in every post and page the app kept and has memory fill them in, over and over. One text in ten it never practises on. There a word is hidden too, and you see what memory expects in its place, before it practised and after, and which words have come together. Before it practised it only remembers which words stood side by side.",
	Costs:   "No cost, it writes to no story",
	Seconds: 60,
	Says:    Words{Told: "Tried"},
	Head:    "What came of it",
	Means:   "Tried is a practice that ran to its end.",
	Cases:   []Case{{No: 1}},
	Try: func(ctx context.Context, l *Lab, _ Asked) (Outcome, error) {
		texts, err := memory.Texts(l.Store)
		if err != nil {
			return Outcome{}, err
		}
		h := Hide(ctx, texts, func(ctx context.Context, texts []core.Text, rounds int) Expects {
			return core.Practise(ctx, texts, rounds)
		})
		return Outcome{Came: Told, Headline: "Words hidden in texts memory never practised on", Said: h.Verdict, Hidden: h}, ctx.Err()
	},
}

// Expects is a memory that says which words it expects at a hidden place of a sentence, and which can stand in for one.
type Expects interface {
	Expect(words []string, hidden, n int) []core.Guess
	Alike(word string, n int) []core.Guess
}

// Hidden is what came of hiding words.
type Hidden struct {
	Verdict string `json:"verdict"`
	// Practised and Apart are how many texts memory practised on and how many it never saw.
	Practised int       `json:"practised"`
	Apart     int       `json:"apart"`
	Measures  []Measure `json:"measures"`
	Gaps      []Gap     `json:"gaps"`
	Near      []Near    `json:"near"`
}

// Measure is how often something was so, Of so many times: before memory practised, by the better of the two words beside
// the place alone, by both together, and after. Below nought is what nobody can say.
type Measure struct {
	What      string `json:"what"`
	Of        int    `json:"of"`
	Before    int    `json:"before"`
	Neighbour int    `json:"neighbour"`
	Both      int    `json:"both"`
	After     int    `json:"after"`
}

func (m Measure) share(n int) float64 { return float64(n) / float64(max(m.Of, 1)) }

// Gap is a sentence with one word hidden and what was expected there.
type Gap struct {
	Words  []string     `json:"words"`
	At     int          `json:"at"`
	Before []core.Guess `json:"before"`
	After  []core.Guess `json:"after"`
}

// Near is the words nearest to one.
type Near struct {
	Word   string       `json:"word"`
	Before []core.Guess `json:"before"`
	After  []core.Guess `json:"after"`
}

const (
	places  = 1000 // the sentences a word is hidden in
	guesses = 10
	nearest = 5
	shown   = 40  // of each, on the page
	alikes  = 500 // the words whose nearest are counted
	known   = 50  // as often a word on the page was met
	rounds  = 6   // as often memory goes through all it practises on
)

// The judge knows what a number and a month is, to count. Memory is never told.
var (
	aNumber  = regexp.MustCompile(`^[.,$€£]?\d[\d.,:/-]*[kmbx%]?$`)
	calendar = []string{"january", "february", "march", "april", "june", "july", "august", "september", "october", "november", "december", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}
)

// Hide has memory practise on nine texts in ten, hides a word in sentences of the tenth and holds what it expects there
// against what it expected before, and against the neighbours of the place alone.
func Hide(ctx context.Context, texts map[string]core.Text, practise func(context.Context, []core.Text, int) Expects) *Hidden {
	var on, apart []core.Text
	for _, of := range slices.Sorted(maps.Keys(texts)) {
		if lot(of)%10 == 0 {
			apart = append(apart, texts[of])
		} else {
			on = append(on, texts[of])
		}
	}
	beside := neighboursOf(on)
	gaps := gapsIn(apart, beside)
	before, after := practise(ctx, on, 0), practise(ctx, on, rounds)
	out := &Hidden{Practised: len(on), Apart: len(apart), Measures: []Measure{}, Gaps: []Gap{}, Near: []Near{}}
	word := Measure{What: "The hidden word is among the ten expected first"}
	number := Measure{What: "Where a number is hidden, the ten are numbers"}
	other := Measure{What: "Where another word is hidden, the ten are numbers"}
	var left, right int
	for _, g := range gaps {
		if ctx.Err() != nil {
			return out
		}
		g.Before, g.After = list(before.Expect(g.Words, g.At, guesses)), list(after.Expect(g.Words, g.At, guesses))
		l, r, both := beside.expect(g)
		word.Of++
		word.Before += hit(g, g.Before)
		word.After += hit(g, g.After)
		left += hit(g, l)
		right += hit(g, r)
		word.Both += hit(g, both)
		m := &other
		if aNumber.MatchString(strings.ToLower(g.Words[g.At])) {
			m = &number
		}
		m.Of += guesses
		m.Before += numbersIn(g.Before)
		m.After += numbersIn(g.After)
		m.Neighbour += max(numbersIn(l), numbersIn(r))
		m.Both += numbersIn(both)
		if len(out.Gaps) < shown {
			out.Gaps = append(out.Gaps, g)
		}
	}
	word.Neighbour = max(left, right)
	days := Measure{What: "Of the five words nearest to a month or a weekday, months and weekdays", Neighbour: -1, Both: -1}
	for _, day := range calendar {
		if beside.met[day] == 0 {
			continue
		}
		days.Of += nearest
		for _, g := range before.Alike(day, nearest) {
			days.Before += among(g)
		}
		for _, g := range after.Alike(day, nearest) {
			days.After += among(g)
		}
	}
	out.Measures = []Measure{word, number, other, days}
	for _, numbers := range []bool{true, false} {
		m := Measure{What: "Of the five words nearest to any other word, numbers", Neighbour: -1, Both: -1}
		if numbers {
			m.What = "Of the five words nearest to a number, numbers"
		}
		for _, w := range beside.some(alikes, 1, func(w string) bool { return len(w) > 1 && aNumber.MatchString(w) == numbers }) {
			m.Of += nearest
			m.Before += numbersIn(before.Alike(w, nearest))
			m.After += numbersIn(after.Alike(w, nearest))
		}
		out.Measures = append(out.Measures, m)
	}
	for _, kind := range []func(string) bool{
		aNumber.MatchString,
		func(w string) bool { return slices.Contains(calendar, w) },
		func(w string) bool { return len(w) > 2 && !aNumber.MatchString(w) && !slices.Contains(calendar, w) },
	} {
		for _, w := range beside.some(shown/4, known, kind) {
			out.Near = append(out.Near, Near{Word: w, Before: list(before.Alike(w, nearest)), After: list(after.Alike(w, nearest))})
		}
	}
	out.Verdict = Verdict(word, number, other, days)
	return out
}

// Verdict is what the measures say of the idea that filling in hidden words brings together what can stand in for each
// other, by what was written down on 2 January 2027 before the first run. Held: the hidden word is expected at least a
// fifth more often than by the better neighbour and more often than by both together, where a number is hidden at least
// 80 % of what is expected are numbers and elsewhere 10 % at the most, and at least 60 % of what is nearest to a month or
// a weekday are months or weekdays. Failed: it is expected no more often than by the better neighbour. Open is the rest.
//
// What is nearest to numbers was counted only once the first run had come to Open, and decides nothing here.
func Verdict(word, number, other, days Measure) string {
	switch {
	case word.After <= word.Neighbour:
		return "Failed"
	case float64(word.After) >= 1.2*float64(word.Neighbour) && word.After > word.Both && number.share(number.After) >= .8 && other.share(other.After) <= .1 && days.share(days.After) >= .6:
		return "Held"
	}
	return "Open"
}

// list is said, never nil, since the page reads how long it is.
func list(said []core.Guess) []core.Guess { return append([]core.Guess{}, said...) }

func hit(g Gap, said []core.Guess) int {
	if slices.ContainsFunc(said, func(x core.Guess) bool { return strings.EqualFold(x.Word, g.Words[g.At]) }) {
		return 1
	}
	return 0
}

func numbersIn(said []core.Guess) (n int) {
	for _, g := range said {
		if aNumber.MatchString(strings.ToLower(g.Word)) {
			n++
		}
	}
	return n
}

func among(g core.Guess) int {
	if slices.Contains(calendar, strings.ToLower(g.Word)) {
		return 1
	}
	return 0
}

// gapsIn hides one word in each of so many sentences of texts, both by lot: one that says something, that memory met
// while it practised, in a sentence it did not meet.
func gapsIn(texts []core.Text, met *neighbours) []Gap {
	type drawn struct {
		Gap
		lot uint64
	}
	var all []drawn
	had := map[string]bool{}
	for _, t := range texts {
		for _, said := range t {
			words := grammar.Words(said)
			key := strings.ToLower(strings.Join(words, " "))
			if len(words) < 5 || had[key] || met.lines[lot(key)] {
				continue
			}
			had[key] = true
			at, least := -1, uint64(math.MaxUint64)
			for i := 1; i < len(words)-1; i++ {
				word := strings.ToLower(words[i])
				if x := lot(key, word); (len(word) > 3 || aNumber.MatchString(word)) && met.met[word] > 0 && x < least {
					at, least = i, x
				}
			}
			if at > 0 {
				all = append(all, drawn{Gap{Words: words, At: at}, lot(key)})
			}
		}
	}
	slices.SortFunc(all, func(a, b drawn) int { return cmp.Compare(a.lot, b.lot) })
	var out []Gap
	for _, g := range all[:min(places, len(all))] {
		out = append(out, g.Gap)
	}
	return out
}

// lot draws by what something is called, the same each time.
func lot(of ...string) uint64 {
	h := fnv.New64a()
	for _, s := range of {
		_, _ = h.Write([]byte(s))
		_, _ = h.Write([]byte{0})
	}
	// The last steps of a short name hardly reach the first digits.
	x := h.Sum64()
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	return x ^ x>>33
}

// neighbours is the simplest that could be learned: how often each word followed each other.
type neighbours struct {
	met         map[string]int
	after, lead map[string]map[string]int
	lines       map[uint64]bool
	n           float64
}

func neighboursOf(texts []core.Text) *neighbours {
	b := &neighbours{met: map[string]int{}, after: map[string]map[string]int{}, lead: map[string]map[string]int{}, lines: map[uint64]bool{}}
	put := func(m map[string]map[string]int, a, b string) {
		if m[a] == nil {
			m[a] = map[string]int{}
		}
		m[a][b]++
	}
	for _, t := range texts {
		for _, said := range t {
			words := grammar.Words(strings.ToLower(said))
			b.lines[lot(strings.Join(words, " "))] = true
			for i, w := range words {
				b.met[w]++
				b.n++
				if i > 0 {
					put(b.after, words[i-1], w)
					put(b.lead, w, words[i-1])
				}
			}
		}
	}
	return b
}

// expect is the words that stood most often behind the word before the place of g, those before the word behind it, and
// those that stand between both most often for how often they stand anywhere.
func (b *neighbours) expect(g Gap) (before, behind, both []core.Guess) {
	l, r := b.after[strings.ToLower(g.Words[g.At-1])], b.lead[strings.ToLower(g.Words[g.At+1])]
	between := map[string]float64{}
	for _, m := range []map[string]int{l, r} {
		for w := range m {
			chance := float64(b.met[w]) / b.n
			between[w] = (float64(l[w]) + chance) * (float64(r[w]) + chance) / chance
		}
	}
	return most(l, guesses), most(r, guesses), most(between, guesses)
}

// most is the n words of m with the highest numbers.
func most[N int | float64](m map[string]N, n int) []core.Guess {
	words := slices.SortedFunc(maps.Keys(m), func(a, b string) int { return cmp.Or(cmp.Compare(m[b], m[a]), cmp.Compare(a, b)) })
	out := []core.Guess{}
	for _, w := range words[:min(n, len(words))] {
		out = append(out, core.Guess{Word: w})
	}
	return out
}

// some is at most so many words met at least so often that are of a kind, by lot: nobody picked the ones that look good.
func (b *neighbours) some(most, least int, kind func(string) bool) []string {
	var out []string
	for w, n := range b.met {
		if n >= least && kind(w) {
			out = append(out, w)
		}
	}
	slices.SortFunc(out, func(x, y string) int { return cmp.Compare(lot(x), lot(y)) })
	return out[:min(most, len(out))]
}
