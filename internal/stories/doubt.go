package stories

import (
	"context"
	"math"
	"regexp"

	"ethertimes/internal/store"
)

// Two posts whose points lie from meaningTie to below surelySame are in doubt:
// some tell one event and some two of one theme, and no line drawn through their
// closeness tells the two apart. Of 68 such pairs of 21 to 28 December 2026 the
// rules of ties joined 16 of the 31 that told one event and 16 of the 37 that did
// not. So they are settled one pair at a time, by whoever Editor.Same is, from
// what is known of them, and what comes of it teaches the next, as the user asked
// on 28 December 2026: "merging and splitting stories. Because the app is not
// good at that". See docs/decisions/2026-12-29-one-memory-that-learns.md.

// surelySame is how close two posts lie from where they are the same news with
// nothing to settle.
const surelySame = 0.85

// Pair is two posts in doubt, the earlier one first, and what is known of them,
// see hinted. Told says a brief before told one of them, see toldPairs, and Marks
// that a story is called told before by it, see Editor.agreed: the weights settle
// no such pair, so without an answer it is left out.
type Pair struct {
	A, B        store.Item
	Hints       []float64
	Told, Marks bool
}

// Key names the pair.
func (p Pair) Key() [2]string { return [2]string{p.A.ID, p.B.ID} }

// Same settles pairs of brief: whether both tell one event, by Pair.Key. The rules
// of ties are for a pair it leaves out, and for all where nothing settles them.
type Same func(ctx context.Context, brief string, pairs []Pair) (map[[2]string]bool, error)

// PairHints names what is known of two posts in doubt, in the order of
// Pair.Hints: how close their points lie, how alike their words are, each by how
// rare it is that day, the share of the numbers they have in common, the same
// of the words of their headlines, how much of store.ToldDays lies between them,
// since what comes days later is more often the next step, and whether a brief told
// the earlier one.
var PairHints = []string{"near", "words", "numbers", "headline", "days", "told"}

// hintTold is the place of the last of PairHints.
const hintTold = 5

// daysApart is how much of store.ToldDays lies between a and b, 1 at most.
func daysApart(a, b store.Item) float64 {
	return min(1, b.At.Sub(a.At).Abs().Hours()/24/store.ToldDays)
}

// doubted is the pairs of items in doubt, by their closeness, of those where
// asked says one of the two is new. A change to code and a dashboard's number are
// never in doubt, nor are two happenings kept apart, see ties.
func doubted(items []store.Item, meant func(i, j int) float32, asked func(i, j int) bool) []Pair {
	if meant == nil {
		return nil
	}
	tells := happenings(items)
	pair := hinted(items)
	var out []Pair
	for i := range items {
		for j := i + 1; j < len(items); j++ {
			a, b := items[i], items[j]
			if a.Code || b.Code || a.Kind == "finding" || b.Kind == "finding" || !asked(i, j) {
				continue
			}
			near := meant(i, j)
			if near < meaningTie || near >= surelySame || tells[i].apartFrom(tells[j]) {
				continue
			}
			out = append(out, pair(i, j, near))
		}
	}
	return out
}

// hinted gives two of items, by their places and how close they lie, as a pair with
// its Hints. The words of all of them say how rare each is.
func hinted(items []store.Item) func(i, j int, near float32) Pair {
	vecs := weighed(items)
	heads := make([]map[string]float64, len(items))
	numbers := make([]map[string]bool, len(items))
	ready := make([]bool, len(items))
	return func(i, j int, near float32) Pair {
		for _, k := range []int{i, j} {
			if !ready[k] {
				ready[k], numbers[k], heads[k] = true, numbersIn(textOf(items[k])), headWords(items[k], vecs[k])
			}
		}
		a, b := items[i], items[j]
		if b.At.Before(a.At) {
			a, b = b, a
		}
		return Pair{A: a, B: b, Hints: []float64{float64(near), cosine(vecs[i], vecs[j]), shared(numbers[i], numbers[j]), cosine(heads[i], heads[j]), daysApart(a, b), 0}}
	}
}

// headWords is the words of it's headline, each by its weight in vec, and the
// whole of unit length, nil where none has one.
func headWords(it store.Item, vec map[string]float64) map[string]float64 {
	out, sum := map[string]float64{}, 0.0
	for _, w := range Terms(headOf(it)) {
		if x := vec[w]; x > 0 && out[w] == 0 {
			out[w] = x
			sum += x * x
		}
	}
	if sum == 0 {
		return nil
	}
	for w := range out {
		out[w] /= math.Sqrt(sum)
	}
	return out
}

// aNumber is a number of two digits or more, as a text writes it.
var aNumber = regexp.MustCompile(`\d[\d,.]*\d`)

func numbersIn(text string) map[string]bool {
	out := map[string]bool{}
	for _, n := range aNumber.FindAllString(link.ReplaceAllString(text, " "), -1) {
		out[n] = true
	}
	return out
}

// shared is how many of the numbers of the text with fewer the other has too, as
// a share that one number alone does not fill.
func shared(a, b map[string]bool) float64 {
	n := 0
	for x := range a {
		if b[x] {
			n++
		}
	}
	return float64(n) / float64(1+min(len(a), len(b)))
}

// apartNews is what withSettled makes of the closeness of two posts that tell two
// events: nothing but a key ties them.
const apartNews = -1

// settledOf is what said says of the posts a and b, and whether it says anything.
func settledOf(said map[[2]string]bool, a, b string) (one, there bool) {
	if one, there = said[[2]string{a, b}]; !there {
		one, there = said[[2]string{b, a}]
	}
	return one, there
}

// withSettled is meant with the pairs of said settled: one event is the same news
// retold, and two are apartNews.
func withSettled(items []store.Item, meant func(i, j int) float32, said map[[2]string]bool) func(i, j int) float32 {
	if meant == nil || len(said) == 0 {
		return meant
	}
	return func(i, j int) float32 {
		one, there := settledOf(said, items[i].ID, items[j].ID)
		switch {
		case !there:
			return meant(i, j)
		case one:
			return max(meant(i, j), sameNews)
		}
		return apartNews
	}
}
