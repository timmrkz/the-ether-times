package lens

import (
	"slices"
	"strings"
	"time"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
)

// Two things in the same days are neighbours, and a page that tells both has not said that one made the other. So what
// memory says of why a number moved goes by what a page does with the two, never by their days alone.

// why is what one line of a page says of a move.
type why struct {
	bubbles.Telling
	said string
	// words is its words that are neither small nor of whose number it is, for what else tells the same.
	words []string
	// part is how much of the move who made, "half of the climb", cause says that it speaks of a cause of it, and doubt
	// that it takes one back. Cause was right in 3 of 8 lines another agent read, so nothing is told from it.
	who, part    string
	cause, doubt bool
	// moves says it tells how much something of theirs moved.
	moves bool
}

// because is the one word given by hand, what answers a why. Its relatives, "cause" and "causation", are found by how
// they are spelled.
const because = "caus"

// whys is every line of the pages of the days of m that says something of why, of who and of the move itself. way is
// the words for a move that way.
func (w *Web) whys(m *Moved, until time.Time, f *Forms, way map[string]bool, written func(bubbles.Telling) string) []why {
	var out []why
	for _, p := range w.pages {
		if m.Board(w.lines[p.first].Of) || !w.ofDays(m, p, until) {
			continue
		}
		tells := false
		// A share is believed where the page is about the move by its title, "Who made the rise on X". Of all pages, 7 in 50
		// lines that read like a share were one of a move.
		title := w.spelledIn(p.first)
		titled := run(title, m.of) && slices.ContainsFunc(title, f.moves)
		var of []why
		for l := p.first; l < p.end; l++ {
			if w.lines[l].worn {
				continue
			}
			said := written(w.lines[l].Telling)
			h := hang(hangSafely(said))
			h.done()
			t := why{Telling: w.lines[l].Telling, said: said}
			if titled && (m.money() || !strings.Contains(said, "$")) {
				t.who, t.part = h.partOf(f, way)
			}
			moves := h.movesOf(m, f, way)
			if moves >= 0 {
				tells, t.moves, t.words = true, true, w.telling(l, m)
			}
			for k, word := range h.keys {
				if !strings.Contains(word, because) {
					continue
				}
				t.doubt = t.doubt || w.takenBack(&h, k)
				// A cause counts where it hangs on the move itself: a page has many, and most are of something else.
				t.cause = t.cause || moves >= 0 && h.hangsOn(k, moves)
			}
			t.cause = t.cause && !t.doubt
			if t.part != "" || t.moves || t.cause || t.doubt {
				of = append(of, t)
			}
		}
		if !tells { // it never says that the number moved, so its no is to something else
			of = slices.DeleteFunc(of, func(t why) bool { return t.doubt })
		}
		out = append(out, of...)
	}
	return out
}

// ofDays says the page speaks of whose number moved, in the days it did.
func (w *Web) ofDays(m *Moved, p page, until time.Time) bool {
	named, then := false, false
	for l := p.first; l < p.end && !(named && then); l++ {
		words := w.spelledIn(l)
		named = named || run(words, m.of)
		at := dayIn(words, until)
		if at.IsZero() {
			at = w.lines[l].Day
		}
		then = then || m.on(at) > 0
	}
	return named && then
}

// partOf is who a line says made how much of a move: "three wallets" and "half of the climb", by the order of its
// words, since the grammar hangs such an end of a sentence now here and now there. Both are empty for none.
func (l *hung) partOf(f *Forms, way map[string]bool) (who, share string) {
	for i := 1; i+1 < len(l.keys); i++ {
		amount := func(k int) bool {
			return l.keys[k] == "%" || slices.Contains([]string{"DET", "PRON", "NUM"}, l.words[k].Kind)
		}
		if l.keys[i] != "of" || !amount(i-1) {
			continue
		}
		j := i + 1
		for j < len(l.keys)-1 && slices.Contains([]string{"DET", "PRON"}, l.words[j].Kind) {
			j++
		}
		if !f.moves(l.keys[j]) && !way[l.keys[j]] || slices.ContainsFunc(l.words[i+1:j], func(x grammar.Hung) bool { return x.As == "nmod:poss" }) {
			continue // "all of its" is of a thing somebody has, and not of the move
		}
		from := i - 1
		for from > 0 && (amount(from-1) || l.words[from-1].Kind == "ADV") {
			from--
		}
		if slices.ContainsFunc([]int{from, i - 1}, l.denies) {
			continue // "none of them moved" is no share
		}
		share = l.between(from, j)
		for k := range l.words {
			if k < from && strings.HasPrefix(l.words[k].As, "nsubj") {
				a, b := l.reach(k)
				for x := a; x <= b; x++ {
					if l.denies(x) {
						return "", "" // "against none before" is nobody
					}
				}
				return l.between(a, b), share
			}
		}
		return "", share
	}
	return "", ""
}

// between is the words from from to to, as they are written.
func (l *hung) between(from, to int) string {
	var out []string
	for _, x := range l.words[from : to+1] {
		out = append(out, x.Text)
	}
	return strings.ReplaceAll(strings.Join(out, " "), " %", "%")
}

// movesOf is the act that tells how much something of whose number moved did, -1 for none.
func (l *hung) movesOf(m *Moved, f *Forms, way map[string]bool) int {
	for k := range l.words {
		if !way[l.keys[k]] && f.Counts(l.keys[k]) < .2 || !slices.ContainsFunc(l.kids[k], l.amounts) {
			continue
		}
		if slices.ContainsFunc(l.kids[k], func(x int) bool {
			from, to := l.reach(x)
			return strings.HasPrefix(l.words[x].As, "nsubj") && run(l.keys[from:to+1], m.of)
		}) {
			return k
		}
	}
	return -1
}

// links says the word at k only joins two things told, as "because" does, and is no thing told itself.
func (l *hung) links(k int) bool {
	return slices.Contains([]string{"mark", "case", "cc", "fixed"}, l.words[k].As)
}

// hangsOn says what the word at k tells is why the act at on came about.
func (l *hung) hangsOn(k, on int) bool {
	at := l.words[k].On
	if at == on { // "rose because of it", "rose, causing a loss" is the other way round
		return l.links(k)
	}
	return l.links(k) && at >= 0 && l.words[at].On == on
}

// takenBack says a no stands over the word at k, or that it is told with a word turned round, "remains unproven", whose
// other half pages say too. A no in another part of the line is of something else.
func (w *Web) takenBack(l *hung, k int) bool {
	if l.links(k) {
		return k > 0 && l.denies(k-1)
	}
	for at, n := k, 0; at >= 0 && n < len(l.words); at, n = l.words[at].On, n+1 {
		for _, x := range append([]int{at}, l.kids[at]...) {
			no := l.denies(x) && (x == 0 || l.keys[x-1] != "$") // "$NOT" is a coin
			if no || x != k && l.words[x].As != "amod" && w.turned(l.keys[x]) {
				return true
			}
		}
		if at != k && l.words[at].Kind == "VERB" && l.words[at].As != "xcomp" && !strings.HasPrefix(l.words[at].As, "ccomp") {
			break
		}
	}
	return false
}

// turned says word is the other half of one pages say too, "unproven" of "proven".
func (w *Web) turned(word string) bool {
	rest, ok := strings.CutPrefix(word, "un")
	if !ok || len(rest) < 5 {
		return false
	}
	_, known := w.find(rest)
	return known
}

// telling is the words of a line that say what it is of.
func (w *Web) telling(l uint32, m *Moved) []string {
	var out []string
	for _, u := range w.lines[l].words {
		if word := w.space.Spelled(bubbles.Word(u)); !w.small[u] && !slices.Contains(m.of, word) && !digit(strings.TrimLeft(word, "$")) && !monthly(word) {
			out = append(out, word)
		}
	}
	return out
}
