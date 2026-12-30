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

// The weight of a fact is who else tells it, from what they know themselves. The app does
// not settle for one page, nor for the language model's pick among sentences. The graph
// says who tells it, and here is said which of them are one voice, since that takes
// knowing the web.
//
// It is kept nowhere and worked out when asked for, over all the app has kept so far, so a
// page put right or taken away takes its voice along.
//
// It says that a fact is likely true and never that it answers a question: three sites that
// tell what a pool lost say nothing of its balance. So it is a hint of its own beside how
// well a sentence fits, moves none of them up, and what the user presses on Memory teaches
// what it is worth, see Trust in internal/memory.

// voicesRead is how many sentences that share the rarest words of a small fact are asked
// whether they tell it, and voicesShare the least share of its words, each counted by how
// rare it is, that one has to have. To tell a fact is to say all of it.
const (
	voicesRead  = 40
	voicesShare = 0.5
)

// voices is how many besides f tell its small fact at i, in memory and among near, what the
// run has at hand: 0 for none, a half for one, and never quite 1. The user is one where they
// said that a sentence telling it is right, but not for the story of the question about,
// whose own answers the hint is held against. A verb is placed only where all else of the
// fact is told, so it costs nothing for the many that tell something else.
func (r Run) voices(ctx context.Context, points func(context.Context, []string) ([][]float32, error), f graph.Fact, i int, about string, near []graph.Fact) float64 {
	asked, rare := r.Archive.asks(f.Says(i)), r.Archive.asks(f.Words+" "+f.Title)
	var held []graph.Fact
	for _, s := range r.Archive.said(asked, voicesRead, voicesShare, nil) {
		held = append(held, graph.Fact{Words: s.words, Page: s.page.Link, Title: s.page.Title, Day: s.page.At, Given: store.GivenIn(s.words, s.page.Given)})
	}
	var tell []graph.Fact
	for _, b := range slices.Concat(near, graph.TakeAll(held)) {
		if b.Page == f.Page && b.Words == f.Words {
			continue
		}
		told := f.ToldBy(b, i, r.Verbs, rare.of)
		if told.ButAct() && r.Verbs.Place(ctx, points, f, b) == nil {
			told = f.ToldBy(b, i, r.Verbs, rare.of)
		}
		if told.Known() {
			tell = append(tell, b)
		}
	}
	n := float64(len(others(f, i, tell)))
	if r.Right != nil {
		if right := r.Right(about); slices.ContainsFunc(append(tell, f), func(b graph.Fact) bool { return right[store.Sentence{Words: b.Words, Page: b.Page}.ID()] }) {
			n++
		}
	}
	return n / (1 + n)
}

// others is those of tell that have the small fact at i of f from somebody else than f and
// than each other. One that copies another or has it from the same is one voice with it,
// and what the app wrote itself is none.
func others(f graph.Fact, i int, tell []graph.Fact) []graph.Fact {
	fact := stories.Terms(f.Says(i))
	heard, out := []graph.Fact{f}, []graph.Fact(nil)
	for _, b := range tell {
		from := origins(b)
		if len(from) == 0 {
			continue
		}
		if !slices.ContainsFunc(heard, func(o graph.Fact) bool {
			return slices.ContainsFunc(origins(o), func(name string) bool { return slices.Contains(from, name) }) || copies(fact, o.Words, b.Words)
		}) {
			out = append(out, b)
		}
		heard = append(heard, b) // what repeats one of them is theirs too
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

// copies says that one of two sentences that tell fact has it from the other: all its words
// stand there in a row, or more than 7 in 10 of those that are not of the fact do in the
// same order. Two that tell one fact share its names and amounts either way, so only what
// they say around it tells.
func copies(fact []string, a, b string) bool {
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
		return slices.DeleteFunc(words, func(w string) bool { return slices.Contains(fact, w) })
	}
	x, y = around(x), around(y)
	return 10*inOrder(x, y) > 7*min(len(x), len(y))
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
