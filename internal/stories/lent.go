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

// LentOf is what the items of a story, its note, linked, the pages that links
// to, and what found says of its number and its facts say, for In. A fact not
// known to come from a page that leaves somebody out, see store.Fact.Unnamed,
// is the story's own.
func LentOf(items []store.Item, found *store.Research, note string, linked []store.Linked) Lent {
	l := Lent{own: map[string]bool{}}
	if found == nil || !slices.ContainsFunc(found.Facts, func(f store.Fact) bool { return len(f.Unnamed) > 0 }) {
		return l
	}
	addStems(l.own, note)
	// Who moved a data story's number is the app's own finding on that very
	// number, though a page on another names the same app.
	addStems(l.own, found.Course+"\n"+found.Who)
	for _, it := range items {
		addStems(l.own, it.Title+"\n"+it.Text)
		linked = append(slices.Clip(linked), it.Linked...)
	}
	for _, p := range linked {
		addStems(l.own, p.Title+"\n"+p.Text)
	}
	// Its page names whom the story is about, see memory.Before.
	if k := found.Known; k != nil {
		addStems(l.own, k.Before+"\n"+k.Quote)
	}
	for _, f := range found.Facts {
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

// out is drafts without such sentences, each kept in the draft's Mended, and how
// many they are. A draft with nothing left, or whose headline is one, goes whole
// while another is left. Where none is they stay, and stay says which, for the
// line of research.
func (l Lent) out(drafts []store.Draft) (own []store.Draft, stay []string, n int) {
	var bad []store.Draft
	for _, d := range drafts {
		var kept, lent []string
		for _, s := range Sentences(d.Blurb) {
			if l.In(s) {
				lent = append(lent, s)
			} else {
				kept = append(kept, s)
			}
		}
		head := l.In(d.Headline)
		n += len(lent)
		if head {
			n++
			stay = append(stay, d.Headline)
		}
		if len(kept) == 0 {
			stay = append(stay, lent...)
		} else if len(lent) > 0 {
			d.Blurb = strings.Join(kept, " ")
			for _, s := range lent {
				d.Mended = wrote(d.Mended, s)
			}
		}
		if head || len(kept) == 0 && len(lent) > 0 {
			bad = append(bad, d)
		} else {
			own = append(own, d)
		}
	}
	if len(own) > 0 {
		return own, nil, n
	}
	return bad, stay, n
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
