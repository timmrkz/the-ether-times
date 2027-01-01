package lens

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"ethertimes/internal/grammar"
)

// way is how a word for a move is used, learned from the lines that say from what to what: how often, how often up, and
// how far it went each time.
type way struct {
	said, up float64
	far      []float64
}

// enoughWays is how often a word has to be seen with both numbers, and oneWay how mostly it has to go that way.
const (
	enoughWays = 3
	oneWay     = .8
)

// fromTo says a line may say from what to what a number went.
func fromTo(line string) bool {
	return strings.Contains(line, " from ") && strings.Contains(line, " to ") && strings.ContainsAny(line, "0123456789")
}

// learnWay learns from a line which words say that a number went up or down, and how far.
func (f *Forms) learnWay(words []grammar.Hung) {
	l := hang(words)
	for k, word := range l.words {
		if word.Kind != "VERB" || strings.HasSuffix(l.keys[k], "ing") || !slices.Contains([]string{"root", "conj", "ccomp", "advcl"}, word.As) ||
			slices.ContainsFunc(l.kids[k], func(x int) bool { return strings.HasPrefix(l.words[x].As, "aux") }) {
			continue
		}
		from, to := 0.0, 0.0
		for _, x := range l.kids[k] {
			switch l.slot(x) {
			case "obl from":
				from = cmp.Or(from, l.worth(x))
			case "obl to":
				to = cmp.Or(to, l.worth(x))
			}
		}
		// A year is no number that went anywhere.
		if from <= 0 || to <= 0 || from == to || yearly(from) && yearly(to) {
			continue
		}
		w := f.ways[l.keys[k]]
		if w == nil {
			w = &way{}
			f.ways[l.keys[k]] = w
		}
		w.said++
		if to > from {
			w.up++
		}
		w.far = append(w.far, math.Abs(math.Log(to/from)))
	}
}

func yearly(x float64) bool { return x > 1990 && x < 2100 }

// worth is the number the word at k is or has, 0 for none.
func (l *hung) worth(k int) float64 {
	for _, x := range append([]int{k}, l.kids[k]...) {
		if x != k && l.words[x].As != "nummod" {
			continue
		}
		if x > 0 && sizes[l.keys[x]] > 0 && l.words[x-1].On == x {
			x-- // the grammar hangs the "10" of "$10 million" on the "million"
		}
		next := ""
		if x+1 < len(l.keys) {
			next = l.keys[x+1]
		}
		if v := worth(l.keys[x], next); v > 0 {
			return v
		}
	}
	return 0
}

// sizes are the words and letters behind a number that say how large it is.
var sizes = map[string]float64{"k": 1e3, "thousand": 1e3, "m": 1e6, "million": 1e6, "b": 1e9, "bn": 1e9, "billion": 1e9, "t": 1e12, "trillion": 1e12}

func worth(word, next string) float64 {
	word = strings.ReplaceAll(strings.TrimLeft(word, "$€£~"), ",", "")
	end := strings.TrimLeft(word, "0123456789.")
	size, ok := sizes[end]
	if !ok {
		if end != "" {
			return 0
		}
		size = max(1, sizes[next])
	}
	x, err := strconv.ParseFloat(strings.TrimSuffix(word, end), 64)
	if err != nil {
		return 0
	}
	return x * size
}

// went is the word for a move of that many times, used for moves about as large, and every word that goes that way. It is
// "went", which goes either way, before any was learned.
func (f *Forms) went(times float64) (word string, all map[string]bool) {
	word, all = "went", map[string]bool{}
	most, far := 0.0, math.Abs(math.Log(times))
	for key, w := range f.ways {
		share := w.up / w.said
		if times < 1 {
			share = 1 - share
		}
		if w.said < enoughWays || share < oneWay {
			continue
		}
		all[key] = true
		slices.Sort(w.far)
		if x := math.Sqrt(w.said) / (1 + math.Abs(far-w.far[len(w.far)/2])); x > most || x == most && key < word {
			word, most = key, x
		}
	}
	return word, all
}
