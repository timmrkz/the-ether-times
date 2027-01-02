package lens

import (
	"slices"
	"strings"
)

// Two things that happened are one line where they share somebody or something. What they share has to be the same
// one: a name is the same wherever it stands, and "the protocol" only where the two lines are connected.

// How a line goes on to the other.
const (
	byAnd   = "and"
	byWho   = "who"
	byWhich = "which"
)

// ending is the way the act at k is told, by what stands before it and how it ends, so that two acts side by side can
// be told alike: "rose and fell", never "rose and falls".
func (l *hung) ending(k int) string {
	helped := ""
	for _, x := range l.kids[k] {
		if strings.HasPrefix(l.words[x].As, "aux") || l.words[x].As == "cop" {
			helped = l.keys[x] + " "
			break
		}
	}
	key := l.keys[k]
	for _, end := range []string{"ing", "ed", "s"} {
		if strings.HasSuffix(key, end) {
			return helped + end
		}
	}
	return helped + "-"
}

// whom counts how often each thing is gone on about with "who" and with "which", right after it.
func whom(texts []string) map[string][2]float64 {
	out := map[string][2]float64{}
	for _, text := range texts {
		words := strings.Fields(strings.ToLower(text))
		for i := 1; i < len(words); i++ {
			if at := slices.Index([]string{byWho, byWhich}, words[i]); at >= 0 && spoken(strings.Trim(words[i-1], ",")) {
				key := strings.Trim(words[i-1], ",.;:()\"“”")
				by := out[key]
				by[at]++
				out[key] = by
			}
		}
	}
	return out
}

// goes says two such endings stand side by side at least nearly as often as they would by chance.
func (f *Forms) goes(a, b string) bool {
	if a == b {
		return true
	}
	if f.beside[[2]string{a, b}] < 3 {
		return false
	}
	all, left, right := 0.0, 0.0, 0.0
	for k, x := range f.beside {
		all += x
		if k[0] == a {
			left += x
		}
		if k[1] == b {
			right += x
		}
	}
	return f.beside[[2]string{a, b}] > .8*left*right/max(all, 1)
}

// surely is the share of one of who and which over which a thing is gone on about with it.
const surely = .7

// whoOr is who or which, by how things like the head are gone on about, or nothing where that is not known.
func (f *Forms) whoOr(key string) string {
	by := f.whom[key]
	switch all := by[0] + by[1]; {
	case all == 0:
		return ""
	case by[0] > surely*all:
		return byWho
	case by[1] > surely*all:
		return byWhich
	}
	return ""
}

// one is a thing in a line: its words, and the places it was read at.
type one struct {
	words []string
	at    []standing
}

// named says it is called by a name.
func (s *speaker) named(o one) bool {
	return len(o.at) > 0 && !slices.ContainsFunc(o.at, func(a standing) bool { return s.lines[a.line].words[a.at].Kind != "PROPN" })
}

// same says a and b are one thing: one name ends with the other, or both are "the" same thing in lines that are connected.
func (s *speaker) same(a, b one) bool {
	if len(a.words) == 0 || len(b.words) == 0 {
		return false
	}
	x, y := strings.ToLower(strings.Join(a.words, " ")), strings.ToLower(strings.Join(b.words, " "))
	if x != y && (strings.Contains(x, " and ") || strings.Contains(y, " and ")) {
		return false // one of two is not the two
	}
	if s.named(a) && s.named(b) {
		x, y = strings.TrimPrefix(x, "the "), strings.TrimPrefix(y, "the ")
		return x == y || strings.HasSuffix(x, " "+y) || strings.HasSuffix(y, " "+x)
	}
	return x == y && strings.HasPrefix(x, "the ") && slices.ContainsFunc(a.at, func(p standing) bool {
		return slices.ContainsFunc(b.at, func(q standing) bool { return s.connected(p.line, q.line) })
	})
}

// connected says the lines a and b of s are.
func (s *speaker) connected(a, b int) bool {
	l := s.lines[a].line
	ties, ok := s.ties[l]
	if !ok {
		ties = s.w.ties(l)
		s.ties[l] = ties
	}
	return a == b || slices.Contains(ties, s.lines[b].line)
}

// whoIs is who or which for o. Where memory never went on about it with either, the grammar says it: the words of a
// person's name lie flat beside each other, and no person has a "the".
func (s *speaker) whoIs(o one) string {
	key := s.lines[o.at[0].line].keys[o.at[0].at]
	if by := s.forms.whoOr(key); by != "" {
		return by
	}
	if strings.EqualFold(o.words[0], "the") {
		return byWhich
	}
	flat, all := 0, 0
	for i := range s.lines {
		l := &s.lines[i]
		for k := range l.words {
			if l.keys[k] != key || l.words[k].Kind != "PROPN" {
				continue
			}
			all++
			if slices.ContainsFunc(l.kids[k], func(x int) bool { return l.words[x].As == "flat" && l.words[x].Kind == "PROPN" }) {
				flat++
			}
		}
	}
	if 2*flat > all {
		return byWho
	}
	return ""
}

// says says o has another act in it that is what somebody said or planned.
func (o own) says() bool {
	return slices.ContainsFunc(o.asked, func(a Asked) bool { return a.Slot == "ccomp" || a.Slot == "xcomp" })
}

// plainly says some line tells o as it is, and not as what somebody says or as part of another act.
func (s *speaker) plainly(o own) bool {
	return slices.ContainsFunc(o.in, func(at standing) bool {
		l, k := &s.lines[at.line], at.at
		for l.words[k].As == "conj" && l.words[k].On >= 0 {
			k = l.words[k].On
		}
		return l.words[k].As == "root"
	})
}

// meets is how p goes on from o in one line, or nothing where it doesn't.
func (s *speaker) meets(o, p own) string {
	if of := func(x own) bool {
		return slices.ContainsFunc(x.words, func(w string) bool { return strings.EqualFold(w, "his") || strings.EqualFold(w, "her") })
	}; of(o) || of(p) {
		return "" // whose it is stands in the line before it, and no more once another is there
	}
	if p.act == o.act || o.who == 0 || p.who == 0 || !s.plainly(p) || p.fresh(o) < 2 || o.says() && p.says() {
		return ""
	}
	if s.same(o.does, p.does) && s.goes(o, p) {
		return byAnd
	}
	if !o.says() && s.same(o.last, p.does) {
		return s.whoIs(o.last)
	}
	return ""
}

// goes says the acts of o and p can stand side by side.
func (s *speaker) goes(o, p own) bool {
	end := func(x own) string {
		for _, at := range x.in {
			if l := &s.lines[at.line]; l.keys[at.at] == x.act {
				return l.ending(at.at)
			}
		}
		return ""
	}
	return s.forms.goes(end(o), end(p))
}

// fresh is how many words p has to say that o does not say, none where more than a third of them are said.
func (p own) fresh(o own) int {
	all, fresh := 0, 0
	for _, w := range p.words[p.who:] {
		if len(w) < 4 && !digit(w) {
			continue
		}
		all++
		if !slices.ContainsFunc(o.words, func(u string) bool { return strings.EqualFold(u, w) }) {
			fresh++
		}
	}
	if 3*fresh < 2*all {
		return 0
	}
	return fresh
}

// join is o and p in one line, whichever of the two the line opens with, and how bright the question was that led from
// one to the other. It is false where they share nobody.
func (s *speaker) join(o, p own, light float64) (own, bool) {
	how := s.meets(o, p)
	if how == "" {
		if how = s.meets(p, o); how == "" || how == byAnd {
			return o, false
		}
		o, p = p, o
	}
	of := o.act
	if how != byAnd {
		of = s.lines[o.last.at[0].line].keys[o.last.at[0].at]
	}
	out := o
	out.words = joined(o, p, how)
	out.asked = append(slices.Clone(o.asked), Asked{Slot: how, Of: of, Answer: p.act, Light: light, Pages: s.sites(p.in)})
	for _, a := range p.asked {
		if !a.who {
			out.asked = append(out.asked, a)
		}
	}
	out.in = append(slices.Clone(o.in), p.in...)
	out.points = append(slices.Clone(o.points), p.points...)
	return out, true
}

// joined is the words of o going on with what p tells. What somebody said goes last, since all after it would be said too.
func joined(o, p own, by string) []string {
	if by == byAnd && o.says() {
		return slices.Concat(o.words[:o.who], p.words[p.who:], []string{by}, o.words[o.who:])
	}
	if by == byAnd {
		return slices.Concat(o.words, []string{by}, p.words[p.who:])
	}
	return slices.Concat(o.words, []string{",", by}, p.words[p.who:])
}
