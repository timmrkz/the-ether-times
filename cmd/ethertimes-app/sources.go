package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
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
	// at the rate so far, all in millionths of a dollar.
	Spent    int64 `json:"spent"`
	Budget   int64 `json:"budget"`
	OnCourse int64 `json:"on_course"`
	// Healthy, Failing and Empty count the sources read, Suggested the
	// ones waiting for Tim.
	Healthy   int         `json:"healthy"`
	Failing   int         `json:"failing"`
	Empty     int         `json:"empty"`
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
	// Checked is when it was last collected, null before the first.
	Checked *time.Time `json:"checked"`
	// Items is how many items it gave in the last 30 days, InBriefs how
	// many stories of briefs that went out it was in.
	Items    int `json:"items"`
	InBriefs int `json:"in_briefs"`
	// Replies says whether its replies are let in, null for a kind that
	// has none, see the spec's X accounts.
	Replies *bool `json:"replies"`
	// Cost is what it is on course to cost this month, in millionths of
	// a dollar, at the rate so far, -1 for a source that costs nothing.
	Cost int64 `json:"cost"`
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
		for _, b := range d.Budgets(now) {
			page.Spent += b.Spent
			page.Budget += b.Budget
		}
		for _, src := range d.Sources {
			page.Sources = append(page.Sources, s.row(*src, counts[src.ID], now))
		}
	})
	page.OnCourse = istore.OnCourse(page.Spent, now)
	for _, r := range page.Sources {
		switch {
		case r.State == string(istore.Suggested):
			page.Suggested++
		case r.Health == istore.HealthFailed:
			page.Failing++
		case r.Health == istore.HealthEmpty:
			page.Empty++
		case r.Health == istore.HealthGood:
			page.Healthy++
		}
	}
	return page, nil
}

func (s *EtherTimes) row(src istore.Source, c istore.SourceCount, now time.Time) SourceRow {
	r := SourceRow{ID: src.ID, Name: s.kinds.Title(src), Kind: s.kinds[src.Kind].Name, Address: src.Address,
		State: string(src.State), Items: c.Items, InBriefs: c.InBriefs, Cost: -1}
	r.Health, r.Says, r.Why = src.HealthAt(now)
	if !src.Checked.IsZero() {
		at := src.Checked
		r.Checked = &at
	}
	if s.kinds[src.Kind].Replies {
		on := src.Replies
		r.Replies = &on
	}
	if s.kinds.Paid(src.Kind) {
		r.Cost = istore.OnCourse(src.SpentIn(now), now)
	}
	return r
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

// removedSources keeps the sources removed while the app runs, each with
// the line of the log that removed it, so Put it back brings one back as
// it was, with its cursor and its health, and logs the undo of that line.
type removedSources struct {
	mu   sync.Mutex
	kept map[int64]removedSource
}

type removedSource struct {
	src istore.Source
	at  int   // where it was in the list
	seq int64 // the line of the log that removed it
}

// RemoveSource removes a source. The next collection leaves it out, and
// PutBackSource brings it back as it was.
func (s *EtherTimes) RemoveSource(id int64) error {
	var gone removedSource
	err := s.store.data.Update(func(d *istore.Data) error {
		i := slices.IndexFunc(d.Sources, func(src *istore.Source) bool { return src.ID == id })
		if i < 0 {
			return fmt.Errorf("there is no source %d", id)
		}
		gone = removedSource{src: *d.Sources[i], at: i}
		d.Sources = slices.Delete(d.Sources, i, i+1)
		return nil
	})
	if err != nil {
		return err
	}
	gone.seq = s.logSource(id, &gone.src, nil)
	s.removed.mu.Lock()
	if s.removed.kept == nil {
		s.removed.kept = map[int64]removedSource{}
	}
	s.removed.kept[id] = gone
	s.removed.mu.Unlock()
	return nil
}

// PutBackSource brings a source removed while the app runs back, where
// it was, as it was.
func (s *EtherTimes) PutBackSource(id int64) error {
	s.removed.mu.Lock()
	gone, ok := s.removed.kept[id]
	delete(s.removed.kept, id)
	s.removed.mu.Unlock()
	if !ok {
		return fmt.Errorf("there is no source %d to put back", id)
	}
	err := s.store.data.Update(func(d *istore.Data) error {
		if slices.ContainsFunc(d.Sources, func(src *istore.Source) bool { return src.ID == id }) {
			return nil
		}
		src := gone.src
		d.Sources = slices.Insert(d.Sources, min(gone.at, len(d.Sources)), &src)
		return nil
	})
	if err != nil {
		return err
	}
	if gone.seq > 0 {
		if _, err := s.store.data.Decisions().Undo(gone.seq, ""); err != nil {
			theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("putting a source back could not be logged")
		}
	}
	return nil
}

// SetReplies lets a source's replies in, or leaves them out again, from
// the next collection on. Reposts stay out either way.
func (s *EtherTimes) SetReplies(id int64, on bool) error {
	var before, after istore.Source
	err := s.store.data.Update(func(d *istore.Data) error {
		i := slices.IndexFunc(d.Sources, func(src *istore.Source) bool { return src.ID == id })
		if i < 0 {
			return fmt.Errorf("there is no source %d", id)
		}
		if !s.kinds[d.Sources[i].Kind].Replies {
			return fmt.Errorf("a source of kind %s has no replies", d.Sources[i].Kind)
		}
		before = *d.Sources[i]
		d.Sources[i].Replies = on
		after = *d.Sources[i]
		return nil
	})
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
