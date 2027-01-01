package lens

import (
	"cmp"
	"slices"
	"strings"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
)

// What a name is stands in commas behind it, "Vaultco, a layer-2 network, paid". Memory learns it from all pages, so a
// line can say of somebody what none of its own pages had to.

// called is what a page says a name is, and where.
type called struct {
	what string
	at   bubbles.Telling
}

// longestName is the most words of what a name is.
const longestName = 9

// behind are words that only go on from the thing a name is, "a network of" and "a firm that".
var behind = map[string]bool{"of": true, "for": true, "that": true, "which": true, "who": true, "in": true, "on": true, "with": true, "from": true, "by": true, "to": true, "at": true, "and": true, "built": true, "backed": true, "focused": true, "behind": true, "whose": true, "where": true}

// beside are words that only say something beside another line, "the busier of the two".
var beside = map[string]bool{"two": true, "three": true, "four": true, "it": true, "its": true, "their": true, "his": true, "her": true, "this": true, "these": true, "that's": true, "other": true, "same": true, "such": true, "them": true, "here": true}

// names is what each name is by the lines, each read from at.
func names(texts []string, at []bubbles.Telling) map[string]called {
	all := map[string][]called{}
	for i, text := range texts {
		words := strings.Fields(text)
		for k := 1; k < len(words); k++ {
			if name, what := nameAt(words, k); name != "" && saysWhat(text, name, what) {
				all[strings.ToLower(name)] = append(all[strings.ToLower(name)], called{what, at[i]})
			}
		}
	}
	out := map[string]called{}
	for name, said := range all {
		if what, ok := agreed(said); ok {
			out[name] = what
		}
	}
	return out
}

// nameAt is a name that ends with the comma before k and what the words from k on say it is.
func nameAt(words []string, k int) (name, what string) {
	if !strings.HasSuffix(words[k-1], ",") || !(strings.Contains(" a an the ", " "+words[k]+" ") || k+1 < len(words) && words[k+1] == "of" && !large(words[k])) {
		return "", ""
	}
	if k+1 < len(words) && !large(words[k+1]) && (strings.HasSuffix(words[k+1], "'s") || strings.HasSuffix(words[k+1], "’s")) {
		return "", "" // "the company's" is whose, in another line
	}
	to := k
	for to < len(words) && to-k < longestName && !ends(words[to]) {
		to++
	}
	if to == len(words) || to-k >= longestName || !strings.HasSuffix(words[to], ",") && !(to == len(words)-1 && strings.HasSuffix(words[to], ".")) {
		return "", ""
	}
	if to+1 < len(words) && strings.Contains(" and or ", " "+words[to+1]+" ") {
		return "", "" // a list
	}
	for _, w := range words[k : to+1] {
		if beside[strings.ToLower(strings.Trim(w, ",."))] || strings.ContainsAny(w, "%$€£") || digit(w) {
			return "", ""
		}
	}
	return nameBefore(words, k), strings.TrimRight(strings.Join(words[k:to+1], " "), ",.")
}

// saysWhat says the grammar too reads what as said of name in text, and not as a line of its own, "the firm said".
func saysWhat(text, name, what string) bool {
	l := hang(hangSafely(text))
	words, is := grammar.Words(name+","), grammar.Words(what)
	for from := 0; from+len(words)+len(is) <= len(l.words); from++ {
		k := from + len(words)
		if !l.reads(from, words) || !l.reads(k, is) {
			continue
		}
		for x := from; x < k-1; x++ {
			if l.words[x].Kind != "PROPN" {
				return false
			}
		}
		if from > 0 && l.words[from-1].Kind == "PROPN" {
			return false // half a name
		}
		for x := k; x < k+len(is); x++ {
			if on := l.words[x].On; l.words[x].As == "appos" && on >= from && on < k {
				return true
			}
		}
		return false
	}
	return false
}

// reads says words stand in l from at on.
func (l *hung) reads(at int, words []string) bool {
	for i, word := range words {
		if l.words[at+i].Text != word {
			return false
		}
	}
	return true
}

// nameBefore is the name that ends with the comma before k, and none where no name does.
func nameBefore(words []string, k int) string {
	from := k
	for from > 0 && k-from < 4 && large(words[from-1]) && !digit(words[from-1]) && (from == k || !ends(words[from-1])) {
		from--
	}
	if from == k || from > 0 && (strings.HasSuffix(words[from-1], ",") || strings.Contains(" and or of in & ", " "+words[from-1]+" ")) {
		return ""
	}
	return strings.TrimRight(strings.Join(words[from:k], " "), ",")
}

// thing is the word that says what kind of thing what is: "network" of "a layer-2 network for payments".
func thing(what string) string {
	words := strings.Fields(what)
	to := 1
	for to < len(words) && !behind[words[to]] {
		to++
	}
	return strings.ToLower(words[to-1])
}

// agreed is what a name is by most pages, in the words most of them have, the shortest first. It is none where two
// kinds of things are said of it as often: two names, or one of them wrong.
func agreed(said []called) (called, bool) {
	kinds, whats := map[string]float64{}, map[string]float64{}
	had := map[[2]string]bool{}
	for _, c := range said {
		if key := [2]string{thing(c.what), c.at.Of}; !had[key] {
			had[key] = true
			kinds[thing(c.what)]++
		}
		whats[c.what]++
	}
	kind := most(kinds, 2)
	if len(kind) > 1 && kinds[kind[0]] == kinds[kind[1]] {
		return called{}, false
	}
	said = slices.DeleteFunc(slices.Clone(said), func(c called) bool { return thing(c.what) != kind[0] })
	return slices.MinFunc(said, func(a, b called) int {
		return cmp.Or(cmp.Compare(whats[b.what], whats[a.what]), len(a.what)-len(b.what), strings.Compare(a.what+a.at.Of, b.what+b.at.Of))
	}), true
}

// introduced is o with what its name is, where memory knows and the line has no more on it yet, and where it knows it
// from.
func (s *speaker) introduced(o own, light float64) (own, []bubbles.Telling) {
	if len(o.does.at) == 0 || !s.named(o.does) || o.who != len(o.does.words) || slices.Contains(o.words, ",") {
		return o, nil
	}
	name := strings.TrimPrefix(strings.ToLower(strings.Join(o.does.words, " ")), "the ")
	what, ok := s.forms.names[name]
	if !ok || slices.ContainsFunc(o.words, func(w string) bool { return strings.EqualFold(w, thing(what.what)) }) {
		return o, nil
	}
	out := o
	out.words = slices.Concat(o.words[:o.who], []string{","}, strings.Fields(what.what), []string{","}, o.words[o.who:])
	out.asked = append(slices.Clone(o.asked), Asked{Slot: "is", Of: name, Answer: thing(what.what), Light: light, Pages: 1})
	return out, []bubbles.Telling{what.at}
}
