package research

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"unicode"
)

// clean is link as research keeps it, so one page under two links is
// one page: https, the host in lower case without www, no fragment, no
// tracking parameters and no slash at the end. Empty for a link that is
// no web page.
func clean(link string) string {
	if strings.HasPrefix(link, earlierScheme) {
		// An earlier brief's story, as research keeps it, see Earlier.
		return link
	}
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return ""
	}
	u.Scheme = "https"
	u.Host = strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	u.Fragment, u.RawFragment = "", ""
	q := u.Query()
	for k := range q {
		if k = strings.ToLower(k); strings.HasPrefix(k, "utm_") || k == "ref" || k == "ref_src" || k == "fbclid" || k == "gclid" || k == "s" || k == "t" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	if u.Path != "/" {
		u.Path = strings.TrimSuffix(u.Path, "/")
	}
	return u.String()
}

// host is the host of a cleaned link.
func host(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return u.Host
}

// The kinds of page, by how close to the source each is.
const (
	KindCode      = "repository"
	KindSpec      = "specification"
	KindForum     = "forum"
	KindDashboard = "dashboard"
	KindPost      = "post"
	KindBlog      = "blog"
	KindNews      = "news"
)

// KindOf is the kind of page a link leads to, by its site: a
// repository, a specification, a forum, a dashboard, a post, a blog, or
// news, the retelling, for any other site.
func KindOf(link string) string {
	if strings.HasPrefix(link, earlierScheme) {
		return KindBrief
	}
	h := host(clean(link))
	has := func(sites ...string) bool {
		for _, s := range sites {
			if h == s || strings.HasSuffix(h, "."+s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("github.com", "gitlab.com", "codeberg.org"):
		return KindCode
	case has("eips.ethereum.org", "ethereum.github.io", "arxiv.org", "eprint.iacr.org"):
		return KindSpec
	case has("ethresear.ch", "ethereum-magicians.org") || strings.HasPrefix(h, "forum.") || strings.HasPrefix(h, "gov.") || strings.HasPrefix(h, "governance.") || strings.HasPrefix(h, "research."):
		return KindForum
	case has("defillama.com", "growthepie.com", "l2beat.com", "dune.com", "etherscan.io", "ultrasound.money", "rwa.xyz", "ethbeat.org"):
		return KindDashboard
	case has("x.com", "twitter.com", "warpcast.com", "farcaster.xyz", "bsky.app"):
		return KindPost
	case strings.HasPrefix(h, "blog.") || has("substack.com", "paragraph.com", "mirror.xyz", "medium.com", "hackmd.io", "notion.site"):
		return KindBlog
	}
	return KindNews
}

// closeness is how close to the source a kind of page is, the higher
// the closer.
func closeness(kind string) int {
	switch kind {
	case KindBrief:
		// What readers were told already is read first.
		return 6
	case KindCode, KindSpec:
		return 5
	case KindForum, KindDashboard:
		return 4
	case KindBlog:
		return 3
	case KindPost:
		return 2
	}
	return 1
}

// words is the words of s in lower case, letters and digits only.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// fingerprint is a hash of a page's words, the same for the same text
// copied onto another site, empty for a page with too few words to tell.
func fingerprint(text string) string {
	w := words(text)
	if len(w) < 30 {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(w[:min(len(w), 400)], " ")))
	return hex.EncodeToString(sum[:8])
}

// quoted says the page's text holds quote, word for word, ignoring case
// and punctuation, and that it is at least 3 words: a fact whose quote
// the page lacks was made up.
func quoted(text, quote string) bool {
	q := words(quote)
	if len(q) < 3 {
		return false
	}
	return strings.Contains(" "+strings.Join(words(text), " ")+" ", " "+strings.Join(q, " ")+" ")
}

// alike says two questions share most of their words: their words in
// common are at least 60 % of the words of either, the shorter one.
func alike(a, b string) bool {
	set := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, w := range words(s) {
			if len(w) > 2 {
				m[w] = true
			}
		}
		return m
	}
	x, y := set(a), set(b)
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	both := 0
	for w := range x {
		if y[w] {
			both++
		}
	}
	return float64(both) >= 0.6*float64(min(len(x), len(y)))
}
