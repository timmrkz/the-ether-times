package graph

import (
	"slices"
	"strings"
	"time"

	"ethertimes/internal/grammar"
)

// Gap is a question a story leaves open, made from what it tells and not by the language
// model.
type Gap struct {
	Asks string
	// From is the place, among the facts looked at, of the one it was made of.
	From int
	// Name is what a question for what a name stands for asks of, empty for every other.
	Name string
}

const (
	// gapWords is the most words such a question has: a longer one asks with so much
	// around it that no page says it so.
	gapWords = 12
	// often is how many times a story has to name a name before it is asked what it is.
	often = 2
	// surelyName is from where each word of a name has to be one, to ask what it is.
	surelyName = 0.8
)

// Gaps is what facts, those of one story, leave open: the places of its small facts
// that say too little, see grammar.Fact.Gaps, and the names in it that it never explains,
// but for those known says a reader knows. A gap another of the facts fills is none.
func Gaps(facts []Fact, day time.Time, known func(name string) bool) []Gap {
	var out []Gap
	seen := map[string]bool{}
	for i, f := range facts {
		over := map[string]bool{}
		for _, small := range f.Small {
			over[small.Act.Under] = true
		}
		for _, small := range f.Small {
			// Of "said that it moved" the gap is in what moved, never in who said it.
			if over[small.Act.Word] {
				continue
			}
			for _, gap := range small.Gaps(f.Words) {
				asks := grammar.Pose(f.Words, small, gap)
				if asks == "" || seen[asks] || len(strings.Fields(asks)) > gapWords {
					continue
				}
				seen[asks] = true
				question := Ask("", asks, day)
				if len(question.Nodes) == 0 || slices.ContainsFunc(facts, func(o Fact) bool { return Compare(question, o, nil).Is == Fills }) {
					continue
				}
				out = append(out, Gap{Asks: asks, From: i})
			}
		}
	}
	return append(out, unexplained(facts, known)...)
}

// unexplained asks for each name of facts what it is, where none of them says so
// and known does not know it.
func unexplained(facts []Fact, known func(name string) bool) []Gap {
	type named struct {
		name        string
		first, many int
	}
	var all []named
	told := map[string]bool{}
	for i, f := range facts {
		for _, small := range f.Small {
			if grammar.Lemma(small.Act.Word) != "be" {
				continue
			}
			for _, p := range small.Places {
				if p.On == grammar.Whole && p.Part == grammar.Doer {
					told[joined(p.Words)] = true
				}
			}
		}
		for _, t := range f.Things {
			name := surely(t)
			if name == "" {
				continue
			}
			at := slices.IndexFunc(all, func(n named) bool { return strings.EqualFold(n.name, name) })
			if at < 0 {
				all = append(all, named{name: name, first: i})
				at = len(all) - 1
			}
			all[at].many++
		}
	}
	var out []Gap
	for _, n := range all {
		// Emmer is Tom Emmer, whom the longer name asks for.
		if slices.ContainsFunc(all, func(o named) bool {
			return strings.Contains(" "+o.name+" ", " "+n.name+" ") && len(o.name) > len(n.name)
		}) {
			continue
		}
		if n.many < often || told[strings.ToLower(strings.ReplaceAll(n.name, " ", ""))] || known(n.name) {
			continue
		}
		out = append(out, Gap{Asks: "What is " + n.name + "?", From: n.first, Name: n.name})
	}
	return out
}

func joined(words []grammar.Word) string {
	var b strings.Builder
	for _, w := range words {
		b.WriteString(strings.ToLower(w.Text))
	}
	return b.String()
}

// surely is the name in t, empty where a word of it may be none, where it is an account
// or a ticker, which are asked for by what they stand for, and where it is too long or
// short to be one.
func surely(t grammar.Thing) string {
	var name []string
	for _, w := range t.Words {
		switch {
		case w.Name <= 0.5:
			continue
		case w.Name < surelyName || strings.ContainsAny(w.Text, "@$#%./"):
			return ""
		}
		name = append(name, w.Text)
	}
	if out := strings.Join(name, " "); len(name) <= 3 && len(out) >= 3 {
		return out
	}
	return ""
}
