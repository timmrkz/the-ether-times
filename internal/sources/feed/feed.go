// Package feed reads RSS and Atom feeds: the Ethereum Foundation's blog,
// the blogs of clients and projects on Paragraph, Substack and Mirror,
// Rekt, and other newsletters. A feed is asked with the ETag and the
// Last-Modified date of its last answer, so one with nothing new answers
// 304 and nothing is read.
package feed

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// MaxEntries is the most entries of one feed that are read. A feed holds
// its last 10 to 50 posts.
const MaxEntries = 200

// Reader reads feeds through its client.
type Reader struct {
	Client *http.Client
}

// Read asks the feed for what is new since its cursor.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{
		Address:    req.Source.Address,
		Validators: sources.ParseValidators(req.Source.Cursor),
	})
	if err != nil {
		return sources.Result{}, err
	}
	if ans.Unchanged {
		return sources.Result{Cursor: req.Source.Cursor, Unchanged: true}, nil
	}
	base, _ := url.Parse(req.Source.Address)
	items, err := Parse(ans.Body, base, req.Since)
	if err != nil {
		return sources.Result{}, err
	}
	for i := range items {
		items[i].Source = req.Source.ID
	}
	return sources.Result{Items: items, Cursor: ans.Validators.Cursor()}, nil
}

// ErrNotAFeed is a document that is neither RSS nor Atom.
var ErrNotAFeed = errors.New("this is not an RSS or Atom feed")

// The two shapes of a feed, as much of each as the app reads.
type rss struct {
	XMLName xml.Name `xml:"rss"`
	Items   []struct {
		Title       string `xml:"title"`
		Link        string `xml:"link"`
		GUID        string `xml:"guid"`
		PubDate     string `xml:"pubDate"`
		Description string `xml:"description"`
		Content     string `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
		Creator     string `xml:"http://purl.org/dc/elements/1.1/ creator"`
		Author      string `xml:"author"`
	} `xml:"channel>item"`
}

type atom struct {
	XMLName xml.Name `xml:"http://www.w3.org/2005/Atom feed"`
	Entries []struct {
		Title string `xml:"title"`
		Links []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"link"`
		ID        string `xml:"id"`
		Updated   string `xml:"updated"`
		Published string `xml:"published"`
		Summary   string `xml:"summary"`
		Content   string `xml:"content"`
		Author    string `xml:"author>name"`
	} `xml:"entry"`
}

// entry is one post of either shape.
type entry struct {
	id, title, link, date, text, author string
}

// Parse reads a feed, RSS or Atom, and gives its posts from since on as
// items, each with its link made whole against base, the address of the
// feed. A post with no link that leads to a page on the web is left out,
// and so is one older than since. A post with no date it can read is
// kept, dated since, since the feed has it now.
func Parse(doc []byte, base *url.URL, since time.Time) ([]store.Item, error) {
	entries, err := entriesOf(doc)
	if err != nil {
		return nil, err
	}
	if len(entries) > MaxEntries {
		entries = entries[:MaxEntries]
	}
	var items []store.Item
	for _, e := range entries {
		link, ok := page(base, e.link)
		if !ok {
			continue
		}
		at, ok := date(e.date)
		if !ok {
			at = since
		}
		if at.Before(since) {
			continue
		}
		key := strings.TrimSpace(e.id)
		if key == "" {
			key = link
		}
		sum := sha256.Sum256([]byte(key))
		items = append(items, store.Item{
			ID:     "feed:" + hex.EncodeToString(sum[:12]),
			Author: sources.Plain(e.author, sources.MaxTitle),
			At:     at.UTC(),
			URL:    link,
			Title:  sources.PlainHTML(e.title, sources.MaxTitle),
			Text:   sources.PlainHTML(e.text, sources.MaxText),
			Kind:   "article",
		})
	}
	return items, nil
}

func entriesOf(doc []byte) ([]entry, error) {
	root, err := rootOf(doc)
	if err != nil {
		return nil, err
	}
	switch root {
	case xml.Name{Local: "rss"}:
		var f rss
		if err := decode(doc, &f); err != nil {
			return nil, err
		}
		out := make([]entry, 0, len(f.Items))
		for _, it := range f.Items {
			text := it.Content
			if strings.TrimSpace(text) == "" {
				text = it.Description
			}
			author := it.Creator
			if author == "" {
				author = it.Author
			}
			out = append(out, entry{id: it.GUID, title: it.Title, link: it.Link, date: it.PubDate, text: text, author: author})
		}
		return out, nil
	case xml.Name{Space: "http://www.w3.org/2005/Atom", Local: "feed"}:
		var f atom
		if err := decode(doc, &f); err != nil {
			return nil, err
		}
		out := make([]entry, 0, len(f.Entries))
		for _, e := range f.Entries {
			link := ""
			for _, l := range e.Links {
				if l.Rel == "" || l.Rel == "alternate" {
					link = l.Href
					break
				}
			}
			d := e.Published
			if d == "" {
				d = e.Updated
			}
			text := e.Content
			if strings.TrimSpace(text) == "" {
				text = e.Summary
			}
			out = append(out, entry{id: e.ID, title: e.Title, link: link, date: d, text: text, author: e.Author})
		}
		return out, nil
	}
	return nil, ErrNotAFeed
}

// rootOf is the name of the document's first element.
func rootOf(doc []byte) (xml.Name, error) {
	d := decoder(doc)
	for {
		tok, err := d.Token()
		if err != nil {
			return xml.Name{}, fmt.Errorf("%w: %w", ErrNotAFeed, err)
		}
		if start, ok := tok.(xml.StartElement); ok {
			return start.Name, nil
		}
	}
}

func decode(doc []byte, v any) error {
	if err := decoder(doc).Decode(v); err != nil {
		return fmt.Errorf("the feed cannot be read: %w", err)
	}
	return nil
}

// decoder reads UTF-8, which nearly every feed is, and Latin-1, which
// the rest mostly are, and refuses any other encoding.
func decoder(doc []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(doc))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(charset string, in io.Reader) (io.Reader, error) {
		switch strings.ToLower(charset) {
		case "utf-8", "us-ascii", "ascii":
			return in, nil
		case "iso-8859-1", "latin1", "latin-1":
			// The document is already whole in memory and held to
			// sources.MaxAnswer, so it is read whole again here.
			raw, err := io.ReadAll(in)
			if err != nil {
				return nil, err
			}
			runes := make([]rune, len(raw))
			for i, b := range raw {
				runes[i] = rune(b)
			}
			return strings.NewReader(string(runes)), nil
		}
		return nil, fmt.Errorf("the feed is written in %q, which the app does not read", charset)
	}
	return d
}

// page is a post's link made whole against the feed's own address, when
// it leads to a page on the web, http or https, and nothing else: never
// javascript:, data: or a file.
func page(base *url.URL, link string) (string, bool) {
	link = strings.TrimSpace(link)
	if link == "" {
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
	return u.String(), true
}

// The ways feeds write a date: RFC 822 in RSS, with and without the day
// and the seconds, and RFC 3339 in Atom.
var layouts = []string{
	time.RFC1123Z, time.RFC1123, time.RFC3339, time.RFC3339Nano,
	"Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST",
	"2 Jan 2006 15:04:05 -0700", "2 Jan 2006 15:04:05 MST",
	"Mon, 02 Jan 2006 15:04 -0700", "Mon, 2 Jan 2006 15:04 MST",
	"2006-01-02T15:04:05", "2006-01-02",
}

func date(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
