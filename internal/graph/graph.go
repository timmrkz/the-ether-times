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
	"context"
	"math"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"ethertimes/internal/grammar"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Fact is one sentence and what it says, taken apart by Take. A question is one
// too, with a part empty: the one it asks for.
type Fact struct {
	// ID names it for who asks, and Words are its page's own.
	ID, Words string
	// Page is where it stands, Title that page's own and Day when it was published.
	// Of are the names in the title: a page mostly says there alone whom all of its
	// sentences are about.
	Page  string
	Title string
	Of    []string
	Day   time.Time
	// Numbers are those in it the app knows whole.
	Numbers []store.Number
	// Told are the briefs that went out with it.
	Told []Told
	// Things are what it names, and Nodes the names among them, see Names.
	Things []grammar.Thing
	Nodes  []string
	// Asks is what a question asks for, nil for every other fact.
	Asks *grammar.Parts
	// said and titled are the words of Words and of Title, to look a name up in.
	said, titled spelled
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
	f.said, f.titled = spell(f.Words), spell(f.Title)
	if f.Title != "" {
		f.Of = Nodes(f.Title)
	}
	for _, n := range f.Numbers {
		if of := key(n.Of); of != "" && !slices.Contains(f.Nodes, of) {
			f.Nodes = append(f.Nodes, of)
		}
	}
	return f
}

// takeAtOnce is how many facts one core takes apart before it is handed more.
const takeAtOnce = 64

// TakeAll takes each of facts apart, as many at a time as the machine has cores: a
// month of them is some thousand, at about a millisecond each.
func TakeAll(facts []Fact) []Fact {
	out := make([]Fact, 0, len(facts))
	_ = stories.SideBySide(context.Background(), runtime.GOMAXPROCS(0), func(i int) (func(context.Context) []Fact, bool) {
		if i*takeAtOnce >= len(facts) {
			return nil, false
		}
		some := facts[i*takeAtOnce : min(len(facts), (i+1)*takeAtOnce)]
		return func(context.Context) []Fact {
			taken := make([]Fact, len(some))
			for j, f := range some {
				taken[j] = Take(f)
			}
			return taken
		}, true
	}, func(_ int, taken []Fact) error {
		out = append(out, taken...)
		return nil
	})
	return out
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
			if isName(text, w, says) {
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

// isName says that w is part of a name in text, capitals whether those of text say
// anything. A site's address is no name, and of what stands beside one in the words
// of a link the grammar can't tell where it ends.
func isName(text string, w grammar.Word, capitals bool) bool {
	capital := capitals && w.From > 0 && strings.ContainsFunc(w.Text, unicode.IsUpper) && !opens(text, w.From)
	return (w.Name >= named || capital) && strings.ContainsFunc(w.Text, unicode.IsLetter) && !siteLike.MatchString(w.Text)
}

// siteLike is the address of a site or a page as it stands in a text.
var siteLike = regexp.MustCompile(`(?i)^(?:https?://\S+|(?:[a-z0-9-]+\.)+(?:com|org|net|io|xyz|fi|eth|app|co|dev|news|finance|exchange|network)(?:/\S*)?)$`)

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

// key is how a name is kept: its letters and digits alone, small and without accents,
// so Butter Network and ButterNetwork are one name, and Société Générale and Societe
// Generale. Its possessive goes, and a point stays between two digits.
func key(name string) string {
	name = strings.ToLower(strings.TrimRightFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
	name = strings.TrimSuffix(strings.TrimSuffix(name, "'s"), "’s")
	letters := []rune(norm.NFD.String(name))
	digit := func(i int) bool { return i >= 0 && i < len(letters) && unicode.IsDigit(letters[i]) }
	var out strings.Builder
	for i, r := range letters {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' && digit(i-1) && digit(i+1) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// spelled is the words of a text by their keys, one for each piece a hyphen or a
// slash parts, and which of them may be a name as they are written: all where the text
// gives no word a capital or most, else those that have one or are a number.
type spelled struct {
	words []string
	may   []bool
}

func spell(text string) spelled {
	says := capitalsSay(text)
	var out spelled
	for w := range strings.FieldsFuncSeq(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(".'’&", r)
	}) {
		if k := key(w); k != "" {
			out.words = append(out.words, k)
			out.may = append(out.may, !says || strings.ContainsFunc(w, func(r rune) bool { return unicode.IsUpper(r) || unicode.IsDigit(r) }))
		}
	}
	return out
}

// pairs is every two words that stand together and may be one name.
func (s spelled) pairs() []string {
	var out []string
	for i := 1; i < len(s.words); i++ {
		if s.may[i-1] && s.may[i] {
			out = append(out, s.words[i-1]+s.words[i])
		}
	}
	return out
}

// name is the words from i that make up a name is knows, the longest there is, and how
// many they are, 0 for none.
func (s spelled) name(i int, is func(string) bool) (string, int) {
	if !s.may[i] {
		return "", 0
	}
	for n := min(longestName, len(s.words)-i); n > 0; n-- {
		if name := strings.Join(s.words[i:i+n], ""); is(name) {
			return name, n
		}
	}
	return "", 0
}

// has says that node stands in the text. That is how a name found in one text is found
// in every other, also where nothing there tells one, like at the start of a sentence.
func (s spelled) has(node string) bool {
	for i, w := range s.words {
		if strings.HasPrefix(node, w) {
			if _, n := s.name(i, func(name string) bool { return name == node }); n > 0 {
				return true
			}
		}
	}
	return false
}

// Names says that f names node, in its words or in its page's title.
func (f Fact) Names(node string) bool {
	return slices.Contains(f.Nodes, node) || slices.Contains(f.Of, node) || f.said.has(node) || f.titled.has(node)
}

// Graph is facts and which of them name what.
type Graph struct {
	facts []Fact
	by    map[string][]int
	// saying is which facts have a word, in their own or in their page's title, and
	// which have it written as two, "Up Shift".
	saying map[string][]int
}

// New is the graph of facts, each taken apart, see Take.
func New(facts []Fact) *Graph {
	g := &Graph{facts: facts, by: map[string][]int{}, saying: map[string][]int{}}
	for i, f := range facts {
		for _, n := range f.Nodes {
			g.by[n] = append(g.by[n], i)
		}
		for _, n := range f.Of {
			if !slices.Contains(f.Nodes, n) {
				g.by[n] = append(g.by[n], i)
			}
		}
		for _, w := range slices.Concat(f.said.words, f.said.pairs(), f.titled.words, f.titled.pairs()) {
			if in := g.saying[w]; len(in) == 0 || in[len(in)-1] != i {
				g.saying[w] = append(in, i)
			}
		}
	}
	return g
}

// Knows is how many facts name node.
func (g *Graph) Knows(node string) int { return len(g.by[node]) }

// Named are the names in text the graph knows from at least namedLeast facts, found
// by the words alone, so also where nothing else tells one: in small letters, in a
// link, in a headline that gives every word a capital. The longest at a place counts.
func (g *Graph) Named(text string) []string {
	return g.named(spell(text))
}

func (g *Graph) named(in spelled) []string {
	var out []string
	for i := 0; i < len(in.words); i++ {
		name, n := in.name(i, func(name string) bool { return len(g.by[name]) >= namedLeast })
		if n > 0 && !slices.Contains(out, name) {
			out = append(out, name)
		}
		i += max(0, n-1)
	}
	return out
}

// naming is the facts that name node, which stands in the text in: those it was found
// in, and those that only have its words.
func (g *Graph) naming(node string, in spelled) []int {
	out := slices.Clone(g.by[node])
	for i := range in.words {
		name, n := in.name(i, func(name string) bool { return name == node })
		if name == "" {
			continue
		}
		// The rarest of its words has the fewest facts to look at.
		rarest := slices.MinFunc(in.words[i:i+n], func(a, b string) int { return cmp.Compare(len(g.saying[a]), len(g.saying[b])) })
		for _, at := range slices.Concat(g.saying[rarest], g.saying[node]) {
			if !slices.Contains(out, at) && g.facts[at].Names(node) {
				out = append(out, at)
			}
		}
		break
	}
	return out
}

const (
	// namedLeast is how many facts have to name a thing before a text is searched for
	// it: what one fact alone calls a name may be a word taken for one.
	namedLeast = 3
	// longestName is the most words of a name looked for.
	longestName = 5
)

// Near is a fact Find gives and what it says of the one asked about.
type Near struct {
	Fact Fact
	Says
}

// Find is the most facts like about, the likest first: those that name what it
// names, a name few facts have counting for more. A name the graph knows is found in
// about's words too, and a name of about in every fact that has its words. close is how near a fact's words
// are in meaning, from 0 to 1, and may be nil. Not among them is about itself.
func (g *Graph) Find(about Fact, most int, close func(Fact) float64) []Near {
	worth := map[int]float64{}
	whole := 0.0
	nodes := about.Nodes
	for _, n := range g.named(about.said) {
		if !slices.Contains(nodes, n) {
			nodes = append(slices.Clip(nodes), n)
		}
	}
	for _, n := range nodes {
		in := g.naming(n, about.said)
		rare := math.Log(1 + float64(len(g.facts))/float64(1+len(in)))
		whole += rare
		for _, i := range in {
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
