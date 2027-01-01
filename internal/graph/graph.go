// Package graph is what the app knows and how it hangs together: facts, each a
// sentence as its page says it, and the things they name. Every part of the app
// that asks "do we know something like this" asks here, Find for the facts most
// like one, Compare for what two say of each other and Web for the way from one to
// the next, so there is one answer to each. Whether a question is answered, news was told before or a draft holds is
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
	// Given are the small facts in it the app was given whole, off a dashboard or a list.
	Given []store.Given
	// Things are what it names, and Nodes the names among them, see Names.
	Things []grammar.Thing
	Nodes  []string
	// Small are the facts its words tell, each an act with who, what, when and how much
	// around it, and behind them those of Given. The sentence is only where they were read,
	// and a gap is filled from them, wherever each came from.
	Small []grammar.Fact
	// Asks is, of a question, the fact that would answer it, with the place it asks for
	// empty. It has no place at all where the question asks for none, why or whether. It is nil
	// for every other fact.
	Asks *grammar.Fact
	// about is, of a question, the days it asks about, "in November", none where it names
	// none.
	//
	// Every fact is kept with its own days, and the question picks among them. Of 80 pairs
	// told of one act with another value, the later one replaced the earlier for 7, and for
	// 46 both stayed true, so no fact is taken away because a later one says otherwise.
	about stories.Span
	// said and titled are the words of Words and of Title, to look a name up in.
	said, titled spelled
}

// Take takes f's words apart.
func Take(f Fact) Fact {
	f = take(f)
	f.Small = grammar.Facts(f.Words)
	for _, g := range f.Given {
		f.Small = append(f.Small, grammar.Known{Of: g.Of, What: g.What, Is: g.Is, As: g.As}.Fact(f.Words))
	}
	return f
}

func take(f Fact) Fact {
	f.Things = grammar.Things(f.Words)
	f.Nodes, f.said = names(f.Things), spell(f.Words, f.Things)
	if f.Title != "" {
		titled := grammar.Things(f.Title)
		f.Of, f.titled = names(titled), spell(f.Title, titled)
	}
	for _, n := range f.Given {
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

// Ask takes a question apart that was asked on day, which its "yesterday" counts from.
func Ask(id, question string, day time.Time) Fact {
	f := take(Fact{ID: id, Words: question, Day: day})
	asks, _ := grammar.Ask(question)
	f.Asks, f.about = &asks, whenIn(question, day, asks)
	return f
}

// named is how likely a word is to be part of a name to be taken for one.
const named = 0.5

// names are the names among things: the words of one that stand side by side and
// are each likely one, so of "Ethereum node operators" Ethereum.
func names(things []grammar.Thing) []string {
	var out []string
	for _, t := range things {
		for _, run := range runs(t.Words, func(w grammar.Word) bool { return w.Name >= named }) {
			if k := joinedKey(run); k != "" && !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// runs are the words that stand side by side and are each part of a name, as is says.
func runs(words []grammar.Word, is func(grammar.Word) bool) [][]grammar.Word {
	var out [][]grammar.Word
	from := 0
	end := func(to int) {
		if to > from {
			out = append(out, words[from:to])
		}
	}
	for i, w := range words {
		// A site's address is no name, and of what stands beside one in the words of
		// a link the grammar can't tell where it ends.
		if !is(w) || !strings.ContainsFunc(w.Text, unicode.IsLetter) || siteLike.MatchString(w.Text) {
			end(i)
			from = i + 1
			continue
		}
		if i > from && words[i-1].To < w.From-1 {
			end(i)
			from = i
		}
	}
	end(len(words))
	return out
}

// joinedKey is the key of words as one name.
func joinedKey(words []grammar.Word) string { return key(textOf(words)) }

// siteLike is the address of a site or a page as it stands in a text.
var siteLike = regexp.MustCompile(`(?i)^(?:https?://\S+|(?:[a-z0-9-]+\.)+(?:com|org|net|io|xyz|fi|eth|app|co|dev|news|finance|exchange|network)(?:/\S*)?)$`)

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
// slash parts, and how likely each is part of a name as it stands there.
type spelled struct {
	words  []string
	chance []float64
	// sure is whether the text alone says so.
	sure []bool
}

// heard is how much it speaks for a word being a name, as log odds, that it is one in
// another text. So "Upshift has 40 clients" names Upshift and "an echo was heard" no Echo.
const heard = 1.8

// pieces says that r stands between two words: "hash-based" is two here, though it is one
// word of a thing to the grammar.
func pieces(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(".'’&", r)
}

func spell(text string, things []grammar.Thing) spelled {
	var out spelled
	chance, small := map[int]float64{}, grammar.Uncapped(text)
	for _, t := range things {
		for _, w := range t.Words {
			chance[w.From] = w.Name
		}
	}
	for at := 0; at < len(text); {
		if n := strings.IndexFunc(text[at:], func(r rune) bool { return !pieces(r) }); n > 0 {
			at += n
		} else if n < 0 {
			break
		}
		end := len(text)
		if n := strings.IndexFunc(text[at:], pieces); n >= 0 {
			end = at + n
		}
		if k := key(text[at:end]); k != "" {
			is := chance[at]
			if !small[at] {
				// That the grammar has not met a word says nothing against it.
				is = max(is, named)
			}
			out.words, out.chance, out.sure = append(out.words, k), append(out.chance, is), append(out.sure, chance[at] >= named)
		}
		at = end
	}
	return out
}

// pairs is every two words that stand together and may be one name.
func (s spelled) pairs() []string {
	var out []string
	for i := 1; i < len(s.words); i++ {
		if min(s.chance[i-1], s.chance[i]) >= named {
			out = append(out, s.words[i-1]+s.words[i])
		}
	}
	return out
}

// name is the words from i that make up a name is knows, the longest there is, and how
// many they are, 0 for none. odds says what is known of a word from elsewhere, and
// weighs on what the text says of it.
func (s spelled) name(i int, is func(string) bool, odds func(string) float64) (string, int) {
	for n := min(longestName, len(s.words)-i); n > 0; n-- {
		name := strings.Join(s.words[i:i+n], "")
		if !is(name) {
			continue
		}
		sure := 0.0
		for j := i; j < i+n; j++ {
			sure += grammar.Weigh(s.chance[j], odds(s.words[j])) / float64(n)
		}
		if sure >= named {
			return name, n
		}
	}
	return "", 0
}

func heardOf(string) float64 { return heard }

// has says that node stands in the text. That is how a name found in one text is found
// in every other, also where nothing there tells one, like at the start of a sentence.
func (s spelled) has(node string) bool { return s.spells(node) != "" }

// spells is the words of the text that name node, empty where none do.
func (s spelled) spells(node string) string {
	for i, w := range s.words {
		if strings.HasPrefix(node, w) {
			if _, n := s.name(i, func(name string) bool { return name == node }, heardOf); n > 0 {
				return strings.Join(s.words[i:i+n], " ")
			}
		}
	}
	return ""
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
	// asName is in how many facts a word is part of a name.
	asName map[string]int
}

// New is the graph of facts, each taken apart, see Take.
func New(facts []Fact) *Graph {
	g := &Graph{facts: facts, by: map[string][]int{}, saying: map[string][]int{}, asName: map[string]int{}}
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
		is := map[string]bool{}
		for _, in := range []spelled{f.said, f.titled} {
			for j, w := range in.words {
				if in.sure[j] && !is[w] {
					is[w] = true
					g.asName[w]++
				}
			}
		}
	}
	return g
}

// odds is how much it speaks for a word being part of a name that it was one in some of
// the facts and none in the others, so Ethereum is one in any text and base only where the
// text says so too.
func (g *Graph) odds(word string) float64 {
	is := float64(g.asName[word])
	return math.Log((is + 0.5) / (float64(len(g.saying[word])) - is + 0.5))
}

// named are the names in a text the graph knows from at least namedLeast facts, found
// by the words alone, so also where nothing else tells one: in small letters, in a
// link, in a headline that gives every word a capital. The longest at a place counts.
func (g *Graph) named(in spelled) []string {
	var out []string
	for i := 0; i < len(in.words); i++ {
		name, n := in.name(i, func(name string) bool { return len(g.by[name]) >= namedLeast }, g.odds)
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
		name, n := in.name(i, func(name string) bool { return name == node }, heardOf)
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
	// Named is the names of the one asked about that Fact has too, as they are spelled
	// there: "upshift" where Fact says Up Shift. Whoever counts shared words counts these.
	Named []string
}

// Find is the most facts like about, the likest first: those that name what it
// names, a name few facts have counting for more. A name the graph knows is found in
// about's words too, and a name of about in every fact that has its words. Not among them is about itself.
func (g *Graph) Find(about Fact, most int) []Near {
	worth := map[int]float64{}
	whole := 0.0
	nodes := about.Nodes
	for _, n := range g.named(about.said) {
		if !slices.Contains(nodes, n) {
			nodes = append(slices.Clip(nodes), n)
		}
	}
	named := map[int][]string{}
	for _, n := range nodes {
		in := g.naming(n, about.said)
		as := about.said.spells(n)
		rare := math.Log(1 + float64(len(g.facts))/float64(1+len(in)))
		whole += rare
		for _, i := range in {
			worth[i] += rare
			named[i] = append(named[i], as)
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
		all = append(all, scored{i, w / whole})
	}
	slices.SortFunc(all, func(a, b scored) int {
		return cmp.Or(cmp.Compare(b.sum, a.sum), g.facts[b.at].Day.Compare(g.facts[a.at].Day), cmp.Compare(a.at, b.at))
	})
	out := make([]Near, 0, min(most, len(all)))
	for _, s := range all[:min(most, len(all))] {
		out = append(out, Near{Fact: g.facts[s.at], Says: Compare(about, g.facts[s.at], nil), Named: named[s.at]})
	}
	return out
}
