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
		// "Coins were due to expire" and "were set to" say what is still to come, so the "were" is not of the act.
		if (w.As == "aux:pass" || w.As == "cop") && w.On > k && slices.ContainsFunc(kids[w.On], func(x int) bool {
			return x > k && words[x].As == "mark" && (strings.EqualFold(words[x].Text, "to") || strings.EqualFold(words[x].Text, "due"))
		}) {
			w.As = "dep"
		}
		// The "up" of "woke up" is of the act, and "scraps a fund after a deal" scraps no deal.
		if w.As == "compound" && w.Kind == "ADP" && w.On == k-1 && words[k-1].Kind == "VERB" {
			w.As = "compound:prt"
		}
		if w.As == "obj" && w.On >= 0 && w.On < k && words[w.On].Kind == "VERB" && slices.ContainsFunc(kids[k], func(x int) bool { return x < k && words[x].As == "case" && words[x].Kind == "ADP" }) {
			w.As = "obl"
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
	// "On December 18, 2026, Vaultco was robbed" is about Vaultco, that day, and not about one on a December.
	for k := range words {
		on := words[k].On
		who := strings.HasPrefix(words[k].As, "nsubj")
		if !who && (words[k].As != "obl" || on < k || slices.ContainsFunc(kids[on], func(x int) bool { return strings.HasPrefix(words[x].As, "nsubj") })) || on < k || len(kids[k]) < 2 || words[kids[k][0]].As != "case" {
			continue
		}
		small, when := kids[k][0], kids[k][1]
		last := when
		for x := when + 1; x < k; x++ {
			if under(words, x, when) {
				last = x
			}
		}
		if last > when && last+1 < k && words[when].Kind != "PUNCT" && words[when].As != "det" && (words[last].Text == "," || words[last+1].Text == ",") {
			words[small].On = when
			words[when].On, words[when].As = on, "obl"
			if !who {
				words[k].As = "nsubj"
				if slices.ContainsFunc(kids[on], func(x int) bool { return words[x].As == "aux:pass" }) {
					words[k].As = "nsubj:pass"
				}
			}
		}
	}
	kids = kidsOf(words)
	// In "supply falls as Vaultco adds 40 wallets" it falls while Vaultco adds them, and not "as Vaultco".
	for k := 1; k+1 < len(words); k++ {
		as, who, act := &words[k-1], &words[k], &words[k+1]
		if strings.EqualFold(as.Text, "as") && as.As == "case" && as.On == k && (who.As == "nmod" || who.As == "obl") && who.On >= 0 && who.On < k-1 && act.Kind == "VERB" && act.On >= 0 && act.On < k-1 &&
			!strings.HasSuffix(act.Text, "ing") && !slices.ContainsFunc(kids[k+1], func(x int) bool {
			return words[x].As == "cc" || strings.HasPrefix(words[x].As, "nsubj") || words[x].As == "aux:pass"
		}) &&
			slices.ContainsFunc(kids[k+1], func(x int) bool { return words[x].As == "obj" }) {
			as.On, as.As = k+1, "mark"
			who.On, who.As = k+1, "nsubj"
			act.As = "advcl"
		}
	}
	kids = kidsOf(words)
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
	stated(words, kids, root)
	kids = kidsOf(words)
	root = slices.IndexFunc(words, func(w grammar.Hung) bool { return w.On < 0 })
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
		if act < 0 && !led(k) && !strings.HasSuffix(words[k].Text, "ing") && slices.ContainsFunc(kids[k], func(x int) bool { return words[x].As == "obj" }) {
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

// stated puts right what is said of somebody with "is", or by an act that has who did it before it, where the grammar hung it
// beside: "a trader who bought coins is down $9" is about the trader, and "the buyer bought coins" is no part of a "the".
func stated(words []grammar.Hung, kids [][]int, root int) {
	has := func(k int, as string) bool {
		return slices.ContainsFunc(kids[k], func(x int) bool { return words[x].As == as })
	}
	if root < 0 || words[root].Kind == "VERB" || has(root, "cop") || has(root, "nsubj") {
		root = -1
	}
	for k := range words {
		on := words[k].On
		switch {
		case on < 0:
		case words[k].As == "obl" && has(k, "cop") && has(k, "cc"):
			words[k].As = "conj"
		case root < 0 || on != root && words[on].On != root:
		case words[k].As == "obl" && has(k, "cop") && words[on].As == "acl" && strings.Contains(" NOUN PROPN ", " "+words[root].Kind+" "):
			words[k].On, words[k].As = -1, "root"
			words[root].On, words[root].As = k, "nsubj"
			return
		case words[k].As == "acl" && words[k].Kind == "VERB" && strings.Contains(" DET SYM ", " "+words[root].Kind+" "):
			who := slices.IndexFunc(kids[k], func(x int) bool {
				return words[x].As == "nsubj" && x < k && strings.Contains(" NOUN PROPN ", " "+words[x].Kind+" ")
			})
			if who < 0 {
				continue
			}
			words[k].On, words[k].As = -1, "root"
			words[root].On, words[root].As = kids[k][who], "det"
			if words[root].Kind == "SYM" {
				words[root].As = "nmod"
			}
			return
		}
	}
}

// under says the word at k hangs on the one at on, by itself or by others.
func under(words []grammar.Hung, k, on int) bool {
	for n := 0; k >= 0 && n < len(words); k, n = words[k].On, n+1 {
		if k == on {
			return true
		}
	}
	return false
}
