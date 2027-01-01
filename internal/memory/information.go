package memory

import (
	"cmp"
	"context"
	"hash/maphash"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Information is the information space: every post and page the app keeps, of every story alike,
// poured whole into one web of words. Nothing in it is a fact or a guess, so nothing
// has to be right for a sentence to go in. What the words mean to each other comes on top, see
// docs/decisions/2027-01-01-one-memory-of-words.md. Its zero value is ready to use.
type Information struct {
	bubbles.Space
	mu   sync.Mutex
	held store.PerBrief[map[string]version]
	// poured is the version of each text that is in the space.
	poured map[string]version
}

// version is one of the texts a name has over the briefs: a page is a teaser in one and
// whole in the next.
type version struct {
	letters int
	sum     uint64
}

var seed = maphash.MakeSeed()

// keptText is a text the app keeps, under the name the space knows it by.
type keptText struct {
	title, text string
	day         time.Time
}

func (t keptText) version() version {
	return version{len(t.title) + len(t.text), maphash.String(seed, t.title+"\n"+t.text)}
}

// Kept is where the texts are: the store.
type Kept interface {
	store.BriefReader
	Briefs() ([]string, error)
	// Pages is the pages research read for a story of brief.
	Pages(brief, story string) []store.ResearchPage
}

// Poured is what one Pour changed, and what the space holds after it.
type Poured struct {
	In, Out int
	bubbles.Size
}

// Pour brings the space to what st keeps now: the texts that are new, in the order of their
// briefs, and out with those forgotten since. Only briefs written since the last Pour are read.
func (in *Information) Pour(ctx context.Context, st Kept) (Poured, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	ids, err := st.Briefs()
	if err != nil {
		return Poured{}, err
	}
	in.held.Keep(ids)
	// read is the texts of the briefs this Pour reads, and fullest the version of each text
	// that says the most, with the brief it is in.
	read := map[string]map[string]keptText{}
	of := func(id string) (map[string]version, error) {
		return in.held.Of(st, id, func(b store.Brief) map[string]version {
			read[id] = textsOf(st, b)
			out := map[string]version{}
			for name, t := range read[id] {
				out[name] = t.version()
			}
			return out
		})
	}
	type best struct {
		version
		brief string
	}
	fullest := map[string]best{}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return Poured{}, err
		}
		has, err := of(id)
		if err != nil {
			// A damaged brief holds nothing until it is mended.
			continue
		}
		for name, v := range has {
			if had, ok := fullest[name]; !ok || v.letters > had.letters {
				fullest[name] = best{v, id}
			}
		}
	}
	var out []string
	for name, v := range in.poured {
		if fullest[name].version != v {
			out = append(out, name)
			delete(in.poured, name)
		}
	}
	in.Forget(out...)
	wanted := map[string][]string{}
	for name, b := range fullest {
		if _, ok := in.poured[name]; !ok {
			wanted[b.brief] = append(wanted[b.brief], name)
		}
	}
	if in.poured == nil {
		in.poured = map[string]version{}
	}
	p := Poured{Out: len(out)}
	for _, id := range ids {
		if len(wanted[id]) == 0 {
			continue
		}
		if read[id] == nil {
			b, err := st.Brief(id)
			if err != nil {
				continue
			}
			read[id] = textsOf(st, b)
		}
		texts := read[id]
		slices.SortFunc(wanted[id], func(x, y string) int {
			return cmp.Or(texts[x].day.Compare(texts[y].day), cmp.Compare(x, y))
		})
		for _, name := range wanted[id] {
			if err := ctx.Err(); err != nil {
				return Poured{}, err
			}
			t, ok := texts[name]
			if !ok {
				continue
			}
			in.Space.Pour(bubbles.Text{Of: name, Day: t.day, Lines: linesOf(t)})
			in.poured[name] = t.version()
			p.In++
		}
	}
	p.Size = in.Size()
	return p, nil
}

// textsOf is the posts and pages b holds, by their links, and by its ID a post without one and a
// finding, since many share the page of their dashboard. Changes to code are left out, which are no news. So is every
// page of an earlier brief, which has no link: a language model wrote it.
func textsOf(st Kept, b store.Brief) map[string]keptText {
	out, code := map[string]keptText{}, map[string]bool{}
	add := func(name string, t keptText) {
		if name != "" && len(t.title)+len(t.text) > len(out[name].title)+len(out[name].text) {
			out[name] = t
		}
	}
	for _, it := range b.Items {
		link := store.PageLink(it.URL)
		if it.Code {
			code[link] = true
			continue
		}
		if it.Kind == "finding" {
			link = ""
		}
		add(cmp.Or(link, it.ID), keptText{it.Title, it.Text, it.At})
		for _, l := range it.Linked {
			add(store.PageLink(l.URL), keptText{l.Title, l.Text, time.Time{}})
		}
	}
	for _, s := range b.Stories {
		for _, p := range st.Pages(b.ID, s.ID) {
			add(store.PageLink(p.Link), keptText{p.Title, p.Text, p.Day})
		}
	}
	maps.DeleteFunc(out, func(name string, _ keptText) bool { return code[name] })
	return out
}

// linesOf is t as its lines, its title first, each as its words: a sentence, a heading, an entry
// of a list or a row of a table, and none is joined to the next.
func linesOf(t keptText) [][]string {
	var out [][]string
	add := func(line string) {
		if w := grammar.Words(line); len(w) > 0 {
			out = append(out, w)
		}
	}
	add(t.title)
	for line := range strings.Lines(t.text) {
		line = strings.TrimSpace(line)
		if line == strings.TrimSpace(t.title) {
			continue
		}
		if store.Tabled(line) {
			add(store.Unmarked(line))
			continue
		}
		for _, s := range stories.Sentences(store.Unmarked(line)) {
			add(s)
		}
	}
	return out
}
