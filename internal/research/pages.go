package research

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/stories"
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
	// A photo or a video of a post on X is the post: its page is the
	// post's text again. 6 of the 16 pages of one story on 21 December
	// 2026 were x.com/<name>/status/<id>/photo/1 to 3, issue 395.
	if u.Host == "x.com" || u.Host == "twitter.com" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) > 3 && parts[1] == "status" && (parts[3] == "photo" || parts[3] == "video") {
			u.Path = "/" + strings.Join(parts[:3], "/")
		}
	}
	return u.String()
}

// shareLink says a cleaned link is a button to share a page or a stock
// photo, which research never reads: 42 of the 676 pages research read
// from 16 to 19 December 2026 were twitter.com/intent, facebook.com/
// sharer, t.me/share, wa.me, vk.com/share.php, LinkedIn's share and
// Pixabay, and none gave a fact, issue 345. A channel on t.me or a post
// on X is no share button and is read. Nor is a page to sign up or log
// in, or a link that carries a referral code: an affiliate link of a
// news site led research to an exchange's sign-up, log-in and reward
// pages on 21 December 2026, issue 395.
func shareLink(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	h, p := u.Host, strings.ToLower(u.Path)
	if slices.Contains(stockHosts, h) {
		return true
	}
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if slices.Contains(signUpPages, parts[len(parts)-1]) {
		return true
	}
	for k := range u.Query() {
		if slices.Contains(referralKeys, strings.ToLower(k)) {
			return true
		}
	}
	for _, s := range shareButtons {
		if (h == s.host || strings.HasSuffix(h, "."+s.host)) && (s.path == "" || p == s.path || strings.HasPrefix(p, s.path+"/")) {
			return true
		}
	}
	return false
}

// listPage says a cleaned link leads to a site's list of headlines, those
// of a tag, a category or an author. Of the 230 pages research read by
// the report of 21 December 2026, 29 were tag lists of one wire, and
// what they gave was the first lines of other news, issue 396. A
// repository's tag is a release, not a list.
func listPage(link string) bool {
	switch KindOf(link) {
	case KindNews, KindBlog:
	default:
		return false
	}
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	parts := strings.Split(strings.Trim(strings.ToLower(u.Path), "/"), "/")
	return slices.ContainsFunc(parts[:len(parts)-1], func(p string) bool { return slices.Contains(listPaths, p) })
}

// listPaths are the parts of a path the name of a tag, a category or an
// author follows.
var listPaths = []string{"tag", "tags", "category", "categories", "author", "authors"}

// shareButtons are the hosts and paths of the buttons that share a
// page, a path empty for a host that is nothing else.
var shareButtons = []struct{ host, path string }{
	{"twitter.com", "/intent"}, {"x.com", "/intent"}, {"twitter.com", "/share"}, {"x.com", "/share"},
	{"facebook.com", "/sharer"}, {"facebook.com", "/sharer.php"}, {"facebook.com", "/share.php"}, {"facebook.com", "/dialog/share"},
	{"linkedin.com", "/sharing"}, {"linkedin.com", "/sharearticle"}, {"linkedin.com", "/cws/share"},
	{"t.me", "/share"}, {"telegram.me", "/share"}, {"wa.me", ""}, {"api.whatsapp.com", "/send"},
	{"vk.com", "/share.php"}, {"reddit.com", "/submit"}, {"pinterest.com", "/pin/create"},
	{"news.ycombinator.com", "/submitlink"}, {"bsky.app", "/intent"}, {"warpcast.com", "/~/compose"}, {"farcaster.xyz", "/~/compose"},
}

// signUpPages are the last parts of the paths of pages to sign up or
// log in, which hold a form and no fact.
var signUpPages = []string{"register", "signup", "sign-up", "login", "log-in", "signin", "sign-in"}

// referralKeys are the parameters of a link that carry a referral or
// affiliate code, in lower case.
var referralKeys = []string{"vipcode", "referral", "referralcode", "refcode", "ref_code", "invitecode", "invite_code", "affiliate", "aff"}

// stockHosts are the sites of stock photos, whose pages are a picture
// and its licence.
var stockHosts = []string{"pixabay.com", "cdn.pixabay.com", "unsplash.com", "images.unsplash.com", "pexels.com", "images.pexels.com", "shutterstock.com", "gettyimages.com", "istockphoto.com", "stock.adobe.com", "freepik.com"}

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
	case has("defillama.com", "growthepie.com", "l2beat.com", "dune.com", "etherscan.io", "ultrasound.money", "rwa.xyz", "ethbeat.org", "coingecko.com"):
		return KindDashboard
	case has("x.com", "twitter.com", "warpcast.com", "farcaster.xyz", "explorer.neynar.com", "bsky.app"):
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

// fingerprint is a hash of a page's words, the same for the same text
// copied onto another site, empty for a page with too few words to tell.
func fingerprint(text string) string {
	w := stories.Words(text)
	if len(w) < 30 {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(w[:min(len(w), 400)], " ")))
	return hex.EncodeToString(sum[:8])
}

// sentenceMost is the longest a fact may be, in letters, once its quote
// is widened to its sentence, see sentenceOf, and backMost and onMost
// how many words it is widened by at most, back to where its sentence
// starts and on to where it ends.
const (
	sentenceMost = 400
	backMost     = 40
	onMost       = 20
)

// sentenceOf is the sentence of text that holds quote, in the page's own
// words, and whether the page holds quote at all. The model copies a
// clause, and a clause can lose what it is about: "which Sepolia and
// Hoodi have and mainnet gets on 26 January 2027" kept of "every fork
// from Frontier to Amsterdam, which ...", and the drafts said the client
// reaches mainnet then, report of 21 December 2026, issue 397.
//
// A page's text comes with its line breaks folded into spaces, so a
// heading, a menu or a list's number runs into the sentence after it
// with no full stop between. So a quote that starts with a capital is
// taken to start its sentence, and only one that starts within one, on
// a small letter or a digit, is widened back to the sentence's start,
// and no further than backMost words: farther than that, the start is
// not known, and the fact is none, since a fact missing is better than
// a fact wrong, as Tim said on 20 December 2026. The quote is widened on
// to its sentence's end when that is at most onMost words away, and a
// fact longer than sentenceMost is none.
func sentenceOf(text, quote string) (string, bool) {
	q := spans(quote)
	if len(q) < 3 {
		return "", false
	}
	words := spans(text)
	at := -1
	for i := 0; i+len(q) <= len(words) && at < 0; i++ {
		if slices.EqualFunc(words[i:i+len(q)], q, func(a, b span) bool { return a.word == b.word }) {
			at = i
		}
	}
	if at < 0 {
		return "", false
	}
	from, to := words[at].from, words[at+len(q)-1].to
	if within(text, from) {
		for from > 0 && !sentenceEnds(text, from, true) {
			from--
		}
		if wordsIn(words[:at], from, len(text)) > backMost {
			return "", false
		}
	}
	end := to
	for end < len(text) && !sentenceEnds(text, end, false) {
		end++
	}
	if wordsIn(words[at+len(q):], 0, end) > onMost {
		end = to
	}
	out := oneLine(strings.TrimRightFunc(text[from:end], func(r rune) bool { return unicode.IsSpace(r) || r == '·' || r == '•' || r == '|' }), sentenceMost+1)
	if utf8.RuneCountInString(out) > sentenceMost {
		return "", false
	}
	return out, true
}

// within says the quote starting at i of text starts within a sentence,
// not at its start: on a small letter or a digit, or on a capital right
// after a small letter or a mark that goes on, a comma, a colon, a
// bracket or a dash: "Amsterdam, which Sepolia and Hoodi have". A
// capital after a number or a word with a capital is taken to start a
// sentence, as a heading or a list's number runs into it.
func within(text string, i int) bool {
	if first, _ := utf8.DecodeRuneInString(text[i:]); !unicode.IsUpper(first) {
		return true
	}
	if sentenceEnds(text, i, true) {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(strings.TrimRightFunc(text[:i], unicode.IsSpace))
	return unicode.IsLower(r) || strings.ContainsRune(",;:(–—-.", r)
}

// wordsIn is how many of words stand within text[from:to].
func wordsIn(words []span, from, to int) int {
	n := 0
	for _, w := range words {
		if w.from >= from && w.to <= to {
			n++
		}
	}
	return n
}

// span is one word of a text, in lower case, and where it stands: the
// words stories.Words reads, letters and digits.
type span struct {
	word     string
	from, to int
}

// spans is the words of s, each with where it stands in s.
func spans(s string) []span {
	var out []span
	start := -1
	for i, r := range s {
		in := unicode.IsLetter(r) || unicode.IsDigit(r)
		switch {
		case in && start < 0:
			start = i
		case !in && start >= 0:
			out = append(out, span{word: strings.ToLower(s[start:i]), from: start, to: i})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, span{word: strings.ToLower(s[start:]), from: start, to: len(s)})
	}
	return out
}

// sentenceEnds says a sentence of text ends right before i, or starts
// at i: after a full stop, a question or an exclamation mark that a
// space and no small letter follow, and not after a single letter or a
// short title, U.S. or Dr., after a line's end, and after a mark that
// lists, a dot in the middle or a bullet, as a page's menu has. With
// lists, a list's number standing alone before a capital ends one too,
// see listNumber, which is only asked going back to a sentence's start:
// going on, "on 26 January" would end at 26.
func sentenceEnds(text string, i int, lists bool) bool {
	r, n := utf8.DecodeLastRuneInString(text[:i])
	switch {
	case n == 0:
		return true
	case r == '\n' || r == '·' || r == '•' || r == '|':
		return true
	case !unicode.IsSpace(r):
		return false
	}
	before := strings.TrimRightFunc(text[:i], unicode.IsSpace)
	if lists && listNumber(before) {
		next := text[i:]
		if r, _ := utf8.DecodeRuneInString(next); unicode.IsUpper(r) && !month(next) {
			return true
		}
	}
	// A quote or a bracket closed after the mark ends the sentence too:
	// it ships." The next one.
	before = strings.TrimRight(before, "\"”’')]")
	mark, _ := utf8.DecodeLastRuneInString(before)
	if mark != '.' && mark != '!' && mark != '?' {
		return false
	}
	if next, _ := utf8.DecodeRuneInString(text[i:]); unicode.IsLower(next) {
		return false
	}
	if mark == '.' {
		word := before[:len(before)-1]
		word = word[strings.LastIndexFunc(word, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' })+1:]
		letters := []rune(strings.ReplaceAll(word, ".", ""))
		if (len(letters) == 1 && unicode.IsLetter(letters[0])) || slices.Contains(titles, strings.ToLower(word)) {
			return false
		}
	}
	return true
}

// listNumber says before ends in a list's number standing alone, 2, 3.
// or 4), as a numbered list folded into one line shows it: "December 2
// Six crypto services" is item 2 of a list, not a date.
func listNumber(before string) bool {
	trimmed := strings.TrimRight(before, ".)")
	start := strings.LastIndexFunc(trimmed, func(r rune) bool { return !unicode.IsDigit(r) })
	n := len(trimmed) - start - 1
	return n >= 1 && n <= 2 && (start < 0 || unicode.IsSpace(rune(trimmed[start])))
}

// month says s starts with the name of a month, as a day's number
// stands before it: 26 January.
func month(s string) bool {
	for _, m := range []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"} {
		if strings.HasPrefix(s, m) {
			return true
		}
	}
	return false
}

// titles are the short words a full stop follows inside a sentence, the
// months too, Dec. 26.
var titles = []string{"mr", "mrs", "ms", "dr", "st", "jr", "sr", "inc", "ltd", "co", "corp", "vs", "no", "approx", "e.g", "i.e", "etc", "u.s", "u.k",
	"jan", "feb", "mar", "apr", "jun", "jul", "aug", "sep", "sept", "oct", "nov", "dec"}

// alike says two questions share most of their words: their words in
// common are at least 60 % of the words of either, the shorter one.
func alike(a, b string) bool {
	set := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, w := range stories.Words(s) {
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
