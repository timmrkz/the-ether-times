package collect

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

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
		return store.Linked{}, plainly(err)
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

// plain is why a link could not be read in the pane's words, with its
// cause kept for who asks what kind of failure it was.
type plain struct {
	words string
	cause error
}

func (p plain) Error() string { return p.words }
func (p plain) Unwrap() error { return p.cause }

// plainly is why a link could not be read, in the words the story's pane
// says it in: what the site answered or that it could not be reached,
// never Go's own words for a connection, which repeat the link.
func plainly(err error) error {
	var netErr net.Error
	switch {
	case errors.Is(err, sources.ErrNotPublic):
		return sources.ErrNotPublic
	case errors.Is(err, sources.ErrMissing):
		return plain{"the site has no such page", err}
	case errors.Is(err, sources.ErrLimited):
		return errors.New("the site takes no more requests for now")
	case errors.Is(err, sources.ErrStatus):
		// Fetch ends its error with the status, 403 Forbidden.
		msg := err.Error()
		return fmt.Errorf("the site answered %s", msg[strings.LastIndex(msg, ", ")+2:])
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return errors.New("the site did not answer in time")
	case errors.As(err, new(*url.Error)):
		var redirect *url.Error
		if errors.As(err, &redirect) && redirect.Err != nil && strings.HasPrefix(redirect.Err.Error(), "it sends the app on") {
			return redirect.Err
		}
		return errors.New("the site could not be reached")
	}
	return err
}
