package research

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"slices"
	"strconv"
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

// sentenceMost is the longest a fact may be, in letters: a run of text with
// no sentence's end in that many is a table or a menu. lineLeast is how long
// a line without a full stop stands by itself: a heading or a cell under it
// goes before the next line, which it is about. rowNumbers is how many
// numbers make a line a row of a table, see row.
const (
	sentenceMost = 400
	lineLeast    = 40
	rowNumbers   = 5
)

// listed is a sentence that ends with the number of a list's next entry,
// and entry such a number within a run of text, before a capital.
var (
	listed = regexp.MustCompile(`(^|\s)\d{1,2}\.$`)
	entry  = regexp.MustCompile(`(?:^|\s)(\d{1,2})([.)]?)\s+(\p{Lu})`)
)

// linesOf is text in the lines the model is shown, each a sentence of the
// page in its own words, which a fact then is, whole: a clause can lose
// what it is about. "Which Sepolia and Hoodi have and mainnet gets on 26
// January 2027" was kept of "every fork from Frontier to Amsterdam, which
// ...", and the drafts said the client reaches mainnet then, report of 21
// December 2026, issue 397.
//
// The model wrote the sentence out before, and one that was not on the
// page word for word was dropped with nothing said. Of Aave's own report on
// the rsETH incident that lost the date and the amount, 25 December 2026.
func linesOf(text string) []string {
	var out []string
	head := ""
	for _, s := range stories.Sentences(text) {
		s = strings.TrimRight(oneLine(s, utf8.RuneCountInString(s)), " ·•|")
		if !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		if head != "" {
			s, head = head+" "+s, ""
		}
		// A list's number stands with what it counts: "The apps with the
		// most: 1." and "Frax Swap, $4,145" are one line.
		if last, _ := utf8.DecodeLastRuneInString(s); listed.MatchString(s) || utf8.RuneCountInString(s) < lineLeast && !strings.ContainsRune(".!?", last) {
			head = s
			continue
		}
		out = append(out, entries(s)...)
	}
	if head != "" {
		out = append(out, head)
	}
	return out
}

// entries is s, or where it is longer than a fact may be, the entries of
// the list in it, cut at their numbers: "4 Consensus-layer security remains
// under evaluation 5 No date has been set" are two, as news pages sum
// themselves up, with no full stop between them. A number with a dot
// after it is such a one, and one without where the next or the last counts
// on from it, at least lineLeast letters away: "stole 40 ETH" is cut
// nowhere. Only a run that reads as words holds a list. In a table such a
// number is a row's, and the row has lost its head.
func entries(s string) []string {
	if utf8.RuneCountInString(s) <= sentenceMost || countOf(s).tabular() {
		return []string{s}
	}
	found := entry.FindAllStringSubmatchIndex(s, -1)
	counts := func(i, j int) bool {
		if i < 0 || j >= len(found) || found[j][0]-found[i][1] < lineLeast {
			return false
		}
		a, _ := strconv.Atoi(s[found[i][2]:found[i][3]])
		b, _ := strconv.Atoi(s[found[j][2]:found[j][3]])
		return b == a+1
	}
	var out []string
	from := 0
	add := func(to int) {
		if e := strings.TrimSpace(s[from:to]); e != "" {
			out = append(out, e)
		}
	}
	for i, at := range found {
		if dotted := at[5] > at[4]; dotted || counts(i-1, i) || counts(i, i+1) {
			add(at[0])
			from = at[6]
		}
	}
	add(len(s))
	return out
}

// lineAt is line n of lines, from 1, as the model named it, and whether it
// can be a fact: one of the page's own sentences, no run of text longer
// than sentenceMost and no row of a table.
func lineAt(lines []string, n int) (string, bool) {
	if n < 1 || n > len(lines) || utf8.RuneCountInString(lines[n-1]) > sentenceMost || row(lines[n-1]) {
		return "", false
	}
	return lines[n-1], true
}

// row says s is numbers beside names rather than a sentence: rowNumbers
// numbers or more, few of its words written small, and two numbers side by
// side, but for a date's, or hardly a small word at all. A page's text runs
// the cells of a table together, so a row has lost its head and can begin in
// the row before: "188.53+41.4% 603.98 on 21 Aug 2026 847.46 M+5.23% 1.00 3
// Base Chain" holds RISE's numbers beside Base's name, and a draft would
// tell them of Base. "The attacker drained 4.3B $TAC, 439K $USDT, 5.55
// $cbBTC" stays a sentence.
func row(s string) bool {
	c := countOf(s)
	return c.numbers >= rowNumbers && c.tabular() && (c.beside || 10*c.small < c.words)
}

// count is what a piece of a page is made of: its words, how many of them
// are written small and how many hold a number, and whether two numbers
// stand side by side.
type count struct {
	words, small, numbers int
	beside                bool
}

// tabular says under two in five words are written small, as in a table or
// a menu. A sentence has more, but for a headline.
func (c count) tabular() bool { return 5*c.small < 2*c.words }

func countOf(s string) count {
	var c count
	after := false
	for w := range strings.FieldsSeq(s) {
		bare := strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if bare == "" {
			continue
		}
		c.words++
		first, _ := utf8.DecodeRuneInString(bare)
		if strings.ContainsFunc(bare, unicode.IsDigit) {
			c.numbers++
		} else if unicode.IsLower(first) {
			c.small++
		}
		// A name with a number in it, $USDT0, stands beside none.
		c.beside = c.beside || after && unicode.IsDigit(first)
		after = unicode.IsDigit(first) && !strings.HasSuffix(w, ",")
	}
	return c
}

// before is what lines say right before line n, from 1: beforeMost of them
// at most, and none that take it over sentenceMost letters: farther back
// than that is another matter, or a menu.
func before(lines []string, n int) string {
	out := ""
	for i := n - 2; i >= max(0, n-1-beforeMost); i-- {
		more := strings.TrimSpace(lines[i] + " " + out)
		if utf8.RuneCountInString(more) > sentenceMost {
			break
		}
		out = more
	}
	return out
}

// beforeMost is how many lines before a reason are kept with it, see
// before.
const beforeMost = 2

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
