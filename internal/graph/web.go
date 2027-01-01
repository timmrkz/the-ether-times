package graph

import (
	"cmp"
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// Web is facts as one web: every thing they speak of once, however many of them do, and
// the bridges between the things. A bridge is one small fact: "Attackers drained Butter
// Network" joins the attackers and Butter Network by what was done. Whoever follows the web
// goes from a thing over a bridge to the next, and every bridge still has its sentence.
type Web struct {
	Facts   []Fact
	Things  []Node
	Bridges []Bridge
}

// Node is one thing of a Web.
type Node struct {
	// Words are how the first fact that speaks of it writes it.
	Words string
	// Name says that it is a name, and Counts that it is an amount or a time.
	Name, Counts bool
	// Bridges are those that end at it, by their place in the Web.
	Bridges []int
}

// Bridge is one small fact of a Web, Facts[Fact].Small[Small], and the things it joins,
// each once and two at least.
type Bridge struct {
	Fact, Small int
	Ends        []End
}

// End is where a bridge ends: a thing, by its place in the Web, and its Part of the fact,
// see grammar.Place.
type End struct {
	Thing int
	Part  string
}

// Pages are the pages that tell of thing, each once, in the order of the facts.
func (w *Web) Pages(thing int) []string {
	var out []string
	for _, b := range w.Things[thing].Bridges {
		if p := w.Facts[w.Bridges[b].Fact].Page; !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// Web lays the facts of g out as things and bridges.
//
// A place of a small fact is the thing its head names, and every name in it is a thing
// too: "the Butter Network exploit" is an exploit and Butter Network, or what is told of
// the one would never lead to the other. What only points back, "it", is no thing, and a
// small fact that joins fewer than two is no bridge.
func (g *Graph) Web() *Web {
	w := &weaver{g: g, web: &Web{Facts: g.facts}, at: map[string]int{}, long: g.shortFor()}
	for i, f := range g.facts {
		for j, small := range f.Small {
			w.bridge(i, j, small)
		}
	}
	return w.web
}

// weaver is a Web as it is laid out.
type weaver struct {
	g   *Graph
	web *Web
	// at is where each thing stands by its key, and counts the amounts and times among them.
	at     map[string]int
	counts []counted
	// long is, of a short name, the long one it is short for, see shortFor.
	long map[string]string
}

// counted is an amount or a time, and the key of the thing it is.
type counted struct {
	place grammar.Place
	key   string
}

// spot is a place of a small fact as the thing it is.
type spot struct {
	Node
	key, part string
	counted   grammar.Place
}

// bridge adds the small fact j of fact i, where it joins two things.
func (w *weaver) bridge(i, j int, small grammar.Fact) {
	var spots []spot
	add := func(s spot) {
		if s.key != "" && !slices.ContainsFunc(spots, func(o spot) bool { return o.key == s.key }) {
			spots = append(spots, s)
		}
	}
	for _, p := range small.Places {
		switch {
		case p.Back:
		case p.When || len(p.Words) == 0:
			add(w.count(p))
		default:
			named, head := w.g.namesIn(p.Words), p.Words[p.Head]
			if !slices.ContainsFunc(named, func(run []grammar.Word) bool { return slices.Contains(run, head) }) {
				add(spot{key: root(key(head.Text)), part: p.Part, Node: Node{Words: head.Text}})
			}
			for _, run := range named {
				k := joinedKey(run)
				if long := w.long[k]; long != "" {
					k = long
				}
				add(spot{key: k, part: p.Part, Node: Node{Words: textOf(run), Name: true}})
			}
		}
	}
	if len(spots) < 2 {
		return
	}
	at, b := len(w.web.Bridges), Bridge{Fact: i, Small: j}
	for _, s := range spots {
		thing, had := w.at[s.key]
		if !had {
			thing = len(w.web.Things)
			w.at[s.key] = thing
			w.web.Things = append(w.web.Things, s.Node)
			if s.Counts {
				w.counts = append(w.counts, counted{s.counted, s.key})
			}
		}
		to := &w.web.Things[thing]
		to.Name = to.Name || s.Name
		to.Bridges = append(to.Bridges, at)
		b.Ends = append(b.Ends, End{thing, s.part})
	}
	w.web.Bridges = append(w.web.Bridges, b)
}

// count is a bare amount or a time as the thing it is: one the web has where both say one,
// "$2.8M" beside "$2.8 million", or else one of its own.
func (w *weaver) count(p grammar.Place) spot {
	words := textOf(slices.Concat(p.Amount, p.Words))
	s := spot{part: p.Part, counted: p, Node: Node{Words: words, Counts: true}}
	for _, c := range w.counts {
		if grammar.SamePlace(c.place, p, nil).Same >= sure {
			s.key = c.key
			return s
		}
	}
	// No word has the mark, so an amount is never taken for a name: 1inch.
	if k := key(words); k != "" {
		s.key = "#" + k
	}
	return s
}

// namesIn are the names in the words of a place, by the text and by what the other facts
// take each word for.
func (g *Graph) namesIn(words []grammar.Word) [][]grammar.Word {
	return runs(words, func(w grammar.Word) bool { return grammar.Weigh(w.Name, g.odds(key(w.Text))) >= named })
}

// clearly is how many times as many facts must have one long name as any other for a
// short one to be short for it. Allman is nobody where Kathleen and Nathan Allman are told of.
const clearly = 4

// shortFor is, of each name of one word, the longer one the facts mean by it: the one that
// has the word and that clearly more of them name than any other, two at least. One the
// facts name more often than that is a thing of its own, Ethereum beside the Ethereum
// Foundation.
func (g *Graph) shortFor() map[string]string {
	told, short, long := map[string]int{}, map[string]bool{}, map[string][]string{}
	for _, f := range g.facts {
		had := map[string]bool{}
		for _, small := range f.Small {
			for _, p := range small.Places {
				for _, run := range g.namesIn(p.Words) {
					k := joinedKey(run)
					if k == "" || had[k] {
						continue
					}
					had[k] = true
					told[k]++
					if len(run) == 1 {
						short[k] = true
						continue
					}
					for _, w := range run {
						if part := key(w.Text); part != "" && part != k && !slices.Contains(long[part], k) {
							long[part] = append(long[part], k)
						}
					}
				}
			}
		}
	}
	out := map[string]string{}
	for s := range short {
		all := long[s]
		if len(all) == 0 {
			continue
		}
		slices.SortFunc(all, func(a, b string) int { return cmp.Or(cmp.Compare(told[b], told[a]), cmp.Compare(a, b)) })
		if first := told[all[0]]; first >= 2 && first >= told[s] && (len(all) == 1 || first >= clearly*told[all[1]]) {
			out[s] = all[0]
		}
	}
	return out
}

// textOf is words as they are written, one space between two.
func textOf(words []grammar.Word) string {
	var all strings.Builder
	for i, w := range words {
		if i > 0 {
			all.WriteByte(' ')
		}
		all.WriteString(w.Text)
	}
	return all.String()
}
