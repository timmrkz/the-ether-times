package sources

import (
	"crypto/sha256"
	"encoding/hex"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/publicsuffix"

	"ethertimes/internal/store"
)

// MaxLink is the longest link an item keeps, in bytes. A real one is a
// few hundred. One longer is no page anybody shares, and a brief's file
// is written whole on every change, so it is left out.
const MaxLink = 2048

// Page is a link an item points to, made whole against base, the address
// it was read from, when it leads to a page on the web, http or https,
// with a host and no user in it, of at most MaxLink bytes. Anything else,
// javascript:, data:, a file or a link too long, is no page. Every kind
// of source keeps an item's link through it, so it is where links are
// normalised, see the spec's Items: tracking parameters are dropped and
// a mirror is named by its one domain, so two items that share a page
// say the same link.
func Page(base *url.URL, link string) (string, bool) {
	link = strings.TrimSpace(link)
	if link == "" || len(link) > MaxLink {
		return "", false
	}
	u, err := url.Parse(link)
	if err != nil {
		return "", false
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return "", false
	}
	normalise(u)
	out := u.String()
	if len(out) > MaxLink {
		return "", false
	}
	return out, true
}

// mirrors are the other names of a site, by the name it goes by.
var mirrors = map[string]string{
	"twitter.com":        "x.com",
	"www.twitter.com":    "x.com",
	"mobile.twitter.com": "x.com",
	"www.x.com":          "x.com",
	"mobile.x.com":       "x.com",
	"warpcast.com":       "farcaster.xyz",
	"www.warpcast.com":   "farcaster.xyz",
	"www.github.com":     "github.com",
}

// Site is the one name of a host, lower case, a mirror named by the site
// it mirrors and www. left out, so x.com is x.com however a link wrote
// it. Every kind of source knows its own links by it.
func Site(host string) string {
	h := strings.ToLower(host)
	if to, ok := mirrors[h]; ok {
		return to
	}
	return strings.TrimPrefix(h, "www.")
}

// tracking are the parameters that only say who shared a link or how it
// was found, on any site, and xTracking the ones X adds to a post.
var (
	tracking  = []string{"fbclid", "gclid", "dclid", "mc_cid", "mc_eid", "igshid", "ref_src", "ref_url", "_hsenc", "_hsmi", "mkt_tok"}
	xTracking = []string{"s", "t", "ref"}
)

// normalise names u's site by its one domain and drops the parameters
// that track who followed it.
func normalise(u *url.URL) {
	host := strings.ToLower(u.Host)
	if to, ok := mirrors[host]; ok {
		host = to
	}
	u.Host = host
	if u.RawQuery == "" {
		return
	}
	q, dropped := u.Query(), false
	for name := range q {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "utm_") || slices.Contains(tracking, lower) || (host == "x.com" && slices.Contains(xTracking, lower)) {
			q.Del(name)
			dropped = true
		}
	}
	// A query with nothing to drop is left as it was written.
	if dropped {
		u.RawQuery = q.Encode()
	}
}

// ItemID is the ID of an item: its kind and a hash of what the source
// calls it, so a later collection knows it again and the ID is the same
// length whatever the source said. Parts are joined so that two sources
// that call different things by the same short name, a feed's guid 42,
// give two IDs.
func ItemID(kind string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return kind + ":" + hex.EncodeToString(sum[:12])
}

// Author is the name of who wrote an item, as a source says it, without
// an email address: RSS writes its author as "alice@example.org
// (Alice)", and an address is nobody's news. One that is only an address
// is no name at all.
func Author(s string) string {
	s = Plain(s, MaxTitle)
	if open := strings.LastIndexByte(s, '('); open >= 0 && strings.HasSuffix(s, ")") {
		if name := strings.TrimSpace(s[open+1 : len(s)-1]); name != "" && !strings.Contains(name, "@") {
			return name
		}
	}
	if a, err := mail.ParseAddress(s); err == nil {
		return strings.TrimSpace(a.Name)
	}
	if strings.Contains(s, "@") && !strings.ContainsAny(s, " ") && !strings.HasPrefix(s, "@") {
		return ""
	}
	return s
}

// MaxLinked is the most of a linked page's text that is kept, in runes:
// a little more than the 500 the judge reads of it, since it is other
// people's words, kept in every item that links to the page.
const MaxLinked = 600

// MaxWhole is the most of a linked page's text that is read, in runes,
// store.Linked's Whole, which nothing keeps. Of the 774 pages kept with the
// report of 25 December 2026, 439 went on past the 3,000 letters a page is
// kept to.
const MaxWhole = 24_000

// Said is what a source said a link leads to, the page's title and
// description, made plain, and whether it said anything. X and Neynar
// send them beside a link, read from the page's own head.
func Said(link, title, description string) (store.Linked, bool) {
	l := store.Linked{URL: link, Title: Plain(title, MaxTitle), Text: Plain(description, MaxLinked)}
	if all := Lines(description, MaxUncut); utf8.RuneCountInString(all) > MaxLinked {
		l.Uncut = all
	}
	return l, l.Title != "" || l.Text != ""
}

// LinksOut is the links of a piece of HTML, an article in a feed, that
// lead off the site of the page at page: each read against it as Page
// reads a link, once, in the order they stand, at most most of them. A
// link to the page's own site is its own navigation, a tag or another
// of its posts, and is left out, so the posts of one site are not tied
// together by it. What is left is where a post points, the start of the
// news a news wire retells, see store.Wire.
func LinksOut(s string, page *url.URL, most int) []string {
	if page == nil || most <= 0 {
		return nil
	}
	own := Site(page.Hostname())
	var out []string
	z := xhtml.NewTokenizer(strings.NewReader(s))
	for len(out) < most {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		if tt != xhtml.StartTagToken && tt != xhtml.SelfClosingTagToken {
			continue
		}
		name, hasAttr := z.TagName()
		if atom.Lookup(name) != atom.A || !hasAttr {
			continue
		}
		for {
			k, v, more := z.TagAttr()
			if string(k) == "href" {
				link, ok := Page(page, string(v))
				if u, err := url.Parse(link); ok && err == nil && Site(u.Hostname()) != own && !slices.Contains(out, link) {
					out = append(out, link)
				}
				break
			}
			if !more {
				break
			}
		}
	}
	return out
}

// SiteOf is the one name of the site of a link on the web, "" for an
// address that is none: its host, and on a host where many authors each
// have a site of their own under a path, see manyHere, the author's path
// too, so one author's feed is not taken for all of them.
func SiteOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	host := Site(u.Host)
	if !manyHere[host] {
		return host
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	// Medium names a feed /feed/@author, and the author's posts
	// /@author/a-post.
	if len(parts) > 1 && parts[0] == "feed" {
		parts = parts[1:]
	}
	if parts[0] == "" {
		return host
	}
	return host + "/" + strings.ToLower(parts[0])
}

// NameOf is the name the site of a link goes by, "coinbase" for blog.coinbase.com and
// "bbc" for bbc.co.uk, and on a host of many authors the author's: "lido" for
// medium.com/@lido and for lido.substack.com. Empty where SiteOf is.
func NameOf(address string) string {
	host, author, many := strings.Cut(SiteOf(address), "/")
	if many {
		return author
	}
	domain, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return host
	}
	if of, sub := strings.CutSuffix(host, "."+domain); sub && manyHere[domain] {
		return of
	}
	suffix, _ := publicsuffix.PublicSuffix(domain)
	return strings.TrimSuffix(domain, "."+suffix)
}

// manyHere are the hosts where each author's site is a path of its own,
// mirror.xyz/author or medium.com/@author, rather than a host of its own.
var manyHere = map[string]bool{
	"mirror.xyz":    true,
	"paragraph.com": true,
	"paragraph.xyz": true,
	"medium.com":    true,
	"hackmd.io":     true,
	"substack.com":  true,
	"dev.to":        true,
	"hashnode.com":  true,
}
