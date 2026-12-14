// Package site reads a site that has no feed and is no forum, from the
// page that lists its articles, like ethereuminstitutional.org/insights.
// The source is that page. Each read asks it for the links to the
// articles under it, the ones whose path goes on from the page's own,
// and reads the articles it did not list before, each through
// internal/sources/page, for its title, its text and when it was
// published. It is one more kind read through sources.Reader, as the
// decision record 2026-12-09-sources-read-through-one-interface.md
// lays a kind out.
//
// A page is untrusted. Only links on the source's own site are read, and
// only those under the page Tim gave, never a link an article holds, so
// what is read is what that site published and nothing a stranger
// linked to, as a feed's entries are its own site's posts. The record
// 2026-12-11-what-a-link-leads-to.md keeps the links of items to the
// kinds that know their site, and this kind knows only its own site's.
// Everything is held to a size and fuzzed.
package site

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/page"
	"ethertimes/internal/store"
)

// MaxLinks is the most links to articles one listing gives, and so the
// most a cursor keeps. A listing shows its last 10 to 50.
const MaxLinks = 100

// MaxRead is the most articles one read asks for, each a request to the
// site. An article left over is read at the next collection.
const MaxRead = 10

// enough is how many links to articles a page must list by their
// headlines to be read as a site's list of them: fewer are a page that
// links to a few others.
const enough = 3

// Reader reads a site's list of articles through Client.
type Reader struct {
	Client *http.Client
}

// Link is one link to an article on a listing: where it leads and the
// words it was written with, the article's headline on most sites.
type Link struct {
	URL   string
	Words string
}

// cursor is what a read leaves for the next: what the listing said of
// itself, so a listing that did not change costs nothing, and the
// articles it listed that were read or left out, so only new ones are
// asked for.
type cursor struct {
	sources.Validators
	Seen []string `json:"seen,omitempty"`
}

func readCursor(s string) cursor {
	var c cursor
	if s == "" || json.Unmarshal([]byte(s), &c) != nil {
		return cursor{}
	}
	c.Validators = sources.ParseValidators(c.Validators.Cursor())
	if len(c.Seen) > MaxLinks {
		c.Seen = c.Seen[:MaxLinks]
	}
	return c
}

func (c cursor) String() string {
	b, _ := json.Marshal(c)
	return string(b)
}

// ErrNoArticles is a listing on which no links to articles under it are
// left: the site changed how it lists them, or moved them.
var ErrNoArticles = errors.New("the page lists no articles under it any more")

// Read asks the listing for the articles it did not list before and
// reads each of them. On a first read every article listed counts as
// seen, and only the newest are read, for those published since
// req.Since: a site's list is mostly older news. So is a read where
// none of the articles listed were listed before. A later read takes
// every article new to the list, dated as it says, or at req.Since when
// it does not say, and one dated before req.Since is old news newly
// listed. An article that cannot be read is given as its link and the
// words it was listed with.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	cur := readCursor(req.Source.Cursor)
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: req.Source.Address, Validators: cur.Validators})
	if err != nil {
		return sources.Result{}, err
	}
	if ans.Unchanged {
		return sources.Result{Cursor: req.Source.Cursor, Unchanged: true}, nil
	}
	links := Links(ans.Body, req.Source.Address)
	if len(links) == 0 {
		return sources.Result{}, ErrNoArticles
	}
	seen := map[string]bool{}
	for _, l := range cur.Seen {
		seen[l] = true
	}
	// A list none of whose links were seen before is read as a first
	// time too: the site moved its articles, and what it lists now is
	// as likely old as new.
	first := req.Source.Checked.IsZero() || !slices.ContainsFunc(links, func(l Link) bool { return seen[l.URL] })
	reader := page.Reader{Client: r.Client}
	var (
		items []store.Item
		next  []string
		asked int
	)
	for _, l := range links {
		if seen[l.URL] {
			next = append(next, l.URL)
			continue
		}
		if asked == MaxRead {
			if first {
				next = append(next, l.URL)
			}
			continue
		}
		asked++
		next = append(next, l.URL)
		it, ok := r.article(ctx, reader, l, req.Since, first)
		if ok {
			it.Source = req.Source.ID
			items = append(items, it)
		}
	}
	return sources.Result{Items: items, Cursor: cursor{Validators: ans.Validators, Seen: next}.String()}, nil
}

// article reads the article l leads to as an item, or says it is none:
// one published before since, or on a first read one that does not say
// when it was published.
func (r Reader) article(ctx context.Context, reader page.Reader, l Link, since time.Time, first bool) (store.Item, bool) {
	it := store.Item{ID: sources.ItemID("site", l.URL), URL: l.URL, Kind: "article"}
	got, at, err := reader.Article(ctx, l.URL)
	if err != nil {
		if ctx.Err() != nil || first {
			return store.Item{}, false
		}
		it.Title = sources.Plain(l.Words, sources.MaxTitle)
	} else {
		it.Title = sources.Plain(got.Title, sources.MaxTitle)
		it.Text = sources.Plain(got.Text, sources.MaxText)
	}
	if it.Title == "" && it.Text == "" {
		return store.Item{}, false
	}
	if at.IsZero() {
		if first {
			return store.Item{}, false
		}
		at = since
	}
	if at.Before(since) {
		return store.Item{}, false
	}
	it.At = at.UTC()
	return it, true
}

// Links are the links to articles on the listing doc, read from
// address: those on the same site whose path goes on from the
// listing's own, made whole and without their query and fragment, in
// the order the page lists them, each once, at most MaxLinks. A listing
// at the root of its site gives none, since every page of a site is
// under its root.
func Links(doc []byte, address string) []Link {
	base, err := url.Parse(address)
	if err != nil || base.Host == "" {
		return nil
	}
	under := strings.TrimSuffix(base.Path, "/") + "/"
	if under == "/" {
		return nil
	}
	var (
		out   []Link
		at    = map[string]int{}
		inA   = -1
		words strings.Builder
	)
	z := xhtml.NewTokenizer(bytes.NewReader(doc))
	for len(out) < MaxLinks || inA >= 0 {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		switch tt {
		case xhtml.TextToken:
			if inA >= 0 && words.Len() < sources.MaxTitle*4 {
				words.Write(z.Text())
				words.WriteByte(' ')
			}
		case xhtml.EndTagToken:
			name, _ := z.TagName()
			if atom.Lookup(name) == atom.A && inA >= 0 {
				if w := sources.Plain(words.String(), sources.MaxTitle); out[inA].Words == "" {
					out[inA].Words = w
				}
				inA = -1
			}
		case xhtml.StartTagToken:
			name, hasAttr := z.TagName()
			if atom.Lookup(name) != atom.A || !hasAttr {
				continue
			}
			link, ok := article(base, under, href(z))
			if !ok {
				continue
			}
			i, known := at[link]
			if !known {
				if len(out) == MaxLinks {
					continue
				}
				i = len(out)
				at[link] = i
				out = append(out, Link{URL: link})
			}
			inA = i
			words.Reset()
		}
	}
	return out
}

func href(z *xhtml.Tokenizer) string {
	for more := true; more; {
		var k, v []byte
		k, v, more = z.TagAttr()
		if string(k) == "href" {
			return string(v)
		}
	}
	return ""
}

// article is link made whole against the listing base, when it leads to
// an article under it: on the same site, https, with a path that goes on
// from under and is not a file a page is not, a picture or a PDF.
func article(base *url.URL, under, link string) (string, bool) {
	whole, ok := sources.Page(base, link)
	if !ok {
		return "", false
	}
	u, err := url.Parse(whole)
	if err != nil || u.Scheme != "https" || sources.Site(u.Host) != sources.Site(base.Host) {
		return "", false
	}
	if !strings.HasPrefix(u.Path, under) || strings.TrimSuffix(u.Path, "/") == strings.TrimSuffix(under, "/") {
		return "", false
	}
	last := u.Path[strings.LastIndexByte(u.Path, '/')+1:]
	if dot := strings.LastIndexByte(last, '.'); dot >= 0 && !webPage[strings.ToLower(last[dot:])] {
		return "", false
	}
	u.RawQuery, u.Fragment = "", ""
	return u.String(), true
}

// webPage are the endings of a path that is a web page all the same.
var webPage = map[string]bool{".html": true, ".htm": true, ".php": true, ".aspx": true}

// Probe asks link whether it is a page that lists a site's articles and
// gives it as the source's address, without its query, fragment and
// last slash, or "" when it is the root of its site or lists fewer than
// three under it by their headlines. An error is a link that could not
// be read.
func Probe(ctx context.Context, client *http.Client, link string) (string, error) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", nil
	}
	u.RawQuery, u.Fragment = "", ""
	u.Path = strings.TrimSuffix(u.Path, "/")
	if u.Path == "" {
		return "", nil
	}
	address := u.String()
	ans, err := sources.Fetch(ctx, client, sources.Call{Address: address})
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(http.DetectContentType(ans.Body), "text/html") {
		return "", nil
	}
	headlines := 0
	for _, l := range Links(ans.Body, address) {
		if len(strings.Fields(l.Words)) >= headline {
			headlines++
		}
	}
	if headlines < enough {
		return "", nil
	}
	return address, nil
}

// headline is how many words the link to an article must be written
// with to be one. A menu of a site's sections links under one page too,
// polymarket.com/crypto to /crypto/ethereum, each in a word or two.
const headline = 4

// Title is how Sources names a site's list of articles: its host and
// its path.
func Title(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return address
	}
	return strings.TrimPrefix(u.Host, "www.") + u.Path
}

// Page is the list of articles itself, the page a person reads.
func Page(address string) string { return address }
