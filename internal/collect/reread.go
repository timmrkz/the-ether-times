package collect

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ethertimes/engine/trace"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Until 2 January 2027 the app kept the first 2,000 letters of an item and the
// first 3,000 of a page research read. The user asked that day that what was cut
// is fetched again, whole. Each collection reads some of it beside its sources,
// the newest brief first, and keeps it with the texts of the brief it was cut in,
// see docs/decisions/2027-01-02-what-was-cut-is-read-again.md. Once all briefs were
// gone through, what is still cut is asked for in another pass, a day after the one
// before began at the soonest, since a site may be down or take only so many
// requests. After RereadsIdle passes in a row that brought nothing back it is over.

// MostReread is how many pages one collection reads again at the most. At least
// 4,195 were cut, by the user's report of 1 January 2027, which has the pages of
// seven briefs alone.
const MostReread = 100

// RereadsIdle is how many passes in a row bring nothing before nothing is asked for
// again, and rereadEvery how long after one began the next may: a page that is gone
// is asked for once a day, and a site has three days to come back.
const (
	RereadsIdle = 3
	rereadEvery = 24 * time.Hour
)

// rereadPerHost is how many of them are asked of one site at once. Half of all are
// of one site, 2,007 of 4,195, so the pages of the others are read beside its own.
const rereadPerHost = 2

// refusedMost is how often a site may refuse, or say that it takes no more requests
// for now, in one collection before the rest of its pages wait for the next pass.
const refusedMost = 2

// briefsReread is how many briefs one collection looks through at the most.
const briefsReread = 5

// Rereading is what became of the pages a collection read again: Read were kept
// whole, and Unread could not be read or were not the whole of what was cut. Failed
// is why some could not be looked for or kept, and faults are the app's own faults met, both for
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
// the texts of that brief call it, and the start of it the app has.
type cutPage struct {
	brief, link string
	of          []string
	start       string
	// after is the one before it in its brief, see store.Reread.
	after string
}

// wasCut says text is the start of a longer one, cut to most letters:
// sources.Cut ends such a text with an ellipsis, and may take the space before it
// away.
func wasCut(text string, most int) bool {
	return strings.HasSuffix(text, "…") && utf8.RuneCountInString(text) >= most-10
}

// startRun is how many words in a row are looked for of a start.
const startRun = 5

// holds says page is what start was cut from: it has at least half of the runs of
// startRun words in start. Of 214 items of the user's whose page research read too, the
// page had 78 to 100 % of them. A front page, a page of cookies or a teaser among
// other stories has not, and is no article however long it is.
func holds(page, start string) bool {
	runs := func(text string) map[string]bool {
		words := stories.Words(text)
		out := map[string]bool{}
		for i := range len(words) - startRun + 1 {
			out[strings.Join(words[i:i+startRun], " ")] = true
		}
		return out
	}
	of, in, both := runs(start), runs(page), 0
	for r := range of {
		if in[r] {
			both++
		}
	}
	return len(of) > 0 && both*2 >= len(of)
}

// cutIn is what was cut in the brief id, in one order, and which of it its texts
// have whole by now.
func (c *Collector) cutIn(id string) (cut []cutPage, whole map[string]bool, err error) {
	b, err := c.Store.Brief(id)
	if err != nil {
		return nil, nil, err
	}
	at := map[string]int{}
	add := func(link, of, text string, most int) {
		if !strings.HasPrefix(link, "https://") || !wasCut(text, most) {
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
		if len(text) > len(cut[i].start) {
			cut[i].start = text
		}
	}
	for _, it := range b.Items {
		add(it.URL, it.ID, it.Text, sources.MaxText)
		for _, l := range it.Linked {
			if l.Followed {
				add(l.URL, l.URL, l.Text, sources.MaxLinked)
			}
		}
	}
	for _, st := range b.Stories {
		for _, p := range c.Store.Pages(id, st.ID) {
			add(p.Link, p.Link, p.Text, sources.MaxText)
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
		whole[p.link] = slices.ContainsFunc(p.of, func(of string) bool { return longest[of] > utf8.RuneCountInString(p.start) })
	}
	return cut, whole, nil
}

// toReread is what of the briefs ids this collection reads again, from where the last one stopped,
// and the brief the next goes on in once all of it was asked for, "" after the last,
// and after which of its links.
// A brief that cannot be read is passed over, and failed says why.
func (c *Collector) toReread(from store.Reread, ids []string) (out []cutPage, next, after string, failed error) {
	if i := slices.Index(ids, from.Brief); i >= 0 {
		ids = ids[:i+1]
	}
	for i, id := range slices.Backward(ids) {
		if len(ids)-1-i == briefsReread {
			return out, id, "", failed
		}
		cut, whole, err := c.cutIn(id)
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			failed = err
			continue
		}
		if id == from.Brief && from.After != "" {
			cut = cut[slices.IndexFunc(cut, func(p cutPage) bool { return p.link == from.After })+1:]
		}
		for _, p := range cut {
			if whole[p.link] {
				continue
			}
			if len(out) == MostReread {
				return out, p.brief, p.after, failed
			}
			out = append(out, p)
		}
	}
	return out, "", "", failed
}

// reread reads some of what was cut again, readers at a time, as far as room goes
// and no longer than ctx, which ends with errSourcesRead once the sources are read.
// A page that holds the start the app has and goes on is kept whole with the texts
// of its brief, and then the place the next collection goes on from.
func (c *Collector) reread(ctx context.Context, room *sources.Room, readers int) (out Rereading) {
	if c.Look == nil {
		return out
	}
	var at store.Reread
	c.Store.Read(func(d *store.Data) { at = d.Reread })
	now := c.Store.Now()
	if at.Brief == "" {
		if at.Idle >= RereadsIdle || now.Sub(at.Began) < rereadEvery {
			return out
		}
		at.Began, at.Got = now, false
	}
	failed := func(err error) {
		if err != nil {
			out.Failed = err.Error()
		}
	}
	ids, err := c.Store.Briefs()
	if err != nil {
		failed(err)
		return out
	}
	pages, next, after, err := c.toReread(at, ids)
	failed(err)
	got, asked := c.askAgain(ctx, pages, room, readers, &out)
	texts := map[string][]store.Text{}
	for i, p := range pages {
		if !asked[i] {
			continue
		}
		text := cmp.Or(got[i].Uncut, got[i].Text)
		if utf8.RuneCountInString(text) <= utf8.RuneCountInString(p.start) || !holds(text, p.start) {
			out.Unread++
			continue
		}
		texts[p.brief] = append(texts[p.brief], store.TextOfPage(got[i], now))
	}
	for id, of := range texts {
		if err := c.Store.AddTexts(id, of); err != nil {
			// The next pass asks for them again.
			failed(err)
			out.Unread += len(of)
			continue
		}
		out.Read += len(of)
	}
	at.Brief, at.After, at.Got = next, after, at.Got || out.Read > 0
	if i := slices.Index(asked, false); i >= 0 {
		at.Brief, at.After = pages[i].brief, pages[i].after
	}
	if at.Brief == "" {
		at.Idle++
		if at.Got {
			at.Idle = 0
		}
	}
	failed(c.Store.Update(func(d *store.Data) error {
		at.Newer = d.Reread.Newer
		d.Reread = at
		return nil
	}))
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
	var all []int
	for i := range pages {
		all = append(all, i)
	}
	link := func(i int) string { return pages[i].link }
	l := newLine(all, rereadPerHost, link)
	// mu holds got, asked, refused and out's faults.
	var mu sync.Mutex
	refused := map[string]int{}
	left := func(i int) bool {
		mu.Lock()
		defer mu.Unlock()
		asked[i] = refused[hostOf(link(i))] >= refusedMost
		return asked[i]
	}
	read := func(i int) {
		page, fault, err := c.lookAgain(ctx, link(i))
		mu.Lock()
		defer mu.Unlock()
		if fault != nil {
			out.faults = append(out.faults, Faulted{Fault: *fault})
		}
		if errors.Is(err, sources.ErrRefused) || errors.Is(err, sources.ErrLimited) {
			refused[hostOf(link(i))]++
		}
		if err == nil {
			got[i] = page
		}
		asked[i] = err == nil || ctx.Err() == nil || i == 0 && errors.Is(context.Cause(ctx), errSourcesRead)
	}
	var wg sources.Group
	for range min(readers, len(pages)) {
		wg.Go(func() {
			for {
				i, more := l.take(ctx)
				if !more {
					return
				}
				if left(i) {
					l.done(i)
					continue
				}
				if !room.Take() {
					l.done(i)
					return
				}
				read(i)
				l.done(i)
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
