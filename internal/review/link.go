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
// link on the main source's own site fixes its link, a post scrolled to
// or a share mark that the cleaning of sources.Page did not catch. A link
// to another site is the real source, added as the story's main one, and
// the source it took the place of stays, second, with its words. Only the
// main source is fixed, as Tim asked: another is made the main one first.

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
		if site(it.URL) == site(page) {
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

// handLink is a link Tim typed or pasted, as an item keeps it: cleaned by
// sources.Page, as every collected link is, and https. A link without
// its https:// gets it, and an http link is made https, never opened
// insecure.
func handLink(link string) (string, error) {
	link = strings.TrimSpace(link)
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	if rest, ok := strings.CutPrefix(link, "http://"); ok {
		link = "https://" + rest
	}
	page, ok := sources.Page(nil, link)
	if !ok || !strings.HasPrefix(page, "https://") || !strings.Contains(strings.TrimPrefix(page, "https://"), ".") {
		return "", ErrNotALink
	}
	return page, nil
}

// site is the one name of the host of link, see sources.Site.
func site(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return sources.Site(u.Hostname())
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
