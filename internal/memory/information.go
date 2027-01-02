package memory

import (
	"cmp"
	"context"
	"hash/maphash"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
	"ethertimes/internal/holds"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Information is the information space: every post and page the app keeps, of every story alike,
// poured whole into one web of words. Nothing in it is a fact or a guess, so nothing
// has to be right for a sentence to go in. What the words mean to each other comes on top, see
// docs/decisions/2027-01-01-one-memory-of-words.md. Its zero value is ready to use.
type Information struct {
	// space is changed by Pour alone, which knows what is in it.
	space bubbles.Space
	// mu lets one Pour work at a time: a Collect and a research end side by side.
	mu   sync.Mutex
	held store.PerBrief[map[string]version]
	// poured is the version of each text that is in the space, and home the brief it was poured from.
	poured map[string]version
	home   map[string]string
}

// Find is the word spelled so, see bubbles.Space.
func (in *Information) Find(spelled string) (bubbles.Word, bool) { return in.space.Find(spelled) }

// Spelled is w in small letters, see bubbles.Space.
func (in *Information) Spelled(w bubbles.Word) string { return in.space.Spelled(w) }

// Tellings is every line w stands in, see bubbles.Space.
func (in *Information) Tellings(w bubbles.Word) []bubbles.Telling { return in.space.Tellings(w) }

// Space is the web itself, to read.
func (in *Information) Space() *bubbles.Space { return &in.space }

// version is one of the texts a name has over the briefs, and day the second it came out, 0 for
// not known.
type version struct {
	letters int
	sum     uint64
	day     int64
}

// after is the version a text has once v was kept after had: what a page says now comes before
// what it said, but for a teaser of it, which is not half as long. Its day is any of the two
// that knows one.
func (v version) after(had version) version {
	day := cmp.Or(v.day, had.day)
	if 2*v.letters < had.letters {
		v, day = had, cmp.Or(had.day, v.day)
	}
	v.day = day
	return v
}

var seed = maphash.MakeSeed()

// keptText is a text the app keeps, under the name the space knows it by.
type keptText struct {
	title, text string
	day         time.Time
}

func (t keptText) version() version {
	v := version{letters: len(t.title) + len(t.text), sum: maphash.String(seed, t.title+"\n"+t.text)}
	if !t.day.IsZero() {
		v.day = t.day.Unix()
	}
	return v
}

// Kept is where the texts are: the store.
type Kept interface {
	store.BriefReader
	Briefs() ([]string, error)
	// PagesIn is every page research kept in brief.
	PagesIn(brief string) []store.ResearchPage
	// Texts is every text the app was given for brief, as its source gave it, whole.
	Texts(brief string) ([]store.Text, error)
}

// Poured is what one Pour changed, the texts and the words in them, and what the space holds after it.
type Poured struct {
	In, Out int
	Read    int
	bubbles.Size
}

// Pour brings the space to what st keeps now: the texts that are new, in the order of their
// briefs, and out with those forgotten since. Only briefs written since the last Pour are read,
// one at a time, and no text is held on to. One stopped halfway goes on with the next. It is a step
// of the run it is a part of, which says how much went in and what the space holds after it.
func (in *Information) Pour(ctx context.Context, st Kept) (p Poured, err error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	run := ctx
	ctx, step := trace.Start(ctx, "pour the news into memory")
	defer func() {
		p.Size = in.space.Size()
		step.Know(trace.Int("texts", p.In), trace.Int("texts_out", p.Out), trace.Int("words", p.Read), trace.Int("knows", p.Words), trace.Int("of_texts", p.Texts))
		step.End(err)
		if p.In+p.Out > 0 {
			weighed(run, "kept", in)
		}
	}()
	ids, err := st.Briefs()
	if err != nil {
		return p, err
	}
	in.held.Keep(ids)
	// kept is the version of each text that counts, and from the brief it is in.
	kept, from := map[string]version{}, map[string]string{}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return p, err
		}
		has, err := in.held.Of(st, id, func(b store.Brief) map[string]version {
			out := map[string]version{}
			for name, t := range textsOf(st, b) {
				out[name] = t.version()
			}
			return out
		})
		if err != nil {
			// A damaged brief costs its own words alone.
			continue
		}
		for name, v := range has {
			now := v.after(kept[name])
			if now.sum == v.sum {
				from[name] = id
			}
			kept[name] = now
		}
	}
	var out []string
	for name, v := range in.poured {
		if kept[name] != v {
			out = append(out, name)
			delete(in.poured, name)
			delete(in.home, name)
		}
	}
	in.space.Forget(out...)
	p.Out = len(out)
	wanted := map[string][]string{}
	for name, id := range from {
		if _, ok := in.poured[name]; !ok {
			wanted[id] = append(wanted[id], name)
		}
	}
	if in.poured == nil {
		in.poured, in.home = map[string]version{}, map[string]string{}
	}
	for _, id := range ids {
		if len(wanted[id]) == 0 {
			continue
		}
		b, err := st.Brief(id)
		if err != nil {
			continue
		}
		texts := textsOf(st, b)
		slices.SortFunc(wanted[id], func(x, y string) int {
			return cmp.Or(cmp.Compare(kept[x].day, kept[y].day), cmp.Compare(x, y))
		})
		for _, name := range wanted[id] {
			if err := ctx.Err(); err != nil {
				return p, err
			}
			t, ok := texts[name]
			if !ok {
				continue
			}
			v := t.version()
			v.day = kept[name].day
			var day time.Time
			if v.day != 0 {
				day = time.Unix(v.day, 0).UTC()
			}
			lines := linesOf(t)
			in.space.Pour(bubbles.Text{Of: name, Day: day, Lines: lines})
			in.poured[name], in.home[name] = v, id
			p.In++
			for _, l := range lines {
				p.Read += len(l)
			}
		}
	}
	return p, nil
}

// weighed has the run of ctx say how much memory value holds, which is the memory as it is kept or as
// a story is told from it. It is a step of its own, so what it takes is in no other.
func weighed(ctx context.Context, as string, value any) {
	if _, step := trace.Start(ctx, "weigh the memory", trace.Word("as", as)); step != nil {
		step.Know(trace.Int("bytes", holds.Of(value)))
		step.End(nil)
	}
}

// beside is the texts kept in the same brief as the one known by of, itself among them.
func (in *Information) beside(of string) []string {
	in.mu.Lock()
	defer in.mu.Unlock()
	id, ok := in.home[of]
	if !ok {
		return nil
	}
	var out []string
	for name, home := range in.home {
		if home == id {
			out = append(out, name)
		}
	}
	return out
}

// Written is the lines of the texts known by of as they were written, each at the place its words
// have in the space. One that was forgotten since is not there.
func (in *Information) Written(st Kept, of ...string) map[string][]string {
	in.mu.Lock()
	defer in.mu.Unlock()
	wanted := map[string][]string{}
	for _, name := range of {
		if id, ok := in.home[name]; ok {
			wanted[id] = append(wanted[id], name)
		}
	}
	out := map[string][]string{}
	for id, names := range wanted {
		b, err := st.Brief(id)
		if err != nil {
			continue
		}
		texts := textsOf(st, b)
		for _, name := range names {
			if t, ok := texts[name]; ok {
				out[name] = written(t)
			}
		}
	}
	return out
}

// textsOf is the posts and pages b holds, by their links, and by its ID a post without one and a
// finding, since many share the page of their dashboard. Of a page kept twice it is the
// longer, with the day either knows. Changes to code are left out, which are no news. So is every
// page of an earlier brief, which has no link: a language model wrote it. What b holds is cut, and
// whole is the same texts as their sources gave them, for who wants them so.
func textsOf(st Kept, b store.Brief, whole ...store.Text) map[string]keptText {
	out, code := map[string]keptText{}, map[string]bool{}
	add := func(name string, t keptText) {
		had := out[name]
		if name == "" || len(t.title)+len(t.text) == 0 {
			return
		}
		if len(had.title)+len(had.text) >= len(t.title)+len(t.text) {
			t, had = had, t
		}
		if t.day.IsZero() {
			t.day = had.day
		}
		out[name] = t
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
	for _, p := range st.PagesIn(b.ID) {
		add(store.PageLink(p.Link), keptText{p.Title, p.Text, p.Day})
	}
	for _, t := range whole {
		link := store.PageLink(t.Link)
		if t.Kind == "finding" {
			link = ""
		}
		add(cmp.Or(link, t.Of), keptText{t.Title, t.Text, t.Day})
	}
	maps.DeleteFunc(out, func(name string, _ keptText) bool { return code[name] })
	return out
}

// linesOf is the lines of t, see written, each as its words.
func linesOf(t keptText) [][]string {
	lines := written(t)
	out := make([][]string, len(lines))
	for i, l := range lines {
		out[i] = grammar.Words(l)
	}
	return out
}

// byline is who wrote an article, run into its first sentence.
var byline = regexp.MustCompile(`^By \p{Lu}\p{L}+ \p{Lu}\p{L}+ `)

// written is t as its lines, its title first: a sentence, a heading, an entry
// of a list or a row of a table, and none is joined to the next.
func written(t keptText) []string {
	var out []string
	add := func(line string) {
		line = strings.ReplaceAll(line, "ethereum:native", "ETH") // as one source of posts writes the coin
		line = strings.TrimLeft(strings.TrimPrefix(line, "TL;DR"), ": ")
		if rest, ok := strings.CutPrefix(line, "ET"); ok && len(out) > 0 && (strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, ",")) {
			out[len(out)-1] += " " + line // "at 5 p.m. ET" is no end of a sentence
			return
		}
		if by := byline.FindString(line); by != "" {
			line = line[len(by):]
		}
		if len(grammar.Words(line)) > 0 {
			out = append(out, line)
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
