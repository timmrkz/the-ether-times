package lens

import (
	"cmp"
	"slices"
	"strings"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
)

// Said is one line told from the words: the light went from the act to who did it, to what, and on
// to what belongs to each, over the connections of every line it lit. So it may be a line nobody
// wrote. From is the lines its connections stand in, the one that gave the most first.
type Said struct {
	Line   string
	Places []bubbles.Place
	From   []bubbles.Telling
}

// evidence is how many of the brightest lines lend their connections to a story.
const evidence = 300

// hung is a line of the web with its words hung on each other.
type hung struct {
	bubbles.Telling
	line  uint32
	light float64
	words []grammar.Hung
	keys  []string
	kids  [][]int
}

// standing is where a word stands in a line.
type standing struct{ line, at int }

// speaker tells from the words of the lines one story lit.
type speaker struct {
	lens  Lens
	w     *Web
	lines []hung
	in    map[string][]standing
	order order
	gave  map[int]float64
	// against is how much each line speaks against what the line being told says so far.
	against map[int]float64
}

// order is what stands before what: how often a word that is a to its head stands before one that
// is b, where "" is the head itself. It is how lines are put in words, learned from lines.
type order map[[2]string]float64

func (o order) learn(words []grammar.Hung, kids [][]int, counts float64) {
	for h, of := range kids {
		for i, a := range of {
			if a < h {
				o[[2]string{words[a].As, ""}] += counts
			} else {
				o[[2]string{"", words[a].As}] += counts
			}
			for _, b := range of[i+1:] {
				if (a < h) == (b < h) && words[a].As != words[b].As {
					o[[2]string{words[a].As, words[b].As}] += counts
				}
			}
		}
	}
}

// before is how much more often a stands before b than behind it, from -1 to 1.
func (o order) before(a, b string) float64 {
	x, y := o[[2]string{a, b}], o[[2]string{b, a}]
	return (x - y) / (x + y + 1)
}

func kidsOf(words []grammar.Hung) [][]int {
	kids := make([][]int, len(words))
	for i, h := range words {
		if h.On >= 0 && h.On != i {
			kids[h.On] = append(kids[h.On], i)
		}
	}
	return kids
}

// Near is the lines whose connections the light of lens may go over.
func (w *Web) Near(lens Lens) []bubbles.Telling {
	var out []bubbles.Telling
	for _, l := range brightest(w.begin(lens, &Behavior{}).light, evidence) {
		out = append(out, w.lines[l].Telling)
	}
	return out
}

// Speak tells each step from the words: the light falls on a line, takes the act it hangs on, and
// goes on from there over the connections of all lines the story lit, for as long as most of the
// light on a word goes the same way. sent are sentences the user sent, which say how words are put in order.
func (w *Web) Speak(lens Lens, steps []Step, by Weights, sent []string, written func(bubbles.Telling) string) []Said {
	t := w.begin(lens, by.behavior)
	s := &speaker{w: w, lens: lens, in: map[string][]standing{}, order: order{}}
	for _, l := range brightest(t.light, evidence) {
		h := hung{Telling: w.lines[l].Telling, line: l, light: float64(t.light[l]), words: grammar.Hang(written(w.lines[l].Telling))}
		h.kids = kidsOf(h.words)
		for i, x := range h.words {
			key := strings.ToLower(x.Text)
			h.keys = append(h.keys, key)
			s.in[key] = append(s.in[key], standing{len(s.lines), i})
		}
		s.order.learn(h.words, h.kids, 1)
		s.lines = append(s.lines, h)
	}
	for _, one := range sent {
		words := grammar.Hang(one)
		s.order.learn(words, kidsOf(words), 5)
	}
	var out []Said
	for range steps {
		for i := range s.lines {
			l := s.lines[i].line
			s.lines[i].light = float64(t.light[l]) * t.fresh(l) * t.pages[w.lines[l].page]
		}
		// Of the acts the light falls on it tells the one that says the most that is bright and not told yet.
		var grown limb
		var gave map[int]float64
		best := 0.0
		for _, act := range s.acts() {
			s.gave, s.against = map[int]float64{}, map[int]float64{}
			tried := s.grow(act, "", "", -1, nil)
			x := 0.0
			tried.each(func(word string) {
				if u, ok := w.space.Find(word); ok && !t.said[uint32(u)] {
					x += s.bright(strings.ToLower(word))
				}
			})
			if x > best {
				best, grown, gave = x, tried, s.gave
			}
		}
		s.gave = gave
		if len(grown.kids) == 0 {
			continue
		}
		said := Said{Line: s.say(grown)}
		grown.each(func(word string) {
			if u, ok := w.space.Find(word); ok {
				t.said[uint32(u)] = true
				said.Places = append(said.Places, bubbles.Place(u))
			}
		})
		from := make([]int, 0, len(s.gave))
		for l := range s.gave {
			from = append(from, l)
		}
		slices.SortFunc(from, func(a, b int) int { return cmp.Or(cmp.Compare(s.gave[b], s.gave[a]), cmp.Compare(a, b)) })
		for _, l := range from {
			said.From = append(said.From, s.lines[l].Telling)
		}
		out = append(out, said)
	}
	return out
}

// acts is the words most light goes on from, the brightest first: what the lit lines hang on, where they
// say who does it.
func (s *speaker) acts() []string {
	acts := map[string]float64{}
	for i := range s.lines {
		l := &s.lines[i]
		for at, h := range l.words {
			if h.On < 0 && slices.ContainsFunc(l.kids[at], func(k int) bool { return strings.HasPrefix(l.words[k].As, "nsubj") && !l.points(k) }) {
				acts[l.keys[at]] += l.light * l.light
			}
		}
	}
	return most(acts, 12)
}

// bright is how much of the lens lies on a word, from 0 to 1.
func (s *speaker) bright(key string) float64 {
	u, ok := s.w.space.Find(key)
	if !ok {
		return 0
	}
	return float64(s.lens[uint32(u)]) * max(s.own(key), .1)
}

// limb is a word of a line being told and what hangs on it.
type limb struct {
	id, text, as string
	// mark is the comma or colon between it and the rest, where most lines have one there.
	mark string
	kids []limb
	// votes is how much light of the lines that hold both says that one of two kids, or the word
	// itself, which is "", stands before the other.
	votes map[[2]string]float64
}

func (l limb) each(do func(word string)) {
	do(l.text)
	for _, k := range l.kids {
		k.each(do)
	}
}

// own is how much a word is one thing wherever it stands, from 0 to 1: a name is, and carries the light
// into another line, a common word is another thing in each.
func (s *speaker) own(key string) float64 {
	u, ok := s.w.space.Find(key)
	if !ok || int(u) >= len(s.w.says) || digit(key) {
		return 0
	}
	return min(1, float64(s.w.says[u])/40)
}

// slot is what the word at k of l is to the one it hangs on: its role, and the small word that says which
// of several, "obl in".
func (l *hung) slot(k int) string {
	as := l.words[k].As
	if as == "obl" || as == "nmod" || as == "advcl" || as == "acl" {
		for _, x := range l.kids[k] {
			if r := l.words[x].As; r == "case" || r == "mark" {
				return as + " " + l.keys[x]
			}
		}
	}
	return as
}

// glimmer is a word where it stands in a line, and the light on it there.
type glimmer struct {
	standing
	light float64
}

// grow is the word key, which is as to the word on, with all that most of its light goes on to. from is the
// line the light fell on.
func (s *speaker) grow(key, on, as string, from int, above []string) limb {
	var all []glimmer
	own := s.own(key)
	for _, at := range s.in[key] {
		l := &s.lines[at.line]
		h := l.words[at.at]
		x := l.light * l.light
		if fits := h.On < 0 && on == "" || h.On >= 0 && on != "" && l.keys[h.On] == on && h.As == as; !fits {
			x *= own
		}
		if at.line == from {
			x *= 2
		}
		x *= 1 - s.against[at.line]
		if x > 0 {
			all = append(all, glimmer{at, x})
		}
	}
	texts := map[string]float64{}
	for _, a := range all {
		texts[s.lines[a.line].words[a.at].Text] += a.light
	}
	out := limb{id: as + " " + key, text: heaviest(texts), as: as, votes: map[[2]string]float64{}}
	above = append(slices.Clone(above), key)
	had := map[string]bool{}
	first := slices.Clone(all)
	for len(above) < 9 {
		// First what the word asks for, who or how many, and then the brightest that fills it.
		sum, slots, kids := 0.0, map[string]float64{}, map[string]map[string]float64{}
		for _, a := range all {
			sum += a.light
			l := &s.lines[a.line]
			here := map[string]bool{}
			for _, k := range l.kids[a.at] {
				slot := l.slot(k)
				if l.words[k].As == "punct" || had[slot+" "+l.keys[k]] || slices.Contains(above, l.keys[k]) || strings.HasPrefix(l.keys[k], "http") {
					continue
				}
				// What "it" is stands in its own line, so nothing with one goes into another.
				if a.line != from && l.points(k) {
					continue
				}
				if !here[slot] {
					slots[slot] += a.light
					here[slot] = true
				}
				if kids[slot] == nil {
					kids[slot] = map[string]float64{}
				}
				kids[slot][l.keys[k]] += a.light
			}
		}
		// Most lines on it have that part, or fewer and it is bright.
		slot, kid, odds := "", "", 0.0
		for _, x := range most(slots, len(slots)) {
			k := heaviest(kids[x])
			if o := slots[x] / sum * (1 + 2*s.bright(k)); o > odds {
				slot, kid, odds = x, k, o
			}
		}
		if odds < .5 {
			break
		}
		had[slot+" "+kid] = true
		line, top := from, 0.0
		for i, a := range all {
			l := &s.lines[a.line]
			if slices.ContainsFunc(l.kids[a.at], func(k int) bool { return l.keys[k] == kid && l.slot(k) == slot }) {
				s.gave[a.line] += a.light
				if a.light > top {
					line, top = a.line, a.light
				}
			} else if slices.ContainsFunc(l.kids[a.at], func(k int) bool { return l.slot(k) == slot }) {
				// A line with another there tells of something else.
				all[i].light = 0
				if digit(kid) {
					s.against[a.line] = 1
				} else {
					s.against[a.line] = 1 - (1-s.against[a.line])*.4
				}
			} else {
				all[i].light /= 2
			}
		}
		out.kids = append(out.kids, s.grow(kid, key, strings.Fields(slot)[0], line, above))
	}
	chosen := map[string]bool{}
	for _, k := range out.kids {
		chosen[k.id] = true
	}
	marks := map[string]map[string]float64{}
	for _, a := range first {
		l := &s.lines[a.line]
		for i, k := range l.kids[a.at] {
			id := l.words[k].As + " " + l.keys[k]
			if !chosen[id] {
				continue
			}
			vote := func(one, two string, before bool) {
				if !before {
					one, two = two, one
				}
				out.votes[[2]string{one, two}] += a.light
			}
			vote(id, "", k < a.at)
			if marks[id] == nil {
				marks[id] = map[string]float64{}
			}
			marks[id][l.mark(k, a.at)] += a.light
			for _, o := range l.kids[a.at][i+1:] {
				if other := l.words[o].As + " " + l.keys[o]; chosen[other] && other != id {
					vote(id, other, k < o)
				}
			}
		}
	}
	for i := range out.kids {
		out.kids[i].mark = heaviest(marks[out.kids[i].id])
	}
	return out
}

// points says the word at k, or one under it, stands for a thing named elsewhere, "it" or "which".
func (l *hung) points(k int) bool {
	return l.words[k].Kind == "PRON" || slices.ContainsFunc(l.kids[k], l.points)
}

// mark is the comma or colon between what hangs on k and its head, "" where there is none.
func (l *hung) mark(k, head int) string {
	from, to := l.reach(k)
	at := from - 1
	if k < head {
		at = to + 1
	}
	if at >= 0 && at < len(l.words) && strings.Contains(",:;", l.keys[at]) {
		return l.keys[at]
	}
	return ""
}

// reach is the first and the last word of what hangs on k.
func (l *hung) reach(k int) (from, to int) {
	from, to = k, k
	for _, x := range l.kids[k] {
		if l.words[x].As != "punct" {
			a, b := l.reach(x)
			from, to = min(from, a), max(to, b)
		}
	}
	return from, to
}

func heaviest(of map[string]float64) string {
	best := ""
	for t, x := range of {
		if best == "" || x > of[best] || x == of[best] && t < best {
			best = t
		}
	}
	return best
}

// say puts a limb in words, each before or behind its head as such words stand.
func (s *speaker) say(l limb) string {
	words := s.words(l)
	line := strings.Join(strings.Fields(strings.Join(words, " ")), " ")
	for _, glued := range []string{"'s", "’s", "n't", "n’t", "%"} {
		line = strings.ReplaceAll(line, " "+glued, glued)
	}
	line = strings.ReplaceAll(line, "$ ", "$")
	if line == "" {
		return ""
	}
	r := []rune(line)
	return strings.ToUpper(string(r[:1])) + string(r[1:]) + "."
}

func (s *speaker) words(l limb) []string {
	// before is how sure a stands before b, by the lines that hold both, and else by how such words stand.
	before := func(a, b limb) float64 {
		x, y := l.votes[[2]string{a.id, b.id}], l.votes[[2]string{b.id, a.id}]
		return (x-y)/(x+y+1e-9) + .1*s.order.before(a.as, b.as)
	}
	var left, right []limb
	for _, k := range l.kids {
		if before(k, limb{}) > 0 {
			left = append(left, k)
		} else {
			right = append(right, k)
		}
	}
	for _, side := range [][]limb{left, right} {
		rank := map[string]float64{}
		for _, a := range side {
			for _, b := range side {
				rank[a.id] += before(b, a)
			}
		}
		slices.SortStableFunc(side, func(a, b limb) int { return cmp.Compare(rank[a.id], rank[b.id]) })
	}
	var out []string
	for _, k := range left {
		out = append(out, s.words(k)...)
		out[len(out)-1] += k.mark
	}
	out = append(out, l.text)
	for _, k := range right {
		out[len(out)-1] += k.mark
		out = append(out, s.words(k)...)
	}
	return out
}
