package stories

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/store"
)

// Research keeps single sentences, and one cut out of its page does not say
// whose it is: "The operation targeted DevOps personnel, using malicious coding
// assignments". On 27 December 2026 two drafts gave that to one group of
// hackers, from pages that tell of another and never name the first. The model
// cannot be asked: it was 97 % sure of the sentence with those pages taken out
// of what it read, though nothing left spoke of an assignment. Go can count it.

// lentFrom is how many words a sentence has to have from one fact, and from
// nowhere else, to be that fact's. Of 3,954 sentences and bridges of 157
// stories three found 12, 10 of them wrong, see
// docs/decisions/2026-12-27-a-sentence-is-traced-to-its-page.md.
const lentFrom = 3

// Lent finds the sentences that give the story's own what only a page that
// never names it tells, see In.
type Lent struct {
	own   map[string]bool
	facts []lentFact
}

// lentFact is what a fact says, by its words, and whom its page never names.
type lentFact struct {
	words   map[string]bool
	unnamed []string
}

// LentOf is what told, the story's items, its note and the pages that links to,
// and facts, research's, say, for In. A fact kept before store.Fact.Unnamed was
// cannot be found out.
func LentOf(told string, facts []store.Fact) Lent {
	l := Lent{own: map[string]bool{}}
	if !slices.ContainsFunc(facts, func(f store.Fact) bool { return len(f.Unnamed) > 0 }) {
		return l
	}
	addStems(l.own, told)
	for _, f := range facts {
		words := map[string]bool{}
		addStems(words, f.Before+"\n"+f.Quote+"\n"+f.Says)
		l.facts = append(l.facts, lentFact{words: words, unnamed: f.Unnamed})
	}
	return l
}

// In says text names one the story is about and tells of it, in lentFrom words
// or more, what stands in one fact alone, of a page that never names that one.
func (l Lent) In(text string) bool {
	if len(l.facts) == 0 {
		return false
	}
	never := func(f lentFact) bool {
		return slices.ContainsFunc(f.unnamed, func(name string) bool { return writes(text, name) })
	}
	left := map[string]bool{}
	addStems(left, text)
	var lent []lentFact
	for _, f := range l.facts {
		if never(f) {
			lent = append(lent, f)
			continue
		}
		for w := range f.words {
			delete(left, w)
		}
	}
	for w := range left {
		if l.own[w] {
			delete(left, w)
		}
	}
	return slices.ContainsFunc(lent, func(f lentFact) bool {
		n := 0
		for w := range left {
			if f.words[w] {
				n++
			}
		}
		return n >= lentFrom
	})
}

// writes says text has name as a name is written, whole and with its capitals:
// a swarm of agents is not Swarm.
func writes(text, name string) bool {
	part := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for name != "" {
		before, after, found := strings.Cut(text, name)
		if !found {
			break
		}
		last, _ := utf8.DecodeLastRuneInString(before)
		next, _ := utf8.DecodeRuneInString(after)
		if !part(last) && !part(next) {
			return true
		}
		text = after
	}
	return false
}

// addStems puts the words of text that say something into to: those of five
// letters or more by their first five, so an assignment is what was assigned,
// and every number of two digits or more. Shorter words, used, with and also,
// stand in any sentence.
func addStems(to map[string]bool, text string) {
	for _, w := range Words(text) {
		switch r := []rune(w); {
		case strings.ContainsAny(w, "0123456789"):
			to[w] = to[w] || len(r) > 1
		case len(r) >= 5:
			to[string(r[:5])] = true
		}
	}
}
