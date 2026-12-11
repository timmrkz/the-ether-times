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
	// Life is where the source is in its life, in words, empty for an
	// active one: why the app suggested it, how long its probation has
	// left, why it retired, or that it is paused, see store.Data.Age.
	Life string `json:"life"`
	// Costly is a paid source the app suggests removing, see
	// store.Data.Costly, which Sources lists under Suggested.
	Costly bool `json:"costly"`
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
		costly := d.Costly(now, counts)
		var once int64
		for _, b := range d.Budgets(now) {
			page.Spent += b.Spent
			page.Budget += b.Budget
			once += d.OnceIn(b.API, now)
		}
		page.OnCourse = istore.OnCourse(page.Spent, once, now)
		for _, src := range d.Listed() {
			r := s.row(*src, counts[src.ID], now)
			if costly[src.ID] {
				r.Costly = true
				r.Life = fmt.Sprintf("Costs $%.2f this month, in no brief in %d days", float64(r.Cost)/1e6, counted/(24*time.Hour))
			}
			page.Sources = append(page.Sources, r)
		}
		t := d.Tally(now)
		page.Read, page.Healthy, page.Failing, page.Empty, page.Look, page.Suggested = t.Read, t.Healthy, t.Failing, t.Empty, t.Look, t.Suggested+len(costly)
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
	r.Life = life(src, now)
	return r
}

// life is where src is in its life at now, in the words its row says.
func life(src istore.Source, now time.Time) string {
	switch src.State {
	case istore.Suggested:
		return src.Why
	case istore.Probation:
		if left := src.ProbationLeft(now); left == 1 {
			return "On probation, 1 day left"
		} else if left > 1 {
			return fmt.Sprintf("On probation, %d days left", left)
		}
		return "On probation"
	case istore.Retired:
		if src.Why != "" {
			return "Retired. " + src.Why
		}
		return "Retired"
	case istore.Paused:
		return "Paused"
	}
	return ""
}

// The user's acts on a source's life on Sources, see store.Data.Move:
// Add takes a suggested source in, on probation, Pause and Resume stop
// and start one, and Bring back puts a retired one on probation.

// AcceptSource adds a suggested source, on probation from now. The next
// collection reads it.
func (s *EtherTimes) AcceptSource(id int64) error {
	return s.moveSource(id, func(src istore.Source) (istore.SourceState, error) {
		if src.State != istore.Suggested {
			return "", fmt.Errorf("the source %d is not suggested", id)
		}
		return istore.Probation, nil
	})
}

// PauseSource stops reading a source until it is resumed.
func (s *EtherTimes) PauseSource(id int64) error {
	return s.moveSource(id, func(src istore.Source) (istore.SourceState, error) {
		if !src.Due() {
			return "", fmt.Errorf("the source %d is not read", id)
		}
		return istore.Paused, nil
	})
}

// ResumeSource reads a paused source again, in the state it had.
func (s *EtherTimes) ResumeSource(id int64) error {
	return s.moveSource(id, func(src istore.Source) (istore.SourceState, error) {
		if src.State != istore.Paused {
			return "", fmt.Errorf("the source %d is not paused", id)
		}
		return src.Resumed(), nil
	})
}

// BringBackSource puts a retired source on probation from now.
func (s *EtherTimes) BringBackSource(id int64) error {
	return s.moveSource(id, func(src istore.Source) (istore.SourceState, error) {
		if src.State != istore.Retired {
			return "", fmt.Errorf("the source %d is not retired", id)
		}
		return istore.Probation, nil
	})
}

// moveSource moves the source id to the state to says, and logs it.
func (s *EtherTimes) moveSource(id int64, to func(istore.Source) (istore.SourceState, error)) error {
	var before, after istore.Source
	now := s.store.data.Now()
	err := s.store.data.Update(func(d *istore.Data) error {
		src := d.Source(id)
		if src == nil || src.State == istore.Removed {
			return fmt.Errorf("there is no source %d", id)
		}
		state, err := to(*src)
		if err != nil {
			return err
		}
		before, after, err = d.Move(id, state, now)
		return err
	})
	if err != nil {
		return err
	}
	s.logSource(id, &before, &after)
	return nil
}

// UndoSource takes back the last act on the source id's life, Add,
// Pause, Resume or Bring back, while the source is still as that act left
// it, and logs the undo as a line of its own. A removal is taken back by
// PutBackSource.
func (s *EtherTimes) UndoSource(id int64) error {
	all, err := s.store.data.Decisions().All()
	if err != nil {
		return err
	}
	undone := map[int64]bool{}
	for _, d := range all {
		if d.Act == istore.ActUndo {
			undone[d.Undoes] = true
		}
	}
	var last istore.Decision
	for i := len(all) - 1; i >= 0; i-- {
		if d := all[i]; d.Act == istore.ActSource && d.Source == id && d.Before != nil && d.After != nil && !undone[d.Seq] {
			last = d
			break
		}
	}
	var was, is struct {
		State istore.SourceState `json:"state"`
	}
	if last.Seq == 0 || json.Unmarshal(last.Before, &was) != nil || json.Unmarshal(last.After, &is) != nil || was.State == is.State {
		return errors.New("there is nothing to undo on this source")
	}
	now := s.store.data.Now()
	err = s.store.data.Update(func(d *istore.Data) error {
		src := d.Source(id)
		if src == nil || src.State != is.State {
			return errors.New("the source has changed since, so there is nothing to undo")
		}
		_, _, err := d.Move(id, was.State, now)
		return err
	})
	if err != nil {
		return err
	}
	if _, err := s.store.data.Decisions().Undo(last.Seq, ""); err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("an undo on a source could not be logged")
	}
	return nil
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
	return s.openWeb(page)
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
	// What the app proposed: why it suggested the source, which the
	// user then added or removed.
	var proposed json.RawMessage
	if before != nil && before.State == istore.Suggested && before.Why != "" {
		proposed, _ = json.Marshal(struct {
			Why string `json:"why"`
		}{before.Why})
	}
	d, err := s.store.data.Decisions().Append(istore.Decision{Act: istore.ActSource, Source: id, Proposed: proposed, Before: plain(before), After: plain(after)})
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
