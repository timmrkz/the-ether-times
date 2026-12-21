package feed

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"

	"ethertimes/internal/sources"
)

// Probe asks link whether it is a feed, or a page that names its feed in
// its head or links to it, and gives the feed's address, or "" when it
// is neither. An
// error is a link that could not be read, or a feed that could not, with
// why.
func Probe(ctx context.Context, client *http.Client, link string) (string, error) {
	base, _ := url.Parse(link)
	ans, err := sources.Fetch(ctx, client, sources.Call{Address: link})
	if err != nil {
		return "", err
	}
	_, err = Parse(ans.Body, base, time.Time{}, time.Time{})
	if err == nil {
		return link, nil
	}
	if !errors.Is(err, ErrNotAFeed) {
		// A feed the app cannot read says why, rather than that the
		// link has no feed, issue 114.
		return "", err
	}
	named := Named(ans.Body, base)
	if named == "" {
		named = Linked(ans.Body, base)
	}
	if named == "" {
		return "", nil
	}
	a, err := sources.Fetch(ctx, client, sources.Call{Address: named})
	if err != nil {
		return "", nil
	}
	if _, err := Parse(a.Body, base, time.Time{}, time.Time{}); err != nil {
		if !errors.Is(err, ErrNotAFeed) {
			return "", err
		}
		return "", nil
	}
	return named, nil
}

// Named is the feed a web page names in its head, <link rel="alternate"
// type="application/rss+xml">, made whole against base, or empty.
func Named(page []byte, base *url.URL) string {
	z := xhtml.NewTokenizer(bytes.NewReader(page))
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			return ""
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			name, more := z.TagName()
			if string(name) == "body" {
				return ""
			}
			if string(name) != "link" || !more {
				continue
			}
			var rel, typ, href string
			for more {
				var k, v []byte
				k, v, more = z.TagAttr()
				switch string(k) {
				case "rel":
					rel = strings.ToLower(string(v))
				case "type":
					typ = strings.ToLower(string(v))
				case "href":
					href = string(v)
				}
			}
			if strings.Contains(rel, "alternate") && (typ == "application/rss+xml" || typ == "application/atom+xml") {
				if link, ok := sources.Page(base, href); ok && strings.HasPrefix(link, "https://") {
					return link
				}
			}
		}
	}
}

// feedNames are the last parts of a path that is a feed's, as sites and
// what they are built with write them.
var feedNames = map[string]bool{"feed": true, "rss": true, "atom": true, "feed.xml": true, "rss.xml": true, "atom.xml": true}

// Linked is the feed a web page links to for its readers, as the RSS mark
// in a head or foot does, made whole against base, or empty: a link on
// the page's own site, under the page's own path, that ends as a feed's
// does. The feed of the whole site is not that of its page of research,
// which is read itself, see site.Probe. It is the shortest, since a
// site's own feed is nearer its root than one of a section, and never the
// feed of its comments. blockchainreporter.net names its feed
// nowhere else, so Sources refused it on 21 December 2026.
func Linked(page []byte, base *url.URL) string {
	best := ""
	z := xhtml.NewTokenizer(bytes.NewReader(page))
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			return best
		case xhtml.StartTagToken:
			name, more := z.TagName()
			if string(name) != "a" {
				continue
			}
			for more {
				var k, v []byte
				k, v, more = z.TagAttr()
				if string(k) != "href" {
					continue
				}
				if link, ok := ownFeed(base, string(v)); ok && (best == "" || len(link) < len(best)) {
					best = link
				}
			}
		}
	}
}

// ownFeed is href made whole against base, when it leads to a feed of
// the same site under base by its path, see Linked.
func ownFeed(base *url.URL, href string) (string, bool) {
	link, ok := sources.Page(base, href)
	if !ok {
		return "", false
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || sources.Site(u.Host) != sources.Site(base.Host) {
		return "", false
	}
	path := strings.ToLower(strings.TrimSuffix(u.Path, "/"))
	under := strings.ToLower(strings.TrimSuffix(base.Path, "/")) + "/"
	return link, strings.HasPrefix(path, under) && feedNames[path[strings.LastIndexByte(path, '/')+1:]] && !strings.Contains(path, "/comments/")
}

// Page is what a feed's name in Sources opens: the feed's own link, the
// one its row shows, as Tim asked on 18 December 2026, when etherworld.co's
// row read its feed and opened the site.
func Page(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return ""
	}
	return address
}
