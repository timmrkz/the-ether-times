package lens

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/grammar"
	"ethertimes/internal/weigh"
)

// What may be left out of a sentence and leaves one: the branches that say more of something. The
// act, who does it and to whom stay, and so does a "not".
var branches = []string{"obl", "nmod", "acl", "acl:relcl", "advcl", "advmod", "amod", "appos", "parataxis", "conj", "nmod:poss", "obl:npmod", "obl:tmod", "dep"}

// The hints a branch is weighed by: one for each kind, how bright it is against its sentence, how
// much of it was told, and how long it is.
const (
	shines = iota
	spent
	size
	kinds
)

// branch is a part of a sentence that hangs on one word and may go.
type branch struct {
	root  int
	words []int
	hints []float64
}

// onWord is how much light falls on each word of a sentence, and whether it was told.
type onWord func(spelled string) (light float64, told bool)

// branching is the branches of a sentence, the widest first.
func branching(s []grammar.Hung, on onWord) []branch {
	kids := make([][]int, len(s))
	for i, h := range s {
		if h.On >= 0 {
			kids[h.On] = append(kids[h.On], i)
		}
	}
	var under func(i int) []int
	under = func(i int) []int {
		out := []int{i}
		for _, k := range kids[i] {
			if k != i {
				out = append(out, under(k)...)
			}
		}
		return out
	}
	mean := func(words []int) (light, told float64) {
		n := 0.0
		for _, i := range words {
			x, was := on(s[i].Text)
			if s[i].Kind == "PUNCT" {
				continue
			}
			n++
			light += x
			if was {
				told++
			}
		}
		return light / max(1, n), told / max(1, n)
	}
	all := make([]int, len(s))
	for i := range s {
		all[i] = i
	}
	whole, _ := mean(all)
	var out []branch
	for i, h := range s {
		as, _, _ := strings.Cut(h.As, ":")
		kind := slices.Index(branches, h.As)
		if kind < 0 {
			kind = slices.Index(branches, as)
		}
		if kind < 0 || h.On < 0 || slices.Contains([]string{"not", "n't", "no", "never"}, strings.ToLower(h.Text)) {
			continue
		}
		b := branch{root: i, words: under(i), hints: make([]float64, kinds+len(branches))}
		light, told := mean(b.words)
		b.hints[shines] = light / (whole + 1e-9)
		b.hints[spent], b.hints[size] = told, float64(len(b.words))/10
		b.hints[kinds+kind] = 1
		out = append(out, b)
	}
	slices.SortStableFunc(out, func(a, b branch) int { return len(b.words) - len(a.words) })
	return out
}

// kept is which branches of the lines told the user's own sentences kept, for learning: a branch is
// kept where most of what it says is in what was sent.
func (w *Web) kept(line string, sent Lens, on onWord) []weigh.Case {
	s := grammar.Hang(line)
	var out []weigh.Case
	for _, b := range branching(s, on) {
		in, all := float32(0), float32(0)
		for _, i := range b.words {
			u, ok := w.space.Find(s[i].Text)
			if !ok || int(u) >= len(w.says) {
				continue
			}
			all += w.says[u]
			if sent[uint32(u)] > 0 {
				in += w.says[u]
			}
		}
		if all > 0 {
			out = append(out, weigh.Case{Hints: b.hints, Right: in > all/2})
		}
	}
	return out
}

// cutStart is what a branch is weighed by before anything was learned: what shines stays.
func cutStart() weigh.Start {
	of, spread := make([]float64, kinds+len(branches)), make([]float64, kinds+len(branches))
	for i := range spread {
		spread[i] = .4
	}
	of[shines], of[spent] = 1, -1
	return weigh.Start{Weights: weigh.Weights{Of: of}, Spread: spread, Pull: 6}
}

// cut is the sentence without the branches that are less likely than least to be told.
func cut(line string, on onWord, by weigh.Weights, least float64) string {
	s := grammar.Hang(line)
	if len(s) == 0 {
		return line
	}
	gone := make([]bool, len(s))
	for _, b := range branching(s, on) {
		if gone[b.root] || by.Chance(b.hints) >= least {
			continue
		}
		for _, i := range b.words {
			gone[i] = true
		}
	}
	var out strings.Builder
	end := 0
	for i, h := range s {
		if gone[i] {
			continue
		}
		mark := len(h.Text) == 1 && strings.Contains(",;:", h.Text)
		// A mark between two parts of which one is gone joins nothing.
		if mark && (i+1 >= len(s) || i == 0 || gone[i-1] || gone[i+1] || out.Len() == 0) {
			continue
		}
		stop := strings.ContainsRune(".!?,;:%)'’", rune(h.Text[0])) || strings.HasPrefix(h.Text, "n'")
		if out.Len() > 0 && !stop && (h.From > end || gone[i-1]) {
			out.WriteByte(' ')
		}
		out.WriteString(line[h.From:h.To])
		end = h.To
	}
	said := strings.TrimSpace(out.String())
	r, n := utf8.DecodeRuneInString(said)
	if said == "" {
		return ""
	}
	said = string(unicode.ToUpper(r)) + said[n:]
	if last := said[len(said)-1]; !strings.ContainsRune(".!?", rune(last)) {
		said += "."
	}
	return said
}

// on is the light of lens on a word, where told were told before.
func (w *Web) on(lens Lens, told map[uint32]bool) onWord {
	return func(spelled string) (float64, bool) {
		u, ok := w.space.Find(spelled)
		if !ok || int(u) >= len(w.says) {
			return 0, false
		}
		x := float64(lens[uint32(u)]) + .1
		return x * float64(w.says[u]), told[uint32(u)]
	}
}
