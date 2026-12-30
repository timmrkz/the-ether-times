package graph

import (
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// everywhere is one in how many facts name what tells nothing apart, and fewFacts how
// many may name it before that says anything. Of 4,090 facts of December 2026 one in 8
// names Ethereum, one in 22 ETH, and one in 50 Aave, the most of any app.
const everywhere, fewFacts = 30, 20

// Whom says that the question asks names whom it is about, so that it means the same
// asked of another day's news. "How much was stolen?" doesn't, and three kinds of names
// don't say it either: one that stands in the place asked for, the ETH of "how much ETH",
// one that is a kind of thing since the facts know several, L2s and DAOs, and one that is
// named everywhere. Where a name is wrongly left out, "circles" for Circle, all that costs
// is the look a question takes that nobody asked before.
func (g *Graph) Whom(asks Fact) bool {
	most := max(fewFacts, len(g.facts)/everywhere)
	return slices.ContainsFunc(asks.Nodes, func(node string) bool {
		if asks.Asks != nil && slices.ContainsFunc(asks.Asks.Places, func(p grammar.Place) bool {
			return p.Asked != "" && spelledOf(p.Words).has(node)
		}) {
			return false
		}
		one, several := strings.CutSuffix(node, "s")
		if several && len(g.saying[one]) > 0 || len(g.saying[node+"s"]) > 0 {
			return false
		}
		return len(g.naming(node, asks.said)) <= most
	})
}

// Told is how many facts name name.
func (g *Graph) Told(name string) int {
	return len(g.naming(strings.ToLower(strings.ReplaceAll(name, " ", "")), spelled{}))
}
