// Package page reads what any web page says, with no model: its title,
// its description, its readable text and when it was published, and
// what a PDF says, for
// the links Tim gives in a story's note, see the decision record
// 2026-12-12-the-pages-a-note-links-to.md, for the page of a regulator
// whose feed does not name crypto, collect's lede, and for the articles of a
// site with no feed, internal/sources/site. It is the last of the
// readers a link is given to: a kind that knows a site reads its links
// from its own API first, see collect.Looker.
//
// A page is untrusted. It is asked for only through the client it is
// handed. For a note's links that is sources.PublicClient, so a link a
// note holds never reaches this Mac or its network. The kind site hands
// it the collection's client, and asks it only for pages on the site
// Tim added, under the page he gave. Its text is made plain and fuzzed.
package page

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"ethertimes/engine/runes"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// MaxText is the most of a page's text that the model is given, in runes, about
// 750 tokens: enough for what an article says first, and four of them
// add about 3000 tokens to a drafting ask. All of it is kept, Linked.Uncut.
const MaxText = 3000

// Reader reads any https page through Client.
type Reader struct {
	Client *http.Client
	// PDF reads what a PDF says, Apart.Read. A reader with none does not
	// read them.
	PDF func(ctx context.Context, doc []byte) (store.Linked, error)
}

// Follows says whether r reads what link leads to: any page on https.
func (Reader) Follows(link string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// ErrNoText is a page with no words to read: one drawn by JavaScript,
// or one that is only pictures.
var ErrNoText = errors.New("the page has no text the app can read, it may be drawn by JavaScript")

// Follow reads the page link leads to: HTML, plain text or, with PDF, a
// PDF. Anything else, a picture, is not read. The key is not used: a page
// is asked for with none.
func (r Reader) Follow(ctx context.Context, link, _ string) (store.Linked, error) {
	l, at, _, err := r.read(ctx, link, asResearch)
	l.Published = at.At
	return l, err
}

// Article reads the page link leads to as Follow does, and gives when
// it was published too, as the page says it, Published, or the zero
// Date for a page that does not say. Its Laid is Text in the lines of the page,
// with no marks, which the item made of it keeps.
func (r Reader) Article(ctx context.Context, link string) (store.Linked, Date, error) {
	l, at, _, err := r.read(ctx, link, asItem)
	return l, at, err
}

// refusals are the answers of a site that does not let the app read its
// page: a 401, a 403, a 451, or a 202, the answer of a check for robots.
var refusals = []int{http.StatusAccepted, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnavailableForLegalReasons}

// refused is such an answer, a sources.ErrRefused in the words Fetch gave.
type refused struct{ error }

func (e refused) Unwrap() error      { return e.error }
func (refused) Is(target error) bool { return target == sources.ErrRefused }

// Cite is a link of a page with what the page says where it stands:
// the words before it and the link's own words, in brackets, as a
// person reads a link in an article, "the OCC said in a [statement]".
type Cite struct {
	Link, Said string
}

// Cites reads the page link leads to as Follow does, and gives its links
// with what the page says around each, the first of each link, in the
// order of Links.
func (r Reader) Cites(ctx context.Context, link string) (store.Linked, []Cite, error) {
	l, _, cites, err := r.read(ctx, link, asCites)
	return l, cites, err
}

// use is what a page is read for. Its lines with their marks, see
// store.Linked.Laid, read the page a second time, so one read for its links alone
// goes without, and has no Uncut. Only research has a use for Laid.
type use int

const (
	asCites use = iota
	asItem
	asResearch
)

// read reads the page link leads to.
func (r Reader) read(ctx context.Context, link string, as use) (store.Linked, Date, []Cite, error) {
	if !r.Follows(link) {
		return store.Linked{}, Date{}, nil, sources.ErrNotFollowed
	}
	ans, err := sources.Fetch(ctx, httpsOnly(r.Client), sources.Call{Address: link, Most: r.most(link)})
	if slices.Contains(refusals, sources.Status(err)) && !errors.Is(err, sources.ErrLimited) {
		err = refused{err}
	}
	if err != nil {
		return store.Linked{}, Date{}, nil, err
	}
	kind := http.DetectContentType(ans.Body)
	var (
		l     store.Linked
		at    Date
		cites []Cite
	)
	switch {
	case strings.HasPrefix(kind, "text/html"):
		var raw []Cite
		var desc string
		l, raw, desc = parse(ans.Body)
		if as != asCites {
			inTime, done := context.WithTimeout(ctx, laidMost)
			lines := laid(inTime, ans.Body, desc)
			done()
			l.Uncut = cmp.Or(fitting(lines, sources.MaxUncut), l.Whole)
			if as == asResearch {
				l.Laid = fitting(lines, MaxText)
				l.Whole = cmp.Or(fitting(lines, sources.MaxWhole), l.Whole)
			}
		}
		says := saysOf(ans.Body)
		at, l.Paywall = says.published(), says.paywall()
		cites = absolute(link, raw)
		l.Links, l.Said = make([]string, len(cites)), make([]string, len(cites))
		for i, c := range cites {
			l.Links[i], l.Said[i] = c.Link, c.Said
		}
		l.Profiles = profilesOf(l)
	case strings.HasPrefix(kind, "text/plain"):
		l = store.Linked{Text: sources.Plain(string(ans.Body), MaxText), Whole: sources.Plain(string(ans.Body), sources.MaxWhole), Uncut: sources.Lines(string(ans.Body), sources.MaxUncut)}
	case kind == "application/pdf" && r.PDF != nil:
		if l, err = r.PDF(ctx, ans.Body); err != nil {
			return store.Linked{}, Date{}, nil, err
		}
	default:
		return store.Linked{}, Date{}, nil, fmt.Errorf("it is %s, which the app does not read", strings.TrimSpace(strings.Split(kind, ";")[0]))
	}
	if l.Title == "" && l.Text == "" {
		return store.Linked{}, Date{}, nil, ErrNoText
	}
	return l, at, cites, nil
}

// profilesOf is the accounts the page l links to, for Tags to suggest,
// and none of a page in another language than English: the account a
// Japanese exchange's own notice links to posts in Japanese, and the
// brief is in English, as the user asked on 26 December 2026.
func profilesOf(l store.Linked) []string {
	if runes.NotEnglish(l.Title + "\n" + l.Text) {
		return nil
	}
	return store.Profiles(l.Links)
}

// absolute is each of links as a whole https link, read from the page
// at base, without the links that lead nowhere else: an anchor of the
// page itself, a mail address or a script.
func absolute(base string, links []Cite) []Cite {
	b, err := url.Parse(base)
	if err != nil {
		return nil
	}
	var out []Cite
	for _, l := range links {
		u, err := b.Parse(l.Link)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
			continue
		}
		u.Scheme, u.Fragment = "https", ""
		if s := u.String(); s != base && !slices.ContainsFunc(out, func(c Cite) bool { return c.Link == s }) {
			out = append(out, Cite{Link: s, Said: l.Said})
		}
	}
	return out
}

// httpsOnly is c, sending a request on only to https, as every link the
// app opens, where sources.PublicClient also follows http.
func httpsOnly(c *http.Client) *http.Client {
	only := *c
	before := c.CheckRedirect
	only.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return fmt.Errorf("it sends the app on to %s, which is not https", req.URL.Scheme)
		}
		if before != nil {
			return before(req, via)
		}
		if len(via) >= 10 {
			return errors.New("it sends the app on more than 10 times")
		}
		return nil
	}
	return &only
}

// skipped are the parts of a page that are not what it says: its
// navigation, header, footer and asides, its buttons, and what is never
// text. A form is read: some sites wrap their whole page in one.
var skipped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true, atom.Svg: true,
	atom.Nav: true, atom.Header: true, atom.Footer: true, atom.Aside: true,
	atom.Button: true, atom.Select: true, atom.Iframe: true, atom.Title: true,
}

// laidMost is how long a page may take to be laid out. Most take a few
// milliseconds, so one that takes longer was made to, and what was read until
// then is given.
const laidMost = 5 * time.Second

// enough is how many runes the text of an article or a main must have
// to be the page's text rather than the whole body's.
const enough = 200

// Parse reads a page's title, from its og:title or its title, its
// description, from its og:description or its description, and its
// readable text: what is in its article, or else its main, or else its
// body, without the parts skipped. Of each part it keeps far more than
// MaxText runes and no more, and it stops reading once the article has
// them. It reads on while only the body has: crypto.news opens every
// page on three rounds of its price ticker, and what research read of its
// article on EthBench was the ticker alone, report of 25 December 2026.
// Everything it gives is plain text.
func Parse(doc []byte) store.Linked {
	l, cites, _ := parse(doc)
	l.Links = make([]string, len(cites))
	for i, c := range cites {
		l.Links[i] = c.Link
	}
	l.Profiles = profilesOf(l)
	return l
}

// citeBefore is how many runes of the text before a link a Cite keeps,
// about a sentence, and citeWords how many of the link's own words.
const (
	citeBefore = 160
	citeWords  = 100
)

// cite is a link as parse reads it: its address, the text of its part
// before it, and its own words, until the link ends.
type cite struct {
	href          string
	before, words strings.Builder
}

func (c *cite) said() string {
	before := []rune(sources.Plain(c.before.String(), citeBefore*4))
	before = before[max(0, len(before)-citeBefore):]
	return strings.TrimSpace(string(before) + " [" + sources.Plain(c.words.String(), citeWords) + "]")
}

// parse is Parse with the links as cites, of the part its text is read
// from, in the order they stand, and the page's description.
func parse(doc []byte) (store.Linked, []Cite, string) {
	var (
		title, ogTitle, desc, ogDesc string
		inTitle                      bool
		skip, inArticle, inMain      int
		article, main, body          strings.Builder
		// The links in each part, in the order they stand, and the ones
		// whose words are being read.
		articleLinks, mainLinks, bodyLinks []*cite
		open                               []*cite
	)
	most := sources.MaxWhole
	z := xhtml.NewTokenizer(strings.NewReader(string(doc)))
	put := func(s string) {
		if inArticle > 0 && article.Len() < most {
			article.WriteString(s)
		}
		if inMain > 0 && main.Len() < most {
			main.WriteString(s)
		}
		if body.Len() < most {
			body.WriteString(s)
		}
	}
	for article.Len() < most {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		switch tt {
		case xhtml.TextToken:
			// Text gives the token's text once: a second call gives none.
			text := string(z.Text())
			if inTitle && title == "" {
				title = text
			}
			if skip == 0 {
				put(oneLine.Replace(text))
				for _, c := range open {
					if c.words.Len() < citeWords*4 {
						c.words.WriteString(text)
					}
				}
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken, xhtml.EndTagToken:
			name, hasAttr := z.TagName()
			a := atom.Lookup(name)
			start := tt == xhtml.StartTagToken
			if a == atom.Meta && hasAttr {
				key, content := meta(z)
				switch key {
				case "og:title":
					ogTitle = content
				case "og:description":
					ogDesc = content
				case "description":
					desc = content
				}
			}
			if a == atom.Title {
				inTitle = start
			}
			if a == atom.A && !start {
				open = nil
			}
			if a == atom.A && start && hasAttr && skip == 0 {
				if href := attr(z, "href"); href != "" {
					open = nil
					add := func(to *[]*cite, part *strings.Builder) {
						if len(*to) < maxLinks && part.Len() < most {
							c := &cite{href: href}
							tail := part.String()
							c.before.WriteString(strings.ToValidUTF8(tail[max(0, len(tail)-citeBefore*8):], ""))
							*to = append(*to, c)
							open = append(open, c)
						}
					}
					if inArticle > 0 {
						add(&articleLinks, &article)
					}
					if inMain > 0 {
						add(&mainLinks, &main)
					}
					add(&bodyLinks, &body)
				}
			}
			if tt != xhtml.SelfClosingTagToken {
				count := func(n *int) {
					if start {
						*n++
					} else if *n > 0 {
						*n--
					}
				}
				switch {
				case skipped[a]:
					count(&skip)
				case a == atom.Article:
					count(&inArticle)
				case a == atom.Main:
					count(&inMain)
				}
			}
			switch {
			case sources.EndsLine(a):
				put("\n")
			case !sources.Inline(a):
				put(" ")
			}
		}
	}
	said, links := body.String(), bodyLinks
	for i, part := range []string{article.String(), main.String()} {
		if len([]rune(sources.Plain(part, MaxText))) >= enough {
			said, links = part, [][]*cite{articleLinks, mainLinks}[i]
			break
		}
	}
	cites := make([]Cite, len(links))
	for i, c := range links {
		cites[i] = Cite{Link: c.href, Said: c.said()}
	}
	desc = sources.Plain(first(ogDesc, desc), sources.MaxTitle)
	laid := joined(desc, sources.Lines(said, MaxText))
	return store.Linked{
		Title: sources.Plain(first(ogTitle, title), sources.MaxTitle),
		Text:  oneLine.Replace(laid),
		Laid:  laid,
		Whole: sources.Plain(said, sources.MaxWhole),
	}, cites, desc
}

// maxLinks is the most links of a page kept, from the part its text is
// read from.
const maxLinks = 200

// attr is the value of the attribute key of the tag z is on.
func attr(z *xhtml.Tokenizer, key string) string {
	for {
		k, v, more := z.TagAttr()
		if string(k) == key {
			return strings.TrimSpace(string(v))
		}
		if !more {
			return ""
		}
	}
}

// meta is the name or property of the meta tag z is on, in lower case,
// and its content.
func meta(z *xhtml.Tokenizer) (key, content string) {
	for {
		k, v, more := z.TagAttr()
		switch string(k) {
		case "name", "property":
			key = strings.ToLower(string(v))
		case "content":
			content = string(v)
		}
		if !more {
			return key, content
		}
	}
}

func first(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// joined is the description and then the text, the description left
// out where the text starts with it, as a page often repeats its
// summary as its first paragraph, cut to MaxText runes.
func joined(desc, text string) string {
	if desc == "" || strings.HasPrefix(oneLine.Replace(text), strings.TrimSuffix(desc, "…")) {
		return text
	}
	if text == "" {
		return desc
	}
	return sources.Lines(desc+"\n"+text, MaxText)
}

// oneLine puts a space for the end of each line.
var oneLine = strings.NewReplacer("\n", " ", "\r", " ")

// Date is when a page says it was published. Day says the page gave
// the day alone, with no time of day: At is then the day's start in
// UTC, and the page may have come out at any time of it.
type Date struct {
	At  time.Time
	Day bool
}

// IsZero says the page did not say when it was published.
func (d Date) IsZero() bool { return d.At.IsZero() }

// published are the meta tags a page says when it was published in, by
// their name or property in lower case, the one trusted most first.
// schema.org's datePublished in structured data stands after them, and
// a bare "date" last, which some pages use for when they were changed.
var published = []string{"article:published_time", "og:published_time", "datepublished"}

// datePublished is the date of publishing in a page's structured data,
// schema.org's datePublished, which a script of type
// application/ld+json holds.
var datePublished = regexp.MustCompile(`"datePublished"\s*:\s*"([^"]{1,64})"`)

// notFree is a part of a page that is not free to read in its structured
// data, schema.org's isAccessibleForFree, which a news site gives a
// search engine for an article behind its paywall, as true or false or
// in quotes.
var notFree = regexp.MustCompile(`(?i)"isAccessibleForFree"\s*:\s*"?(?:https?://schema\.org/)?false\b`)

// tiers are the meta tags a page says in who may read it, free, metered
// or locked, by their name or property in lower case.
var tiers = []string{"article:content_tier", "og:article:content_tier"}

// said is what a page says about itself to machines: its meta tags, the
// first of each name, and its structured data.
type said struct {
	metas map[string]string
	data  string
}

// Published is when a page says it was published: in its meta tags in
// the order of published, then in its structured data, datePublished,
// then in a meta tag named date. A page that says none of them, or says
// it in a way that is no date, gives the zero Date.
func Published(doc []byte) Date { return saysOf(doc).published() }

// paywall says the page says itself that it is not free to read, in a
// meta tag of tiers or its structured data. A metered one may still hold
// its whole text.
func (s said) paywall() bool {
	for _, key := range tiers {
		if t := strings.ToLower(strings.TrimSpace(s.metas[key])); t == "locked" || t == "metered" {
			return true
		}
	}
	return notFree.MatchString(s.data)
}

func (s said) published() Date {
	for _, key := range published {
		if d := date(s.metas[key]); !d.IsZero() {
			return d
		}
	}
	if m := datePublished.FindStringSubmatch(s.data); m != nil {
		if d := date(m[1]); !d.IsZero() {
			return d
		}
	}
	return date(s.metas["date"])
}

// saysOf reads what doc says about itself.
func saysOf(doc []byte) said {
	var data strings.Builder
	inData := false
	metas := map[string]string{}
	z := xhtml.NewTokenizer(strings.NewReader(string(doc)))
	for done := false; !done; {
		tt := z.Next()
		switch tt {
		case xhtml.ErrorToken:
			done = true
		case xhtml.TextToken:
			if inData && data.Len() < sources.MaxAnswer/4 {
				data.Write(z.Text())
			}
		case xhtml.EndTagToken:
			inData = false
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			if !hasAttr {
				continue
			}
			switch atom.Lookup(name) {
			case atom.Meta:
				var key, content string
				for more := true; more; {
					var k, v []byte
					k, v, more = z.TagAttr()
					switch string(k) {
					case "name", "property", "itemprop":
						key = strings.ToLower(string(v))
					case "content":
						content = string(v)
					}
				}
				// A date that is none gives way to one that is, as some
				// pages leave the first empty.
				if had, ok := metas[key]; !ok || date(had).IsZero() && !date(content).IsZero() {
					metas[key] = content
				}
			case atom.Script:
				for more := true; more; {
					var k, v []byte
					k, v, more = z.TagAttr()
					if string(k) == "type" && strings.EqualFold(strings.TrimSpace(string(v)), "application/ld+json") {
						inData = tt == xhtml.StartTagToken
					}
				}
			}
		}
	}
	return said{metas: metas, data: data.String()}
}

// date reads a date as pages write it, with its time and zone or as a
// day alone, in UTC, or gives the zero Date.
func date(s string) Date {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05Z0700", "2006-01-02T15:04Z07:00", "2006-01-02T15:04:05"} {
		if at, err := time.Parse(layout, s); err == nil {
			return Date{At: at.UTC()}
		}
	}
	if at, err := time.Parse(time.DateOnly, s); err == nil {
		return Date{At: at, Day: true}
	}
	return Date{}
}
