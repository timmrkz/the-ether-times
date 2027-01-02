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
	for k := range words {
		w := &words[k]
		// "The gap has collapsed" is done to nobody: with no "was" nothing is.
		if w.As == "nsubj:pass" && w.On >= 0 && !slices.ContainsFunc(kids[w.On], func(x int) bool { return words[x].As == "aux:pass" }) {
			w.As = "nsubj"
		}
		// "Bitcoin worth $30 billion moved" is about Bitcoin, and not about a worth.
		if strings.EqualFold(w.Text, "worth") && strings.HasPrefix(w.As, "nsubj") && k > 0 && words[k-1].On == k && strings.Contains(" NOUN PROPN ", " "+words[k-1].Kind+" ") {
			words[k-1].On, words[k-1].As = w.On, w.As
			w.On, w.As = k-1, "acl"
			for _, x := range kids[k] {
				if x < k-1 {
					words[x].On = k - 1
				}
			}
		}
	}
	// In "14 attacks, and three bridges lost $5 million" the bridges lost it.
	for k := range words {
		var who []int
		for _, x := range kids[k] {
			if strings.HasPrefix(words[x].As, "nsubj") && x < k {
				who = append(who, x)
			}
			for _, y := range kids[x] {
				if strings.HasPrefix(words[x].As, "nsubj") && y < k && words[y].As == "conj" && len(kids[y]) > 1 && words[kids[y][0]].Text == "," && words[kids[y][1]].As == "cc" &&
					!slices.ContainsFunc(kids[x], func(z int) bool { return z != y && words[z].As == "conj" }) && words[x].On == k {
					who = append(who, y)
				}
			}
		}
		if len(who) == 2 && words[k].Kind == "VERB" {
			words[who[1]].On, words[who[1]].As = k, words[who[0]].As
			words[who[0]].On, words[who[0]].As = k, "parataxis"
		}
	}
	kids = kidsOf(words)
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
