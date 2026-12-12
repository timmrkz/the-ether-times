package x

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// embedAPIs are X's oEmbed endpoint, which gives a post's text with no
// key, as X documents for embedding a post in a page: publish.x.com in
// its docs of today, and publish.twitter.com, which its older docs name,
// asked when the first gives nothing.
var embedAPIs = []string{"https://publish.x.com/oembed", "https://publish.twitter.com/oembed"}

// Embed reads a post Tim links to in a story's note through X's oEmbed
// endpoint, since a post's page on x.com is drawn by JavaScript and has
// no text to read. It costs nothing and asks with no key. The collection
// does not use it: a post an item links to is an item of its own when
// its author is a source, see the decision record
// 2026-12-12-the-pages-a-note-links-to.md.
type Embed struct {
	Client *http.Client
	// Endpoints are X's oEmbed endpoints, in the order asked, embedAPIs
	// when empty, a test's server in a test.
	Endpoints []string
}

// postOf is the account and the post's number a link to a post names,
// x.com/name/status/1 or the same on twitter.com.
func postOf(link string) (name, id string, ok bool) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || sources.Site(u.Host) != "x.com" {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 3 || parts[1] != "status" || !handle.MatchString(parts[0]) || reserved[strings.ToLower(parts[0])] || !number.MatchString(parts[2]) {
		return "", "", false
	}
	return parts[0], parts[2], true
}

// Follows says whether link is a post on X.
func (Embed) Follows(link string) bool {
	_, _, ok := postOf(link)
	return ok
}

// Follow reads the post link names. The post's address is made again
// from its account and number, so only those two of the link reach X.
func (e Embed) Follow(ctx context.Context, link, _ string) (store.Linked, error) {
	name, id, ok := postOf(link)
	if !ok {
		return store.Linked{}, sources.ErrNotFollowed
	}
	q := url.Values{"url": {"https://x.com/" + name + "/status/" + id}, "omit_script": {"1"}, "dnt": {"true"}}
	endpoints := e.Endpoints
	if len(endpoints) == 0 {
		endpoints = embedAPIs
	}
	var err error
	for _, endpoint := range endpoints {
		var ans sources.Answer
		if ans, err = sources.Fetch(ctx, e.Client, sources.Call{Address: endpoint + "?" + q.Encode()}); err != nil {
			continue
		}
		var l store.Linked
		if l, err = ParseEmbed(ans.Body); err == nil {
			return l, nil
		}
	}
	return store.Linked{}, err
}

// ParseEmbed reads X's oEmbed answer: who wrote the post, and its text,
// read from the HTML of the quote X gives, with the author's line and
// the date under it.
func ParseEmbed(doc []byte) (store.Linked, error) {
	var a struct {
		Author string `json:"author_name"`
		HTML   string `json:"html"`
	}
	if err := json.Unmarshal(doc, &a); err != nil {
		return store.Linked{}, errors.New("X's answer about the post could not be read")
	}
	l := store.Linked{Text: sources.PlainHTML(a.HTML, sources.MaxText)}
	if author := sources.Plain(a.Author, sources.MaxTitle-len("A post by ")); author != "" {
		l.Title = "A post by " + author
	}
	if l.Text == "" {
		return store.Linked{}, errors.New("X gave no text of the post")
	}
	return l, nil
}
