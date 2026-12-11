package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"

	"github.com/rs/zerolog"
)

// SourcesPage is everything Sources shows, see the spec's Sources: three
// numbers on top, and one row for every source.
type SourcesPage struct {
	// Spent is what the paid APIs cost this month together, Budget what
	// they may, and OnCourse what they will have cost by the month's end
	// at the rate so far, what was paid once counted once, all in
	// millionths of a dollar.
	Spent    int64 `json:"spent"`
	Budget   int64 `json:"budget"`
	OnCourse int64 `json:"on_course"`
	// How the sources stand, see store.Tally: Read the ones collections
	// read, Healthy, Failing and Empty of those by their health, Look the
	// ones under Failing, and Suggested the ones waiting for Tim.
	Read      int         `json:"read"`
	Healthy   int         `json:"healthy"`
	Failing   int         `json:"failing"`
	Empty     int         `json:"empty"`
	Look      int         `json:"look"`
	Suggested int         `json:"suggested"`
	Sources   []SourceRow `json:"sources"`
}

// SourceRow is one source as its row shows it.
type SourceRow struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Address string `json:"address"`
	State   string `json:"state"`
	// Health is new, good, warn, bad or wait, Says the words of it, and
	// Why what the last failure said, empty when there is none.
	Health string `json:"health"`
	Says   string `json:"says"`
	Why    string `json:"why"`
	// Look says it is listed under Failing, see store.Source.NeedsLook.
	Look bool `json:"look"`
	// Checked is when it was last collected, null before the first.
	Checked *time.Time `json:"checked"`
	// Items is how many items it gave in the last 30 days, InBriefs how
	// many stories of briefs that went out it was in.
	Items    int `json:"items"`
	InBriefs int `json:"in_briefs"`
	// Replies says whether its replies are let in, null for a kind that
	// has none, see the spec's X accounts.
	Replies *bool `json:"replies"`
	// Page is where its name opens it on the web, "" for none, see
	// collect.Kinds.Page.
	Page string `json:"page"`
	// Cost is what it cost this month so far, in millionths of a dollar,
	// as the app counted its calls, -1 for a source that costs nothing.
	Cost int64 `json:"cost"`
	// Note is the user's note on the source.
	Note string `json:"note"`
}

// counted is how far back Sources counts items and stories.
const counted = 30 * 24 * time.Hour

// Sources is the page of sources, in the order they were added.
func (s *EtherTimes) Sources() (SourcesPage, error) {
	now := s.store.data.Now()
	counts, err := s.store.data.SourceCounts(now.Add(-counted))
	if err != nil {
		return SourcesPage{}, err
	}
	page := SourcesPage{Sources: []SourceRow{}}
	s.store.data.Read(func(d *istore.Data) {
		var once int64
		for _, b := range d.Budgets(now) {
			page.Spent += b.Spent
			page.Budget += b.Budget
			once += d.OnceIn(b.API, now)
		}
		page.OnCourse = istore.OnCourse(page.Spent, once, now)
		for _, src := range d.Listed() {
			page.Sources = append(page.Sources, s.row(*src, counts[src.ID], now))
		}
		t := d.Tally(now)
		page.Read, page.Healthy, page.Failing, page.Empty, page.Look, page.Suggested = t.Read, t.Healthy, t.Failing, t.Empty, t.Look, t.Suggested
	})
	return page, nil
}

func (s *EtherTimes) row(src istore.Source, c istore.SourceCount, now time.Time) SourceRow {
	r := SourceRow{ID: src.ID, Name: s.kinds.Title(src), Kind: s.kinds[src.Kind].Name, Address: src.Address,
		State: string(src.State), Items: c.Items, InBriefs: c.InBriefs, Cost: -1, Note: src.Note, Page: s.kinds.Page(src)}
	r.Health, r.Says, r.Why = src.HealthAt(now)
	r.Look = src.NeedsLook(now)
	if !src.Checked.IsZero() {
		at := src.Checked
		r.Checked = &at
	}
	if s.kinds[src.Kind].Replies {
		on := src.Replies
		r.Replies = &on
	}
	if s.kinds.Paid(src.Kind) {
		r.Cost = src.SpentIn(now)
	}
	return r
}

// OpenSource opens the source id's page on the web in the browser, as
// a click on its name in Sources does.
func (s *EtherTimes) OpenSource(id int64) error {
	page := ""
	s.store.data.Read(func(d *istore.Data) {
		for _, src := range d.Sources {
			if src.ID == id {
				page = s.kinds.Page(*src)
			}
		}
	})
	if page == "" {
		return errors.New("the source has no page on the web")
	}
	if s.app == nil {
		return errors.New("there is no app to open it from")
	}
	return s.app.Browser.OpenURL(page)
}

// AddSource adds what Tim typed or pasted in Sources, see
// collect.Kinds.Add, and logs it.
func (s *EtherTimes) AddSource(text string) (SourceRow, error) {
	now := s.store.data.Now()
	src, err := s.kinds.Add(context.Background(), sources.Client(), s.store.data, text, now)
	if err != nil {
		return SourceRow{}, err
	}
	s.logSource(src.ID, nil, &src)
	return s.row(src, istore.SourceCount{}, now), nil
}

// RemoveSource removes a source, see store.Data.RemoveSource, and logs
// it.
func (s *EtherTimes) RemoveSource(id int64) error {
	var before istore.Source
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		before, err = d.RemoveSource(id)
		return err
	})
	if err != nil {
		return err
	}
	s.logSource(id, &before, nil)
	return nil
}

// PutBackSource brings a removed source back as it was, and logs it as
// the undo of its removal.
func (s *EtherTimes) PutBackSource(id int64) error {
	err := s.store.data.Update(func(d *istore.Data) error {
		_, err := d.PutBackSource(id)
		return err
	})
	if err != nil {
		return err
	}
	if seq := s.removal(id); seq > 0 {
		if _, err := s.store.data.Decisions().Undo(seq, ""); err != nil {
			theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("putting a source back could not be logged")
		}
	}
	return nil
}

// removal is the line of the log that removed source id last, 0 when
// there is none.
func (s *EtherTimes) removal(id int64) int64 {
	all, err := s.store.data.Decisions().All()
	if err != nil {
		return 0
	}
	for i := len(all) - 1; i >= 0; i-- {
		if d := all[i]; d.Act == istore.ActSource && d.Source == id && d.After == nil {
			return d.Seq
		}
	}
	return 0
}

// SetReplies lets a source's replies in, or leaves them out again, see
// collect.Kinds.SetReplies, and logs it.
func (s *EtherTimes) SetReplies(id int64, on bool) error {
	before, after, err := s.kinds.SetReplies(s.store.data, id, on)
	if err != nil {
		return err
	}
	s.logSource(id, &before, &after)
	return nil
}

// logSource writes an act on a source in the decision log, what it was
// before and after, without its health, and gives the line's number, 0
// when it could not be written.
func (s *EtherTimes) logSource(id int64, before, after *istore.Source) int64 {
	plain := func(src *istore.Source) json.RawMessage {
		if src == nil {
			return nil
		}
		b, _ := json.Marshal(struct {
			Kind    istore.SourceKind  `json:"kind"`
			Address string             `json:"address"`
			State   istore.SourceState `json:"state"`
			Replies bool               `json:"replies,omitempty"`
		}{src.Kind, src.Address, src.State, src.Replies})
		return b
	}
	d, err := s.store.data.Decisions().Append(istore.Decision{Act: istore.ActSource, Source: id, Before: plain(before), After: plain(after)})
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("an act on a source could not be logged")
		return 0
	}
	return d.Seq
}

// SourceNote keeps the user's note on a source as it is typed or
// dictated, and logs nothing, as a story's note on Today does.
func (s *EtherTimes) SourceNote(id int64, text string) error {
	return s.store.data.Update(func(d *istore.Data) error {
		src := d.Source(id)
		if src == nil {
			return fmt.Errorf("there is no source %d", id)
		}
		src.Note = text
		return nil
	})
}

// SourceNoteDone logs the note on a source as it stands, once the field
// is left, when it differs from the note the log last has for it.
func (s *EtherTimes) SourceNoteDone(id int64) error {
	note := ""
	found := false
	s.store.data.Read(func(d *istore.Data) {
		if src := d.Source(id); src != nil {
			note, found = src.Note, true
		}
	})
	if !found {
		return fmt.Errorf("there is no source %d", id)
	}
	all, err := s.store.data.Decisions().All()
	if err != nil {
		return err
	}
	logged := ""
	for _, d := range all {
		if d.Act == istore.ActNote && d.Source == id {
			logged = d.Note
		}
	}
	if note == logged {
		return nil
	}
	_, err = s.store.data.Decisions().Append(istore.Decision{Act: istore.ActNote, Source: id, Note: note})
	return err
}
