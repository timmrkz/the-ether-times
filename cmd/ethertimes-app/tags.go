package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/brief"
	"ethertimes/internal/collect"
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
	// before, and Free whether a draft may tag them now. Again is when
	// the first brief that may goes out, while none may, see
	// brief.TagsAgain.
	Tagged *time.Time `json:"tagged"`
	Free   bool       `json:"free"`
	Again  *time.Time `json:"again"`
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
		if row.Free = istore.Free(*t, tagged, now); !row.Free && row.Tagged != nil {
			row.Again = new(brief.TagsAgain(s.store.data, *row.Tagged))
		}
		page.Tags = append(page.Tags, row)
	}
	page.Suggested, err = s.suggestedTags(tags)
	return page, err
}

func tagRow(t istore.Tag) TagRow {
	return TagRow{ID: t.ID, Name: t.Name, X: t.X, Farcaster: t.Farcaster, Handle: t.Handle(), Link: t.Profile()}
}

// suggestedTags is the accounts on X and Farcaster the app met in the
// stories of the newest brief that no tag has, see store.Suggest and
// docs/decisions/2026-12-21-tags-suggested-from-what-the-app-reads.md,
// named by the account's own name where the app knows it, by its handle
// until Tim names it, and as he typed it once he did, see EditSuggested.
// One he typed the account of a tag over is that tag's by now, so it is
// not suggested.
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
	edited := map[string]istore.Tag{}
	s.store.data.Read(func(d *istore.Data) {
		accounts = s.kinds.Accounts(d.Sources)
		maps.Copy(edited, d.Edited)
	})
	for _, g := range istore.Suggest(&b, tags, accounts) {
		row := TagRow{Name: cmp.Or(g.Name, g.Handle), Handle: g.Handle, Link: g.Link, Free: true, From: g.From, Met: g.How}
		if g.Network == istore.PaidX {
			row.X = g.Handle
		} else {
			row.Farcaster = g.Handle
		}
		if t, ok := edited[istore.AccountKey(g.Network, g.Handle)]; ok {
			_, onX := tags.Of(istore.PaidX, t.X)
			_, onFarcaster := tags.Of(istore.NetworkFarcaster, t.Farcaster)
			if onX || onFarcaster {
				continue
			}
			row.Name, row.X, row.Farcaster, row.Handle = t.Name, t.X, t.Farcaster, t.Handle()
		}
		out = append(out, row)
	}
	return out, nil
}

// AddTag adds the account of a profile link as a tag Tim keeps, from a
// suggestion's check, or one he never wants suggested, never true, from
// its trash can. A suggestion gives the name it shows, the account's own,
// which the tag keeps. What Tim typed over the
// suggestion before is what the tag gets, see EditSuggested.
func (s *EtherTimes) AddTag(link, name string, never bool) (TagRow, error) {
	return s.addOne(func(d *istore.Data) (tagAct, error) {
		return addTag(d, link, name, never, s.store.data.Now())
	})
}

// TagAccount is the tag of the account of a profile link pasted in the @
// list of a draft: the one Tim keeps, or a new one, kept from then on. A
// tag kept says nothing of the words of a draft, where he may have taken it
// out again, so one he has is no error, as it was on 1 January 2027, when
// no paste could put an account back into the draft it was taken out of.
func (s *EtherTimes) TagAccount(link string) (TagRow, error) {
	var has *istore.Tag
	row, err := s.addOne(func(d *istore.Data) (tagAct, error) {
		act, err := addTag(d, link, "", false, s.store.data.Now())
		if errors.Is(err, istore.ErrTagExists) {
			has = &act.after
		}
		return act, err
	})
	if has != nil {
		theLog.line(zerolog.InfoLevel, "tags").Int64("tag", has.ID).Msg("kept already, and given to a draft")
		return tagRow(*has), nil
	}
	return row, err
}

// EditSuggested keeps what Tim typed over one field of the suggestion of
// the account of link, which shows it from then on, and adds nothing: only
// its check does, as Tim asked on 24 December 2026, when Return added the
// suggestion too. name is the name the row shows, for one he typed over
// before he did.
func (s *EtherTimes) EditSuggested(link, name, field, words string) error {
	return s.store.data.Update(func(d *istore.Data) error {
		return d.EditSuggested(link, name, istore.TagField(field), words, s.store.data.Now())
	})
}

// addOne does add, which adds one tag, logs it and tells the preview.
func (s *EtherTimes) addOne(add func(*istore.Data) (tagAct, error)) (TagRow, error) {
	var act tagAct
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		act, err = add(d)
		return err
	})
	if err != nil {
		return TagRow{}, err
	}
	s.logTag(act.before, &act.after)
	theLog.line(zerolog.InfoLevel, "tags").Int64("tag", act.after.ID).Bool("never", act.after.Never).Msg("added")
	s.previewAgain()
	return tagRow(act.after), nil
}

// tagAct is a tag added: as it is, and as it was when the account had
// one Tim removed or rejected, nil when it had none.
type tagAct struct {
	before *istore.Tag
	after  istore.Tag
}

// addTag adds the account of link to d, see store.Data.AddNamedTag.
func addTag(d *istore.Data, link, name string, never bool, now time.Time) (act tagAct, err error) {
	if network, h, err := istore.ParseProfile(link); err == nil {
		if t, ok := d.Tags.Of(network, h); ok {
			act.before = new(*t)
		}
	}
	act.after, err = d.AddNamedTag(link, name, never, now)
	return act, err
}

// AddedTags is how adding what was pasted on Tags went, as AddedSources
// is for Sources. IDs are the tags made and Back the tags Tim had
// removed or rejected and has again, whose names and accounts stand, so
// Undo forgets the first and sets the second back to never.
type AddedTags struct {
	Added int     `json:"added"`
	IDs   []int64 `json:"ids"`
	Back  []int64 `json:"back"`
	There int     `json:"there"`
	Left  string  `json:"left"`
	Why   string  `json:"why"`
}

// AddTags adds what Tim typed or pasted in the field on Tags: a list of
// links, read as the one on Sources is, see collect.Links and
// AddSources, one tag for each, and any other text as one. An account
// tagged already counts as there, and a link that names no account, or
// comes after the most, stays in Left with why.
func (s *EtherTimes) AddTags(text string) (AddedTags, error) {
	out := AddedTags{IDs: []int64{}, Back: []int64{}}
	links, one := collect.Links(text), false
	if links == nil {
		links, one = []string{text}, true
	}
	rest := links[min(len(links), collect.MaxLinks):]
	links = links[:len(links)-len(rest)]
	var left, why []string
	var acts []tagAct
	err := s.store.data.Update(func(d *istore.Data) error {
		for _, link := range links {
			act, err := addTag(d, link, "", false, s.store.data.Now())
			switch {
			case err == nil:
				acts = append(acts, act)
			case one:
				return err
			case errors.Is(err, istore.ErrTagExists):
				out.There++
			default:
				left = append(left, link)
				why = append(why, link+": "+err.Error()+".")
			}
		}
		return nil
	})
	if err != nil {
		return AddedTags{}, err
	}
	for _, a := range acts {
		if a.before != nil {
			out.Back = append(out.Back, a.after.ID)
		} else {
			out.IDs = append(out.IDs, a.after.ID)
		}
		s.logTag(a.before, &a.after)
	}
	if len(rest) > 0 {
		left = append(left, rest...)
		why = append(why, collect.TooMany(len(rest)))
	}
	out.Added, out.Left, out.Why = len(acts), strings.Join(left, " "), strings.Join(why, " ")
	theLog.line(zerolog.InfoLevel, "tags").Int("added", out.Added).Int("there", out.There).Int("left", len(left)).Msg("a paste added")
	if len(acts) > 0 {
		s.previewAgain()
	}
	return out, nil
}

// EditTag gives a tag what Tim typed over one field of its row, a
// store.TagField, and the others stay as they are kept, whatever the row
// showed as he typed.
func (s *EtherTimes) EditTag(id int64, field, words string) (TagRow, error) {
	var before, after istore.Tag
	err := s.store.data.Update(func(d *istore.Data) error {
		var t istore.Tag
		if kept := d.Tag(id); kept != nil {
			t = *kept
		}
		t, err := t.With(istore.TagField(field), words)
		if err != nil {
			return err
		}
		before, after, err = d.EditTag(id, t.Name, t.X, t.Farcaster)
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

// ForgetTag takes back the check or the trash can of a suggestion, so it is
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
