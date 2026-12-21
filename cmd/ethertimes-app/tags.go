package main

import (
	"cmp"
	"encoding/json"
	"slices"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/sources/x"
	istore "ethertimes/internal/store"
)

// TagsPage is what the Tags page shows, and what Today's drafts and
// their @ list read: the tags Tim keeps, with when a brief last tagged
// each and whether a draft may tag them now, and the accounts the app
// suggests, those it met in the stories of the newest brief that no tag
// has, see docs/decisions/2026-12-20-tags-in-the-brief.md.
type TagsPage struct {
	Tags      []TagRow `json:"tags"`
	Suggested []TagRow `json:"suggested"`
}

// TagRow is one tag as its row shows it. A suggestion has no ID, and
// Link is the profile it is added from.
type TagRow struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	X         string `json:"x"`
	Farcaster string `json:"farcaster"`
	// Handle is what the tag's token in a draft carries, see
	// store.Tag.Handle.
	Handle string `json:"handle"`
	Link   string `json:"link"`
	// Tagged is when a brief that went out last tagged them, null
	// before, and Free whether a draft may tag them now.
	Tagged *time.Time `json:"tagged"`
	Free   bool       `json:"free"`
	// From is the headline of the story a suggestion came up in, and
	// Met how, a store.Met word: Posted, Mentioned, Linked or Named.
	From string `json:"from"`
	Met  string `json:"met"`
}

// Tags is the Tags page.
func (s *EtherTimes) Tags() (TagsPage, error) {
	now := s.store.data.Now()
	page := TagsPage{Tags: []TagRow{}, Suggested: []TagRow{}}
	var tags istore.Tags
	s.store.data.Read(func(d *istore.Data) {
		for _, t := range d.Tags {
			tags = append(tags, new(*t))
		}
	})
	// Since long ago, so a row says when a brief last tagged them,
	// whenever that was.
	tagged, err := s.store.data.Tagged(time.Time{}, "")
	if err != nil {
		return page, err
	}
	for _, t := range tags {
		if t.Never {
			continue
		}
		row := tagRow(*t)
		if at, ok := istore.LastTagged(*t, tagged); ok {
			row.Tagged = &at
		}
		row.Free = istore.Free(*t, tagged, now)
		page.Tags = append(page.Tags, row)
	}
	page.Suggested, err = s.suggestedTags(tags)
	return page, err
}

func tagRow(t istore.Tag) TagRow {
	return TagRow{ID: t.ID, Name: t.Name, X: t.X, Farcaster: t.Farcaster, Handle: t.Handle(), Link: t.Profile()}
}

// suggestedTags is the accounts on X and Farcaster the app met in the
// stories of the newest brief's Brief, in its order, each once, that no
// tag has, Tim's removed and rejected ones too, see store.MetIn and
// docs/decisions/2026-12-21-tags-suggested-from-what-the-app-reads.md.
// A suggestion is named by the account's own name where the app knows
// it, by its handle until Tim names it.
func (s *EtherTimes) suggestedTags(tags istore.Tags) ([]TagRow, error) {
	out := []TagRow{}
	id := s.newest()
	if id == "" {
		return out, nil
	}
	b, err := s.store.data.Brief(id)
	if err != nil {
		return out, err
	}
	var accounts []istore.Account
	s.store.data.Read(func(d *istore.Data) {
		for _, src := range d.Sources {
			if src.Kind != istore.KindX || src.State == istore.Suggested || src.State == istore.Removed {
				continue
			}
			if h, err := x.Handle(src.Address); err == nil {
				accounts = append(accounts, istore.Account{Handle: h, Name: x.NameOf(src.Cursor)})
			}
		}
	})
	items := make(map[string]istore.Item, len(b.Items))
	for _, it := range b.Items {
		items[it.ID] = it
	}
	seen := map[string]bool{}
	for _, sid := range b.Order {
		i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == sid })
		if i < 0 {
			continue
		}
		story := b.Stories[i]
		headline := story.Headline
		if d, ok := story.Wording(); ok {
			headline = d.Headline
		}
		for _, m := range istore.MetIn(story, items, accounts) {
			network, handle, err := istore.ParseProfile(m.Link)
			if err != nil || seen[network+istore.Key(handle)] {
				continue
			}
			seen[network+istore.Key(handle)] = true
			if _, ok := tags.Of(handle); ok {
				continue
			}
			row := TagRow{Name: cmp.Or(m.Name, handle), Handle: handle, Link: m.Link, Free: true, From: headline, Met: m.How}
			if network == istore.PaidX {
				row.X = handle
			} else {
				row.Farcaster = handle
			}
			out = append(out, row)
		}
	}
	return out, nil
}

// AddTag adds the account of a profile link as a tag Tim keeps, from
// the field on Tags, the @ list of a draft or a suggestion's check, or
// one he never wants suggested, never true, from a suggestion's cross.
func (s *EtherTimes) AddTag(link string, never bool) (TagRow, error) {
	var added istore.Tag
	var before *istore.Tag
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		if _, h, err := istore.ParseProfile(link); err == nil {
			if t, ok := d.Tags.Of(h); ok {
				before = new(*t)
			}
		}
		added, err = d.AddTag(link, never, s.store.data.Now())
		return err
	})
	if err != nil {
		return TagRow{}, err
	}
	s.logTag(before, &added)
	theLog.line(zerolog.InfoLevel, "tags").Int64("tag", added.ID).Bool("never", never).Msg("added")
	s.previewAgain()
	return tagRow(added), nil
}

// EditTag gives a tag the name and handles Tim typed on its row.
func (s *EtherTimes) EditTag(id int64, name, x, farcaster string) (TagRow, error) {
	var before, after istore.Tag
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		before, after, err = d.EditTag(id, name, x, farcaster)
		return err
	})
	if err != nil {
		return TagRow{}, err
	}
	s.logTag(&before, &after)
	s.previewAgain()
	return tagRow(after), nil
}

// RemoveTag removes a tag, never true, so it is neither tagged nor
// suggested again, or puts it back, never false.
func (s *EtherTimes) RemoveTag(id int64, never bool) error {
	var before istore.Tag
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		before, err = d.NeverTag(id, never)
		return err
	})
	if err == nil {
		after := before
		after.Never = never
		s.logTag(&before, &after)
		s.previewAgain()
	}
	return err
}

// OpenProfile opens the profile of handle on network, PaidX or
// NetworkFarcaster, in the browser, as a click on an account in a tag's
// menu or on the Tags page does. It opens a profile on X or Farcaster
// and nothing else, see store.ProfileOf. OpenLink opens only the links
// of the email, which a tag in a draft is not yet.
func (s *EtherTimes) OpenProfile(network, handle string) error {
	link, err := istore.ProfileOf(network, handle)
	if err != nil {
		return err
	}
	return s.openWeb(link)
}

// ForgetTag takes back the check or the cross of a suggestion, so it is
// suggested again.
func (s *EtherTimes) ForgetTag(id int64) error {
	var before *istore.Tag
	err := s.store.data.Update(func(d *istore.Data) error {
		if t := d.Tag(id); t != nil {
			before = new(*t)
		}
		d.ForgetTag(id)
		return nil
	})
	if err == nil {
		if before != nil {
			s.logTag(before, nil)
		}
		s.previewAgain()
	}
	return err
}

// logTag writes an act on a tag in the decision log, as an act on a
// search is, see logSearch: the tag before, nil for one added, and
// after, nil for one taken out. A tag is a public account Tim named, and
// the log keeps it whole.
func (s *EtherTimes) logTag(before, after *istore.Tag) {
	plain := func(t *istore.Tag) json.RawMessage {
		if t == nil {
			return nil
		}
		b, _ := json.Marshal(t)
		return b
	}
	if _, err := s.store.data.Decisions().Append(istore.Decision{Act: istore.ActTag, Before: plain(before), After: plain(after)}); err != nil {
		theLog.line(zerolog.ErrorLevel, "tags").Err(err).Msg("an act on a tag could not be logged")
	}
}
