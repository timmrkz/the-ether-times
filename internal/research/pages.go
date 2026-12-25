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

	"ethertimes/internal/store"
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

// listNumber is a sentence that ends with the number of a list's next entry,
// and entry such a number within a run of text, before a capital.
var (
	listNumber = regexp.MustCompile(`(^|\s)\d{1,2}\.$`)
	entry      = regexp.MustCompile(`(?:^|\s)(\d{1,2})([.)]?)\s+(\p{Lu})`)
)

// line is one line of a page as the model is shown it, and the fact it is
// when the model points at it, empty for a line that can be none, see
// linesOf.
type line struct{ text, fact string }

// linesOf is a page's text in the lines the model is shown, each a sentence of
// the page in its own words, which a fact then is, whole: a clause can lose
// what it is about. "Which Sepolia and Hoodi have and mainnet gets on 26
// January 2027" was kept of "every fork from Frontier to Amsterdam, which
// ...", and the drafts said the client reaches mainnet then, report of 21
// December 2026, issue 397.
//
// The model wrote the sentence out before, and one that was not on the
// page word for word was dropped with nothing said. Of Aave's own report on
// the rsETH incident that lost the date and the amount, 25 December 2026.
//
// An entry of a list and a row of a table, as the page reader lays them out,
// see store.Linked.Laid, are a line each too. The model is shown them as they
// stand, and the fact says what the page says around them: its title, the
// heading over them and the names of the columns, see tabled.
func linesOf(title, text string) []line {
	var out []line
	// head is the lines too short to stand alone before the next, glued
	// says they are more than one, or a heading, and headed that they are a
	// heading alone. over is the headings an entry or a row stands under,
	// and label the line that ends in a colon right before it.
	subject := titled(title, text)
	head, label := "", ""
	var over []string
	glued, headed := false, false
	var columns []string
	// loose ends a line made of short ones alone.
	loose := func() {
		// Short lines that only stand one after the other may be of two
		// things, a name and the number of the next, and a heading alone
		// names what follows. A number with no word says nothing.
		if head != "" {
			l := line{text: head}
			if !glued && strings.ContainsFunc(head, unicode.IsLetter) {
				l.fact = factOf(head)
			}
			out = append(out, l)
		}
		head, glued, headed = "", false, false
	}
	// stands is all that stands over an entry or a row now.
	stands := func() []string {
		if label != "" {
			return append(slices.Clone(over), label)
		}
		return over
	}
	// list is the numbers with their names that came right one after the
	// other, value by chain. Told as one line, since the model took each for
	// a fact of its own: of Aave's page it kept the value on eight chains and
	// none of the fees the story was about.
	var list []string
	listed := func() {
		if len(list) < listLeast {
			for _, s := range list {
				out = append(out, line{text: store.NumberMark + s, fact: fits(leading(subject, stands(), s) + s)})
			}
		} else {
			s := strings.Join(list, ", ")
			out = append(out, line{text: store.NumberMark + s, fact: fits(leading(subject, stands(), s) + s)})
		}
		list = nil
	}
	for raw := range strings.Lines(text) {
		raw = strings.TrimSpace(raw)
		if s, ok := strings.CutPrefix(raw, store.NumberMark); ok {
			loose()
			// A number with a time of its own, Fees (7d), is no list's.
			timed := period.MatchString(s)
			if timed || utf8.RuneCountInString(strings.Join(list, ", ")+s) > listMost {
				listed()
			}
			if list = append(list, s); timed {
				listed()
			}
			continue
		}
		listed()
		if store.Tabled(raw) {
			loose()
			l := line{text: raw}
			if cells, ok := strings.CutPrefix(raw, store.ColumnsMark); ok {
				columns = strings.Split(cells, store.CellMark)
			} else if cells, ok := strings.CutPrefix(raw, store.RowMark); ok {
				l.fact = tabled(leading(subject, stands(), ""), columns, strings.Split(cells, store.CellMark))
			}
			out = append(out, l)
			continue
		}
		if s, ok := strings.CutPrefix(raw, store.FactMark); ok {
			loose()
			out = append(out, line{text: s, fact: fits(s)})
			continue
		}
		told, isEntry := strings.CutPrefix(raw, store.EntryMark)
		if isEntry && figure.MatchString(told) {
			loose()
			out = append(out, line{text: raw, fact: fits(leading(subject, stands(), told) + told)})
			continue
		}
		// A short line with a number goes before no line of another
		// paragraph, but for a list's number and a heading: "$624,000,000"
		// is of the name before it, not of the sentence after.
		if !headed && strings.ContainsFunc(listNumber.ReplaceAllString(head, ""), unicode.IsDigit) {
			loose()
			glued = true
		}
		named := false
		if isEntry {
			loose()
			raw = told
		} else if depth, h := store.Heading(raw); depth > 0 {
			depth = min(depth, headingsMost)
			for len(over) < depth-1 {
				over = append(over, "")
			}
			over = append(over[:depth-1], strings.TrimSuffix(h, ":"))
			raw, label, named = h, "", true
		}
		// within says head is of this paragraph.
		within := false
		for _, s := range stories.Sentences(raw) {
			s = strings.TrimRight(oneLine(s, utf8.RuneCountInString(s)), " ·•|")
			if !says(s) {
				continue
			}
			last, _ := utf8.DecodeLastRuneInString(s)
			short := utf8.RuneCountInString(s) < lineLeast && !strings.ContainsRune(".!?", last)
			if isEntry && short && head == "" {
				// The page's own name says nothing of an entry that is no
				// number of it: other headlines, under a page's.
				of := slices.DeleteFunc(slices.Clone(stands()), func(h string) bool { return h == subject || strings.HasPrefix(oneLine(title, 300), h) })
				out = append(out, line{text: s, fact: fits(leading("", of, s) + s)})
				continue
			}
			if !isEntry && !named {
				label = ""
				if last == ':' {
					label = strings.TrimSuffix(s, ":")
				}
			}
			counted := within && listNumber.MatchString(head)
			headed = named && (head == "" || headed)
			if head != "" {
				s, head, glued = head+" "+s, "", glued || !within
			}
			// A list's number stands with what it counts: "The apps with the
			// most: 1." and "Frax Swap, $4,145" are one line.
			if listNumber.MatchString(s) || short && utf8.RuneCountInString(s) < lineLeast {
				head, glued, within = s, glued || named, true
				continue
			}
			if short && !counted {
				head, glued = s, glued || named
				loose()
				continue
			}
			glued = false
			for _, e := range entries(s) {
				out = append(out, line{text: e, fact: factOf(e)})
			}
		}
		if isEntry {
			loose()
		}
	}
	listed()
	loose()
	return out
}

// says is whether s holds a letter or a digit.
func says(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// titled is what a page is about: the first of its headings its title begins
// with, "Uniswap ($UNI)" of "Uniswap TVL, Revenue, Fees & Volume -
// DefiLlama", or else its title without the site's name and what else follows
// it. Empty for a title that is a sentence.
func titled(title, text string) string {
	title = oneLine(title, 300)
	for l := range strings.Lines(text) {
		depth, h := store.Heading(strings.TrimSuffix(l, "\n"))
		if h = oneLine(h, 300); depth > 0 && h != "" && utf8.RuneCountInString(h) <= subjectMost {
			name, _, _ := strings.Cut(h, " (")
			if after, ok := strings.CutPrefix(title, name); ok && !says(after[:min(1, len(after))]) {
				return h
			}
		}
	}
	if at := titleEnds.FindStringIndex(title); at != nil {
		title = title[:at[0]]
	}
	if utf8.RuneCountInString(title) > subjectMost {
		return ""
	}
	return title
}

var titleEnds = regexp.MustCompile(`\s[-–—|·:]\s|:\s`)

const subjectMost = 60

// leading is what said is of, written before it: the page's subject and all
// the headings it stands under, over, since "2025" and "2026 (planned)" over
// "Costs" make them two numbers. A headline is none. Where said or a
// heading has a time of its own, "Volume (7d)" under "DEXs Volume (24h)",
// those over it lose theirs.
func leading(subject string, over []string, said string) string {
	of := slices.DeleteFunc(slices.Clone(over), func(h string) bool { return h == "" || h == subject || utf8.RuneCountInString(h) > 2*subjectMost })
	timed := period.MatchString(said)
	for i := len(of) - 1; i >= 0; i-- {
		had := period.MatchString(of[i])
		if timed {
			of[i] = strings.TrimSpace(window.ReplaceAllString(of[i], ""))
		}
		timed = timed || had
		// What the next says again, "Fees" of "Fees (7d)", is said once.
		if next := append(slices.Clone(of[i+1:]), said); of[i] == "" || slices.ContainsFunc(next, func(s string) bool { return s == of[i] || strings.HasPrefix(s, of[i]+" ") }) {
			of = slices.Delete(of, i, i+1)
		}
	}
	if subject != "" {
		of = slices.Insert(of, 0, subject)
	}
	if len(of) == 0 {
		return ""
	}
	return strings.Join(of, ", ") + ": "
}

// listLeast is how many numbers with their names make a list, see linesOf,
// and listMost its longest line, in letters, with room for what it is of.
const (
	listLeast = 3
	listMost  = 200
)

// headingsMost is how many headings stand over each other at most.
const headingsMost = 20

// period is the time a number is over, as a dashboard writes it, and window
// that in brackets, which can be left out of a heading.
var (
	window = regexp.MustCompile(`(?i)\((?:\d+ ?(?:h|d|w|m|y|hours?|days?|weeks?|months?|years?)|all[ -]time|ytd|annualized)\)`)
	period = regexp.MustCompile(window.String() + `|(?i)^(?:hourly|daily|weekly|monthly|yearly|annual|cumulative)\b`)
)

// tabled is what a row of a table says by itself, each cell with the name of
// its column, "Activity, Base Chain, Past day UOPS 7D: 189.70 +21.4%, Max
// UOPS: 470.74 on 2 Nov 2026", of being what it is about. Empty for a row that
// names nothing or does not fit its columns. A cell that would take it over
// sentenceMost letters is left out with those after it, never cut.
func tabled(of string, columns, row []string) string {
	if len(columns) != len(row) {
		return ""
	}
	name := nameOf(row)
	if name < 0 {
		return ""
	}
	out := row[name]
	// The end of support is no name of a release, and a day none of a flow,
	// but both say it with their column.
	if first, _ := utf8.DecodeRuneInString(out); says(columns[name]) && (unicode.IsDigit(first) || slices.ContainsFunc(row[:name], func(c string) bool { return says(c) && !place.MatchString(c) })) {
		out = columns[name] + ": " + out
	}
	if of != "" {
		out = strings.TrimSuffix(of, ": ") + ", " + out
	}
	told := 0
	for i, c := range row {
		head := columns[i]
		// A column with no name, or one for the row's place, #, says nothing.
		if i == name || c == head || !says(head) || !says(c) {
			continue
		}
		more := ", " + head + ": " + c
		if utf8.RuneCountInString(out+more) > sentenceMost {
			break
		}
		out += more
		told++
	}
	if told == 0 {
		return ""
	}
	return out
}

// nameOf is the cell of a row that says what it is about: the first that is
// no place among the others, where it has a word or is a day, 1inch, 26.04 LTS
// or 24 Dec 2026, or else the first that begins with a letter.
func nameOf(row []string) int {
	for i, c := range row {
		if !says(c) || place.MatchString(c) {
			continue
		}
		if worded.MatchString(c) || dated.MatchString(c) {
			return i
		}
		break
	}
	return slices.IndexFunc(row, func(c string) bool { r, _ := utf8.DecodeRuneInString(c); return unicode.IsLetter(r) })
}

var (
	place  = regexp.MustCompile(`^#?\d{1,3}[.)]?$`)
	worded = regexp.MustCompile(`\pL{2}`)
	dated  = regexp.MustCompile(`^(?:\d{4}|\d{1,4}[-/.]\d{1,2}[-/.]\d{1,4})$`)
)

// squeezed is a ticker between two numbers, or two sums side by side: of
// "USDT $44.48 M USDC $36.63 M" nothing says which number is whose.
var squeezed = regexp.MustCompile(`[$€£¥]\d[\d.,]* ?(?:[KMBTkmbt]|bn|mn)? \$?[A-Z]{2,6} [$€£¥]\d|[$€£¥]\d[\d.,]* ?(?:[KMBTkmbt]|bn|mn)? [$€£¥]\d`)

// figure is an entry that begins with what its number is, "Daily
// transactions: 15.5M, up 25.2% week over week.", a sentence that leaves to
// the page to say of whom.
var figure = regexp.MustCompile(`^[^.:!?]{1,60}: [^\w\s]?\d`)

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

// lineAt is the fact line n of lines is, from 1, as the model named it, and
// whether it is one, see line.
func lineAt(lines []line, n int) (string, bool) {
	if n < 1 || n > len(lines) || lines[n-1].fact == "" {
		return "", false
	}
	return lines[n-1].fact, true
}

// factOf is s where it can be a fact: a sentence, no run of text longer
// than sentenceMost and no row of a table nor numbers squeezed, or empty.
func factOf(s string) string {
	if row(s) || squeezed.MatchString(s) {
		return ""
	}
	return fits(s)
}

// fits is s, or empty where it is longer than a fact may be.
func fits(s string) string {
	if utf8.RuneCountInString(s) > sentenceMost {
		return ""
	}
	return s
}

// row says s is numbers beside names rather than a sentence: rowNumbers
// numbers or more, few of its words written small, and two numbers side by
// side, but for a date's, or hardly a small word at all. A page that draws a
// table without saying it is one runs its cells together, so a row has lost
// its head and can begin in the row before: "188.53+41.4% 603.98 on 21 Aug 2026 847.46 M+5.23% 1.00 3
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
func before(lines []line, n int) string {
	out := ""
	for i := n - 2; i >= max(0, n-1-beforeMost); i-- {
		more := strings.TrimSpace(store.Prose(lines[i].text) + " " + out)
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
