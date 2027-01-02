package collect

import (
	"cmp"
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/runes"
	"ethertimes/engine/trace"
	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// FollowMost is the most links one collection reads, FollowWithoutKey
// the most when a kind that follows links has no key saved, and
// followPerItem the most of one item's, see the decision record
// 2026-12-11-what-a-link-leads-to.md. A repository is two requests to
// GitHub: 240 a collection are a small part of the 5000 an hour GitHub
// allows a key, and 16 leave most of the 60 it allows without one to
// research. A post on X takes from the same count, one request each, about
// 10 a day. A link left over waits on its item, Item.Later,
// and the next collection reads it first, see followLate.
const (
	FollowMost       = 120
	FollowWithoutKey = 8
	followPerItem    = 3
)

// followWait is how long one link is waited for. The three followed in the
// user's log of 22 to 27 December 2026 took under a third of a second, and the
// links of a source are read one after another, so an API that hangs must
// cost a collection this once and not for each.
const followWait = 10 * time.Second

// follower reads what the links of a collection's new items lead to,
// through the kinds that follow them, each link once a brief.
type follower struct {
	c     *Collector
	mu    sync.Mutex
	links map[string]*followed
	// left is how many more links the collection may read, and aside how
	// many of its most are kept for those left over before, so the new
	// items read beside them take none of theirs.
	left, aside int
	// spent is the APIs that said their limit is spent or did not answer in
	// time, by Kind.api, so X's refusal costs GitHub's links nothing.
	spent map[string]bool
	// done counts what became of the links, for the log.
	done Following
	// late is what followLate read, by the item's ID, for the flush.
	late map[string]lateLinks
	// faults are the faults met, see Result.Faults.
	faults []Faulted
	// pages is the pages read since takeRead gave them last, whole.
	pages []store.Linked
	// waiting, when a test sets it, is told that an asker waits for the
	// read another started, before it waits.
	waiting func(link string)
}

// Following is what became of the links of a collection's new items, and
// of those the collection before left over: how many were read, Late of
// them left over before, could not be read, were left over for the next
// collection once the most a collection reads were read, the API's limit
// was spent or the collection stopped, and were on a site no kind
// follows, which keep what their source said of them.
type Following struct {
	Read    int `json:"read"`
	Late    int `json:"late"`
	Unread  int `json:"unread"`
	Left    int `json:"left"`
	Unknown int `json:"unknown"`
}

// followed is one link being read, or read: done is closed once got and
// ok say what it gave. left says it was not read after all, the API's
// limit spent or the collection stopped, and waits for the next.
type followed struct {
	done     chan struct{}
	got      store.Linked
	ok, left bool
}

// lateLinks is what followLate made of the links an item was left with:
// what those read lead to, and those left over still.
type lateLinks struct {
	got  []store.Linked
	left []string
}

// newFollower starts from what the brief's items already followed, so a
// link shared by ten items of a day is read once.
func newFollower(c *Collector, b store.Brief) *follower {
	f := &follower{c: c, links: map[string]*followed{}, spent: map[string]bool{}, left: FollowMost}
	for _, kind := range c.Kinds {
		if kind.Follow == nil || kind.followKey() == "" {
			continue
		}
		if _, err := c.Keys.Get(kind.Key); err != nil {
			f.left = FollowWithoutKey
		}
	}
	for _, it := range b.Items {
		f.aside += len(it.Later)
		for _, l := range it.Linked {
			if l.Followed {
				done := make(chan struct{})
				close(done)
				f.links[l.URL] = &followed{done: done, got: l, ok: true}
			}
		}
	}
	f.aside = min(f.aside, f.left)
	f.left -= f.aside
	return f
}

// followKey is the key Follow is asked with, none for a kind it is free of.
func (k Kind) followKey() keys.Kind {
	if k.FollowsFree {
		return ""
	}
	return k.Key
}

// api is what the links of a kind share a limit by: the key they are read
// with, or with none the kind itself.
func (k Kind) api() string { return cmp.Or(string(k.followKey()), k.Name) }

// itself says link leads to the post at url, as X links a post's own picture:
// 279 of the 410 links to posts in the user's briefs of 20 to 27 December 2026.
func (k Kind) itself(link, url string) bool {
	if k.Post == nil {
		return false
	}
	to, _, _ := k.Post(link)
	own, _, _ := k.Post(url)
	return to != "" && to == own
}

// ledeMost is how much of its own page a regulator's item is given, in
// letters, of its first lines and again of where it comes to crypto: about
// what the SEC's feeds say of theirs. The CFTC's two feeds are titles alone,
// and its first lines say what a page is about.
const ledeMost = 300

// lede gives a regulator's item that does not name crypto what its page says,
// so what it is about can be told, see sources.Official: the first lines, when
// the feed said a title and nothing more, and the lines where the page comes
// to crypto, when it is about it and says so further down, see
// stories.CryptoPassage, each past an empty line, see store.Item.Flat. It counts
// as a link read. A page that cannot be read
// leaves the item as its feed gave it.
func (f *follower) lede(ctx context.Context, it *store.Item) {
	if f.c.Page == nil || !sources.Official(it.URL) || !f.c.Page.Follows(it.URL) || it.Text != "" && stories.CryptoWords(*it) {
		return
	}
	l, ok, _ := f.get(ctx, it.URL, Kind{Name: "Page", Follow: f.c.Page}, false)
	if !ok {
		return
	}
	if it.Text == "" {
		it.Text = runes.Prefix(l.Text, ledeMost)
	}
	if stories.CryptoWords(*it) {
		return
	}
	if at := stories.CryptoPassage(strings.TrimSpace(store.Prose(l.Whole))); at != "" {
		it.Text += "\n\n" + strings.ReplaceAll(runes.Prefix(at, ledeMost), "\n", "\n\n")
	}
}

// follow reads the links of items not seen before, each up to
// followPerItem of them, and puts what they lead to in the item's Linked,
// in place of what its source said of the same link. A link that cannot
// be read leaves the item as it was: it is no failure of its source. One
// left over is kept in the item's Later.
func (f *follower) follow(ctx context.Context, items []store.Item, seen func(id string) bool) {
	for i := range items {
		it := &items[i]
		if seen(it.ID) {
			continue
		}
		f.lede(ctx, it)
		if len(it.Links) == 0 {
			continue
		}
		var got []store.Linked
		n := 0
		for _, link := range it.Links {
			if n == followPerItem {
				break
			}
			kind, ok := f.kindFor(link)
			if !ok {
				f.count(func(d *Following) { d.Unknown++ })
				continue
			}
			if kind.itself(link, it.URL) {
				continue
			}
			n++
			switch l, ok, left := f.get(ctx, link, kind, false); {
			case ok:
				got = append(got, l)
			case left:
				it.Later = append(it.Later, link)
				f.count(func(d *Following) { d.Left++ })
			}
		}
		it.Linked = withLinks(it.Linked, got)
	}
}

// withLinks is linked with what got's links lead to, in place of what
// linked said of the same links.
func withLinks(linked, got []store.Linked) []store.Linked {
	if len(got) == 0 {
		return linked
	}
	out := slices.DeleteFunc(slices.Clone(linked), func(l store.Linked) bool {
		return slices.ContainsFunc(got, func(g store.Linked) bool { return g.URL == l.URL })
	})
	return append(out, got...)
}

// followLate reads the links the collection before left over on items,
// Item.Later, those of the newest item first, readers at a time, as many
// as fit in room and within the most a collection reads, and keeps what
// each item got for the flush. It runs beside the reading of the
// sources, and the new items' links take none of the reads kept for
// these, see follower.aside.
func (f *follower) followLate(ctx context.Context, items []store.Item, room *sources.Room, readers int) {
	type wait struct{ item, link string }
	items = slices.DeleteFunc(slices.Clone(items), func(it store.Item) bool { return len(it.Later) == 0 })
	slices.SortStableFunc(items, func(a, b store.Item) int { return b.At.Compare(a.At) })
	var line []wait
	for _, it := range items {
		for _, link := range it.Later {
			line = append(line, wait{it.ID, link})
		}
	}
	if len(line) > 0 {
		var following *trace.Span
		ctx, following = trace.Start(ctx, "follow the links left over", trace.Int("links", len(line)))
		defer following.EndWith(nil)
	}
	out := map[string]lateLinks{}
	var mu sync.Mutex
	next := 0
	// take is the next link to read, and whether the room has time for
	// it: those it has none for are left over again.
	take := func() (wait, bool, bool) {
		mu.Lock()
		defer mu.Unlock()
		if next == len(line) {
			return wait{}, false, false
		}
		next++
		return line[next-1], room.Take(), true
	}
	var wg sources.Group
	for range min(readers, len(line)) {
		wg.Go(func() {
			for {
				w, time, more := take()
				if !more {
					return
				}
				var got store.Linked
				ok, left := false, true
				if kind, known := f.kindFor(w.link); !known {
					left = false
				} else if time {
					got, ok, left = f.get(ctx, w.link, kind, true)
				}
				mu.Lock()
				l := out[w.item]
				if ok {
					l.got = append(l.got, got)
				}
				if left {
					l.left = append(l.left, w.link)
				}
				out[w.item] = l
				mu.Unlock()
				f.count(func(d *Following) {
					if ok {
						d.Late++
					}
					if left {
						d.Left++
					}
				})
			}
		})
	}
	wg.Wait()
	f.mu.Lock()
	f.late = out
	// What the room had no time for goes to the new items' links.
	f.left, f.aside = f.left+f.aside, 0
	f.mu.Unlock()
}

// kindFor is the first kind, in one order, that follows link.
func (f *follower) kindFor(link string) (Kind, bool) {
	for _, k := range f.c.Kinds.sorted() {
		if kind := f.c.Kinds[k]; kind.Follow != nil && f.follows(kind, link) {
			return kind, true
		}
	}
	return Kind{}, false
}

// follows says whether kind follows link, behind a recover, so a link that
// brings out a fault is one nobody follows, and costs neither its source
// nor the other links anything.
func (f *follower) follows(kind Kind, link string) (does bool) {
	defer func() {
		if raised := recover(); raised != nil {
			f.faulted(raised)
			does = false
		}
	}()
	return kind.Follow.Follows(link)
}

// faulted keeps a fault met while links were followed, see Result.Faults.
// Called in the function that recovers it, see sources.Caught.
func (f *follower) faulted(raised any) {
	fault := sources.Caught(raised)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.faults = append(f.faults, Faulted{Fault: fault})
}

// get is what link leads to, read once, and whether it could be read: a
// second asker waits for the first. left says it was not read and waits
// for the next collection: FollowMost links were read, the API's limit
// is spent or the collection stopped. late says link was left over
// before.
func (f *follower) get(ctx context.Context, link string, kind Kind, late bool) (got store.Linked, ok, left bool) {
	f.mu.Lock()
	e, asked := f.links[link]
	if !asked {
		most := &f.left
		if late && f.aside > 0 {
			most = &f.aside
		}
		if *most == 0 || f.spent[kind.api()] || ctx.Err() != nil {
			f.mu.Unlock()
			return store.Linked{}, false, true
		}
		*most--
		e = &followed{done: make(chan struct{})}
		f.links[link] = e
		f.mu.Unlock()
		f.read1(ctx, link, kind, e)
		return e.got, e.ok, e.left
	}
	f.mu.Unlock()
	if f.waiting != nil {
		f.waiting(link)
	}
	select {
	case <-e.done:
		return e.got, e.ok, e.left
	case <-ctx.Done():
		return store.Linked{}, false, true
	}
}

// read1 reads one link behind a recover, so a kind's fault leaves the
// link unread and the collection goes on. The API's limit spent, or no
// answer within followWait, leaves every link of that API not yet started,
// since each would be refused or waited for too.
func (f *follower) read1(ctx context.Context, link string, kind Kind, e *followed) {
	defer close(e.done)
	defer func() {
		if raised := recover(); raised != nil {
			f.faulted(raised)
			f.count(func(d *Following) { d.Unread++ })
		}
	}()
	key := ""
	if k := kind.followKey(); k != "" {
		// A kind that follows links reads them without its key too, only
		// with less room, so no key is no reason to leave a link.
		if got, err := f.c.Keys.Get(k); err == nil {
			key = got
		} else if !errors.Is(err, keys.ErrNoKey) {
			f.count(func(d *Following) { d.Unread++ })
			return
		}
	}
	at, reading := trace.Start(ctx, "follow a link")
	at, enough := context.WithTimeout(at, followWait)
	got, err := kind.Follow.Follow(at, link, key)
	enough()
	reading.End(err)
	if err != nil {
		// A link refused for the limit, not answered in time or cut short by
		// the stop is no link that cannot be read, so it is read at the next
		// collection.
		var netErr net.Error
		spent := errors.Is(err, sources.ErrLimited) || errors.As(err, &netErr) && netErr.Timeout()
		e.left = spent || ctx.Err() != nil
		f.count(func(d *Following) {
			if spent {
				f.spent[kind.api()] = true
			}
			if !e.left {
				d.Unread++
			}
		})
		return
	}
	got.URL, got.Followed = link, true
	page := got
	got.Uncut, got.Raw = "", ""
	e.got, e.ok = got, true
	f.mu.Lock()
	defer f.mu.Unlock()
	f.done.Read++
	f.pages = append(f.pages, page)
}

// takeRead gives the pages read since it was asked last, each with its whole text,
// for the writer to keep.
func (f *follower) takeRead() []store.Linked {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.pages
	f.pages = nil
	return out
}

// count changes what the follower counts, under its lock.
func (f *follower) count(change func(d *Following)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(&f.done)
}

// following is what became of the links so far.
func (f *follower) following() Following {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.done
}
