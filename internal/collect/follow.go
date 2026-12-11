package collect

import (
	"context"
	"errors"
	"slices"
	"sync"

	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// FollowMost is the most links one collection reads, FollowWithoutKey
// the most when a kind that follows links has no key saved, and
// followPerItem the most of one item's, see the decision record
// 2026-12-11-what-a-link-leads-to.md. A repository is two requests to
// GitHub: 240 a collection are a small part of the 5000 an hour GitHub
// allows a key, and 16 leave most of the 60 it allows without one to
// the GitHub sources. A link left over is not read later: the item it
// is in is seen by then.
const (
	FollowMost       = 120
	FollowWithoutKey = 8
	followPerItem    = 3
)

// follower reads what the links of a collection's new items lead to,
// through the kinds that follow them, each link once a brief.
type follower struct {
	c     *Collector
	mu    sync.Mutex
	links map[string]*followed
	left  int
	// done counts what became of the links of new items, for the log.
	done Following
	// waiting, when a test sets it, is told that an asker waits for the
	// read another started, before it waits.
	waiting func(link string)
}

// Following is what became of the links of a collection's new items:
// how many were read, could not be read, were left over once the most
// a collection reads were read or the API's limit was spent, and were on
// a site no kind follows, which keep what their source said of them.
type Following struct {
	Read    int `json:"read"`
	Unread  int `json:"unread"`
	Left    int `json:"left"`
	Unknown int `json:"unknown"`
}

// followed is one link being read, or read: done is closed once got and
// ok say what it gave.
type followed struct {
	done chan struct{}
	got  store.Linked
	ok   bool
}

// newFollower starts from what the brief's items already followed, so a
// link shared by ten items of a day is read once.
func newFollower(c *Collector, b store.Brief) *follower {
	f := &follower{c: c, links: map[string]*followed{}, left: FollowMost}
	for _, kind := range c.Kinds {
		if kind.Follow == nil || kind.Key == "" {
			continue
		}
		if _, err := c.Keys.Get(kind.Key); err != nil {
			f.left = FollowWithoutKey
		}
	}
	for _, it := range b.Items {
		for _, l := range it.Linked {
			if l.Followed {
				done := make(chan struct{})
				close(done)
				f.links[l.URL] = &followed{done: done, got: l, ok: true}
			}
		}
	}
	return f
}

// follow reads the links of items not seen before, each up to
// followPerItem of them, and puts what they lead to in the item's Linked,
// in place of what its source said of the same link. A link that cannot
// be read leaves the item as it was: it is no failure of its source.
func (f *follower) follow(ctx context.Context, items []store.Item, seen func(id string) bool) {
	for i := range items {
		it := &items[i]
		if len(it.Links) == 0 || seen(it.ID) {
			continue
		}
		var linked []store.Linked
		n := 0
		for _, link := range it.Links {
			if n == followPerItem || ctx.Err() != nil {
				break
			}
			kind, ok := f.kindFor(link)
			if !ok {
				f.count(func(d *Following) { d.Unknown++ })
				continue
			}
			n++
			if got, ok := f.get(ctx, link, kind); ok {
				if linked == nil {
					linked = slices.Clone(it.Linked)
				}
				linked = slices.DeleteFunc(linked, func(l store.Linked) bool { return l.URL == link })
				linked = append(linked, got)
			}
		}
		if linked != nil {
			it.Linked = linked
		}
	}
}

// kindFor is the first kind, in one order, that follows link.
func (f *follower) kindFor(link string) (Kind, bool) {
	for _, k := range f.c.Kinds.sorted() {
		if kind := f.c.Kinds[k]; kind.Follow != nil && kind.Follow.Follows(link) {
			return kind, true
		}
	}
	return Kind{}, false
}

// get is what link leads to, read once: a second asker waits for the
// first, and once FollowMost links were read the rest are left.
func (f *follower) get(ctx context.Context, link string, kind Kind) (store.Linked, bool) {
	f.mu.Lock()
	e, ok := f.links[link]
	if !ok {
		if f.left == 0 {
			f.done.Left++
			f.mu.Unlock()
			return store.Linked{}, false
		}
		f.left--
		e = &followed{done: make(chan struct{})}
		f.links[link] = e
		f.mu.Unlock()
		f.read1(ctx, link, kind, e)
		return e.got, e.ok
	}
	f.mu.Unlock()
	if f.waiting != nil {
		f.waiting(link)
	}
	select {
	case <-e.done:
		return e.got, e.ok
	case <-ctx.Done():
		return store.Linked{}, false
	}
}

// read1 reads one link behind a recover, so a kind's fault leaves the
// link unread and the collection goes on. The API's limit spent leaves
// every link not yet started, since each would be refused too.
func (f *follower) read1(ctx context.Context, link string, kind Kind, e *followed) {
	defer close(e.done)
	defer func() {
		if recover() != nil {
			f.count(func(d *Following) { d.Unread++ })
		}
	}()
	key := ""
	if kind.Key != "" {
		// A kind that follows links reads them without its key too, only
		// with less room, so no key is no reason to leave a link.
		if k, err := f.c.Keys.Get(kind.Key); err == nil {
			key = k
		} else if !errors.Is(err, keys.ErrNoKey) {
			f.count(func(d *Following) { d.Unread++ })
			return
		}
	}
	got, err := kind.Follow.Follow(ctx, link, key)
	if err != nil {
		f.count(func(d *Following) {
			d.Unread++
			if errors.Is(err, sources.ErrLimited) {
				f.left = 0
			}
		})
		return
	}
	got.URL, got.Followed = link, true
	e.got, e.ok = got, true
	f.count(func(d *Following) { d.Read++ })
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
