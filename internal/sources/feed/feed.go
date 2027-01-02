// Package feed reads RSS and Atom feeds: the Ethereum Foundation's blog,
// the blogs of clients and projects on Paragraph, Substack and Mirror,
// Rekt, and other newsletters. A feed is asked with the ETag and the
// Last-Modified date of its last answer, so one with nothing new answers
// 304 and nothing is read.
package feed

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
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

// cursor is what a read leaves for the next: what the feed said of
// itself, so one that did not change costs nothing, and the posts it
// listed that are still news, or say no date, by their marks. A post
// listed later than it is dated, as one dated by its day alone is, is
// told as new by that, whatever its date says.
type cursor struct {
	sources.Validators
	Listed []string `json:"listed,omitempty"`
}

func readCursor(s string) cursor {
	var c cursor
	if s == "" || json.Unmarshal([]byte(s), &c) != nil {
		return cursor{}
	}
	c.Validators = sources.ParseValidators(s)
	return c
}

func (c cursor) String() string {
	if len(c.Listed) == 0 {
		return c.Validators.Cursor()
	}
	b, _ := json.Marshal(c)
	return string(b)
}

// mark is a post's ID cut short, enough to tell a feed's few posts apart.
func mark(id string) string {
	id = strings.TrimPrefix(id, "feed:")
	return id[:min(len(id), 8)]
}

// Read asks the feed for what is new since its last read: every post
// dated from req.Since on, and every one it did not list at the last
// read whose date is still news, req.Fresh, or that says none. A feed no
// Collect has read yet, or not since it was paused, gives only what is
// dated from req.Since on, since what it lists is as likely old as new.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	first := req.Source.ReadTo.IsZero()
	was := readCursor(req.Source.Cursor)
	if first {
		// Read whole, though it did not change, for what it lists.
		was = cursor{}
	}
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: req.Source.Address, Validators: was.Validators})
	if err != nil {
		return sources.Result{}, err
	}
	if ans.Unchanged {
		return sources.Result{Cursor: req.Source.Cursor, Unchanged: true}, nil
	}
	base, _ := url.Parse(req.Source.Address)
	posts, err := Parse(ans.Body, base)
	if err != nil {
		return sources.Result{}, err
	}
	listed := make(map[string]bool, len(was.Listed))
	for _, m := range was.Listed {
		listed[m] = true
	}
	// A feed that lists none of the posts it listed moved them to other
	// addresses, or went past them all, so one new to it is not known to
	// be new.
	same := len(listed) == 0 || slices.ContainsFunc(posts, func(p Post) bool { return listed[mark(p.ID)] })
	next := cursor{Validators: ans.Validators}
	var items []store.Item
	for _, p := range posts {
		dated, unlisted := !p.At.IsZero(), !first && !listed[mark(p.ID)]
		fresh := !dated || !p.At.Before(req.Fresh)
		if fresh {
			next.Listed = append(next.Listed, mark(p.ID))
		}
		if !dated && !unlisted || dated && p.At.Before(req.Since) && !(unlisted && same && fresh) {
			continue
		}
		it, ok := p.Item()
		if !ok {
			continue
		}
		if !dated {
			it.At = req.Since.UTC()
		}
		it.Source = req.Source.ID
		items = append(items, it)
	}
	return sources.Result{Items: items, Cursor: next.String()}, nil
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

// Post is one post a feed lists: its ID, its link, and when the feed
// says it was published, zero for no date it can read.
type Post struct {
	ID, URL string
	At      time.Time
	entry   entry
}

// Parse reads a feed, RSS or Atom, and gives the posts it lists, at most
// MaxEntries, each with its link made whole against base, the address of
// the feed. A post with no link that leads to a page on the web is left
// out.
func Parse(doc []byte, base *url.URL) ([]Post, error) {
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
	posts := make([]Post, 0, len(entries))
	for _, e := range entries {
		link, ok := sources.Page(base, e.link)
		if !ok {
			continue
		}
		at, ok := date(e.date)
		if !ok {
			at = time.Time{}
		}
		// A guid is often a short slug or a number, so it names a post
		// only together with the feed's host. A post without one is
		// named by its link, which is whole already.
		id := sources.ItemID("feed", link)
		if guid := strings.TrimSpace(e.id); guid != "" {
			id = sources.ItemID("feed", host, guid)
		}
		posts = append(posts, Post{ID: id, URL: link, At: at, entry: e})
	}
	return posts, nil
}

// Item is the post as an item, or none for one with neither a title nor
// a text. It keeps the links of its text that lead off its site, at most
// MaxLinks, see sources.LinksOut.
func (p Post) Item() (store.Item, bool) {
	title := sources.PlainHTML(p.entry.title, sources.MaxTitle)
	text := sources.LinesHTML(p.entry.text, sources.MaxUncut)
	if title == "" && text == "" {
		return store.Item{}, false
	}
	var page *url.URL
	if u, err := url.Parse(p.URL); err == nil {
		page = u
	}
	return store.Item{
		ID:     p.ID,
		Author: sources.Author(p.entry.author),
		At:     p.At.UTC(),
		URL:    p.URL,
		Title:  title,
		Text:   sources.Cut(text, sources.MaxText),
		Uncut:  text,
		Raw:    sources.Raw(p.entry.text, text),
		Links:  sources.LinksOut(p.entry.text, page, MaxLinks),
		Kind:   "article",
	}, true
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
