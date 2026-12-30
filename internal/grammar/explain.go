package grammar

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
)

// The weights in model.bin stand behind the hash of each hint, so nobody can read them.
// Explain writes the strongest of them in words, internal/grammar/model.txt, each time
// they are taught. The app never calls it.

// The parts say what each hint of a chooser looks at, by its number, as tagHints, state.hints
// and labelHints make them, a word for each part. The first is always on.
var (
	tagParts = map[uint64]string{
		2: "word", 3: "ending", 4: "ending", 5: "shape first-of-sentence", 6: "kind-before", 7: "kind-before kind-before-that", 8: "kind-before word",
		9: "word-before", 10: "word-after", 11: "second-word-after", 12: "second-word-before", 13: "ending-after", 14: "ending-before",
		15: "word word-after", 16: "word-before word", 17: "ending kind-before", 18: "shape-after shape", 19: "kind-before ending ending-after",
		20: "word first-word", 21: "ending",
	}
	moveParts = partsOf(`top; topkind; top topkind; next; nextkind; next nextkind; second; secondkind; second secondkind; third; thirdkind; under; underkind;
		under underkind; top next; top topkind nextkind; topkind next nextkind; topkind nextkind; top topkind next nextkind; nextkind secondkind;
		topkind nextkind secondkind; nextkind secondkind thirdkind; under top; underkind topkind; underkind topkind nextkind; deepkind underkind topkind;
		under topkind nextkind; underkind top nextkind; underkind topkind next; underkind topkind nextkind secondkind; top-left top;
		top-leftkind top-second-leftkind topkind; top-right top; top-rightkind top-second-rightkind topkind; topkind top-leftkind nextkind;
		topkind top-rightkind nextkind; topkind nextkind next-leftkind; next-leftkind next-second-leftkind nextkind; next-left next;
		underkind under-rightkind topkind; underkind under-leftkind topkind; underkind topkind top-rightkind; underkind topkind top-leftkind;
		under top-left top; underkind top-left topkind; top top-lefts top-rights; topkind top-lefts top-rights; next next-lefts; nextkind next-lefts;
		underkind under-rights topkind; topkind nextkind apart; underkind topkind under-apart; top next apart; top apart; next apart;
		first-word topkind nextkind; first-word underkind topkind nextkind; first-word top nextkind; under top-left topkind;
		underkind top-left topkind nextkind; under next topkind; topkind nextkind next-leftkind secondkind; deepkind underkind topkind nextkind`)
	labelParts = partsOf(`word; kind; over; overkind; kind overkind side; word overkind side; kind over side; word over; kind overkind small-word side;
		small-word over kind; kind overkind kind-before kind-after; kind overkind sisters-before side; kind overkind things-beside side;
		kind overkind apart side; kind overkind sister-before side; kind overkind kind-over-that; first-word kind overkind;
		word kind overkind small-word; ending overkind side; over-ending kind side; kind-before kind kind-after overkind; word-before kind overkind;
		word-after kind overkind; word over small-word side`)
)

func partsOf(s string) map[uint64]string {
	out := map[uint64]string{}
	for i, p := range strings.Split(s, ";") {
		out[uint64(i+2)] = strings.TrimSpace(p) //nolint:gosec // a place in a short list
	}
	return out
}

// Explain writes, for each thing the choosers of m can choose, the most hints that speak for
// it, the strongest first. The words of a hint are found again in the trees it was taught
// with. Nothing else may take a sentence apart meanwhile.
func Explain(out io.Writer, m *Model, trees []Tree, most int) error {
	type hint struct {
		weight int
		key    uint32
	}
	tellMoves := []string{"shift: go on to the next word", "right: the top hangs on the word under it", "left: the top hangs on the next word"}
	choosers := []struct {
		title  string
		s      *Scorer
		names  []string
		parts  map[uint64]string
		wanted [][]hint
		words  map[uint32]string
	}{
		{title: "What kind a word is", s: m.Tags, names: Tags, parts: tagParts},
		{title: "What hangs on what, one move after the other", s: m.Moves, names: tellMoves, parts: moveParts},
		{title: "As what a word hangs on the one over it", s: m.Labels, names: m.Names, parts: labelParts},
		{title: "Whether a verb stands in its past form", s: m.Pasts, names: []string{"no", "yes"}, parts: tagParts},
	}
	for i := range choosers {
		c := &choosers[i]
		c.wanted, c.words = make([][]hint, len(c.names)), map[uint32]string{1: "always"}
		for r, k := range c.s.keys {
			for _, x := range c.s.cells[c.s.from[r]:c.s.from[r+1]] {
				if x.weight > 0 {
					c.wanted[x.class] = append(c.wanted[x.class], hint{int(x.weight), k})
				}
			}
		}
		for j, h := range c.wanted {
			slices.SortFunc(h, func(a, b hint) int { return cmp.Or(b.weight-a.weight, cmp.Compare(a.key, b.key)) })
			c.wanted[j] = h[:min(most, len(h))]
			for _, x := range c.wanted[j] {
				if x.key != 1 {
					c.words[x.key] = ""
				}
			}
		}
	}

	// The sentences are read once more, and each hint asked for tells its words. A verb's
	// past form asks the hints of its kind.
	hear := func(of ...int) func(hash, kind uint64, words [4]string) {
		return func(hash, kind uint64, words [4]string) {
			for _, i := range of {
				c := &choosers[i]
				if had, want := c.words[fold(hash)]; !want || had != "" {
					continue
				}
				var said []string
				for j, p := range strings.Fields(c.parts[kind]) {
					said = append(said, p+" "+words[j])
				}
				c.words[fold(hash)] = strings.Join(said, ", ")
			}
		}
	}
	defer func() { heard = nil }()
	for _, t := range trees {
		low, shapes := lower(t.Words), make([]string, len(t.Words))
		for i, w := range t.Words {
			shapes[i] = shape(w)
		}
		heard = nil
		read := m.parse(t.Words, &taker{})
		for _, tags := range [][]string{read.tags, t.Tags} {
			heard = hear(0, 3)
			for i := range t.Words {
				tagHints(nil, low, shapes, i, at(tags, i-1), at(tags, i-2))
			}
			heard = hear(2)
			for i := range t.Words {
				labelHints(nil, low, tags, read.heads, i)
				labelHints(nil, low, tags, t.Heads, i)
			}
		}
		heard = hear(1)
		m.parse(t.Words, &taker{})
	}

	b := &strings.Builder{}
	fmt.Fprintf(b, "What the parser learned, made with model.bin by the package teach. Nobody edits it.\n\n"+
		"For each thing it can choose, the %d hints that speak for it the most, 127 the strongest.\n"+
		"model.bin holds %d hints in all.\n", most, len(m.Tags.keys)+len(m.Moves.keys)+len(m.Labels.keys)+len(m.Pasts.keys))
	for _, c := range choosers {
		fmt.Fprintf(b, "\n%s\n%s\n", c.title, strings.Repeat("=", len(c.title)))
		for j, name := range c.names {
			if len(c.wanted[j]) == 0 {
				continue
			}
			fmt.Fprintf(b, "\n%s\n", name)
			for _, h := range c.wanted[j] {
				fmt.Fprintf(b, "  %3d  %s\n", h.weight, cmp.Or(c.words[h.key], "?"))
			}
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}
