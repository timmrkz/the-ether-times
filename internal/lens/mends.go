package lens

import (
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// mended is words with two things put right that the grammar often takes wrongly. A whole sentence has an act, so where it
// hangs on a thing, "funds recorded $3 million" or "firms that bought shares face a loss", the act that stands there is
// what it hangs on. And what is said of a thing behind a comma, with no small word, is what that thing is.
func mended(words []grammar.Hung) []grammar.Hung {
	n := len(words)
	if n == 0 {
		return words
	}
	kids := kidsOf(words)
	for k := range words {
		if w := &words[k]; w.As == "nmod" && w.Kind == "NOUN" && w.On < k && len(kids[k]) > 1 && words[kids[k][0]].Text == "," && words[kids[k][1]].As == "det" && words[w.On].Kind != "VERB" &&
			!slices.ContainsFunc(kids[k], func(x int) bool { return words[x].As == "case" || words[x].As == "cc" }) {
			w.As = "appos"
		}
	}
	// "End-2026 target" is a target and no end.
	for k := range words {
		of := words[k].On
		if words[k].As != "conj" || of < 0 || of+2 >= k || words[of+1].Text != "-" || words[of+1].On != k || slices.ContainsFunc(kids[k], func(x int) bool { return words[x].As == "cc" || words[x].Text == "," }) {
			continue
		}
		words[k].On, words[k].As = words[of].On, words[of].As
		for _, x := range kids[of] {
			if x != k {
				words[x].On = k
			}
		}
		words[of].On, words[of].As = k, "compound"
	}
	kids = kidsOf(words)
	root := slices.IndexFunc(words, func(w grammar.Hung) bool { return w.On < 0 })
	if root < 0 || words[n-1].Text != "." || !strings.Contains(" NOUN PROPN ", " "+words[root].Kind+" ") || slices.ContainsFunc(kids[root], func(x int) bool { return words[x].As == "cop" || strings.HasPrefix(words[x].As, "nsubj") }) {
		return words
	}
	led := func(k int) bool {
		return slices.ContainsFunc(kids[k], func(x int) bool {
			return slices.Contains([]string{"that", "which", "who", "to"}, strings.ToLower(words[x].Text)) && x < k
		})
	}
	act, who := -1, root
	for k := range words {
		if words[k].As != "acl" || words[k].Kind != "VERB" {
			continue
		}
		of := words[k].On
		if of != root && !(words[of].As == "conj" && words[of].On == root) {
			continue
		}
		who = of
		for _, x := range kids[k] {
			if x > k && words[x].As == "conj" && words[x].Kind == "VERB" && !led(x) && !slices.ContainsFunc(kids[x], func(y int) bool { return words[y].As == "cc" }) {
				act = x // "firms that bought shares face a loss", "money locked in banks halved"
			}
		}
		if act < 0 && !led(k) && strings.HasSuffix(words[k].Text, "ed") && slices.ContainsFunc(kids[k], func(x int) bool { return words[x].As == "obj" }) {
			act = k
		}
		break
	}
	if act < 0 {
		return words
	}
	words[act].On, words[act].As = -1, "root"
	words[who].On, words[who].As = act, "nsubj"
	if who != root {
		words[root].On, words[root].As = who, "compound" // "spot" of "spot funds"
	}
	return words
}
