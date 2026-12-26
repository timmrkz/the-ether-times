package research

import (
	"cmp"
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A story names a project its readers never heard of, and no draft says what
// it is: "I am still not sure what RFQ is", the user wrote of one, and of
// another that nobody understands how its names relate. Asked for what the
// thing is, the language model picked a sentence that says something else for
// 7 of 17 stories and was sure of 5 of them, so Go looks for a sentence of
// the one form that says it, "Kleros is a protocol …", in what the app has,
// and finds none far more often than a wrong one. See
// docs/decisions/2026-12-26-what-a-thing-is.md.

// kindOfThing is the words that say of what kind a thing of the news is. A
// sentence that says X is a something else, a problem or a first step, tells
// nobody what X is.
const kindOfThing = `(?:protocol|chain|blockchain|network|rollup|layer[- ]?[123]|l[123]|stablecoin|token|exchange|dex|p?amm|bank|issuer|platform|company|startup|firm|client|wallet|upgrade|service|market maker|marketplace|bridge|fund|project|builder|developer|standard|provider|lender|oracle|vault|foundation|organi[sz]ation|regulator|agency|app|application|cooperative|dao)s?`

// The letters a sentence that says what a thing is has at least and at most:
// under it is a label, over it a paragraph that lost its full stops.
const (
	isLeast = 25
	isMost  = 300
)

// knownBefore is how many stories the briefs before ran that name a thing
// before its readers know it, so no draft says what it is again.
const knownBefore = 2

// thingsAsked is how many names of a headline are looked up, the first
// first: what a story is about stands early in it.
const thingsAsked = 3

// statesOf finds what a sentence says name is, "" where it says nothing of
// it: the whole of "Kleros is a protocol …", and of a sentence that tells
// other news too the name and what stands beside it alone, "Metis, an
// Ethereum layer-2 network", of one whose bridge stopped. The name is held to
// its capitals, the rest is not. One that calls it the first of its kind
// boasts, and says little else. After "the rival of Metis" what stands beside
// it is the rival, so the name begins its part of the sentence.
func statesOf(name string) func(sentence string) string {
	x := `(?-i:` + regexp.QuoteMeta(name) + `)(?: (?:finance|protocol|network|chain|labs|mainnet))?(?: \([^)]{1,40}\))?`
	words := `(?:[\w'’.-]+,? ){0,9}?`
	is := regexp.MustCompile(`(?i)^(?:["“(]|the )?` + x + ` (?:is|are) (?:an?|the|one of the|ethereum['’]s) ` + words + kindOfThing + `\b`)
	beside := regexp.MustCompile(`(?i)(?:^|[^\w,] )(` + x + `, (?:an?|the) ` + words + kindOfThing + `\b[^.,;]*),`)
	return func(sentence string) string {
		said := sentence
		if !is.MatchString(said) {
			m := beside.FindStringSubmatch(sentence)
			if m == nil {
				return ""
			}
			said = m[1]
		}
		if n := utf8.RuneCountInString(said); n < isLeast || n > isMost || strings.HasSuffix(sentence, "?") || strings.Contains(said, " the first ") {
			return ""
		}
		return said
	}
}

// things are the names of the story that may be looked up: those of its
// headline, each once, the longest a headline writes together first, Panoptic
// V2 before Panoptic. An everyday word is none, see subject.plain.
func (st *state) things() []string {
	var out []string
	for _, n := range st.subject.names {
		if named(st.headline, n) > 0 && !slices.Contains(out, n) && len(out) < thingsAsked {
			out = append(out, n)
		}
	}
	return out
}

// whatItIs finds what the thing the story is about is, in the first place
// that says it: the user's own notes, the pages the run read, what the app
// kept, and last DefiLlama's list of projects, Run.Listed. Nothing the
// readers were told of twice is looked up. What a run before found stays
// where this one finds nothing.
func (r Run) whatItIs(ctx context.Context, st *state) {
	if is := st.res.Is; is != nil && named(st.headline, is.Name) == 0 {
		// The story is called by another name since.
		st.res.Is = nil
	}
	for _, name := range st.things() {
		if r.Archive.told(name) >= knownBefore {
			continue
		}
		if is := r.lookUp(ctx, st, name); is != nil {
			st.res.Is = is
			return
		}
	}
}

// lookUp is what name is, nil where no place says so.
func (r Run) lookUp(ctx context.Context, st *state, name string) *store.Is {
	if words := r.Archive.noted(name); words != "" {
		return &store.Is{Name: name, Words: words, From: store.IsNoted}
	}
	says := statesOf(name)
	var best *store.Is
	take := func(from, page, text string) {
		if !strings.Contains(text, name) {
			return
		}
		for _, words := range stories.Sentences(text) {
			words = says(strings.TrimSpace(strings.TrimPrefix(words, store.FactMark)))
			if words == "" {
				continue
			}
			// The shortest says it with the least beside it.
			if best == nil || cmp.Or(cmp.Compare(len(words), len(best.Words)), cmp.Compare(words, best.Words), cmp.Compare(page, best.Page)) < 0 {
				best = &store.Is{Name: name, Words: words, Page: page, From: from}
			}
		}
	}
	for _, f := range st.res.Facts {
		take(store.IsRead, f.Page, f.Words())
	}
	for _, p := range slices.Concat(slices.Collect(maps.Values(st.items)), st.had) {
		take(store.IsRead, p.Link, p.Title+"\n"+cmp.Or(p.Whole, p.Text))
	}
	// Letters alone stand for many things, ICE for an exchange, an agency
	// and a coin, so only the story's own pages say which.
	if best != nil || letters.MatchString(name) {
		return best
	}
	for _, p := range r.Archive.Search(name, isPages, func(p Page) bool {
		// What a brief told is the app's own words, no source.
		return strings.HasPrefix(p.Link, earlierScheme)
	}) {
		take(store.IsKept, p.Link, p.Title+"\n"+p.Text)
	}
	if best != nil || r.Listed == nil {
		return best
	}
	if is, ok := r.Listed(ctx, name); ok {
		return &store.Is{Name: name, Words: is.Words, Page: is.Page, From: store.IsNamed}
	}
	return nil
}

// letters is a name of capitals alone, at most four.
var letters = regexp.MustCompile(`^[A-Z0-9]{1,4}$`)

// isPages is how many pages of the archive that name a thing are looked
// through for what it is.
const isPages = 40

// told is in how many stories of earlier briefs, as their readers read them,
// name stands.
func (a *Archive) told(name string) int {
	if a == nil {
		return 0
	}
	n := 0
	for _, p := range a.parts {
		for _, pg := range p.pages {
			if !strings.HasPrefix(pg.Link, earlierScheme) {
				continue
			}
			if read, _, _ := strings.Cut(pg.Text, "\n\n"); named(read, name) > 0 {
				n++
			}
		}
	}
	return n
}

// Noted is one sentence of the user's note on a story, with the headline of
// that story, which says what the note is about.
type Noted struct{ Headline, Words string }

// NotesOf is the sentences of the user's notes on the stories of b that say
// what something is.
func NotesOf(b store.Brief) []Noted {
	var out []Noted
	for _, s := range b.Stories {
		for _, words := range stories.Sentences(s.Note) {
			if words = strings.TrimSpace(words); statesKind.MatchString(words) && !strings.HasSuffix(words, "?") {
				out = append(out, Noted{Headline: s.Headline, Words: words})
			}
		}
	}
	return out
}

// statesKind is a sentence of a note that says a thing is of a kind, with
// what stands before that. The user dictates, so it is looser than statesOf:
// "Move network is a separate L1".
var statesKind = regexp.MustCompile(`(?i)^(.*?) (?:is|are) (?:an?|its own|the|one of the) (?:[\w'’.-]+,? ){0,6}?(?:` + kindOfThing + `|am)\b`)

// notedBefore is how many words a note says before what a thing is at most,
// its name among them. In a longer one another thing is what is meant.
const notedBefore = 4

// noted is the newest sentence of the user's notes that says what name is,
// "" for none. A note says Goliath where the headline says Goliath AMM, so
// the first word of the name is enough, on a story whose headline names it.
func (a *Archive) noted(name string) string {
	if a == nil {
		return ""
	}
	first, _, _ := strings.Cut(name, " ")
	for _, n := range a.notes {
		m := statesKind.FindStringSubmatch(n.Words)
		if m != nil && len(strings.Fields(m[1])) <= notedBefore && named(m[1], first) > 0 && named(n.Headline, first) > 0 {
			return n.Words
		}
	}
	return ""
}
