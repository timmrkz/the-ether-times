package research

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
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
// pages on 21 December 2026, issue 395. Nor is a page of X that is no
// post, 10 of the 702 pages kept from 17 to 24 December 2026, each with no
// word on it, issue 595.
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
	// X draws every page but a post's in the browser: an account, a list, an
	// article or a photo has no word to read. A post is read by X's own way
	// for it.
	if (h == "x.com" || h == "twitter.com") && (len(parts) < 3 || parts[1] != "status") {
		return true
	}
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

// ownLeast is the least words of its own a page must hold to be read, see
// nothingOn. News can be told in few, "Base is now a Stage 2 rollup", but
// not in fewer than these: a name, a copyright line, or "Read more" and a
// link. A handle is a word where at least besideHandles others stand by it,
// "@coinbase acquires @deribit for $2.9B", and none in a list of names.
const (
	ownLeast      = 5
	besideHandles = 3
)

// The most words of a page that is only the wall before the text. A
// teaser before a paywall is a paragraph or two, and a check for robots
// explains itself at some length: the Federal Register's has 171 words.
// Over them the page holds the text whatever stands around it, as a
// newsletter free to read asks its readers to subscribe as well.
const (
	teaserWords = 120
	checkWords  = 220
)

// Why a page has nothing to read, as the trail says it.
const (
	noWords  = "it holds no words of its own"
	paywall  = "it is behind a paywall"
	loginAsk = "it asks for a login or a subscription"
	botCheck = "it asks whether the app is a person"
)

// checks are the words a page asks its reader to prove they are a
// person in, and logins those it asks for an account or a subscription
// in before it goes on, in lower case. Each speaks to the reader and asks
// for something: news of proof of personhood says "apps can now verify you
// are human" as well, and a feed's teaser "to read the full story".
var (
	checks = []string{
		"complete the captcha", "solve the captcha", "complete the security check", "verify you are human by", "verifying you are human. this may",
		"please verify you are human", "please verify that you are human", "please confirm you are human", "please confirm that you are human", "please prove you are human",
		"verify you are not a robot", "verify that you are not a robot", "confirm you are not a robot", "needs to review the security of your connection",
		"are you a robot", "i'm not a robot", "i am not a robot", "if you are human user", "if you are a human user",
		"enable javascript and cookies to continue", "checking your browser", "unusual traffic from your", "you have been blocked", "you don't have permission to access",
	}
	logins = []string{
		"subscribe to continue", "subscribe to read", "subscribe to keep reading", "subscribe to unlock", "subscribe now to read", "already a subscriber", "already have a subscription",
		"for subscribers only", "is for paid subscribers", "for paying subscribers", "is for subscribers", "available to subscribers", "exclusive to subscribers", "subscribers only",
		"log in to continue", "log in to read", "log in to view", "login to continue", "login to view", "sign in to continue", "sign in to read", "sign in to view",
		"sign up to continue", "sign up to read", "sign up to view", "register to continue", "register to read", "you need to log in", "you must log in", "you must be logged in",
		"create a free account to", "create an account to", "to continue reading this", "for members only", "is for members only",
	}
)

// nothingOn says why page has nothing for the model to read, empty for
// one that has: no words of its own, a paywall with only the teaser before
// it, a login, or a check for robots. Of the 639 pages research kept from
// 19 to 24 December 2026, 21 were one of these. Each took a turn of the
// model and one of the run's pages, and two of them ended a question as
// answered by nothing, issue 595.
func nothingOn(page Page) string {
	text := strings.ReplaceAll(strings.ToLower(page.Text), "’", "'")
	has := func(phrases []string) bool {
		return slices.ContainsFunc(phrases, func(p string) bool { return strings.Contains(text, p) })
	}
	words := wordsOf(page.Text)
	switch {
	case ownWordsOf(page.Text) < ownLeast:
		return noWords
	case KindOf(page.Link) == KindPost:
		// X and Farcaster give a post or nothing, never a wall, and a
		// post is as short as one.
		return ""
	case page.Paywall && words < teaserWords:
		return paywall
	case words < checkWords && has(checks):
		return botCheck
	case words < teaserWords && has(logins):
		return loginAsk
	}
	return ""
}

// notOwn is what stands on a page and says nothing of its own: a link, the
// line of a post's author and day that X puts under it, and who holds the
// copyright, which is news without its sign, its year or its rights.
var notOwn = regexp.MustCompile(`(?i)https?://\S+|— [^—]*\(@\w+\) \w+ \d{1,2}, \d{4}\s*$|(?:©|\(c\)|copyright \d{4})[^.]{0,80}|copyright[^.]{0,80}\.? *all rights reserved|all rights reserved`)

// handles is somebody's name on X or Farcaster.
var handles = regexp.MustCompile(`@\w+`)

// ownWordsOf is how many words of its own text holds, see notOwn and
// ownLeast.
func ownWordsOf(text string) int {
	text = notOwn.ReplaceAllString(strings.TrimSpace(text), " ")
	said := wordsOf(handles.ReplaceAllString(text, " "))
	if said >= besideHandles {
		said += len(handles.FindAllString(text, -1))
	}
	return said
}

// wordsOf is how many words text holds. Chinese, Japanese and Thai put no
// space between theirs, so there two letters are counted as one.
func wordsOf(text string) int {
	n := 0
	for _, w := range stories.Words(text) {
		unspaced := 0
		for _, r := range w {
			if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai) {
				unspaced++
			}
		}
		n += max(1, unspaced/2)
	}
	return n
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
		for from > 0 && !stories.SentenceEnds(text, from, true) {
			from--
		}
		if wordsIn(words[:at], from, len(text)) > backMost {
			return "", false
		}
	}
	end := to
	for end < len(text) && !stories.SentenceEnds(text, end, false) {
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

// before is the sentences text has right before quote, beforeMost of them
// at most, and none that take it over sentenceMost letters: farther back
// than that is another matter, or a menu.
func before(text, quote string) string {
	at := strings.Index(text, quote)
	if at < 0 {
		return ""
	}
	told := stories.Sentences(text[:at])
	out := ""
	for i := len(told) - 1; i >= max(0, len(told)-beforeMost); i-- {
		more := strings.TrimSpace(told[i] + " " + out)
		if utf8.RuneCountInString(more) > sentenceMost {
			break
		}
		out = more
	}
	return oneLine(out, sentenceMost)
}

// beforeMost is how many sentences before a reason are kept with it, see
// before.
const beforeMost = 2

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
	if stories.SentenceEnds(text, i, true) {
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
