package lens

import (
	"maps"
	"math"
	"slices"
	"strings"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
)

// Said is one line told from the words: the light fell on an act, which opened questions, and every answer opened its
// own, over the connections of every line it lit. So it may be a line nobody wrote. From is the lines that tell of it,
// the brightest first.
type Said struct {
	Line   string
	Places []bubbles.Place
	From   []bubbles.Telling
	// Parts is what of the line stands like that in which text.
	Parts []Part
	// Says is how many words of the line say something, and Near how many of them one sentence has, in any order.
	Says, Near int
	// Act is what the line hangs on, Asked the questions that made it, in their order, and Open those too faint to be
	// asked when it was over.
	Act   string
	Asked []Asked
	// Again says the light had gone faint, and the lens was laid on what was not told yet again.
	Again bool
	// Asks is the question the whole line answers, in a story that goes by such questions, see TellMove.
	Asks string
	Open []Open
}

// evidence is how many of the brightest lines lend their connections to a story.
const evidence = 300

// hung is a line of the web with its words hung on each other.
type hung struct {
	bubbles.Telling
	line  uint32
	light float64
	// voice is how much the line is one of its own, from 1 down to one of however many that say the same.
	voice float64
	words []grammar.Hung
	keys  []string
	kids  [][]int
	// whole is a word written with others in one, "on-chain", by where the one that stands for it is, and within where
	// the others are.
	whole  map[int]string
	within map[int]bool
}

// knit finds the words written as one with a dash between them, and those that are one only together. The last that hangs on another word stands for it.
func (l *hung) knit() {
	l.whole, l.within = map[int]string{}, map[int]bool{}
	for from := 0; from < len(l.words); from++ {
		to := from
		for to+2 < len(l.words) && l.words[to+1].Text == "-" && l.words[to].To == l.words[to+1].From && l.words[to+1].To == l.words[to+2].From {
			to += 2
		}
		if to == from {
			for x := from + 1; (l.words[from].As == "case" || l.keys[from] == "rather") && x < len(l.words) && l.words[x].As == "fixed" && l.words[x].On == from; x++ {
				if l.whole[from] == "" {
					l.whole[from] = l.words[from].Text
				}
				l.whole[from] += " " + l.words[x].Text // "according to", "rather than"
				l.within[x] = true
			}
			continue
		}
		stands, text := to, ""
		for k := from; k <= to; k++ {
			text += l.words[k].Text
			l.within[k] = true
			if on := l.words[k].On; l.words[k].Text != "-" && (on < from || on > to) {
				stands = k
			}
		}
		delete(l.within, stands)
		for x := from - 1; x >= 0 && l.words[x].On >= from && l.words[x].On <= to && large(l.words[x].Text) && large(l.words[x+1].Text); x-- {
			text = l.words[x].Text + " " + text // "New York-licensed"
			l.within[x] = true
		}
		l.whole[stands] = text
		from = to
	}
}

// standing is where a word stands in a line.
type standing struct{ line, at int }

// speaker tells from the words of the lines one story lit.
type speaker struct {
	w    *Web
	by   Weights
	t    *telling
	lens Lens
	// at is where each line of the web is in lines.
	at    map[uint32]int
	lines []hung
	forms *Forms
	// faint is the light under which a question is not asked any more.
	faint float64
	// bare says no act that hangs on another is asked for, but one that says when alone it holds, see clauses.
	bare bool
	// ties is what the lines asked about are connected to.
	ties map[uint32][]uint32
	// points is what the line being spelled only points to, see own.
	points []string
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
	for _, l := range w.begin(lens, &Behavior{}).evidence(nil, 0) {
		out = append(out, w.lines[l].Telling)
	}
	return out
}

// evidence is the brightest lines, and the brightest titles, of what belongs to the story: what only shares a word with it
// lies in another bubble.
func (t *telling) evidence(belongs func(l uint32) float64, least float64) []uint32 {
	out := brightest(t.light, evidence)
	name := float32(0)
	for _, x := range t.names {
		name = max(name, x)
	}
	names := maps.Clone(t.names)
	maps.DeleteFunc(names, func(_ uint32, x float32) bool { return x < max(aside, name/2) })
	out = append(out, brightest(names, titles)...)
	if t.w.by != nil || least == 0 {
		return out // the days of a number are its light by themselves
	}
	// A story put together from several news has no bubble as bright, and is what its brightest tells.
	most := 0.0
	for _, l := range out {
		most = max(most, belongs(l))
	}
	least = min(least, nearly*most)
	return slices.DeleteFunc(out, func(l uint32) bool { return belongs(l) < least })
}

// nearly is how bright a bubble is beside the brightest to be of the same news.
const nearly = .8

// aside is the light under which a title is of other news.
const aside = .2

// titles is how many of the brightest titles lend their connections too.
const titles = 30

// alike is how steeply lines that say the same count as one voice: two that share half are two, copies are one.
const alike = 4

// speaker hangs the words of every line lens lights.
func (w *Web) speaker(lens Lens, by Weights, f *Forms, written func(bubbles.Telling) string) *speaker {
	t := w.begin(lens, by.behavior)
	s := &speaker{w: w, by: by, at: map[uint32]int{}, t: t, lens: lens, forms: f, faint: faint, ties: map[uint32][]uint32{}}
	for _, l := range t.evidence(w.belonging(lens), by.enough.light) {
		h := hung{Telling: w.lines[l].Telling, line: l, light: float64(max(t.light[l], t.names[l])), words: mended(grammar.Hang(pastColon(f.read(written(w.lines[l].Telling)))))}
		if as := f.recast(h.words); w.title(l) && as != "" {
			h.words = mended(grammar.Hang(as))
		} else if on := f.acted(h.words); on != nil {
			h.words = on
		}
		h.kids = kidsOf(h.words)
		if w.by != nil {
			h.done()
		}
		for _, x := range h.words {
			h.keys = append(h.keys, strings.ToLower(x.Text))
		}
		h.knit()
		for k := range h.words {
			if by := f.cases.seen[h.keys[k]]; h.whole[k] == "" && large(h.words[k].Text) && by[1] > by[0] {
				h.whole[k] = h.words[k].Text // "Russian" is large wherever it stands
			}
		}
		s.at[l] = len(s.lines)
		s.lines = append(s.lines, h)
	}
	for i := range s.lines {
		all := 0.0
		for j := range s.lines {
			all += math.Pow(w.shared(s.lines[i].line, s.lines[j].line), alike)
		}
		s.lines[i].voice = 1 / max(all, 1)
	}
	return s
}

// bright is how much of the lens lies on a word, from 0 to 1.
func (s *speaker) bright(key string) float64 {
	u, ok := s.w.find(key)
	if !ok {
		return 0
	}
	return float64(s.lens[uint32(u)]) * max(s.own(key), .1)
}

// rareWhole is how rare a word is that is one thing wherever it stands.
const rareWhole = 40

// own is how much a word is one thing wherever it stands, from 0 to 1: a name is, and carries the light
// into another line, a common word is another thing in each.
func (s *speaker) own(key string) float64 {
	u, ok := s.w.find(key)
	if !ok || int(u) >= len(s.w.says) || digit(key) {
		return 0
	}
	return min(1, float64(s.w.says[u])/rareWhole)
}

// slot is what the word at k of l is to the one it hangs on: its role, and the small word that says which
// of several, "obl in".
func (l *hung) slot(k int) string {
	as := l.words[k].As
	if as == "obl" || as == "nmod" || as == "advcl" || as == "acl" {
		for _, x := range l.kids[k] {
			if r := l.words[x].As; r == "case" || r == "mark" || r == "cc" && l.keys[x] == "rather" {
				if whole, ok := l.whole[x]; ok {
					return as + " " + strings.ToLower(whole) // "according to"
				}
				if l.keys[x] == "based" && x+1 < len(l.keys) && l.keys[x+1] == "on" {
					return as + " based on"
				}
				return as + " " + l.keys[x]
			}
		}
	}
	return as
}

// denies says the word at k turns what it hangs on into its opposite: "not", or "no longer".
func (l *hung) denies(k int) bool {
	return slices.Contains([]string{"not", "n't", "n’t", "never", "no", "neither", "nor", "without", "hardly", "nobody", "none", "nothing"}, l.keys[k]) ||
		l.keys[k] == "longer" && slices.ContainsFunc(l.kids[k], l.denies)
}

// core says what hangs on an act in that slot is part of what the act is, as whom it was done to is.
func core(slot string) bool {
	return slices.Contains([]string{"obj", "iobj", "ccomp", "xcomp"}, slot)
}

// little says a word of that role only says how its head stands there.
func little(as string) bool {
	return strings.Contains(" case det mark cop aux aux:pass cc expl fixed ", " "+as+" ")
}

// clause is the words that stand with the act the word at k belongs to, without those of other acts. One that names
// nobody who did it, "and sold them", shares those of the act before it.
func (l *hung) clause(k int) map[string]bool {
	out := map[string]bool{}
	var take func(at int)
	take = func(at int) {
		out[l.keys[at]] = true
		for _, x := range l.kids[at] {
			if l.words[x].Kind != "VERB" {
				take(x)
			}
		}
	}
	for range l.words {
		for l.words[k].On >= 0 && l.words[k].Kind != "VERB" {
			k = l.words[k].On
		}
		take(k)
		if l.words[k].On < 0 || slices.ContainsFunc(l.kids[k], func(x int) bool { return strings.HasPrefix(l.words[x].As, "nsubj") }) {
			break
		}
		k = l.words[k].On
	}
	return out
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

// lined is words written as a line.
func lined(words []string) string {
	for i, word := range words[:max(len(words)-1, 0)] {
		if word == "a" || word == "an" {
			words[i] = "a"
			if next := strings.ToLower(words[i+1]); (strings.ContainsAny(next[:1], "aeio") || strings.HasPrefix(next, "un") && !strings.HasPrefix(next, "uni") || strings.HasPrefix(next, "hour")) && !strings.HasPrefix(strings.ToLower(words[i+1]), "one") {
				words[i] = "an"
			}
		}
	}
	// Two parts may each bring the same small words, "up to up to five".
	for n := 1; n <= 3; n++ {
		for i := 0; i+2*n <= len(words); i++ {
			if slices.Equal(words[i:i+n], words[i+n:i+2*n]) {
				words = slices.Delete(words, i, i+n)
			}
		}
	}
	line := strings.Join(strings.Fields(strings.Join(words, " ")), " ")
	for _, glued := range []string{"'s", "’s", "'", "n't", "n’t", "%"} {
		line = strings.ReplaceAll(line, " "+glued, glued)
	}
	line = strings.ReplaceAll(line, "$ ", "$")
	line = strings.ReplaceAll(strings.ReplaceAll(line, " ,", ","), "can not", "cannot")
	if line == "" {
		return ""
	}
	r := []rune(line)
	if first, _, _ := strings.Cut(line, " "); digit(strings.TrimLeft(first, "abcdefghijklmnopqrstuvwxyz")) {
		return strings.TrimRight(line, ",:; ") + "." // "x402" is written small
	}
	return strings.ToUpper(string(r[:1])) + strings.TrimRight(string(r[1:]), ",:; ") + "."
}

// done puts right who does an act the grammar took for one done to somebody: with no "was" before it and something it
// is done to, "9 wallets together sent 2 million coins" is what the wallets did.
func (l *hung) done() {
	for k := range l.words {
		at := -1
		obj, aux := false, false
		for _, x := range l.kids[k] {
			switch l.words[x].As {
			case "nsubj:pass":
				at = x
			case "obj":
				obj = true
			case "aux:pass":
				aux = true
			}
		}
		if at >= 0 && obj && !aux {
			l.words[at].As = "nsubj"
		}
	}
}
