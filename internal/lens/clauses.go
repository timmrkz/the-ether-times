package lens

import (
	"maps"
	"slices"
	"strings"
)

// What an act was done for, when and with what it came is often an act of its own, "after thieves took 12 coins", "to pay
// agents", "cutting its debt". It is asked like anything else, and answered the way a line is, by its own questions. Where
// it says when alone something holds, "only when they sell", or which ones, "firms that lack a licence", a line without it
// says something else, so it is told or the line is not.

// leaders are the small words such an act is told behind. One behind "if" is no news, and one behind "while" a line of its own.
var leaders = map[string]bool{"to": true, "after": true, "as": true, "so": true, "when": true, "because": true, "since": true, "before": true, "until": true}

// needsWho are those of them that say nothing without who did it, "so recovering the key".
var needsWho = map[string]bool{"so": true, "as": true, "because": true, "until": true}

// relative are the words that go on about the thing before them.
var relative = map[string]bool{"that": true, "who": true, "which": true}

// leader is the words the act at k is told behind, and false where it is told in no way that can be said again.
func (l *hung) leader(k int) (words []string, ok bool) {
	for _, x := range l.kids[k] {
		if x >= k || l.words[x].As != "mark" && l.words[x].As != "advmod" && l.words[x].As != "case" {
			continue
		}
		switch {
		case leaders[l.keys[x]] && len(words) == 0:
			words = []string{l.keys[x]}
			if x > 0 && l.keys[x-1] == "only" {
				words = []string{"only", l.keys[x]}
			}
		case l.words[x].As == "mark":
			return nil, false
		}
	}
	if len(words) == 0 && strings.HasSuffix(l.keys[k], "ing") && k > 0 && l.words[k-1].Text == "," {
		words = []string{","}
	}
	return words, len(words) > 0
}

// clauses is the questions the act of w opens that another act answers, each by the brightest line that has one.
func (s *speaker) clauses(w *word, light float64) []question {
	if w.slot == "advcl" {
		return nil // one that hangs on one that hangs on the act is a line of its own
	}
	best := map[string]question{}
	lit := map[string]float64{}
	for _, at := range w.h.in {
		l := &s.lines[at.line]
		for _, x := range l.kids[at.at] {
			if l.words[x].As != "advcl" || l.words[x].Kind != "VERB" || x < at.at {
				continue
			}
			by, ok := l.leader(x)
			if name := strings.Join(by, " "); ok && l.light > lit[name] {
				bright := 0.0
				for _, y := range l.kids[x] {
					bright = max(bright, s.lit(l.keys[y]))
				}
				lit[name] = l.light
				best[name] = question{slot: "advcl", of: w, answer: l.keys[x], light: light * max(bright, s.lit(l.keys[x])), off: float64(x - at.at), at: []standing{{at.line, x}}, must: by[0] == "only"}
			}
		}
	}
	var out []question
	for _, name := range slices.Sorted(maps.Keys(best)) {
		q := best[name]
		if s.bare && !q.must {
			continue
		}
		if q.must {
			q.light = max(s.faint, q.light)
		}
		out = append(out, q)
	}
	return out
}

// told is the act that answers q, in the form it is mostly told in, and nil where it can't be told whole.
func (s *speaker) told(q question) *word {
	l := &s.lines[q.at[0].line]
	k := q.at[0].at
	var by []string
	who := ""
	for _, x := range l.kids[k] {
		if strings.HasPrefix(l.words[x].As, "nsubj") {
			who = l.keys[x]
			if l.stands(x) && !(q.slot == "acl:relcl" && relative[who]) {
				return nil // "after they sold" says who in another line
			}
		}
	}
	if q.slot == "acl:relcl" {
		by = []string{who}
	} else {
		by, _ = l.leader(k)
		if slices.ContainsFunc(l.kids[k], l.denies) || who == "" && needsWho[by[len(by)-1]] {
			return nil
		}
	}
	sub := s.happened(q.at)
	led := who == "" || relative[who]
	act, form, x := s.shape(sub, led)
	if x == 0 && who == "" {
		act, form, x = s.asItStands(q.at[0], true)
	}
	if x == 0 {
		return nil
	}
	return &word{key: act, slot: q.slot, at: q.at, off: q.off, h: &sub, form: form, by: by}
}

// sortsOut says the act at k says which ones the thing it hangs on is: "firms that lack a licence", with no comma.
func (l *hung) sortsOut(k int) bool {
	on := l.words[k].On
	if on < 0 || on > k || !strings.HasPrefix(l.words[k].As, "acl") || l.words[on].Kind == "VERB" {
		return false
	}
	return slices.ContainsFunc(l.kids[k], func(x int) bool { return x < k && relative[l.keys[x]] }) &&
		!slices.ContainsFunc(l.keys[on:k], func(key string) bool { return key == "," || key == "—" || key == "(" })
}
