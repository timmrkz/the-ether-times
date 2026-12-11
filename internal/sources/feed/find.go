package feed

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"

	"ethertimes/internal/sources"
)

// Probe asks link whether it is a feed, or a page that names its feed in
// its head, and gives the feed's address, or "" when it is neither. An
// error is a link that could not be read.
func Probe(ctx context.Context, client *http.Client, link string) (string, error) {
	base, _ := url.Parse(link)
	ans, err := sources.Fetch(ctx, client, sources.Call{Address: link})
	if err != nil {
		return "", err
	}
	if _, err := Parse(ans.Body, base, time.Time{}, time.Time{}); err == nil {
		return link, nil
	}
	named := Named(ans.Body, base)
	if named == "" {
		return "", nil
	}
	a, err := sources.Fetch(ctx, client, sources.Call{Address: named})
	if err != nil {
		return "", nil
	}
	if _, err := Parse(a.Body, base, time.Time{}, time.Time{}); err != nil {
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

// Title is how Sources names a feed or a forum: its host and its path,
// without the endings a feed's address has.
func Title(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return address
	}
	return strings.TrimPrefix(u.Host, "www.") + feedless(u.Path)
}

// Page is the site a feed comes from, its address without the feed's own
// ending, the page a person reads.
func Page(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + feedless(u.Path)
}

// feedless is the path of a feed's address without the feed's ending.
func feedless(path string) string {
	path = strings.TrimSuffix(path, "/")
	for _, end := range []string{"/feed", "/rss", "/atom.xml", "/feed.xml", "/rss.xml", "/index.xml", ".xml", "/latest"} {
		path = strings.TrimSuffix(path, end)
	}
	return path
}
