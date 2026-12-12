// Package page reads what any web page says, with no model: its title,
// its description and its readable text, for the links Tim gives in a
// story's note, see the decision record
// 2026-12-12-the-pages-a-note-links-to.md. It is the last of the
// readers a link is given to: a kind that knows a site reads its links
// from its own API first, see collect.Looker.
//
// A page is untrusted. It is asked for only through the client it is
// handed, sources.PublicClient in the app, so a link never reaches this
// Mac or its network, and its text is made plain and fuzzed.
package page

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// MaxText is the most of a page's text that is kept, in runes, about
// 750 tokens: enough for what an article says first, and four of them
// add about 3000 tokens to a drafting ask.
const MaxText = 3000

// Reader reads any https page through Client.
type Reader struct {
	Client *http.Client
}

// Follows says whether r reads what link leads to: any page on https.
func (Reader) Follows(link string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// ErrNoText is a page with no words to read: one drawn by JavaScript,
// or one that is only pictures.
var ErrNoText = errors.New("the page has no text the app can read, it may be drawn by JavaScript")

// Follow reads the page link leads to. A page that is not HTML or plain
// text, a PDF or a picture, is not read. The key is not used: a page
// is asked for with none.
func (r Reader) Follow(ctx context.Context, link, _ string) (store.Linked, error) {
	if !r.Follows(link) {
		return store.Linked{}, sources.ErrNotFollowed
	}
	ans, err := sources.Fetch(ctx, httpsOnly(r.Client), sources.Call{Address: link})
	if err != nil {
		return store.Linked{}, err
	}
	kind := http.DetectContentType(ans.Body)
	var l store.Linked
	switch {
	case strings.HasPrefix(kind, "text/html"):
		l = Parse(ans.Body)
	case strings.HasPrefix(kind, "text/plain"):
		l = store.Linked{Text: sources.Plain(string(ans.Body), MaxText)}
	default:
		return store.Linked{}, fmt.Errorf("it is %s, which the app does not read", strings.TrimSpace(strings.Split(kind, ";")[0]))
	}
	if l.Title == "" && l.Text == "" {
		return store.Linked{}, ErrNoText
	}
	return l, nil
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

// enough is how many runes the text of an article or a main must have
// to be the page's text rather than the whole body's.
const enough = 200

// Parse reads a page's title, from its og:title or its title, its
// description, from its og:description or its description, and its
// readable text: what is in its article, or else its main, or else its
// body, without the parts skipped. It stops reading once it has far
// more than MaxText runes, so a long page costs no more than a short
// one past that point. Everything it gives is plain text.
func Parse(doc []byte) store.Linked {
	var (
		title, ogTitle, desc, ogDesc string
		inTitle                      bool
		skip, inArticle, inMain      int
		article, main, body          strings.Builder
	)
	most := MaxText * 8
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
	for body.Len() < most {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		switch tt {
		case xhtml.TextToken:
			if inTitle && title == "" {
				title = string(z.Text())
			}
			if skip == 0 {
				put(string(z.Text()))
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
			if !sources.Inline(a) {
				put("\n")
			}
		}
	}
	text := sources.Plain(body.String(), MaxText)
	for _, part := range []string{article.String(), main.String()} {
		if t := sources.Plain(part, MaxText); len([]rune(t)) >= enough {
			text = t
			break
		}
	}
	return store.Linked{
		Title: sources.Plain(first(ogTitle, title), sources.MaxTitle),
		Text:  joined(sources.Plain(first(ogDesc, desc), sources.MaxTitle), text),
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
	if desc == "" || strings.HasPrefix(text, strings.TrimSuffix(desc, "…")) {
		return text
	}
	if text == "" {
		return desc
	}
	return sources.Plain(desc+" "+text, MaxText)
}
