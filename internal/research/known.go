package research

import (
	"cmp"
	"context"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/publicsuffix"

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
// nobody what X is. They are words of the language and no names, so no new
// project adds one.
const kindOfThing = `(?:protocol|chain|blockchain|network|rollup|layer[- ]?[123]|l[123]|stablecoin|token|exchange|dex|p?amm|bank|issuer|platform|company|startup|firm|client|wallet|upgrade|operator|service|market maker|marketplace|bridge|fund|project|builder|developer|standard|provider|lender|oracle|vault|foundation|organi[sz]ation|regulator|agency|app|application|cooperative|dao)s?`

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

// between is up to nine words that may stand before the kind of a thing.
const between = `((?:[\w’'.-]+,? ){0,9}?)`

// statesOf finds what a sentence says name is, "" where it says nothing of
// it: "Kleros is a protocol that settles disputes.", and of a sentence that
// tells other news too the name and what stands beside it alone, "Metis, an
// Ethereum layer-2 network", of one whose bridge stopped. After "the rival of
// Metis" what stands beside it is the rival, so the name begins its part of
// the sentence. The name is held to its capitals, the rest is not. A sentence
// with praise in it is cut after the kind, "Lighter is a zk rollup" of one "on
// a mission to revolutionize trading".
func statesOf(name string) func(sentence string) string {
	if name == "" || !utf8.ValidString(name) {
		return func(string) string { return "" }
	}
	x := `(?-i:` + regexp.QuoteMeta(name) + `)(?: (?:finance|protocol|network|chain|labs|mainnet))?(?: \([^)]{1,40}\))?`
	is := regexp.MustCompile(`(?i)^(?:["“(]|the )?(` + x + ` (?:is|are) (an?|the|one of the|ethereum['’]s) ` + between + kindOfThing + `)((?:[^\w-].*)?)$`)
	beside := regexp.MustCompile(`(?i)(?:^|[^\w,] )(` + x + `, (an?|the) ` + between + kindOfThing + `)((?:[^\w.,;-][^.,;]*)?),`)
	return func(sentence string) string {
		if strings.HasSuffix(sentence, "?") {
			return ""
		}
		m := is.FindStringSubmatch(sentence)
		if m == nil {
			m = beside.FindStringSubmatch(sentence)
		}
		if m == nil || !ofKind(m[2], m[3], m[4]) || stories.Praises(m[1]) {
			return ""
		}
		said := m[1]
		if !stories.Praises(m[4]) {
			said += m[4]
		}
		if n := utf8.RuneCountInString(said); n < isLeast || n > isMost {
			return ""
		}
		return said
	}
}

// ofKind says the kind is what the thing is, by its article, the words
// between the two and what follows: "the target of a lawsuit by the agency" is
// no agency, "the 1st of 8 protocols" says where it stands this week, "the
// Foundation said" is another's name, and "the protocol's module" is no
// protocol.
func ofKind(article, words, after string) bool {
	if strings.EqualFold(article, "the") && words == "" || strings.HasPrefix(after, "'s") || strings.HasPrefix(after, "’s") || tells.MatchString(after) {
		return false
	}
	return !elsewise.MatchString(words)
}

var (
	// tells is a word of saying right after the kind.
	tells = regexp.MustCompile(`(?i)^ (?:said|says|told|wrote|added|reported|announced)\b`)
	// elsewise is a word that ties the kind to another thing, or a rank, which
	// another takes tomorrow.
	elsewise = regexp.MustCompile(`(?i)(?:^|[ -])(?:of|in|to|for|by|from|with|on|at|as|than|that|who|which|whose|and|or|but|is|was|are|were|be|been|has|had|have|not|no|away|another|same|other|first|second|third|last|latest|next|only|[\w]+est|most|more|top|\d+(?:st|nd|rd|th))\b`)
)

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
// that says it: the user's own notes, the story's items and the pages the run
// read, and last DefiLlama's list of projects, Run.Listed. Nothing the
// readers were told of twice is looked up. What a run before found stays
// where this one finds nothing.
func (r Run) whatItIs(ctx context.Context, st *state) {
	if is := st.res.Is; is != nil && named(st.headline, is.Name) == 0 {
		// The story is called by another name since.
		st.res.Is = nil
	}
	for _, name := range st.things() {
		if r.Archive.told(name) >= knownBefore {
			if is := st.res.Is; is != nil && is.Name == name {
				st.res.Is = nil
			}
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
	take := func(page, text string) {
		// What a brief told is the app's own words, no source.
		if !strings.Contains(text, name) || strings.HasPrefix(page, earlierScheme) {
			return
		}
		for _, words := range stories.Sentences(text) {
			words = says(strings.TrimSpace(strings.TrimPrefix(words, store.FactMark)))
			if words == "" {
				continue
			}
			// The shortest says it with the least beside it.
			if best == nil || cmp.Or(cmp.Compare(len(words), len(best.Words)), cmp.Compare(words, best.Words), cmp.Compare(page, best.Page)) < 0 {
				best = &store.Is{Name: name, Words: words, Page: page, From: store.IsRead}
			}
		}
	}
	for _, f := range st.res.Facts {
		take(f.Page, f.Words())
	}
	for _, p := range slices.Concat(slices.Collect(maps.Values(st.items)), st.had) {
		take(p.Link, p.Title+"\n"+cmp.Or(p.Whole, p.Text))
	}
	// What the app kept of other stories is not looked through: by the name
	// alone Polygon's Plasma bridge was the chain Plasma.
	if best != nil || r.Listed == nil {
		return best
	}
	if l, ok := r.Listed(ctx, name); ok && st.leadsTo(l) {
		return &store.Is{Name: name, Words: l.Words, Page: l.Page, From: store.IsNamed}
	}
	return nil
}

// Listed is what a list says of the project it has by a name: Words what it
// is, Page the list's own page of it, Site its site and Handle its account on
// X, each "" where the list has none.
type Listed struct{ Words, Page, Site, Handle string }

// leadsTo says the story is about the project l, and not about another of
// its name: a link of its items or of the pages read goes to the project's
// page on the list, its site or its account, or its items name that account or
// are the list's own numbers.
// By the name alone Electra, Ethereum's upgrade, was an exchange, and at least
// 10 of the 104 names found in the stories of 16 to 26 December 2026 were
// another project.
func (st *state) leadsTo(l Listed) bool {
	// A finding of DefiLlama's names the project as DefiLlama does.
	if st.core != "" && slices.ContainsFunc(slices.Collect(maps.Values(st.items)), func(p Page) bool { return host(p.Link) == host(l.Page) && host(l.Page) != "" }) {
		return true
	}
	account := strings.ToLower(l.Handle)
	if account != "" {
		if strings.EqualFold(st.by, account) {
			return true
		}
		for _, p := range st.items {
			if slices.ContainsFunc(strings.Fields(p.Title+" "+p.Text), func(w string) bool {
				return strings.HasPrefix(strings.TrimLeft(w, `("“.`), "@") && strings.EqualFold(strings.TrimPrefix(bareWord(w), "@"), account)
			}) {
				return true
			}
		}
	}
	return slices.ContainsFunc(st.links(), func(link string) bool {
		if under(link, l.Page) || under(link, l.Site) {
			return true
		}
		at := host(link)
		return account != "" && (at == "x.com" || at == "twitter.com") && under(strings.ToLower(link), "https://"+at+"/"+account)
	})
}

// links are the addresses of the story's items and of the pages read, and
// what they link to.
func (st *state) links() []string {
	var out []string
	for _, p := range slices.Concat(slices.Collect(maps.Values(st.items)), st.had) {
		out = append(append(out, p.Link), p.Links...)
	}
	for _, t := range st.res.Trail {
		out = append(out, t.Link)
	}
	return out
}

// under says link is the page at address or one below it. Of an address with
// no path, a site, any page of its domain is: docs.kleros.io for
// https://kleros.io.
func under(link, address string) bool {
	a, err := url.Parse(address)
	if err != nil || a.Hostname() == "" {
		return false
	}
	l, err := url.Parse(link)
	if err != nil || l.Hostname() == "" {
		return false
	}
	of, err := publicsuffix.EffectiveTLDPlusOne(a.Hostname())
	at, err2 := publicsuffix.EffectiveTLDPlusOne(l.Hostname())
	if err != nil || err2 != nil || of != at {
		return false
	}
	path := strings.TrimSuffix(a.Path, "/")
	return path == "" || l.Path == path || strings.HasPrefix(l.Path, path+"/")
}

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
// what stands before that, its article, what is between and what follows. The
// user dictates, so it is looser than statesOf: "Move network is a separate
// L1".
var statesKind = regexp.MustCompile(`(?i)^(.*?) (?:is|are) (an?|its own|the|one of the) ` + between + `(?:` + kindOfThing + `|prop am)\b(.*)$`)

// ofHisOwn is a word of a sentence that says what the user thinks of a story
// rather than what a thing is, so it stays with the story it is about.
var ofHisOwn = regexp.MustCompile(`(?i)\b(?:i|i'm|me|my|we|us|our|you|story|stories|draft|drafts|blurb|headline|brief|think|maybe|probably|should)\b`)

// notedBefore is how many words a note says before what a thing is at most,
// its name among them. In a longer one another thing is what is meant.
const notedBefore = 4

// noted is the newest sentence of the user's notes that says what name is,
// "" for none. A note says Goliath where the headline says Goliath AMM, so
// the first word of the name is enough where the headline of the note's own
// story has all of it: Titan Locker's note says nothing of Titan Builder.
func (a *Archive) noted(name string) string {
	if a == nil {
		return ""
	}
	first, _, _ := strings.Cut(name, " ")
	for _, n := range a.notes {
		m := statesKind.FindStringSubmatch(n.Words)
		if m != nil && len(strings.Fields(m[1])) <= notedBefore && named(m[1], first) > 0 && named(n.Headline, name) > 0 &&
			ofKind(m[2], m[3], m[4]) && !ofHisOwn.MatchString(n.Words) {
			return n.Words
		}
	}
	return ""
}
