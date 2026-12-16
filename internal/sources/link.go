package sources

import (
	"crypto/sha256"
	"encoding/hex"
	"net/mail"
	"net/url"
	"slices"
	"strings"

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
// that track who followed it, and what only scrolls the page, see
// scrolls.
func normalise(u *url.URL) {
	host := strings.ToLower(u.Host)
	if to, ok := mirrors[host]; ok {
		host = to
	}
	u.Host = host
	topic := scrolls(u)
	if u.RawQuery == "" {
		return
	}
	q, dropped := u.Query(), false
	for name := range q {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "utm_") || slices.Contains(tracking, lower) || (host == "x.com" && slices.Contains(xTracking, lower)) || (topic && lower == "u") {
			q.Del(name)
			dropped = true
		}
	}
	// A query with nothing to drop is left as it was written.
	if dropped {
		u.RawQuery = q.Encode()
	}
}

// scrolls drops what only scrolls the page u leads to, and says whether
// it is a topic on a Discourse forum, /t/<slug>/<id>, where ?u= only
// says who shared it. A text fragment, #:~:text=, scrolls to words
// somebody picked, on any page. On a topic, the fragment, #post_7, and
// the first post's own number, /1, only scroll to a post: the topic is
// the page. A post number over 1 stays, since that reply may be the
// news. Any other fragment stays, since it may be what tells two items
// on one page apart, a changelog's versions or a pull request's
// comments.
func scrolls(u *url.URL) bool {
	if i := strings.Index(u.Fragment, ":~:"); i >= 0 {
		u.Fragment = u.Fragment[:i]
		u.RawFragment = ""
	}
	if !strings.HasPrefix(u.Path, "/t/") {
		return false
	}
	parts := strings.Split(strings.TrimSuffix(u.Path, "/"), "/")
	// "", "t", slug, id and maybe the post's number.
	if len(parts) < 4 || len(parts) > 5 || parts[0] != "" || parts[1] != "t" || parts[2] == "" || !number(parts[3]) || (len(parts) == 5 && !number(parts[4])) {
		return false
	}
	if len(parts) == 5 && parts[4] == "1" {
		u.Path = strings.Join(parts[:4], "/")
		u.RawPath = ""
	}
	u.Fragment, u.RawFragment = "", ""
	return true
}

// number says whether s is a whole number, as a forum writes an ID.
func number(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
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

// Said is what a source said a link leads to, the page's title and
// description, made plain, and whether it said anything. X and Neynar
// send them beside a link, read from the page's own head.
func Said(link, title, description string) (store.Linked, bool) {
	l := store.Linked{URL: link, Title: Plain(title, MaxTitle), Text: Plain(description, MaxLinked)}
	return l, l.Title != "" || l.Text != ""
}
