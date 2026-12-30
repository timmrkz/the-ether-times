// Package graph is what the app knows and how it hangs together: facts, each a
// sentence as its page says it, and the things they name. Every part of the app
// that asks "do we know something like this" asks here, Find for the facts most
// like one and Compare for what two say of each other, so there is one answer to
// each. Whether a question is answered, news was told before or a draft holds is
// for who asks to make of it.
//
// It keeps nothing of its own: the briefs hold the facts, and a Graph is made of
// them again. A fact it cannot place it says so of, Unknown, and that is never a
// no. See docs/decisions/2026-12-30-one-graph-asked-by-every-part.md.
package graph

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"ethertimes/internal/grammar"
	"ethertimes/internal/store"
)

// Fact is one sentence and what it says, taken apart by Take. A question is one
// too, with a part empty: the one it asks for.
type Fact struct {
	// ID names it for who asks, and Words are its page's own.
	ID, Words string
	// Page is where it stands, and Day when that was published.
	Page string
	Day  time.Time
	// Numbers are those in it the app knows whole.
	Numbers []store.Number
	// Told are the briefs that went out with it.
	Told []Told
	// Things are what it names, and Nodes the names among them, see Names.
	Things []grammar.Thing
	Nodes  []string
	// Asks is what a question asks for, nil for every other fact.
	Asks *grammar.Parts
}

// Told is a brief that went out with a fact, and its day.
type Told struct {
	Brief string
	Day   time.Time
}

// Take takes f's words apart.
func Take(f Fact) Fact {
	f.Things = grammar.Things(f.Words)
	f.Nodes = names(f.Words, f.Things)
	for _, n := range f.Numbers {
		if of := key(n.Of); of != "" && !slices.Contains(f.Nodes, of) {
			f.Nodes = append(f.Nodes, of)
		}
	}
	return f
}

// Ask takes a question apart.
func Ask(id, question string) Fact {
	f := Take(Fact{ID: id, Words: question})
	parts := grammar.Apart(question)
	f.Asks = &parts
	return f
}

// Nodes are the names in text, in small letters, each once.
func Nodes(text string) []string { return names(text, grammar.Things(text)) }

// named is how likely a word is to be part of a name to be taken for one.
const named = 0.5

// names are the names among things: the words of one that stand side by side and
// are each likely one, so of "Ethereum node operators" Ethereum. A capital inside a
// sentence says more than the grammar where the text has any, and nothing where it
// has none or gives every word one.
func names(text string, things []grammar.Thing) []string {
	says := capitalsSay(text)
	var out []string
	for _, t := range things {
		var run []string
		end := func() {
			if k := key(strings.Join(run, " ")); k != "" && !slices.Contains(out, k) {
				out = append(out, k)
			}
			run = run[:0]
		}
		for i, w := range t.Words {
			capital := says && w.From > 0 && strings.ContainsFunc(w.Text, unicode.IsUpper) && !opens(text, w.From)
			if (w.Name >= named || capital) && strings.ContainsFunc(w.Text, unicode.IsLetter) {
				if i > 0 && len(run) > 0 && t.Words[i-1].To < w.From-1 {
					end()
				}
				run = append(run, w.Text)
				continue
			}
			end()
		}
		end()
	}
	return out
}

// capitalsSay says that text gives some words a capital and not most of them.
func capitalsSay(text string) bool {
	up, all := 0, 0
	for w := range strings.FieldsSeq(text) {
		i := strings.IndexFunc(w, unicode.IsLetter)
		if i < 0 {
			continue
		}
		all++
		if unicode.IsUpper([]rune(w[i:])[0]) {
			up++
		}
	}
	return up > 0 && up*10 <= all*6
}

// opens says that a sentence begins at the byte at.
func opens(text string, at int) bool {
	before := strings.TrimRight(text[:at], " \n\t\"“‘'(")
	return before == "" || strings.ContainsAny(before[len(before)-1:], ".!?:")
}

// key is how a name is kept: small, without what stands around it, its possessive
// and a cashtag's sign.
func key(name string) string {
	name = strings.ToLower(strings.TrimFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
	name = strings.TrimSuffix(strings.TrimSuffix(name, "'s"), "’s")
	return strings.Join(strings.Fields(name), " ")
}

// Graph is facts and which of them name what.
type Graph struct {
	facts []Fact
	by    map[string][]int
}

// New is the graph of facts, each taken apart, see Take.
func New(facts []Fact) *Graph {
	g := &Graph{facts: facts, by: map[string][]int{}}
	for i, f := range facts {
		for _, n := range f.Nodes {
			g.by[n] = append(g.by[n], i)
		}
	}
	return g
}

// Knows is how many facts name node.
func (g *Graph) Knows(node string) int { return len(g.by[node]) }

// Near is a fact Find gives and what it says of the one asked about.
type Near struct {
	Fact Fact
	Says
}

// Find is the most facts like about, the likest first: those that name what it
// names, a name few facts have counting for more. close is how near a fact's words
// are in meaning, from 0 to 1, and may be nil. Not among them is about itself.
func (g *Graph) Find(about Fact, most int, close func(Fact) float64) []Near {
	worth := map[int]float64{}
	whole := 0.0
	for _, n := range about.Nodes {
		rare := math.Log(1 + float64(len(g.facts))/float64(1+len(g.by[n])))
		whole += rare
		for _, i := range g.by[n] {
			worth[i] += rare
		}
	}
	type scored struct {
		at  int
		sum float64
	}
	var all []scored
	for i, w := range worth {
		if g.facts[i].ID == about.ID && about.ID != "" {
			continue
		}
		s := scored{i, w / whole}
		if close != nil {
			s.sum += close(g.facts[i])
		}
		all = append(all, s)
	}
	slices.SortFunc(all, func(a, b scored) int {
		return cmp.Or(cmp.Compare(b.sum, a.sum), g.facts[b.at].Day.Compare(g.facts[a.at].Day), cmp.Compare(a.at, b.at))
	})
	out := make([]Near, 0, min(most, len(all)))
	for _, s := range all[:min(most, len(all))] {
		out = append(out, Near{Fact: g.facts[s.at], Says: Compare(about, g.facts[s.at])})
	}
	return out
}
