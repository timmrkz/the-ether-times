package review

import (
	"errors"
	"net/url"
	"slices"
	"strings"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A story's main source is fixed by hand on its pane: the pencil on the
// main pill, or Cmd+K, as Tim chose on 16 December 2026, issue #119. A
// link from the main source itself fixes its link, one that scrolled
// down to a reply say: from its site, and on X, Farcaster and GitHub
// from its account or repository too, see source. The link is kept as
// Tim typed it, nothing cleaned out of it, see handLink. A link from any other is the real source, added as
// the story's main one, and the source it took the place of stays,
// second, with its words. Why the item's own link, and not a link kept
// on the story: docs/decisions/2026-12-16-a-source-link-fixed-by-hand.md.
// Only the main source is fixed, as Tim asked: another is made the main
// one first.

// ErrNotALink is a link typed that leads to no web page.
var ErrNotALink = errors.New("not a link")

// linkMark is the link of the item Item, URL, and whether Tim gave it,
// Fixed, see store.Item.Fixed.
type linkMark struct {
	Item  string `json:"item"`
	URL   string `json:"url"`
	Fixed bool   `json:"fixed,omitempty"`
}

// addedMark is an item Tim added, in the story when In says so and out
// of it, and of the brief, when not.
type addedMark struct {
	Item store.Item `json:"item"`
	In   bool       `json:"in,omitempty"`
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
		at := map[string]int{}
		for i, it := range b.Items {
			byID[it.ID] = it
			at[it.ID] = i
		}
		main := thebrief.Main(s, byID)
		if main == "" {
			return mark{}, mark{}, errors.New("this story has no source on the web to fix")
		}
		it := byID[main]
		if source(it.URL) == source(page) {
			if it.URL == page {
				return mark{}, mark{}, nil
			}
			before := mark{Link: &linkMark{Item: main, URL: it.URL, Fixed: it.Fixed}}
			after := mark{Link: &linkMark{Item: main, URL: page, Fixed: true}}
			setLink(b, *after.Link)
			return before, after, nil
		}
		act = store.ActAddLink
		added := store.Item{ID: sources.ItemID("link", page), At: b.Window.To, URL: page, Kind: "page", Fixed: true}
		if had, ok := byID[added.ID]; ok {
			// The same link added before, to this story or another,
			// is the one item.
			added = had
		}
		before := mark{Main: ptr(s.Main)}
		after := mark{Main: ptr(added.ID)}
		if !slices.Contains(s.Items, added.ID) {
			before.Added = &addedMark{Item: added}
			after.Added = &addedMark{Item: added, In: true}
			setAdded(b, s, *after.Added)
		}
		s.Main = added.ID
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

// source is who a link is from: its site, see sources.Site, and on a
// site of many people's posts the account too, or on GitHub the
// repository, so a link to Bob's post does not take the place of
// Alice's, whom the email credits, and is added as the main source.
func source(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	site := sources.Site(u.Hostname())
	parts := strings.Split(strings.Trim(strings.ToLower(u.Path), "/"), "/")
	switch site {
	case "x.com", "farcaster.xyz":
		return site + "/" + parts[0]
	case "github.com":
		if len(parts) > 1 {
			return site + "/" + parts[0] + "/" + parts[1]
		}
		return site + "/" + parts[0]
	}
	return site
}

// setLink puts m on the item it names.
func setLink(b *store.Brief, m linkMark) {
	for i := range b.Items {
		if b.Items[i].ID == m.Item {
			b.Items[i].URL, b.Items[i].Fixed = m.URL, m.Fixed
		}
	}
}

// setAdded puts the item of m into the story s and the brief b, or takes
// it out of both: out of the brief too, unless another story has it, or
// grouping would find it in no story and make it one.
func setAdded(b *store.Brief, s *store.Story, m addedMark) {
	if m.In {
		if !slices.ContainsFunc(b.Items, func(it store.Item) bool { return it.ID == m.Item.ID }) {
			b.Items = append(b.Items, m.Item)
		}
		if !slices.Contains(s.Items, m.Item.ID) {
			s.Items = append(s.Items, m.Item.ID)
		}
		return
	}
	s.Items = slices.DeleteFunc(s.Items, func(id string) bool { return id == m.Item.ID })
	for _, o := range b.Stories {
		if slices.Contains(o.Items, m.Item.ID) {
			return
		}
	}
	b.Items = slices.DeleteFunc(b.Items, func(it store.Item) bool { return it.ID == m.Item.ID })
}
