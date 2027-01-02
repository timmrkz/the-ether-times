package memory

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"ethertimes/engine/trace"
	"ethertimes/internal/core"
	"ethertimes/internal/store"
)

// Anew tells stories with the core alone, see internal/core: what was poured in is a web of words and of what happened,
// and a story is told from that web with no sentence opened. Its zero value is ready. It reads what the app keeps and
// writes nothing.
type Anew struct {
	// More is what is poured in beside what the app keeps, all of it, like the articles of a standard set of texts. It may
	// be nil.
	More func(context.Context) ([]core.Text, error)

	of  string
	web *core.Web
	law core.Law
	// said is the words of every line poured in, to say how much of a line told one sentence has.
	said []line
	in   map[string][]int
}

// line is the words of a line poured in, and the text it is of.
type line struct {
	words map[string]bool
	of    string
}

// Tell tells a story of brief, a line for each step of its light.
func (x *Anew) Tell(ctx context.Context, st Kept, brief, story string) ([]Lit, error) {
	b, err := st.Brief(brief)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == story })
	if i < 0 {
		return nil, errors.New("the brief has no such story any more")
	}
	if x.of != b.ID {
		if err := x.train(ctx, until{st, b.ID}); err != nil {
			return nil, err
		}
		x.of = b.ID
	}
	_, step := trace.Start(ctx, "tell a story from the web alone")
	defer step.End(nil)
	out := []Lit{}
	for _, s := range x.web.Tell(x.web.Lens(postsOf(b, b.Stories[i])...), x.law) {
		out = append(out, x.held(x.web.Say(s.Hap, s.Say)))
	}
	return out, nil
}

// train pours everything st keeps into a new web and has it learn from that.
func (x *Anew) train(ctx context.Context, st Kept) (err error) {
	ctx, step := trace.Start(ctx, "learn the web of words anew")
	defer step.EndWith(&err)
	kept, err := Texts(st)
	if err != nil {
		return err
	}
	more := x.More
	*x = Anew{More: more, in: map[string][]int{}}
	var texts []core.Text
	for _, of := range slices.Sorted(maps.Keys(kept)) {
		texts = append(texts, kept[of])
		for _, line := range kept[of] {
			x.keep(of, line)
		}
	}
	if more != nil {
		others, err := more(ctx)
		if err != nil {
			return err
		}
		for i, t := range others {
			for _, line := range t {
				x.keep("more "+strconv.Itoa(i), line)
			}
		}
		texts = append(texts, others...)
	}
	x.web, x.law = core.Train(ctx, texts)
	step.Know(trace.Int("texts", len(texts)), trace.Int("words", len(x.web.Words)), trace.Int("happenings", len(x.web.Haps)))
	return ctx.Err()
}

// Texts is every post and page st keeps, whole where the app has it so, by what it is of.
func Texts(st Kept) (map[string]core.Text, error) {
	ids, err := st.Briefs()
	if err != nil {
		return nil, err
	}
	out := map[string]core.Text{}
	for _, id := range ids {
		b, err := st.Brief(id)
		if err != nil {
			continue // A damaged brief teaches nothing.
		}
		whole, err := st.Texts(id)
		if err != nil {
			return nil, err
		}
		for of, text := range textsOf(st, b, whole...) {
			out[of] = written(text)
		}
	}
	return out, nil
}

// postsOf is what the items of s say, each a text.
func postsOf(b store.Brief, s store.Story) []core.Text {
	var out []core.Text
	for _, id := range s.Items {
		if i := slices.IndexFunc(b.Items, func(it store.Item) bool { return it.ID == id }); i >= 0 {
			out = append(out, written(keptText{title: b.Items[i].Title, text: b.Items[i].Text}))
		}
	}
	return out
}

func (x *Anew) keep(of, said string) {
	words := saying(said)
	for w := range words {
		x.in[w] = append(x.in[w], len(x.said))
	}
	x.said = append(x.said, line{words, of})
}

// held is a line told, with how many of its words the one sentence has that has most of them.
func (x *Anew) held(line string) Lit {
	words, both := saying(line), map[int]int{}
	for w := range words {
		for _, i := range x.in[w] {
			both[i]++
		}
	}
	out := Lit{Line: line, From: []string{}, Parts: []Part{}, Says: len(words)}
	for _, i := range slices.Sorted(maps.Keys(both)) {
		if both[i] > out.Near {
			out.Near, out.From = both[i], []string{x.said[i].of}
		}
	}
	return out
}

// saying is the words of line that say something, those of more than three letters and the numbers.
func saying(line string) map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsFuncSeq(strings.ToLower(line), func(r rune) bool { return strings.ContainsRune(" ,.:;!?()\"“”'’", r) }) {
		if len(w) > 3 || strings.ContainsAny(w, "0123456789") {
			out[w] = true
		}
	}
	return out
}

// Articles is each article of a text of articles, a title on a line of its own, its lines under it, and a blank line
// before the next, as Simple English Wikipedia is kept.
func Articles(body []byte) []core.Text {
	var out []core.Text
	for _, block := range strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n\n") {
		title, text, _ := strings.Cut(strings.TrimSpace(block), "\n")
		if text == "" || strings.Contains(title, ". ") {
			title, text = "", strings.TrimSpace(block) // no title, as the first is cut off
		}
		if t := written(keptText{title: title, text: text}); len(t) > 0 {
			out = append(out, t)
		}
	}
	return out
}
