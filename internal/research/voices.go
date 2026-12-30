package research

import (
	"cmp"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"ethertimes/internal/grammar"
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

// voices is for each of out how many of all give the same short answer to q from somebody
// else than it and than each other: 0 for none, up to a half for one, and never quite 1.
// Each counts as much as its sentence fits the question, since one that hardly speaks of
// it says the same words of something else. The user is one where they said that a
// sentence giving it is right, but not for the story of the question about, whose own
// answers the hint is held against. An answer the grammar is less sure of counts too,
// since here a second page speaks for it.
func (r Run) voices(q store.Question, asks graph.Fact, about string, out, all []found) []float64 {
	cut := r.cutter()
	hear := func(f graph.Fact) (voice, bool) {
		a, ok := cut.AnswerIn(q.Text, f.Words)
		return voice{f, a.Text}, ok && a.Chance >= grammar.Sure/2
	}
	var heard []voice
	had := map[string]bool{}
	add := func(f graph.Fact) {
		if id := (store.Sentence{Words: f.Words, Page: f.Page}).ID(); !had[id] {
			had[id] = true
			if v, ok := hear(f); ok {
				heard = append(heard, v)
			}
		}
	}
	for _, f := range all {
		add(f.fact())
	}
	for _, s := range r.Archive.said(r.Archive.asks(q.Text), answersRead, func(p Page) bool { return p.Code }) {
		add(graph.Fact{Words: s.words, Page: s.page.Link, Title: s.page.Title, Day: s.page.At})
	}
	var right map[string]bool
	if r.Right != nil {
		right = r.Right(about)
	}
	says := make([]float64, len(out))
	for i, f := range out {
		v, ok := hear(f.fact())
		if !ok {
			continue
		}
		var same []voice
		for _, o := range heard {
			if graph.OneAnswer(v.answer, o.answer) {
				same = append(same, o)
			}
		}
		n := 0.0
		for _, o := range others(q.Text, v, same) {
			n += graph.Compare(asks, o.Fact, r.Verbs).Fit
		}
		if slices.ContainsFunc(append(same, v), func(o voice) bool { return right[store.Sentence{Words: o.Words, Page: o.Page}.ID()] }) {
			n++
		}
		says[i] = n / (1 + n)
	}
	return says
}

// others is those of same, who all answer question as v does, that have it from somebody
// else than v and than each other. One that copies another or has it from the same is one
// voice with it, and what the app wrote itself is none. Where v is the app's own, whoever
// comes first is taken for whom the app has it from.
func others(question string, v voice, same []voice) []voice {
	shared := stories.Terms(question + " " + v.answer)
	v.Fact = graph.Take(v.Fact)
	heard, out := []graph.Fact{v.Fact}, []voice(nil)
	from := [][]string{origins(v.Fact)}
	for _, o := range same {
		if o.Words == v.Words && o.Page == v.Page {
			continue
		}
		o.Fact = graph.Take(o.Fact)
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
// on no page of the web, like a brief of the app's own.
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
	out := []string{knownAs(site)}
	if from := f.Source(); from != "" {
		out = append(out, knownAs(from))
	}
	return out
}

// knownAs is the letters and digits of a name, so "The Block" is theblock.co and
// x.com/blockaid_ is Blockaid.
func knownAs(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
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
