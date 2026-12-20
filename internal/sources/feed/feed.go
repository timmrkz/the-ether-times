// Package feed reads RSS and Atom feeds: the Ethereum Foundation's blog,
// the blogs of clients and projects on Paragraph, Substack and Mirror,
// Rekt, and other newsletters. A feed is asked with the ETag and the
// Last-Modified date of its last answer, so one with nothing new answers
// 304 and nothing is read.
package feed

import (
	"bytes"
	"context"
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
	// A post with no date is news only once the feed was read before:
	// on a first read it is as likely to be a year old as new.
	undated := req.Since
	if req.Source.Checked.IsZero() {
		undated = time.Time{}
	}
	items, err := Parse(ans.Body, base, req.Since, undated)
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
		Title       rich   `xml:"title"`
		Link        string `xml:"link"`
		GUID        string `xml:"guid"`
		PubDate     string `xml:"pubDate"`
		Description rich   `xml:"description"`
		Content     rich   `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
		Creator     string `xml:"http://purl.org/dc/elements/1.1/ creator"`
		Author      string `xml:"author"`
	} `xml:"channel>item"`
}

type atom struct {
	XMLName xml.Name `xml:"http://www.w3.org/2005/Atom feed"`
	Entries []struct {
		Title rich `xml:"title"`
		Links []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"link"`
		ID        string `xml:"id"`
		Updated   string `xml:"updated"`
		Published string `xml:"published"`
		Summary   rich   `xml:"summary"`
		Content   rich   `xml:"content"`
		Author    string `xml:"author>name"`
	} `xml:"entry"`
}

// rich is a field that may hold HTML in three ways: escaped, as CDATA,
// or as elements of its own, which Atom writes as type="xhtml" and some
// RSS feeds write without escaping it. A plain string would keep only the
// first two and lose the words of the third.
type rich struct {
	Type  string `xml:"type,attr"`
	Chars string `xml:",chardata"`
	Inner string `xml:",innerxml"`
}

// html is the field as HTML, whichever way it was written.
func (r rich) html() string {
	if r.Type == "xhtml" || strings.TrimSpace(r.Chars) == "" {
		// The inner XML of escaped text is the text still escaped, which
		// PlainHTML reads the same.
		return r.Inner
	}
	return r.Chars
}

// entry is one post of either shape.
type entry struct {
	id, title, link, date, text, author string
}

// Parse reads a feed, RSS or Atom, and gives its posts from since on as
// items, each with its link made whole against base, the address of the
// feed. A post with no link that leads to a page on the web is left out,
// and so is one older than since, and one with neither a title nor a
// text. A post with no date it can read is dated undated, or left out
// when undated is zero. An article keeps the links of its text that lead off its site, at most
// MaxLinks, see sources.LinksOut.
func Parse(doc []byte, base *url.URL, since, undated time.Time) ([]store.Item, error) {
	entries, err := entriesOf(doc)
	if err != nil {
		return nil, err
	}
	if len(entries) > MaxEntries {
		entries = entries[:MaxEntries]
	}
	host := ""
	if base != nil {
		host = base.Host
	}
	var items []store.Item
	for _, e := range entries {
		link, ok := sources.Page(base, e.link)
		if !ok {
			continue
		}
		at, ok := date(e.date)
		if !ok {
			if undated.IsZero() {
				continue
			}
			at = undated
		}
		if at.Before(since) {
			continue
		}
		title := sources.PlainHTML(e.title, sources.MaxTitle)
		text := sources.PlainHTML(e.text, sources.MaxText)
		if title == "" && text == "" {
			continue
		}
		// A guid is often a short slug or a number, so it names a post
		// only together with the feed's host. A post without one is
		// named by its link, which is whole already.
		id := sources.ItemID("feed", link)
		if guid := strings.TrimSpace(e.id); guid != "" {
			id = sources.ItemID("feed", host, guid)
		}
		var page *url.URL
		if u, err := url.Parse(link); err == nil {
			page = u
		}
		items = append(items, store.Item{
			ID:     id,
			Author: sources.Author(e.author),
			At:     at.UTC(),
			URL:    link,
			Title:  title,
			Text:   text,
			Links:  sources.LinksOut(e.text, page, MaxLinks),
			Kind:   "article",
		})
	}
	return items, nil
}

// MaxLinks is the most links of an article a feed's item keeps, those
// that lead off its site, so a long article's links do not fill a brief.
const MaxLinks = 20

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
			text := it.Content.html()
			if strings.TrimSpace(text) == "" {
				text = it.Description.html()
			}
			author := it.Creator
			if author == "" {
				author = it.Author
			}
			out = append(out, entry{id: it.GUID, title: it.Title.html(), link: it.Link, date: it.PubDate, text: text, author: author})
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
			text := e.Content.html()
			if strings.TrimSpace(text) == "" {
				text = e.Summary.html()
			}
			out = append(out, entry{id: e.ID, title: e.Title.html(), link: link, date: d, text: text, author: e.Author})
		}
		return out, nil
	}
	return nil, ErrNotAFeed
}

// rootOf is the name of the document's first element.
func rootOf(doc []byte) (xml.Name, error) {
	d, refused := decoder(doc)
	for {
		tok, err := d.Token()
		if err != nil {
			// A feed in an encoding the app does not read is said as
			// that, not as no feed.
			if *refused != "" {
				return xml.Name{}, fmt.Errorf("%w, %q", ErrEncoding, *refused)
			}
			return xml.Name{}, fmt.Errorf("%w: %w", ErrNotAFeed, err)
		}
		if start, ok := tok.(xml.StartElement); ok {
			return start.Name, nil
		}
	}
}

func decode(doc []byte, v any) error {
	d, _ := decoder(doc)
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("the feed cannot be read: %w", err)
	}
	return nil
}

// decoder reads UTF-8, which nearly every feed is, and Latin-1 and
// Windows-1252, which the rest mostly are, and refuses any other
// encoding, whose name it gives as refused, see ErrEncoding. It read Windows-1252 as no feed at all, as
// www.occ.gov's likely was, issue 114. The two are decoded here, one
// table, rather than through golang.org/x/text, whose tables of every
// encoding made the app about 0.9 MB bigger for feeds nobody reads.
func decoder(doc []byte) (*xml.Decoder, *string) {
	var refused string
	d := xml.NewDecoder(bytes.NewReader(doc))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(charset string, in io.Reader) (io.Reader, error) {
		switch strings.ToLower(charset) {
		case "utf-8", "utf8", "us-ascii", "ascii":
			return in, nil
		case "iso-8859-1", "latin1", "latin-1", "l1", "windows-1252", "cp1252", "x-cp1252":
			// The document is already whole in memory and held to
			// sources.MaxAnswer, so it is read whole again here. Latin-1
			// is read as Windows-1252, as browsers read it: the two differ
			// only where Latin-1 has control codes no feed writes.
			raw, err := io.ReadAll(in)
			if err != nil {
				return nil, err
			}
			runes := make([]rune, len(raw))
			for i, b := range raw {
				runes[i] = rune(b)
				if b >= 0x80 && b < 0xa0 && cp1252[b-0x80] != 0 {
					runes[i] = cp1252[b-0x80]
				}
			}
			return strings.NewReader(string(runes)), nil
		}
		refused = charset
		return nil, ErrEncoding
	}
	return d, &refused
}

// ErrEncoding is a feed written in an encoding the app does not read.
var ErrEncoding = errors.New("the feed is written in an encoding the app does not read")

// cp1252 is what Windows-1252 writes in the bytes 0x80 to 0x9f, where
// Latin-1 has control codes: dashes, quotes and the euro among them. A
// byte Windows-1252 leaves out is read as Latin-1 reads it.
var cp1252 = [32]rune{
	'€', 0, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0, 'Ž', 0,
	0, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0, 'ž', 'Ÿ',
}

// The ways feeds write a date: RFC 822 in RSS, with and without the day,
// the seconds and the century, and RFC 3339 in Atom, with a space in
// place of the T in some. A zone is always an offset by the time it is
// parsed, see zoned, so the Mac's own zone never decides what it means.
var layouts = []string{
	time.RFC1123Z, time.RFC3339, time.RFC3339Nano,
	"Mon, 2 Jan 2006 15:04:05 -0700", "2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04 -0700", "2 Jan 2006 15:04 -0700",
	"Mon, 2 Jan 06 15:04:05 -0700", "2 Jan 06 15:04:05 -0700",
	"Mon, 2 Jan 06 15:04 -0700", "2 Jan 06 15:04 -0700",
	"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02 15:04:05Z07:00",
	"2006-01-02",
}

// zones are the names RFC 822 gives a zone, as offsets. Go reads a name
// it does not know as UTC and one it does through the Mac's own zone, so
// PST would be read as UTC in Berlin and placed 8 hours early.
var zones = map[string]string{
	"UT": "+0000", "GMT": "+0000", "UTC": "+0000", "Z": "+0000",
	"EST": "-0500", "EDT": "-0400", "CST": "-0600", "CDT": "-0500",
	"MST": "-0700", "MDT": "-0600", "PST": "-0800", "PDT": "-0700",
	"CET": "+0100", "CEST": "+0200",
}

// zoned is s with a zone name at its end written as its offset.
func zoned(s string) string {
	cut := strings.LastIndexByte(s, ' ')
	if cut < 0 {
		return s
	}
	if off, ok := zones[strings.ToUpper(s[cut+1:])]; ok {
		return s[:cut+1] + off
	}
	return s
}

func date(s string) (time.Time, bool) {
	s = zoned(strings.Join(strings.Fields(s), " "))
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
