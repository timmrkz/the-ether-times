// Package forum reads Discourse forums: ethresear.ch, Ethereum
// Magicians and the governance forums. A forum is asked for its latest
// topics as JSON, the whole forum's or one category's, with the ETag of
// its last answer, and each topic started since the last collection is
// one item, with the words of its first post. A forum's own feeds are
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
	"slices"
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

// Read asks the forum for the topics started since its cursor.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	base, list, err := Addresses(req.Source.Address)
	if err != nil {
		return sources.Result{}, err
	}
	cur := sources.ParseCursor(req.Source.Cursor)
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: list, Validators: cur.Validators})
	if err != nil {
		return sources.Result{}, err
	}
	if ans.Unchanged {
		return sources.Result{Cursor: req.Source.Cursor, Unchanged: true}, nil
	}
	topics, err := ParseLatest(ans.Body, base, cur.From(req.Since))
	if err != nil {
		return sources.Result{}, err
	}
	next := sources.Cursor{Validators: ans.Validators, After: cur.After}
	var items []store.Item
	for _, t := range topics {
		// The first post's words. A topic whose post cannot be read is
		// kept with its title, and a stop ends the read.
		page := base.JoinPath("t", strconv.FormatInt(t.ID, 10)+".json").String()
		if post, err := sources.Fetch(ctx, r.Client, sources.Call{Address: page}); err == nil {
			if first, err := ParseTopic(post.Body); err == nil {
				t.Item.Text = first.Text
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
	return sources.Result{Items: items, Cursor: next.String()}, nil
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

type latest struct {
	Users []struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		Name     string `json:"name"`
	} `json:"users"`
	TopicList *struct {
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
// its link on base, the forum's root. A pinned topic is left out, since
// it is pinned for being old.
func ParseLatest(doc []byte, base *url.URL, after time.Time) ([]Topic, error) {
	var l latest
	if err := json.Unmarshal(doc, &l); err != nil || l.TopicList == nil {
		return nil, ErrNotAForum
	}
	names := make(map[int64]string, len(l.Users))
	for _, u := range l.Users {
		name := u.Name
		if strings.TrimSpace(name) == "" {
			name = u.Username
		}
		names[u.ID] = name
	}
	var out []Topic
	for _, t := range l.TopicList.Topics {
		if t.ID <= 0 || t.Pinned || (t.Visible != nil && !*t.Visible) || !t.CreatedAt.After(after) {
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
			Text:   sources.PlainHTML(t.Excerpt, sources.MaxText),
			Kind:   "topic",
		}})
	}
	slices.SortStableFunc(out, func(a, b Topic) int { return a.Item.At.Compare(b.Item.At) })
	if len(out) > MaxTopics {
		out = out[:MaxTopics]
	}
	return out, nil
}

// First is a topic's first post.
type First struct {
	Author string
	Text   string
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
		return First{Author: sources.Plain(name, sources.MaxTitle), Text: sources.PlainHTML(p.Cooked, sources.MaxText)}, nil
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
