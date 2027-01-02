// Package memory is prototype 2 of the small memory of the Laboratory, the test
// of issue 797: whether a memory of three spaces learns the structure of text
// by itself, with learners that only learn the rules of its spaces. The user
// asked for it on 2 January 2027, as PR 798 built again closer to the design.
//
// Information, behavior and causation are each a space.Space, the same code.
// Information's nodes are the words, and a text is poured in as it stands.
// Causation's nodes are information's bubbles, the kinds, and a text is poured
// in as the kinds its words are in. Behavior's nodes are the steps light can
// take, and the ways that led light to the truth are poured in. Each has a
// learner of its own that decides whether a connection grows and whether a
// node joins a bubble.
//
// The gym is not the memory. It asks information alone what stands at a
// covered place of a text, before that text is poured in, tells it the truth
// after, and is gone once training is over. Nothing here knows what a
// number, a month or a name is. It writes to no story and no brief.
package memory

import (
	"bufio"
	"bytes"
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// Corpus is the texts, each a run of word ids. Id 0 is a word the training
// texts never had, and the other ids go by how often a word came, the most
// common first.
type Corpus struct {
	Word  []string
	Count []int
	ids   map[string]int32
	// Train is learned from, Judge never.
	Train, Judge [][]int32
}

// marks are the signs a text is split at, each a word of its own.
const marks = `.,;:!?()"`

// ends are the marks a sentence ends with.
func ends(w string) bool { return w == "." || w == "!" || w == "?" }

// tokens gives the words of a line in small letters: runs of letters and
// digits, with an apostrophe or a hyphen inside, and a point or a comma
// between digits, and each mark by itself.
func tokens(line string, add func(string)) {
	rs := []rune(strings.ToLower(line))
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			j := i + 1
			for j < len(rs) {
				c := rs[j]
				if unicode.IsLetter(c) || unicode.IsDigit(c) {
					j++
					continue
				}
				inside := j+1 < len(rs) && (unicode.IsLetter(rs[j+1]) || unicode.IsDigit(rs[j+1]))
				between := inside && unicode.IsDigit(rs[j-1]) && unicode.IsDigit(rs[j+1])
				if inside && (c == '\'' || c == '-') || between && (c == '.' || c == ',') {
					j++
					continue
				}
				break
			}
			add(string(rs[i:j]))
			i = j
		case strings.ContainsRune(marks, r):
			add(string(r))
			i++
		default:
			i++
		}
	}
}

// lines are the texts of a file, one a line. A line left from a table or a
// reference of the wiki is passed over, since it is no text.
func lines(body []byte, each func(string)) {
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.ContainsAny(line, "|{}") || strings.Contains(line, "&lt;") || strings.Contains(line, "style=") {
			continue
		}
		each(line)
	}
}

// Read makes the corpus of the training file and the judged one.
func Read(train, judge []byte) *Corpus {
	counts := map[string]int{}
	var raw [][]string
	taught := map[string]bool{}
	lines(train, func(line string) {
		taught[line] = true
		var ws []string
		tokens(line, func(w string) { ws = append(ws, w); counts[w]++ })
		if len(ws) > 3 {
			raw = append(raw, ws)
		}
	})
	words := make([]string, 0, len(counts))
	for w := range counts {
		words = append(words, w)
	}
	slices.SortFunc(words, func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), strings.Compare(a, b))
	})
	c := &Corpus{Word: append([]string{""}, words...), Count: make([]int, len(words)+1), ids: make(map[string]int32, len(words))}
	for i, w := range words {
		c.ids[w] = int32(i + 1)
		c.Count[i+1] = counts[w]
	}
	for _, ws := range raw {
		t := make([]int32, len(ws))
		for i, w := range ws {
			t[i] = c.ids[w]
		}
		c.Train = append(c.Train, t)
	}
	// A text that both files have was taught, so it is not judged.
	lines(judge, func(line string) {
		if taught[line] {
			return
		}
		var t []int32
		tokens(line, func(w string) { t = append(t, c.ids[w]) })
		if len(t) > 3 {
			c.Judge = append(c.Judge, t)
		}
	})
	return c
}

// mark says whether the word of id is a mark.
func (c *Corpus) mark(id int32) bool {
	w := c.Word[id]
	return len(w) == 1 && strings.Contains(marks, w)
}
