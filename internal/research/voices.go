package research

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"ethertimes/internal/graph"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The weight of a fact is who else tells it, from what they know themselves, so the app
// does not settle for one page, nor for the language model's pick among sentences. The
// question says which part of a fact counts: whoever gives the same answer to it tells the
// same fact, in whatever words, and two that agree on all but that part do not.
//
// It is kept nowhere and worked out when asked for, over what the run read and all the app
// has kept so far, so a page put right or taken away takes its voice along.
//
// It says that an answer is likely true and never that it is one to this question: three
// sites that tell what a pool lost say nothing of its balance. So it is a hint of its own
// beside how well a sentence fits, moves none of them up, and what the user presses on
// Memory teaches what it is worth, see Trust in internal/memory.

// voice is a sentence that answers a question.
type voice struct {
	graph.Fact
	answer string
}

// voices is for each of out how many of all, and of what the app kept, give the same short
// answer to q from somebody else than it and than each other: 0 for none, up to a half for
// one, and never quite 1. Each counts as much as its sentence speaks of what q asks, see
// speaks, since the same words are said of much else. The user is one where they said that
// a sentence giving it is right, but not for the story of the question about, whose own
// answers the hint is held against. Without the reading model nobody says what a sentence
// answers, and it is 0.
func (r Run) voices(ctx context.Context, q store.Question, asks graph.Fact, about string, out, all []found) []float64 {
	for _, s := range r.Archive.said(r.Archive.asks(q.Text), answersRead, func(p Page) bool { return p.Code }) {
		all = append(all[:len(all):len(all)], foundOf(again{page: s.page.Link, title: s.page.Title, words: s.words, day: s.page.At}, s.share))
	}
	var heard []voice
	had := map[string]bool{}
	for _, f := range r.readFor(ctx, q.Text, out, all) {
		if id := (store.Sentence{Words: f.words, Page: f.page}).ID(); !had[id] {
			had[id] = true
			if words, ok := f.answer(); ok {
				heard = append(heard, voice{f.fact(), words})
			}
		}
	}
	var right map[string]bool
	if r.Right != nil {
		right = r.Right(about)
	}
	says := make([]float64, len(out))
	for i, f := range out {
		words, ok := f.answer()
		if !ok {
			continue
		}
		v := voice{graph.Take(f.fact()), words}
		same := v.same(heard)
		n := 0.0
		for _, o := range others(q.Text, v, same) {
			n += speaks(asks, o.Fact, r.Verbs)
		}
		if slices.ContainsFunc(append(same, v), func(o voice) bool { return right[store.Sentence{Words: o.Words, Page: o.Page}.ID()] }) {
			n++
		}
		says[i] = n / (1 + n)
	}
	return says
}

// readFor is all with those marked that nobody read for question yet and that have in them
// what one of out answers. Hardly any of the others can give that answer, and the reading
// model takes its time over each.
func (r Run) readFor(ctx context.Context, question string, out, all []found) []found {
	var answers []string
	for _, f := range out {
		if words, ok := f.answer(); ok {
			answers = append(answers, words)
		}
	}
	all = slices.Clone(all)
	var at []int
	var said []string
	for i, f := range all {
		if !f.read && slices.ContainsFunc(answers, func(answer string) bool { return graph.MayGive(f.words, answer) }) {
			at, said = append(at, i), append(said, f.words)
		}
	}
	if r.Mark == nil || len(said) == 0 {
		return all
	}
	marks, err := r.Mark(ctx, question, said)
	if err != nil || len(marks) != len(said) {
		return all
	}
	for i, m := range marks {
		all[at[i]].mark, all[at[i]].read = m, true
	}
	return all
}

// same is those of all that give the answer of v, and say it as v does: as so, as not so or
// as only planned.
func (v voice) same(all []voice) []voice {
	denied, open, ok := v.Stands(v.answer)
	var out []voice
	for _, o := range all {
		if !ok || !graph.OneAnswer(v.answer, o.answer) {
			continue
		}
		o.Fact = graph.Take(o.Fact)
		if d, p, says := o.Stands(o.answer); says && d == denied && p == open {
			out = append(out, o)
		}
	}
	return out
}

// speaks is how much f speaks of what a question asks, from 0 to 1: how well it fits, and
// how many of the names in the question it or its page's title has. What one bridge lost
// says nothing of another that lost as much.
func speaks(asks, f graph.Fact, verbs *graph.Verbs) float64 {
	fit := graph.Compare(asks, f, verbs).Fit
	if len(asks.Nodes) == 0 {
		return fit
	}
	named := 0
	for _, n := range asks.Nodes {
		if f.Names(n) {
			named++
		}
	}
	return fit * float64(named) / float64(len(asks.Nodes))
}

// others is those of same, who all answer question as v does, that have it from somebody
// else than v and than each other. One that copies another or has it from the same is one
// voice with it, and what the app wrote itself is none. Where v is the app's own, whoever
// comes first is taken for whom the app has it from.
func others(question string, v voice, same []voice) []voice {
	shared := stories.Terms(question + " " + v.answer)
	heard, out := []graph.Fact{v.Fact}, []voice(nil)
	from := [][]string{origins(v.Fact)}
	for _, o := range same {
		if o.Words == v.Words && o.Page == v.Page {
			continue
		}
		by := origins(o.Fact)
		if len(by) == 0 {
			continue
		}
		one := false
		for i, h := range heard {
			one = one || len(from[i]) == 0 && len(heard) == 1 || slices.ContainsFunc(from[i], func(name string) bool { return slices.Contains(by, name) }) || copies(shared, h.Words, o.Words)
		}
		if !one {
			out = append(out, o)
		}
		heard, from = append(heard, o.Fact), append(from, by) // what repeats one of them is theirs too
	}
	return out
}

// origins is by what names f's teller is known: whose page it is and whom its sentence says
// it has it from. Two that share one are no two who know: two papers that quote one
// company, one paper twice, or a company on its own site and account. None for what stands
// on no page of the web, like a brief of the app's own, and for one who has it from
// somebody it doesn't name.
func origins(f graph.Fact) []string {
	site := sources.NameOf(f.Page)
	if kind := KindOf(f.Page); kind == KindPost || kind == KindCode { // many write there, each under their name
		if u, err := url.Parse(f.Page); err == nil {
			author, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
			site = cmp.Or(author, site)
		}
	}
	if site == "" {
		return nil
	}
	names, unnamed := f.Sources()
	if unnamed {
		return nil // whoever that is may be the other one
	}
	out := []string{knownAs(site)}
	for _, from := range names {
		out = append(out, knownAs(from))
	}
	return out
}

// knownAs is the letters and digits of a name without its "the", so what The Block says is
// theblock.co's and x.com/blockaid_ is Blockaid.
func knownAs(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
	return cmp.Or(strings.TrimPrefix(name, "the"), name)
}

// copies says that one of two sentences has it from the other: all its words stand there in
// a row, or more than 7 in 10 of those that are not of shared do in the same order. Two
// that answer one question share its names and the answer either way, so only what they
// say around it tells, and a word or two there is chance.
func copies(shared []string, a, b string) bool {
	x, y := stories.Terms(a), stories.Terms(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	for at := range len(y) - len(x) + 1 {
		if slices.Equal(x, y[at:at+len(x)]) {
			return true
		}
	}
	around := func(words []string) []string {
		return slices.DeleteFunc(words, func(w string) bool { return slices.Contains(shared, w) })
	}
	x, y = around(x), around(y)
	in := inOrder(x, y)
	return in >= 3 && 10*in > 7*min(len(x), len(y))
}

// inOrder is how many words a and b have in the same order, whatever stands between them.
func inOrder(a, b []string) int {
	run := make([]int, len(b)+1) // of a so far and of b up to each word
	for _, w := range a {
		before := 0
		for j, o := range b {
			here := run[j+1]
			if w == o {
				run[j+1] = before + 1
			} else {
				run[j+1] = max(here, run[j])
			}
			before = here
		}
	}
	return run[len(b)]
}
