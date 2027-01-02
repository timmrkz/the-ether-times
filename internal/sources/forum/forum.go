// Package forum reads Discourse forums: ethresear.ch, Ethereum
// Magicians and the governance forums. A forum is asked for its latest
// topics as JSON, the whole forum's or one category's, by when each
// started, page after page back to the last collection, with the ETag
// of its last answer, and each topic started since then is one item,
// with the words of its first post. A forum whose list stopped answering is
// read through its feed of the same topics, see readFeed. A forum's own feeds are
// known as the forum, see Recognise, so it is never read as a feed that
// gives every reply.
package forum

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// MaxTopics is the most new topics one read fetches the first post of. A
// forum starts a few a day. The rest wait for the next collection.
const MaxTopics = 30

// Reader reads forums through its client.
type Reader struct {
	Client *http.Client
}

// Read asks the forum for the topics started since its cursor. The list
// is asked by when each topic started, newest first, and page after
// page until a page reaches back to the cursor or to Request.Since, so
// a busy forum loses none of its new topics over a weekend, issue 217.
// Asked by activity, as Discourse lists by default, thirty replies to
// old topics pushed a new one off the only page read.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	base, list, err := Addresses(req.Source.Address)
	if err != nil {
		return sources.Result{}, err
	}
	cur := readCursor(req.Source.Cursor).next(req.Source.Errors)
	if cur.Feed {
		return r.readFeed(ctx, req, base, list, cur)
	}
	var topics []Topic
	var validators sources.Validators
	unchanged := false
	cut, err := sources.Back(cur.From(req.Since), req.Most, func(n int) (sources.Paged, error) {
		call := sources.Call{Address: byCreation(list, n)}
		if n == 0 {
			call.Validators = cur.Validators
		}
		ans, err := sources.Fetch(ctx, r.Client, call)
		if err != nil {
			return sources.Paged{}, err
		}
		if n == 0 {
			if ans.Unchanged {
				unchanged = true
				return sources.Paged{}, nil
			}
			validators = ans.Validators
		}
		got, page, err := parseLatest(ans.Body, base, cur.From(req.Since))
		topics = append(topics, got...)
		page.New = len(got)
		return page, err
	})
	if err != nil {
		return sources.Result{}, err
	}
	if unchanged {
		return sources.Result{Cursor: req.Source.Cursor, Unchanged: true}, nil
	}
	topics = sources.OnceOldestFirst(topics, Topic.item)
	// Past the forum's cut-off, the newest topics are kept and the rest
	// skipped for good, so the list's validators stay. Short of it,
	// topics past MaxTopics wait for the next collection, which must
	// then read the list again rather than hear that it is unchanged.
	more := cut || (req.Most > 0 && req.Most <= MaxTopics && len(topics) > req.Most)
	left := !more && len(topics) > MaxTopics
	switch {
	case more:
		topics = sources.Newest(topics, min(req.Most, MaxTopics))
	case left:
		topics, validators = topics[:MaxTopics], sources.Validators{}
	}
	next := cursor{Cursor: sources.Cursor{Validators: validators, After: cur.After}}
	var items []store.Item
	for _, t := range topics {
		// The first post's words. A topic whose post cannot be read is
		// kept with its title, and a stop ends the read.
		page := base.JoinPath("t", strconv.FormatInt(t.ID, 10)+".json").String()
		if post, err := sources.Fetch(ctx, r.Client, sources.Call{Address: page}); err == nil {
			if first, err := ParseTopic(post.Body); err == nil {
				t.Item.Text, t.Item.Uncut, t.Item.Raw = sources.Cut(first.Text, sources.MaxText), first.Text, first.Raw
				if first.Author != "" {
					t.Item.Author = first.Author
				}
			}
		} else if ctx.Err() != nil {
			return sources.Result{}, ctx.Err()
		}
		t.Item.Source = req.Source.ID
		items = append(items, t.Item)
		next.Past(t.Item.At)
	}
	return sources.Result{Items: items, Cursor: next.String(), More: more, Left: left}, nil
}

// byCreation is the address of a page of the forum's list, list, with
// the topics in the order they started, the newest first. The first
// page is 0.
func byCreation(list string, page int) string {
	q := url.Values{"order": {"created"}}
	if page > 0 {
		q.Set("page", strconv.Itoa(page))
	}
	return list + "?" + q.Encode()
}

// Probe asks link whether it is a Discourse forum, or one of its
// categories, and gives its address, or "" when it is not one.
func Probe(ctx context.Context, client *http.Client, link string) (string, error) {
	root, list, err := Addresses(link)
	if err != nil {
		return "", nil
	}
	a, err := sources.Fetch(ctx, client, sources.Call{Address: list})
	if err != nil {
		return "", nil
	}
	if _, err := ParseLatest(a.Body, root, time.Now()); err != nil {
		return "", nil
	}
	return strings.TrimSuffix(strings.TrimSuffix(list, ".json"), "/latest"), nil
}

// Recognise knows a Discourse forum by the address of one of its own
// feeds, which it gives as the forum's address: /posts.rss and
// /latest.rss as the forum itself, and a category's /c/.../N.rss as the
// category. Read as a feed, /posts.rss gave every reply under its
// topic's title, so a new reply to Welcome to Lido DAO, a topic of
// years ago, came as news, and a topic came back every day it was
// talked about, report of 18 December 2026. Read as a forum, a topic is
// news once, when it starts. Any other text gives "".
func Recognise(text string) (string, error) {
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", nil
	}
	root := "https://" + strings.ToLower(u.Host)
	switch path := strings.TrimSuffix(u.Path, "/"); {
	case path == "/posts.rss" || path == "/latest.rss":
		return root, nil
	case strings.HasPrefix(path, "/c/") && strings.HasSuffix(path, ".rss") && len(path) > len("/c/.rss"):
		return root + strings.TrimSuffix(path, ".rss"), nil
	}
	return "", nil
}

// Addresses reads a forum's address as Tim gives it, the forum itself or
// one of its categories, and gives the forum's root and the address of
// its latest topics as JSON.
func Addresses(address string) (base *url.URL, list string, err error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, "", fmt.Errorf("%q is not the https address of a forum", address)
	}
	base = &url.URL{Scheme: "https", Host: u.Host}
	path := strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".json")
	if i := strings.Index(path, "/c/"); i >= 0 {
		return base, base.String() + path[i:] + ".json", nil
	}
	return base, base.String() + "/latest.json", nil
}

// ErrNotAForum is an answer that is not a Discourse list of topics.
var ErrNotAForum = errors.New("this is not a Discourse forum's list of topics")

// Topic is one topic of a forum's list, as an item without its text.
type Topic struct {
	ID   int64
	Item store.Item
}

func (t Topic) item() store.Item { return t.Item }

type latest struct {
	Users []struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		Name     string `json:"name"`
	} `json:"users"`
	TopicList *struct {
		// More is the address of the next page, empty on the last.
		More   string `json:"more_topics_url"`
		Topics []struct {
			ID        int64     `json:"id"`
			Title     string    `json:"title"`
			Slug      string    `json:"slug"`
			CreatedAt time.Time `json:"created_at"`
			Pinned    bool      `json:"pinned"`
			Closed    bool      `json:"closed"`
			Visible   *bool     `json:"visible"`
			Excerpt   string    `json:"excerpt"`
			Posters   []struct {
				UserID      int64  `json:"user_id"`
				Description string `json:"description"`
			} `json:"posters"`
		} `json:"topics"`
	} `json:"topic_list"`
}

// ParseLatest reads a forum's list of topics and gives those started
// after after, oldest first and at most MaxTopics, each as an item with
// its link on base, the forum's root. A pinned topic is taken by its age
// like any other: most are old, but an urgent one is pinned the day it is
// posted, and once it was unpinned it was too old to be read, issue 568.
func ParseLatest(doc []byte, base *url.URL, after time.Time) ([]Topic, error) {
	out, _, err := parseLatest(doc, base, after)
	if err != nil {
		return nil, err
	}
	out = sources.OnceOldestFirst(out, Topic.item)
	if len(out) > MaxTopics {
		out = out[:MaxTopics]
	}
	return out, nil
}

// parseLatest reads one page of a forum's list as ParseLatest does, in
// the page's order and every topic started after after, and what the
// page says for sources.Back: every topic on it, when the oldest that is
// not pinned started, since a pinned one may stand above newer topics, and
// whether the forum has a next page.
func parseLatest(doc []byte, base *url.URL, after time.Time) (out []Topic, page sources.Paged, err error) {
	var l latest
	if err := json.Unmarshal(doc, &l); err != nil || l.TopicList == nil {
		return nil, sources.Paged{}, ErrNotAForum
	}
	names := make(map[int64]string, len(l.Users))
	for _, u := range l.Users {
		name := u.Name
		if strings.TrimSpace(name) == "" {
			name = u.Username
		}
		names[u.ID] = name
	}
	page.More = l.TopicList.More != ""
	for _, t := range l.TopicList.Topics {
		page.Keys = append(page.Keys, strconv.FormatInt(t.ID, 10))
		if !t.Pinned && (page.Oldest.IsZero() || t.CreatedAt.Before(page.Oldest)) {
			page.Oldest = t.CreatedAt
		}
		if t.ID <= 0 || (t.Visible != nil && !*t.Visible) || !t.CreatedAt.After(after) {
			continue
		}
		title := sources.Plain(t.Title, sources.MaxTitle)
		if title == "" {
			continue
		}
		slug := t.Slug
		// A slug of dots alone would be read as a step up or none, and
		// lead to another page of the forum, as fuzzing in CI
		// found on 14 December 2026.
		if strings.Trim(slug, ".") == "" || strings.ContainsAny(slug, "/?#%\\") {
			slug = "topic"
		}
		link, ok := sources.Page(base, "/t/"+url.PathEscape(slug)+"/"+strconv.FormatInt(t.ID, 10))
		if !ok {
			continue
		}
		author := ""
		for _, p := range t.Posters {
			if strings.Contains(p.Description, "Original Poster") {
				author = sources.Plain(names[p.UserID], sources.MaxTitle)
				break
			}
		}
		out = append(out, Topic{ID: t.ID, Item: store.Item{
			ID:     sources.ItemID("forum", base.Host, strconv.FormatInt(t.ID, 10)),
			Author: author,
			At:     t.CreatedAt.UTC(),
			URL:    link,
			Title:  title,
			Text:   sources.LinesHTML(t.Excerpt, sources.MaxText),
			Kind:   "topic",
		}})
	}
	return out, page, nil
}

// First is a topic's first post, all of it.
type First struct {
	Author string
	Text   string
	// Raw is the HTML Text was made of.
	Raw string
}

// ParseTopic reads a topic as JSON and gives its first post.
func ParseTopic(doc []byte) (First, error) {
	var t struct {
		PostStream struct {
			Posts []struct {
				PostNumber int    `json:"post_number"`
				Cooked     string `json:"cooked"`
				Username   string `json:"username"`
				Name       string `json:"name"`
			} `json:"posts"`
		} `json:"post_stream"`
	}
	if err := json.Unmarshal(doc, &t); err != nil {
		return First{}, ErrNotAForum
	}
	for _, p := range t.PostStream.Posts {
		if p.PostNumber != 1 {
			continue
		}
		name := p.Name
		if strings.TrimSpace(name) == "" {
			name = p.Username
		}
		return First{Author: sources.Plain(name, sources.MaxTitle), Text: sources.LinesHTML(p.Cooked, sources.MaxUncut), Raw: p.Cooked}, nil
	}
	return First{}, errors.New("the topic has no first post")
}

// Page is the forum's page of latest topics, the one a person reads.
func Page(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + strings.TrimSuffix(strings.TrimSuffix(u.Path, ".json"), "/")
}
