package forum

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/feed"
	"ethertimes/internal/store"
)

// A forum lists its topics twice: as JSON, which has pages and says which
// topic is pinned, and as a feed of the newest thirty, each with its whole
// first post, made for readers like this app. The list is asked. One that
// failed turn times in a row is asked for its feed instead, and what
// answered last is asked first from then on, so a list that comes back is
// read again only once the feed fails as often. One read asks one of them:
// asking the other in the same read would make a Collect wait twice for a
// site that is down.
//
// The Flashbots forum answered in under a second until 23 December 2026 and
// not at all in the seven Collects after it, while the forty other forums
// read the same way did.
const turn = 2

// cursor is where the next read carries on, and whether the feed answered
// last.
type cursor struct {
	sources.Cursor
	Feed bool `json:"feed,omitempty"`
}

func readCursor(s string) cursor {
	c := cursor{Cursor: sources.ParseCursor(s)}
	var raw struct {
		Feed bool `json:"feed"`
	}
	if s != "" && json.Unmarshal([]byte(s), &raw) == nil {
		c.Feed = raw.Feed
	}
	return c
}

// String writes the cursor as a source keeps it.
func (c cursor) String() string {
	if c == (cursor{}) {
		return ""
	}
	b, _ := json.Marshal(c)
	return string(b)
}

// next is c with the way this read asks, the other one after turn
// failures in a row. What the last answer said of itself is of the way it
// came, so it goes with a change.
func (c cursor) next(failed int) cursor {
	if failed/turn%2 == 1 {
		c.Feed, c.Validators = !c.Feed, sources.Validators{}
	}
	return c
}

// ByFeed is what a read through the feed says of itself, see
// sources.Result.By.
const ByFeed = "feed"

// readFeed asks the forum whose list is list for the topics of its feed
// started since cur, with their first posts, so no topic is asked for by
// itself. The feed has no pages: one whose every topic is new may have had
// more, and says so.
func (r Reader) readFeed(ctx context.Context, req sources.Request, base *url.URL, list string, cur cursor) (sources.Result, error) {
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: byCreation(strings.TrimSuffix(list, ".json")+".rss", 0), Validators: cur.Validators})
	if err != nil {
		return sources.Result{By: ByFeed}, err
	}
	if ans.Unchanged {
		return sources.Result{Cursor: cur.String(), Unchanged: true, By: ByFeed}, nil
	}
	posts, err := feed.Parse(ans.Body, base)
	if err != nil {
		return sources.Result{By: ByFeed}, err
	}
	after := cur.From(req.Since)
	var items []store.Item
	more := len(posts) > 0
	for _, p := range posts {
		if !p.At.After(after) {
			more = false
			continue
		}
		if it, ok := topicOf(p, base); ok {
			it.Source = req.Source.ID
			items = append(items, it)
		}
	}
	items = sources.OnceOldestFirst(items, func(it store.Item) store.Item { return it })
	if req.Most > 0 && len(items) > req.Most {
		items, more = sources.Newest(items, req.Most), true
	}
	next := cursor{Cursor: sources.Cursor{Validators: ans.Validators, After: cur.After}, Feed: true}
	for _, it := range items {
		next.Past(it.At)
	}
	return sources.Result{Items: items, Cursor: next.String(), More: more, By: ByFeed}, nil
}

// topicPath is the address of a topic on its forum, with its number.
var topicPath = regexp.MustCompile(`^/t/[^/]*[^/.][^/]*/([1-9]\d{0,17})/?$`)

// under is what a forum's feed writes under a topic's first post: how many
// posts it has, and a link to it.
var under = regexp.MustCompile(`\s*\d+ posts? - \d+ participants?\s+Read full topic\s*$`)

// topicOf is the post p of a forum's feed as the item the forum's list
// gives for the same topic, by the same ID, and whether it is a topic of
// the forum.
func topicOf(p feed.Post, base *url.URL) (store.Item, bool) {
	u, err := url.Parse(p.URL)
	if err != nil || u.Host != base.Host {
		return store.Item{}, false
	}
	m := topicPath.FindStringSubmatch(u.Path)
	it, ok := p.Item()
	if m == nil || !ok || it.Title == "" {
		return store.Item{}, false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return store.Item{}, false
	}
	author := it.Author
	// Older forums write "@name Full Name".
	if _, full, ok := strings.Cut(author, " "); ok && strings.HasPrefix(author, "@") {
		author = full
	}
	return store.Item{
		ID:     sources.ItemID("forum", base.Host, strconv.FormatInt(n, 10)),
		Author: strings.TrimPrefix(author, "@"),
		At:     it.At,
		URL:    it.URL,
		Title:  it.Title,
		Text:   under.ReplaceAllString(it.Text, ""),
		Uncut:  under.ReplaceAllString(it.Uncut, ""),
		Raw:    it.Raw,
		Kind:   "topic",
	}, true
}
