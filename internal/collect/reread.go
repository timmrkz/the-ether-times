package collect

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"ethertimes/engine/trace"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Until 2 January 2027 the app kept the first 2,000 letters of an item and the
// first 3,000 of a page research read. The user asked that day that what was cut
// is fetched again, whole. Each collection reads some of it beside its sources,
// the newest brief first, and keeps it with the texts of the brief it was cut in,
// see docs/decisions/2027-01-02-what-was-cut-is-read-again.md. Every brief is gone
// through Rereads times, since a site may be down, and then never again.

// MostReread is how many pages one collection reads again at the most. At least
// 4,156 were cut, by the user's report of 1 January 2027, which has the pages of
// seven briefs alone.
const MostReread = 100

// Rereads is how often what was cut is asked for until it is there.
const Rereads = 2

// rereadPerHost is how many of them are asked of one site at once. Half of all are
// of one site, 2,007 of 4,156, so the pages of the others are read beside its own.
const rereadPerHost = 2

// refusedMost is how often a site may refuse in one collection before the rest of
// its pages are passed over.
const refusedMost = 2

// briefsReread is how many briefs one collection looks through at the most.
const briefsReread = 5

// Rereading is what became of the pages a collection read again: Read were kept
// whole, and Unread could not be read or said no more than the app has. Failed is
// why none of them could be kept, and faults are the app's own faults met, both for
// its log.
type Rereading struct {
	Read   int    `json:"read"`
	Unread int    `json:"unread"`
	Failed string `json:"failed,omitempty"`
	faults []Faulted
}

// errSourcesRead ends the reading again: the sources are read, and a collection
// takes no longer for what can wait.
var errSourcesRead = errors.New("the sources are read")

// cutPage is a text that was cut: the brief it was cut in, where it is read, what
// the texts of that brief call it and how many letters of it the app has.
type cutPage struct {
	brief, link string
	of          []string
	had         int
	// after is the one before it in its brief, see store.Reread.
	after string
}

// wasCut says text is the start of a longer one: sources.Cut ends such a text
// with an ellipsis, and may take the space before it away.
func wasCut(text string) bool {
	return strings.HasSuffix(text, "…") && utf8.RuneCountInString(text) >= sources.MaxText-10
}

// cutIn is what was cut in the brief id, in one order, and which of it its texts
// have whole by now.
func (c *Collector) cutIn(id string) (cut []cutPage, whole map[string]bool, err error) {
	b, err := c.Store.Brief(id)
	if err != nil {
		return nil, nil, err
	}
	at := map[string]int{}
	add := func(link, of, text string) {
		if !strings.HasPrefix(link, "https://") || !wasCut(text) {
			return
		}
		i, ok := at[link]
		if !ok {
			p := cutPage{brief: id, link: link, of: []string{link}}
			if len(cut) > 0 {
				p.after = cut[len(cut)-1].link
			}
			i, at[link] = len(cut), len(cut)
			cut = append(cut, p)
		}
		cut[i].of = append(cut[i].of, of)
		cut[i].had = max(cut[i].had, utf8.RuneCountInString(text))
	}
	for _, it := range b.Items {
		add(it.URL, it.ID, it.Text)
		for _, l := range it.Linked {
			if l.Followed {
				add(l.URL, l.URL, l.Text)
			}
		}
	}
	for _, st := range b.Stories {
		for _, p := range c.Store.Pages(id, st.ID) {
			add(p.Link, p.Link, p.Text)
		}
	}
	if len(cut) == 0 {
		return nil, nil, nil
	}
	texts, err := c.Store.Texts(id)
	if err != nil {
		return nil, nil, err
	}
	longest := map[string]int{}
	for _, t := range texts {
		longest[t.Of] = max(longest[t.Of], utf8.RuneCountInString(t.Text))
	}
	whole = map[string]bool{}
	for _, p := range cut {
		whole[p.link] = slices.ContainsFunc(p.of, func(of string) bool { return longest[of] > p.had })
	}
	return cut, whole, nil
}

// toReread is what this collection reads again, from where the last one stopped,
// and where the next goes on once all of it was asked for.
func (c *Collector) toReread(from store.Reread) ([]cutPage, store.Reread, error) {
	ids, err := c.Store.Briefs()
	if err != nil {
		return nil, from, err
	}
	if i := slices.Index(ids, from.Brief); i >= 0 {
		ids = ids[:i+1]
	}
	slices.Reverse(ids)
	var out []cutPage
	for n, id := range ids {
		if n == briefsReread {
			return out, store.Reread{Times: from.Times, Brief: id}, nil
		}
		cut, whole, err := c.cutIn(id)
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return nil, from, err
		}
		if id == from.Brief && from.After != "" {
			cut = cut[slices.IndexFunc(cut, func(p cutPage) bool { return p.link == from.After })+1:]
		}
		for _, p := range cut {
			if whole[p.link] {
				continue
			}
			if len(out) == MostReread {
				return out, p.place(from), nil
			}
			out = append(out, p)
		}
	}
	return out, store.Reread{Times: from.Times + 1}, nil
}

// place is where a collection that begins with p goes on.
func (p cutPage) place(from store.Reread) store.Reread {
	return store.Reread{Times: from.Times, Brief: p.brief, After: p.after}
}

// reread reads some of what was cut again, readers at a time, as far as room goes
// and no longer than ctx, which ends with errSourcesRead once the sources are read.
// A page that says more than the app has is kept whole with the texts of its brief,
// and then the place the next collection goes on from.
func (c *Collector) reread(ctx context.Context, room *sources.Room, readers int) (out Rereading) {
	if c.Look == nil {
		return out
	}
	// A fault here costs the collection nothing it read.
	defer func() {
		if raised := recover(); raised != nil {
			out.faults = append(out.faults, Faulted{Fault: sources.Caught(raised)})
		}
	}()
	var from store.Reread
	c.Store.Read(func(d *store.Data) { from = d.Reread })
	if from.Times >= Rereads {
		return out
	}
	pages, next, err := c.toReread(from)
	if err != nil {
		out.Failed = err.Error()
		return out
	}
	at := c.Store.Now()
	got, asked := c.askAgain(ctx, pages, room, readers, &out)
	texts := map[string][]store.Text{}
	for i, p := range pages {
		switch {
		case !asked[i]:
			continue
		case utf8.RuneCountInString(cmp.Or(got[i].Uncut, got[i].Text)) > p.had:
			texts[p.brief] = append(texts[p.brief], store.TextOfPage(got[i], at))
			out.Read++
		default:
			out.Unread++
		}
	}
	for id, of := range texts {
		if err := c.Store.AddTexts(id, of); err != nil {
			return Rereading{Failed: err.Error(), faults: out.faults}
		}
	}
	if i := slices.Index(asked, false); i >= 0 {
		next = pages[i].place(from)
	}
	if err := c.Store.Update(func(d *store.Data) error {
		next.Newer = d.Reread.Newer
		d.Reread = next
		return nil
	}); err != nil {
		out.Failed = err.Error()
	}
	return out
}

// askAgain asks for pages, the first first, and gives what each said and which were
// asked for. Those the room has no time for, or that the end of the reading or a
// stop cut short, were not. The first had all the time a collection has, so it
// counts as asked for when the sources are read before it answers, and never
// stands in the way of those after it.
func (c *Collector) askAgain(ctx context.Context, pages []cutPage, room *sources.Room, readers int, out *Rereading) (got []store.Linked, asked []bool) {
	got, asked = make([]store.Linked, len(pages)), make([]bool, len(pages))
	if len(pages) == 0 {
		return got, asked
	}
	ctx, reading := trace.Start(ctx, "read again what was cut", trace.Int("pages", len(pages)))
	defer reading.EndWith(nil)
	var mu sync.Mutex
	begun := make([]bool, len(pages))
	busy, refused := map[string]int{}, map[string]int{}
	// take is the first page left whose site is asked for fewer than
	// rereadPerHost. With none a reader is done, since those on the sites left
	// go on with them.
	take := func() (int, bool) {
		mu.Lock()
		defer mu.Unlock()
		for i, p := range pages {
			host := hostOf(p.link)
			if begun[i] || busy[host] == rereadPerHost {
				continue
			}
			if refused[host] >= refusedMost {
				begun[i], asked[i] = true, true
				continue
			}
			if ctx.Err() != nil || !room.Take() {
				return 0, false
			}
			begun[i] = true
			busy[host]++
			return i, true
		}
		return 0, false
	}
	var wg sources.Group
	for range min(readers, len(pages)) {
		wg.Go(func() {
			for {
				i, more := take()
				if !more {
					return
				}
				l, fault, err := c.lookAgain(ctx, pages[i].link)
				mu.Lock()
				if fault != nil {
					out.faults = append(out.faults, Faulted{Fault: *fault})
				}
				host := hostOf(pages[i].link)
				busy[host]--
				if err == nil {
					got[i] = l
				} else if errors.Is(err, sources.ErrRefused) || errors.Is(err, sources.ErrLimited) {
					refused[host]++
				}
				asked[i] = err == nil || ctx.Err() == nil || i == 0 && errors.Is(context.Cause(ctx), errSourcesRead)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return got, asked
}

// lookAgain reads one page, behind a recover, so one that brings out a fault is one
// that cannot be read.
func (c *Collector) lookAgain(ctx context.Context, link string) (l store.Linked, fault *sources.Fault, err error) {
	defer func() {
		if raised := recover(); raised != nil {
			caught := sources.Caught(raised)
			fault, err = &caught, errors.New(errPanicPlain)
		}
	}()
	ctx, enough := context.WithTimeout(ctx, followWait)
	defer enough()
	l, err = c.Look(ctx, link)
	return l, nil, err
}
