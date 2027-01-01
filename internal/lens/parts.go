package lens

import (
	"slices"
	"strings"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
)

// Part is words of a line that stand one after the other like that in one text. It is how a line is shown to be put
// together, or not: one that is a single part was said so by somebody.
type Part struct {
	// Text is it as the line has it, and Words how many words that is, no marks counted.
	Text  string
	Words int
	From  bubbles.Telling
	at    int
}

// Parts is how a line told in words stands in the texts, whatever the light took to it: the longest run of it that
// one text has is a part, then the longest of what is left before and behind it, and so on. A word no text has is in none.
func (w *Web) Parts(said string) []Part {
	var line []bubbles.Word
	var from, to []int
	end := 0
	for _, word := range grammar.Words(said) {
		if !spoken(word) {
			continue
		}
		u, ok := w.find(word)
		if !ok {
			u = bubbles.Word(len(w.in)) // no text has it
		}
		if i := strings.Index(said[end:], word); i >= 0 {
			from, to = append(from, end+i), append(to, end+i+len(word))
		} else {
			from, to = append(from, end), append(to, end)
		}
		end = to[len(to)-1]
		line = append(line, u)
	}
	out := w.parts(line, 0)
	for i, p := range out {
		out[i].Text = said[from[p.at]:to[p.at+p.Words-1]]
	}
	return out
}

// parts are those of line, which starts at the word at of the whole.
func (w *Web) parts(line []bubbles.Word, at int) []Part {
	from, long, in := 0, 0, uint32(0)
	for l, n := range w.holding(line) {
		if n < max(long, 1) {
			continue
		}
		start, run := w.run(line, l)
		if run > long || run == long && run > 0 && l < in {
			from, long, in = start, run, l
		}
	}
	if long == 0 {
		return nil
	}
	return slices.Concat(w.parts(line[:from], at), []Part{{Words: long, From: w.lines[in].Telling, at: at + from}}, w.parts(line[from+long:], at+from+long))
}

// holding is how many words of line each line of the web has at the most.
func (w *Web) holding(line []bubbles.Word) map[uint32]int {
	out := map[uint32]int{}
	for _, u := range line {
		if int(u) < len(w.in) {
			for _, l := range w.in[u] {
				out[l]++
			}
		}
	}
	return out
}

// run is where in line the longest run starts that l has too, and how long it is.
func (w *Web) run(line []bubbles.Word, l uint32) (from, long int) {
	was, now := make([]int, len(line)+1), make([]int, len(line)+1)
	for _, p := range w.lines[l].Places {
		if !spoken(w.space.Spelled(p.Word())) {
			continue
		}
		for i, u := range line {
			now[i+1] = 0
			if u == p.Word() {
				now[i+1] = was[i] + 1
				if now[i+1] > long {
					from, long = i+1-now[i+1], now[i+1]
				}
			}
		}
		was, now = now, was
	}
	return from, long
}
