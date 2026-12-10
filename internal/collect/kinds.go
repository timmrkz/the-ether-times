package collect

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"

	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/exa"
	"ethertimes/internal/sources/farcaster"
	"ethertimes/internal/sources/feed"
	"ethertimes/internal/sources/forum"
	"ethertimes/internal/sources/github"
	"ethertimes/internal/sources/x"
	"ethertimes/internal/store"
)

// Readers is the table of readers: every kind of source the app reads,
// with the key it needs and the paid API it spends from, each reading
// through client. A new kind is a line here.
func Readers(client *http.Client) map[store.SourceKind]Kind {
	return map[store.SourceKind]Kind{
		store.KindFeed:      {Reader: feed.Reader{Client: client}},
		store.KindForum:     {Reader: forum.Reader{Client: client}},
		store.KindGitHub:    {Reader: github.Reader{Client: client}, Key: keys.GitHub},
		store.KindX:         {Reader: x.Reader{Client: client}, Key: keys.X, Paid: store.PaidX},
		store.KindFarcaster: {Reader: farcaster.Reader{Client: client}, Key: keys.Neynar},
		store.KindExa:       {Reader: exa.Reader{Client: client}, Key: keys.Exa, Paid: store.PaidExa},
	}
}

// KindNames are the kinds as Sources names them.
var KindNames = map[store.SourceKind]string{
	store.KindFeed:      "Feed",
	store.KindForum:     "Forum",
	store.KindGitHub:    "GitHub",
	store.KindX:         "X",
	store.KindFarcaster: "Farcaster",
	store.KindExa:       "Search",
	store.KindData:      "Data",
}

// ErrNotASource is text that names no source the app can read.
var ErrNotASource = errors.New("this names no source the app can read")

// Recognise reads what Tim typed or pasted to add a source: an X account,
// @name or its link, a Farcaster account or channel by its link or
// /channel, a repository's page on github.com, words to search Exa for,
// with tweets: before them for posts on X, or the link of a feed or a
// forum. A link that is none of the others is told apart by asking it,
// see Probe, so it comes back with an empty kind.
func Recognise(text string) (store.Source, error) {
	t := strings.TrimSpace(text)
	if t == "" {
		return store.Source{}, ErrNotASource
	}
	if strings.HasPrefix(t, "@") {
		h, err := x.Handle(t)
		if err != nil {
			return store.Source{}, err
		}
		return store.Source{Kind: store.KindX, Address: "@" + h}, nil
	}
	if strings.HasPrefix(t, "/") {
		f, err := farcaster.ParseAddress(t)
		if err != nil {
			return store.Source{}, err
		}
		return store.Source{Kind: store.KindFarcaster, Address: "/" + f.Channel}, nil
	}
	if !strings.Contains(t, "://") && !looksLikeLink(t) {
		if _, err := exa.ParseAddress(t); err != nil {
			return store.Source{}, err
		}
		return store.Source{Kind: store.KindExa, Address: t}, nil
	}
	if !strings.Contains(t, "://") {
		t = "https://" + t
	}
	u, err := url.Parse(t)
	if err != nil || u.Host == "" {
		return store.Source{}, ErrNotASource
	}
	if u.Scheme == "http" {
		u.Scheme = "https"
	}
	if u.Scheme != "https" || u.User != nil {
		return store.Source{}, fmt.Errorf("%q is not an https link", text)
	}
	link := u.String()
	switch strings.TrimPrefix(strings.ToLower(u.Host), "www.") {
	case "x.com", "twitter.com", "mobile.twitter.com":
		h, err := x.Handle(link)
		if err != nil {
			return store.Source{}, err
		}
		return store.Source{Kind: store.KindX, Address: "@" + h}, nil
	case "farcaster.xyz", "warpcast.com":
		f, err := farcaster.ParseAddress(link)
		if err != nil {
			return store.Source{}, err
		}
		if f.Channel != "" {
			return store.Source{Kind: store.KindFarcaster, Address: "/" + f.Channel}, nil
		}
		return store.Source{Kind: store.KindFarcaster, Address: "@" + f.User}, nil
	case "github.com":
		r, err := github.ParseAddress(link)
		if err != nil {
			return store.Source{}, err
		}
		address := "https://github.com/" + r.Owner + "/" + r.Name
		if r.What != github.Releases {
			address += "/" + r.What
		}
		return store.Source{Kind: store.KindGitHub, Address: address}, nil
	}
	return store.Source{Address: link}, nil
}

// looksLikeLink says whether t, written without https://, is a link
// all the same: one word whose first part is a host, like
// github.com/ethereum/pm.
func looksLikeLink(t string) bool {
	if strings.ContainsAny(t, " \t") {
		return false
	}
	host, _, _ := strings.Cut(t, "/")
	return strings.Contains(host, ".") && !strings.HasPrefix(host, ".") && !strings.HasSuffix(host, ".") && !strings.Contains(host, ":")
}

// probeTime bounds how long adding a link may ask it.
const probeTime = 20 * time.Second

// Probe asks a link Recognise could not place what it is: a feed itself,
// a page that names its feed, or a Discourse forum. It gives the source
// to add, or says the link is none of them.
func Probe(ctx context.Context, client *http.Client, link string) (store.Source, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTime)
	defer cancel()
	base, _ := url.Parse(link)
	ans, err := sources.Fetch(ctx, client, sources.Call{Address: link})
	if err == nil {
		if _, err := feed.Parse(ans.Body, base, time.Time{}, time.Time{}); err == nil {
			return store.Source{Kind: store.KindFeed, Address: link}, nil
		}
		if named := FeedOf(ans.Body, base); named != "" {
			if a, err := sources.Fetch(ctx, client, sources.Call{Address: named}); err == nil {
				if _, err := feed.Parse(a.Body, base, time.Time{}, time.Time{}); err == nil {
					return store.Source{Kind: store.KindFeed, Address: named}, nil
				}
			}
		}
	}
	if root, list, ferr := forum.Addresses(link); ferr == nil {
		if a, err := sources.Fetch(ctx, client, sources.Call{Address: list}); err == nil {
			if _, err := forum.ParseLatest(a.Body, root, time.Now()); err == nil {
				return store.Source{Kind: store.KindForum, Address: strings.TrimSuffix(strings.TrimSuffix(list, ".json"), "/latest")}, nil
			}
		}
	}
	if err != nil {
		return store.Source{}, fmt.Errorf("%s could not be read: %w", base.Host, err)
	}
	return store.Source{}, fmt.Errorf("%s has no feed and is no forum the app can read", base.Host)
}

// FeedOf is the feed a web page names in its head, <link rel="alternate"
// type="application/rss+xml">, made whole against base, or empty.
func FeedOf(page []byte, base *url.URL) string {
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

// Title is how Sources names a source: its name when it has one, or what
// its address says, @name, a forum's host, a repository and what is read
// of it.
func Title(s store.Source) string {
	if s.Name != "" {
		return s.Name
	}
	switch s.Kind {
	case store.KindGitHub:
		if r, err := github.ParseAddress(s.Address); err == nil {
			switch r.What {
			case github.Issues:
				return r.Owner + "/" + r.Name + " issues"
			case github.Merged:
				return r.Owner + "/" + r.Name + " merged"
			}
			return r.Owner + "/" + r.Name
		}
	case store.KindForum, store.KindFeed:
		if u, err := url.Parse(s.Address); err == nil && u.Host != "" {
			path := strings.TrimSuffix(u.Path, "/")
			for _, end := range []string{"/feed", "/rss", "/atom.xml", "/feed.xml", "/rss.xml", "/index.xml", ".xml", "/latest"} {
				path = strings.TrimSuffix(path, end)
			}
			return strings.TrimPrefix(u.Host, "www.") + path
		}
	case store.KindFarcaster:
		if f, err := farcaster.ParseAddress(s.Address); err == nil && f.Channel != "" {
			return "Farcaster /" + f.Channel
		}
	}
	return s.Address
}
