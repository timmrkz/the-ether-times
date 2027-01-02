package lens

import (
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// A line is told with less than the lines it comes from say, and most that is left out is not missed. What is missed hangs
// on a word that is told and can't stand without it: the "of" of "ahead of the field", the "been" of "had been ruled", the
// "and November" of "between January and November". So a told line is laid over the line it has the most words of, and
// what was left out there is looked at.

// mostly is how much of a told line another has to have to be the one it is looked at beside.
const mostly = .7

// holed says o lost a word it can't stand without.
func (s *speaker) holed(o own) bool {
	told := grammar.Words(lined(slices.Clone(o.words)))
	told = slices.DeleteFunc(told, func(w string) bool { return w == "." || w == "," })
	var best []int
	var of standing
	for _, in := range o.in {
		if at := s.lines[in.line].under(told); len(at) > len(best) {
			best, of = at, in
		}
	}
	if float64(len(best)) < mostly*float64(len(told)) {
		return false
	}
	words := map[string]bool{}
	for _, w := range told {
		words[strings.ToLower(w)] = true
	}
	return s.lines[of.line].misses(best, of.at, words, s.forms)
}

// under is where words stand in l: as many as can in the order they are told in, and the others wherever they do.
func (l *hung) under(words []string) []int {
	n, m := len(words), len(l.keys)
	most := make([][]int, n+1)
	for i := range most {
		most[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if strings.ToLower(words[i]) == l.keys[j] {
				most[i][j] = most[i+1][j+1] + 1
			} else {
				most[i][j] = max(most[i+1][j], most[i][j+1])
			}
		}
	}
	var at []int
	var left []string
	i := 0
	for j := 0; i < n && j < m; {
		switch {
		case strings.ToLower(words[i]) == l.keys[j] && most[i][j] == most[i+1][j+1]+1:
			at = append(at, j)
			i++
			j++
		case most[i+1][j] >= most[i][j+1]:
			left = append(left, words[i])
			i++
		default:
			j++
		}
	}
	for _, w := range append(left, words[i:]...) {
		for j, key := range l.keys {
			if key == strings.ToLower(w) && !slices.Contains(at, j) {
				at = append(at, j)
				break
			}
		}
	}
	return at
}

// misses says l told with only its words at at, for what happened at act, has a hole. said are all the words told.
func (l *hung) misses(at []int, act int, said map[string]bool, f *Forms) bool {
	on := func(k int) bool { return slices.Contains(at, k) || l.within[k] }
	if !on(act) {
		return false
	}
	// Whose object stands before it, "the interest the vault earned", and "where the money went".
	if as := l.words[act].As; as == "acl:relcl" || as == "acl" {
		if !slices.ContainsFunc(l.kids[act], func(x int) bool { return completes(l.words[x].As) && on(x) }) && f.takes(l.keys[act]) > .3 {
			return true
		}
	}
	return slices.ContainsFunc(at, func(k int) bool {
		// "Drops after 3 billion tokens" misses what was done to them, "are minted".
		if of := l.words[k].On; strings.HasPrefix(l.words[k].As, "nsubj") && of != act && l.words[of].Kind == "VERB" && !on(of) && !said[l.keys[of]] {
			return true
		}
		return l.lost(k, on, said)
	})
}

// leads are words that open a question or hang a line on another.
var leads = map[string]bool{"where": true, "how": true, "why": true, "what": true, "whether": true}

// lost says a word on the one at k is not told, and missed.
func (l *hung) lost(k int, on func(int) bool, said map[string]bool) bool {
	last, done := -1, slices.ContainsFunc(l.kids[k], func(x int) bool { return l.words[x].As == "aux:pass" || core(l.words[x].As) && on(x) })
	for _, x := range l.kids[k] {
		as := l.words[x].As
		if on(x) {
			if as == "conj" {
				last = x
			}
			continue
		}
		switch {
		case as == "case" || as == "aux:pass" || as == "cop" || l.denies(x) || leads[l.keys[x]] && x < k:
			return true
		case !done && !said[l.keys[x]] && core(as):
			return true // "should have", "says reserves", "could be delayed"
		case as == "mark" && l.keys[x] == "to" && x < k && slices.ContainsFunc(l.kids[k], func(y int) bool {
			return y < x && on(y) && strings.Contains(" aux aux:pass cop ", " "+l.words[y].As+" ")
		}):
			return true // "coins were due to expire" is not "coins were expire"
		case as == "conj" && slices.ContainsFunc(l.kids[k], func(y int) bool { return l.keys[y] == "between" && on(y) }):
			return true
		case as == "advmod" && strings.Contains(" below above under over ", " "+l.keys[x]+" ") && x < k:
			return true // "fell below $45" is not "fell $45"
		case l.words[k].Kind == "VERB" && strings.HasSuffix(l.keys[k], "ing") && strings.HasPrefix(as, "obl") && !slices.ContainsFunc(l.kids[k], func(y int) bool { return completes(l.words[y].As) && on(y) }):
			return true // "showed it trading"
		case as == "amod" && said["than"], as == "advcl" && l.words[k].Kind == "NOUN":
			return true // "a model than the old one", "exactly two days"
		case as == "amod" && strings.Contains(" first second third last only next ", " "+l.keys[x]+" "):
			return true
		}
	}
	for x := k + 1; x < last; x++ {
		if l.words[x].As == "cc" && on(x) {
			return false
		}
	}
	return last >= 0
}
