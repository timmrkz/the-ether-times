package core

import (
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// label is what a word is for what happens in its line.
type label uint8

const (
	whoPart  label = iota // a word of whoever does it, before the last
	whoHead               // the last word of whoever does it
	act                   // what happens
	actDone               // what happens, told as done to somebody
	whatPart              // a word of what it is done to
	whatHead
	who2Part // the same of any other act of the line
	who2Head
	act2
	what2Part
	what2Head
	thingHead // any other thing, its place named by the small word before it
	thingPart
	rest
	link    // "to", "as"
	also    // "and", "or": what follows is one more of what stood before
	the     // "the", "his"
	helper  // "has", "will"
	mark    // "," and the like
	nLabels = int(iota)
)

// A state is a label and how far its line has got: nothing yet, who, the act, what it is done to.
const (
	stages  = 4
	nStates = nLabels * stages
)

func stageAfter(l label, at int) int {
	switch {
	case l == act || l == actDone:
		return 2
	case (l == whoHead || l == whatHead) && at == 0:
		return 1
	case l == whatHead && at == 2:
		return 3
	}
	return at
}

// after is the states that may follow a line that has got to each stage, a line having one act at the most.
var after = func() (out [stages][]int) {
	for at := range stages {
		for l := range label(nLabels) {
			if (l == act || l == actDone) && at >= 2 {
				continue
			}
			out[at] = append(out[at], int(l)*stages+stageAfter(l, at))
		}
	}
	return out
}()

// taught is what the teacher says each word of a line is, from how it hangs the words on each other. It is nil where the
// teacher has nothing sure to say: it takes a line for one that tells an act and finds nobody in it.
func taught(words []grammar.Hung) []label {
	root := slices.IndexFunc(words, func(w grammar.Hung) bool { return w.On < 0 })
	if root < 0 || len(words) < 4 {
		return nil
	}
	kids := make([][]int, len(words))
	for i, w := range words {
		if w.On >= 0 {
			kids[w.On] = append(kids[w.On], i)
		}
	}
	out, had := make([]label, len(words)), make([]bool, len(words))
	put := func(i int, l label) { out[i], had[i] = l, true }
	role := func(i int) string { r, _, _ := strings.Cut(words[i].As, ":"); return r }
	happens := words[root].Kind == "VERB"
	// A name is known by its last word, and the grammar hangs it on its first.
	thing := func(i int, part, head label) {
		put(i, head)
		for _, k := range slices.Backward(kids[i]) {
			if k > i && strings.HasPrefix(words[k].As, "flat") {
				put(i, part)
				put(k, head)
				break
			}
		}
	}
	small := func(i int) (label, bool) {
		switch a := role(i); {
		case a == "det" || words[i].As == "nmod:poss" && words[i].Kind == "PRON":
			return the, true
		case a == "aux" || a == "cop" || a == "expl":
			return helper, true
		case a == "cc":
			return also, true
		case a == "case" || a == "mark" || words[i].Kind == "PART" && a != "advmod":
			return link, true
		}
		return 0, false
	}
	var hang func(i int, part label, deep int)
	hang = func(i int, part label, deep int) {
		if deep > len(words) {
			return
		}
		for _, k := range kids[i] {
			a, main := role(k), i == root && happens
			passive := strings.Contains(words[k].As, "pass")
			next := thingPart
			switch l, ok := small(k); {
			case had[k]:
				next = part
			case a == "punct" || words[k].Kind == "PUNCT":
				put(k, mark)
				next = part
			case ok:
				put(k, l)
				next = part
			case (a == "nsubj" || a == "csubj") && main && passive, a == "obj" && main:
				thing(k, whatPart, whatHead)
				next = whatPart
			case (a == "nsubj" || a == "csubj") && main:
				thing(k, whoPart, whoHead)
				next = whoPart
			case (a == "nsubj" || a == "csubj") && !passive:
				thing(k, who2Part, who2Head)
				next = who2Part
			case a == "nsubj" || a == "csubj" || a == "obj":
				thing(k, what2Part, what2Head)
				next = what2Part
			case words[k].Kind == "VERB" && slices.Contains([]string{"conj", "ccomp", "xcomp", "advcl", "acl", "parataxis"}, a):
				put(k, act2)
			case slices.Contains([]string{"compound", "flat", "amod", "nummod"}, a) || a == "nmod" && !led(words, kids, k):
				put(k, part)
				next = part
			case slices.Contains([]string{"NOUN", "PROPN", "NUM", "SYM", "PRON"}, words[k].Kind):
				thing(k, thingPart, thingHead)
			default:
				put(k, rest)
			}
			hang(k, next, deep+1)
		}
	}
	if happens {
		put(root, act)
		if slices.ContainsFunc(kids[root], func(k int) bool { return words[k].As == "nsubj:pass" }) {
			put(root, actDone)
		}
	} else {
		thing(root, thingPart, thingHead)
	}
	hang(root, thingPart, 0)
	for i := range out {
		if !had[i] {
			out[i] = rest
		}
	}
	if happens && !slices.Contains(out, whoHead) && !slices.Contains(out, whatHead) {
		return nil
	}
	return out
}

// backs is how many other things stand between each thing that is one more of another and that one.
func backs(words []grammar.Hung, labels []label) (out []int) {
	for i, w := range words {
		if labels[i] != thingHead && labels[i] != thingPart || !strings.HasPrefix(w.As, "conj") {
			continue
		}
		n := 0
		for k := w.On + 1; k < i && n >= 0; k++ {
			switch {
			case isAct(labels[k]):
				n = -1
			case labels[k] == kind(labels[k]) && labels[k] < rest:
				n++
			}
		}
		if labels[w.On] != kind(labels[w.On]) {
			n-- // a name that goes on
		}
		if n >= 0 {
			out = append(out, n)
		}
	}
	return out
}

// leading is a small word right behind a thing. What it leads to is that thing's, "the price of gold", or the act's.
type leading struct {
	word   string
	acted  bool // an act stands before it
	things bool
}

// leadings is how the small words of a line lead on.
func leadings(words []grammar.Hung, labels []label) (out []leading) {
	acted := false
	for i, w := range words {
		acted = acted || isAct(labels[i])
		if i == 0 || w.On < i || labels[i] != link || kind(labels[i-1]) >= rest || isAct(labels[i-1]) {
			continue
		}
		to := words[w.On]
		out = append(out, leading{strings.ToLower(w.Text), acted, strings.HasPrefix(to.As, "nmod") && to.On < i})
	}
	return out
}

// led says a small word leads to the word at k.
func led(words []grammar.Hung, kids [][]int, k int) bool {
	return slices.ContainsFunc(kids[k], func(x int) bool {
		return x < k && strings.HasPrefix(words[x].As, "case") && !strings.EqualFold(words[x].Text, "'s")
	})
}
