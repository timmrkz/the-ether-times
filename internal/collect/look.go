package collect

import (
	"context"
	"errors"

	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Looker reads what a link Tim gives in a story's note leads to, for the
// drafts, see the decision record 2026-12-12-the-pages-a-note-links-to.md:
// through the kind that knows the link, its Given before its Follow, and
// any other page through Page. It writes nothing, and reads only when
// asked, link by link.
type Looker struct {
	Kinds Kinds
	Keys  Keys
	// Page reads any page no kind knows, page.Reader on
	// sources.PublicClient in the app.
	Page sources.Follower
}

// Look reads what link leads to, with the key of the kind that reads it
// when one is saved. A kind that follows links reads them without its
// key too, as the collection does.
func (l Looker) Look(ctx context.Context, link string) (store.Linked, error) {
	reader, kind := l.readerFor(link)
	if reader == nil {
		return store.Linked{}, sources.ErrNotFollowed
	}
	key := ""
	if kind != "" {
		k, err := l.Keys.Get(kind)
		if err != nil && !errors.Is(err, keys.ErrNoKey) {
			return store.Linked{}, err
		}
		key = k
	}
	got, err := reader.Follow(ctx, link, key)
	if err != nil {
		return store.Linked{}, err
	}
	got.URL, got.Followed = link, true
	return got, nil
}

// readerFor is the reader of link and the key it reads with: the first
// kind, in one order, whose Given or Follow reads it, or Page.
func (l Looker) readerFor(link string) (sources.Follower, keys.Kind) {
	for _, k := range l.Kinds.sorted() {
		kind := l.Kinds[k]
		if kind.Given != nil && kind.Given.Follows(link) {
			return kind.Given, ""
		}
		if kind.Follow != nil && kind.Follow.Follows(link) {
			return kind.Follow, kind.Key
		}
	}
	if l.Page != nil && l.Page.Follows(link) {
		return l.Page, ""
	}
	return nil, ""
}
