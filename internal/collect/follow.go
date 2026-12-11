package collect

import (
	"context"
	"errors"
	"slices"
	"sync"

	"ethertimes/internal/keys"
	"ethertimes/internal/store"
)

// FollowMost is the most links one collection reads, and followPerItem
// the most of one item's, see the decision record
// 2026-12-11-what-a-link-leads-to.md. A repository is two requests to
// GitHub, so a collection asks it at most 48 times for links, under the
// 60 an hour it allows without a key.
const (
	FollowMost    = 24
	followPerItem = 3
)

// follower reads what the links of a collection's new items lead to,
// through the kinds that follow them, each link once a brief.
type follower struct {
	c     *Collector
	mu    sync.Mutex
	links map[string]*followed
	left  int
	read  int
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
	select {
	case <-e.done:
		return e.got, e.ok
	case <-ctx.Done():
		return store.Linked{}, false
	}
}

// read1 reads one link behind a recover, so a kind's fault leaves the
// link unread and the collection goes on.
func (f *follower) read1(ctx context.Context, link string, kind Kind, e *followed) {
	defer close(e.done)
	defer func() { _ = recover() }()
	key := ""
	if kind.Key != "" {
		// A kind that follows links reads them without its key too, only
		// with less room, so no key is no reason to leave a link.
		if k, err := f.c.Keys.Get(kind.Key); err == nil {
			key = k
		} else if !errors.Is(err, keys.ErrNoKey) {
			return
		}
	}
	got, err := kind.Follow.Follow(ctx, link, key)
	if err != nil {
		return
	}
	got.URL, got.Followed = link, true
	e.got, e.ok = got, true
	f.mu.Lock()
	f.read++
	f.mu.Unlock()
}

// count is how many links were read.
func (f *follower) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.read
}
