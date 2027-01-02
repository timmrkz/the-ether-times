package review

import (
	"errors"
	"net/url"
	"strings"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
)

// The link of a story's main source is fixed by hand on its pane: the
// pencil on the main pill, or Cmd+K, as Tim chose on 16 December 2026,
// issue #119. Whatever link he gives takes the place of the one the main
// source was collected with, kept as he typed it, see handLink, and the
// source keeps its place and its words. Only the main source is fixed,
// as Tim asked: another is made the main one first. Adding a source of
// his own to a story is not done here, he left that for later. Why the
// item's own link, and not a link kept on the story:
// docs/decisions/2026-12-16-a-source-link-fixed-by-hand.md.

// ErrNotALink is a link typed that leads to no web page.
var ErrNotALink = errors.New("not a link")

// linkMark is the link of the item Item, URL, and whether Tim gave it,
// Fixed, see store.Item.Fixed.
type linkMark struct {
	Item  string `json:"item"`
	URL   string `json:"url"`
	Fixed bool   `json:"fixed,omitempty"`
}

// FixLink gives the main source of the story id the link Tim typed, see
// above. Z takes it back.
func (r *Review) FixLink(brief, id, link string) error {
	page, err := handLink(link)
	if err != nil {
		return err
	}
	act := store.ActFixLink
	return r.act(brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		if s.Own() {
			return mark{}, mark{}, errors.New("a story of your own takes its sources from its note")
		}
		byID := map[string]store.Item{}
		for _, it := range b.Items {
			byID[it.ID] = it
		}
		main := thebrief.Main(b, s, byID)
		if main == "" {
			return mark{}, mark{}, errors.New("this story has no source on the web to fix")
		}
		it := byID[main]
		if it.URL == page {
			return mark{}, mark{}, nil
		}
		before := mark{Link: &linkMark{Item: main, URL: it.URL, Fixed: it.Fixed}}
		after := mark{Link: &linkMark{Item: main, URL: page, Fixed: true}}
		setLink(b, *after.Link)
		return before, after, nil
	})
}

// handLink is a link Tim typed or pasted, kept as he gave it, as he
// asked on 16 December 2026: nothing is taken out of it. A link without
// its https:// gets it, and an http link is made https, never opened
// insecure. It must lead to a page on the web: https, a host with a dot
// in it, and no name or password in it.
func handLink(link string) (string, error) {
	link = strings.TrimSpace(link)
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	if rest, ok := strings.CutPrefix(link, "http://"); ok {
		link = "https://" + rest
	}
	u, err := url.Parse(link)
	// "https:/example.org", a slash missing, is read as the host "https",
	// and localhost is no page on the web.
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.Contains(u.Hostname(), ".") || strings.ContainsAny(link, " \t\n") {
		return "", ErrNotALink
	}
	return link, nil
}

// setLink puts m on the item it names.
func setLink(b *store.Brief, m linkMark) {
	for i := range b.Items {
		if b.Items[i].ID == m.Item {
			b.Items[i].URL, b.Items[i].Fixed = m.URL, m.Fixed
		}
	}
}
