package lens

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/grammar"
)

// A headline Writes Every Word Large, and the grammar takes it for one long name. So memory writes it again the way
// plain sentences write each word, with no list of names: a word is large where they have it large.

// cases is how plain sentences write words within them.
type cases struct {
	// seen is how often a word stands small and how often large, and by the same beside one other word.
	seen map[string][2]float64
	by   map[[2]string][2]float64
}

// bare is a word without its marks and its "'s", and where it stands in the whole.
func bare(word string) (from, to int) {
	text := strings.TrimRightFunc(word, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	to = len(text)
	for _, end := range []string{"'s", "’s"} {
		if strings.HasSuffix(text, end) {
			to -= len(end)
		}
	}
	return len(word) - len(strings.TrimLeftFunc(word, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })), to
}

// core is that word, small, and whether it stood large.
func (c cases) core(word string) (key string, large, ok bool) {
	from, to := bare(word)
	if from >= to {
		return "", false, false
	}
	r, _ := utf8.DecodeRuneInString(word[from:to])
	return strings.ToLower(word[from:to]), unicode.IsUpper(r), unicode.IsLetter(r)
}

// titled says words are written like a headline: nearly all of them large that stand small elsewhere.
func (c cases) titled(words []string) bool {
	small, large := 0, 0
	for _, w := range words[min(1, len(words)):] {
		key, big, ok := c.core(w)
		if by := c.seen[key]; !ok || len(key) < 4 || by[0] <= by[1] {
			continue
		}
		small++
		if big {
			large++
		}
	}
	return large >= 2 && 10*large >= 7*small
}

// learnCases reads how the lines that are no headlines write their words.
func learnCases(texts []string) cases {
	c := cases{seen: map[string][2]float64{}, by: map[[2]string][2]float64{}}
	add := func(by [2]float64, large bool) [2]float64 {
		if large {
			by[1]++
		} else {
			by[0]++
		}
		return by
	}
	var plain, titles [][]string
	for _, text := range texts {
		words := strings.Fields(text)
		if len(words) > 1 && ends(text) { // a line with its mark is hardly ever a headline
			plain = append(plain, words)
			for _, w := range words[1:] {
				if key, large, ok := c.core(w); ok {
					c.seen[key] = add(c.seen[key], large)
				}
			}
		} else {
			titles = append(titles, words)
		}
	}
	// Beside which words it stands how is kept for those alone that stand both ways and are in a headline.
	both := map[string]bool{}
	for _, words := range titles {
		if c.titled(words) {
			for _, w := range words {
				if key, _, ok := c.core(w); ok && c.seen[key][0] > 0 && c.seen[key][1] > 0 {
					both[key] = true
				}
			}
		}
	}
	for _, words := range plain {
		for i := 1; i < len(words); i++ {
			key, large, ok := c.core(words[i])
			if !ok || !both[key] {
				continue
			}
			for _, at := range c.beside(words, i) {
				c.by[at] = add(c.by[at], large)
			}
		}
	}
	return c
}

// beside is the word at i with the one before it and the one after.
func (c cases) beside(words []string, i int) [][2]string {
	key, _, _ := c.core(words[i])
	out := [][2]string{}
	if before, _, _ := c.core(words[i-1]); before != "" {
		out = append(out, [2]string{before, key + " "})
	}
	if i+1 < len(words) {
		if after, _, _ := c.core(words[i+1]); after != "" {
			out = append(out, [2]string{key + " ", after})
		}
	}
	return out
}

// plain is text with its words as plain sentences write them, if it is a headline.
func (c cases) plain(text string) string {
	words := strings.Fields(text)
	if !c.titled(words) {
		return text
	}
	out := append([]string{}, words...)
	for i, w := range words {
		key, large, ok := c.core(w)
		from, to := bare(w)
		if i == 0 || !ok || !large || strings.ToUpper(w[from:to]) == w[from:to] && to-from > 1 {
			continue
		}
		by := c.seen[key]
		if near := c.near(words, i); near[0]+near[1] > 0 {
			by = near
		}
		if by[0] > by[1] {
			out[i] = w[:from] + key + w[to:]
		}
	}
	return strings.Join(out, " ")
}

// near is how the word at i stands beside the two it stands beside here.
func (c cases) near(words []string, i int) (out [2]float64) {
	for _, at := range c.beside(words, i) {
		by := c.by[at]
		out[0], out[1] = out[0]+by[0], out[1]+by[1]
	}
	return out
}

// recast is a headline with the small word it leaves out of its act: "Vaultco hacked" was hacked, and "Vaultco to close" will
// close. It is none where the headline says its act whole.
func (f *Forms) recast(words []grammar.Hung) string {
	n := len(words)
	act := slices.IndexFunc(words, func(w grammar.Hung) bool { return w.On < 0 })
	if act <= 0 || words[act].Kind != "VERB" || strings.Contains(".?!", words[n-1].Text) {
		return ""
	}
	kids := kidsOf(words)[act]
	who := slices.IndexFunc(kids, func(x int) bool { return strings.HasPrefix(words[x].As, "nsubj") && x < act })
	if who < 0 || slices.ContainsFunc(kids, func(x int) bool { return strings.HasPrefix(words[x].As, "aux") }) {
		return ""
	}
	at, small := act, ""
	key := strings.ToLower(words[act].Text)
	switch {
	case words[act-1].As == "mark" && words[act-1].On == act && strings.EqualFold(words[act-1].Text, "to"):
		at, small = act-1, "will"
	case f.passive(key) > .5 && !slices.ContainsFunc(kids, func(x int) bool { return core(words[x].As) }):
		small = "was"
		if x := words[kids[who]]; x.Kind == "NOUN" && strings.HasSuffix(x.Text, "s") {
			small = "were"
		}
	default:
		return ""
	}
	var out []string
	for i, w := range words {
		if i == at {
			out = append(out, small)
			if small == "will" {
				continue
			}
		}
		out = append(out, w.Text)
	}
	return lined(out)
}

// acted is a line hung on the act in it that the grammar took for a thing, "Zenbank scraps bonuses" and "Zenbank plans to
// move", and nil where it has none. Which words are acts is what the kept lines say. It is hung the way it would be with an
// act nobody mistakes in its place.
func (f *Forms) acted(words []grammar.Hung) []grammar.Hung {
	kids := kidsOf(words)
	if slices.ContainsFunc(words, func(w grammar.Hung) bool { return w.On < 0 && w.Kind == "VERB" }) && !slices.ContainsFunc(words, func(w grammar.Hung) bool {
		return w.Kind != "VERB" && strings.HasPrefix(w.As, "nsubj") && f.does(w.Text)
	}) {
		return nil
	}
	for k := 1; k+1 < len(words); k++ {
		if words[k].Kind == "VERB" && len(kids[k]) > 0 || !f.does(words[k].Text) || strings.Contains(" NUM SYM PUNCT DET ADP ", " "+words[k-1].Kind+" ") {
			continue
		}
		clear := "sees"
		if strings.EqualFold(words[k+1].Text, "to") && words[k+1].As == "mark" {
			clear = "wants"
		}
		var text []string
		for i, w := range words {
			if i == k {
				w.Text = clear
			}
			text = append(text, w.Text)
		}
		line := strings.TrimSuffix(lined(slices.DeleteFunc(text, func(w string) bool { return w == "." })), ".")
		if words[len(words)-1].Text == "." {
			line += "."
		}
		out := mended(grammar.Hang(line))
		if len(out) != len(words) || out[k].On >= 0 || out[k].Text != clear {
			continue
		}
		who, what := false, false
		for _, w := range out {
			who = who || w.On == k && strings.HasPrefix(w.As, "nsubj")
			what = what || w.On == k && (w.As == "obj" || w.As == "xcomp")
		}
		if who && what {
			for i := range out {
				out[i].Text = words[i].Text
			}
			return out
		}
	}
	return nil
}

// does says the word is one that somebody does in most of the kept lines that have it, in any of its endings: who scraps
// something has mostly "scrapped" it.
func (f *Forms) does(word string) bool {
	key := strings.ToLower(word)
	stem, ok := strings.CutSuffix(key, "s")
	if !ok || len(stem) < 3 {
		return false
	}
	of := f.of[key] + f.of[stem]
	for _, done := range []string{"ed", "d", stem[len(stem)-1:] + "ed"} {
		of += f.of[stem+done]
	}
	return of >= 3 && of > f.things[key]
}
