package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/discover"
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
	// read, Healthy and Failing of those by their health, Look the
	// ones under Failing, and Suggested the ones waiting for Tim.
	Read      int         `json:"read"`
	Healthy   int         `json:"healthy"`
	Failing   int         `json:"failing"`
	Look      int         `json:"look"`
	Suggested int         `json:"suggested"`
	Sources   []SourceRow `json:"sources"`
	// Probation is how many briefs a probation lasts, store.ProbationBriefs,
	// which Sources says in its words, so the number has one home.
	Probation int `json:"probation"`
}

// SourceRow is one source as its row shows it.
type SourceRow struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Address string `json:"address"`
	State   string `json:"state"`
	// Health is new, good, some, bad or wait, Says the word or two of it,
	// and Why the rest, what the last failure said, empty when there is
	// nothing more, see store.Source.HealthAt.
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
	// Page is where its name opens it on the web, "" for none, see
	// collect.Kinds.Page.
	Page string `json:"page"`
	// Cost is what it cost this month so far, in millionths of a dollar,
	// as the app counted its calls, -1 for a source that costs nothing.
	Cost int64 `json:"cost"`
	// Life is where the source is in its life, in words, empty for an
	// active one: why the app suggested it, how long its probation has
	// left, why it retired, or that it is paused, see store.Data.Age.
	Life string `json:"life"`
	// Costly is a paid source the app suggests removing, see
	// store.Data.Costly, which Sources lists under Suggested.
	Costly bool `json:"costly"`
	// By is the way Find found it, Briefs or Exa, empty
	// for one added by hand, and Newest its newest item when it was
	// found, null when it was not read then, see store.Source.
	By     string         `json:"by"`
	Newest *istore.Newest `json:"newest"`
	// Moved is when the app retired a source, or made it a wire, null
	// for any other, which the Retired and Wires tabs show and sort by.
	Moved *time.Time `json:"moved"`

	// Places is the map of a site the app walks, null for a source of
	// any other kind.
	Places *SourcePlaces `json:"places"`
}

// SourcePlaces is a site's map as Sources shows it: how many places it
// holds and how many were visited, the places whose last visit could not
// read them and why, the site's index first when it could not be read,
// and the parts of the site no reader reads.
type SourcePlaces struct {
	Count  int           `json:"count"`
	Seen   int           `json:"seen"`
	Failed []PlaceFailed `json:"failed"`
	Unread []string      `json:"unread"`
}

// PlaceFailed is a place that could not be read, by its name, and why.
type PlaceFailed struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

// places is the map of the source src as Sources shows it, nil for a
// kind that walks no site.
func (s *EtherTimes) places(src SourceRow, kind string) (*SourcePlaces, error) {
	k, ok := s.kinds[istore.SourceKind(kind)]
	if !ok || !k.Walks {
		return nil, nil
	}
	m, err := s.store.data.MapPlaces(src.ID)
	if err != nil {
		return nil, err
	}
	v := &SourcePlaces{Count: len(m.Places), Failed: []PlaceFailed{}, Unread: append([]string{}, m.Unread...)}
	if m.Unmapped != "" {
		v.Failed = append(v.Failed, PlaceFailed{Name: "The site's index of its places", Why: m.Unmapped})
	}
	for _, p := range m.Places {
		if p.Visited {
			v.Seen++
		}
		if p.Failed != "" {
			name := p.Name
			if k.PlaceName != nil {
				name = k.PlaceName(src.Address, p)
			}
			v.Failed = append(v.Failed, PlaceFailed{Name: name, Why: p.Failed})
		}
	}
	return v, nil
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
	sent, err := s.store.data.Sent()
	if err != nil {
		return SourcesPage{}, err
	}
	proven, err := s.store.data.SourceCounts(istore.Proven(sent))
	if err != nil {
		return SourcesPage{}, err
	}
	page := SourcesPage{Sources: []SourceRow{}, Probation: istore.ProbationBriefs}
	// The kind of each source, by its id, which a row names only as
	// Sources says it.
	kinds := map[int64]string{}
	s.store.data.Read(func(d *istore.Data) {
		costly := d.Costly(now, proven, sent)
		var once int64
		for _, b := range d.Budgets(now) {
			page.Spent += b.Spent
			page.Budget += b.Budget
			once += d.OnceIn(b.API, now)
		}
		page.OnCourse = istore.OnCourse(page.Spent, once, now)
		for _, src := range d.Listed() {
			kinds[src.ID] = string(src.Kind)
			r := s.row(*src, counts[src.ID], now)
			r.Life = life(*src, sent)
			if (src.State == istore.Retired || src.State == istore.Wire) && !src.Since.IsZero() {
				at := src.Since
				r.Moved = &at
			}
			if costly[src.ID] {
				r.Costly = true
				r.Life = costlyWhy(r.Cost)
			}
			page.Sources = append(page.Sources, r)
		}
		t := d.Tally(now)
		page.Read, page.Healthy, page.Failing, page.Look, page.Suggested = t.Read, t.Healthy, t.Failing, t.Look, t.Suggested+len(costly)
	})
	for i := range page.Sources {
		r := &page.Sources[i]
		places, err := s.places(*r, kinds[r.ID])
		if err != nil {
			return SourcesPage{}, err
		}
		r.Places = places
	}
	return page, nil
}

func (s *EtherTimes) row(src istore.Source, c istore.SourceCount, now time.Time) SourceRow {
	r := SourceRow{ID: src.ID, Name: s.kinds.Title(src), Kind: s.kinds[src.Kind].Name, Address: src.Address,
		State: string(src.State), Items: c.Items, InBriefs: c.InBriefs, Cost: -1, Page: s.kinds.Page(src),
		By: src.By, Newest: src.Newest}
	r.Health, r.Says, r.Why = src.HealthAt(now)
	r.Look = src.NeedsLook(now)
	if !src.Checked.IsZero() {
		at := src.Checked
		r.Checked = &at
	}
	if s.kinds.Paid(src.Kind) {
		r.Cost = src.SpentIn(now)
	}
	return r
}

// life is where src is in its life, of the briefs sent, see
// store.Data.Age, in the words its row says.
func life(src istore.Source, sent []time.Time) string {
	switch src.State {
	case istore.Suggested:
		return src.Why
	case istore.Probation:
		said := "On probation"
		if left := src.ProbationLeft(sent); left == 1 {
			said = "On probation, 1 brief left"
		} else if left > 1 {
			said = fmt.Sprintf("On probation, %d briefs left", left)
		}
		// A home the app added by itself after a Collect says why, since
		// Tim never accepted it, see discover.Finder.Field.
		if src.By == discover.ByField && src.Why != "" {
			said += ". Added by the app: " + src.Why
		}
		return said
	case istore.Retired:
		if src.Why != "" {
			return "Retired. " + src.Why
		}
		return "Retired"
	case istore.Wire:
		// Behind the info mark of its Health on Wires, as a source's life
		// is on Sources.
		said := "A wire since " + src.Since.In(istore.Berlin).Format("2 January") + ", its links followed to where its news started"
		if src.Why != "" {
			return said + ". " + src.Why
		}
		return said
	case istore.Paused:
		return "Paused"
	}
	return ""
}

// The user's acts on a source's life on Sources, see store.Data.Live,
// which says which act a source in each state takes.

// AcceptSource adds a suggested source, on probation from now. The next
// collection reads it.
func (s *EtherTimes) AcceptSource(id int64) error { return s.live(id, istore.LifeAdd) }

// PauseSource stops reading a source until it is resumed.
func (s *EtherTimes) PauseSource(id int64) error { return s.live(id, istore.LifePause) }

// ResumeSource reads a paused source again, in the state it had.
func (s *EtherTimes) ResumeSource(id int64) error { return s.live(id, istore.LifeResume) }

// BringBackSource puts a retired source or a wire on probation from now.
func (s *EtherTimes) BringBackSource(id int64) error { return s.live(id, istore.LifeBringBack) }

// WireSource makes a source a wire from now, its links followed, as the
// app does by itself with a source of mostly weak stories, see
// store.Wire.
func (s *EtherTimes) WireSource(id int64) error { return s.live(id, istore.LifeWire) }

// KeepSource removes the app's suggestion to remove a source for its
// cost, which is not made again for the briefs of a probation.
func (s *EtherTimes) KeepSource(id int64) error { return s.live(id, istore.LifeKeep) }

// live does the act on the source id's life, and logs it.
func (s *EtherTimes) live(id int64, act istore.LifeAct) error {
	var before, after istore.Source
	now := s.store.data.Now()
	asked := s.askedToRemove(id)
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		before, after, err = d.Live(id, act, now)
		return err
	})
	if err != nil {
		return err
	}
	s.logSource(id, &before, &after, asked)
	s.lookAtSetup()
	return nil
}

// costlyWhy is why the app suggests removing a source that cost spent
// this month, in millionths of a dollar, see store.Data.Costly.
func costlyWhy(spent int64) string {
	return fmt.Sprintf("Costs $%.2f this month, in none of the last %d briefs", float64(spent)/1e6, istore.ProbationBriefs)
}

// askedToRemove is why the app suggests removing the source id for its
// cost, as Suggested says it, or "" when it does not, so the log tells
// an act that answers the suggestion from one taken by hand.
func (s *EtherTimes) askedToRemove(id int64) string {
	now := s.store.data.Now()
	sent, err := s.store.data.Sent()
	if err != nil {
		return ""
	}
	counts, err := s.store.data.SourceCounts(istore.Proven(sent))
	if err != nil {
		return ""
	}
	why := ""
	s.store.data.Read(func(d *istore.Data) {
		if src := d.Source(id); src != nil && d.Costly(now, counts, sent)[id] {
			why = costlyWhy(src.SpentIn(now))
		}
	})
	return why
}

// UndoSource takes back the last act on the source id's life, see
// store.Store.UndoLife.
func (s *EtherTimes) UndoSource(id int64) error {
	defer s.lookAtSetup()
	return s.store.data.UndoLife(id)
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

// OpenNewest opens the newest item of a suggested source in the browser,
// the post Suggested names, so Tim can read what it says before he adds
// it. It goes through openWeb, which opens only https.
func (s *EtherTimes) OpenNewest(id int64) error {
	link := ""
	s.store.data.Read(func(d *istore.Data) {
		if src := d.Source(id); src != nil && src.Newest != nil {
			link = src.Newest.URL
		}
	})
	if link == "" {
		return errors.New("the source has no newest post to open")
	}
	return s.openWeb(link)
}

// addSource adds what Tim typed or pasted in Sources in the state as,
// see collect.Kinds.Add, and logs it.
func (s *EtherTimes) addSource(text string, as istore.SourceState) (SourceRow, error) {
	now := s.store.data.Now()
	src, suggested, err := s.kinds.Add(context.Background(), sources.Client(), s.store.data, text, as, now)
	if err != nil {
		return SourceRow{}, err
	}
	s.logSource(src.ID, suggested, &src, "")
	return s.row(src, istore.SourceCount{}, now), nil
}

// AddedSources is how adding what was typed went: how many sources were
// added, their IDs, for Undo to remove them again, and how many were
// there already, and the links not added, parted by spaces, to stay in
// the field, and why each was not, one sentence for each.
type AddedSources struct {
	Added int     `json:"added"`
	IDs   []int64 `json:"ids"`
	There int     `json:"there"`
	Left  string  `json:"left"`
	Why   string  `json:"why"`
}

// AddSources adds what Tim typed or pasted in Sources: a list of links,
// see collect.Links, one source for each, as Tim asked on 21 December
// 2026, and any other text as one source, see addSource. The links are
// asked side by side, see collect.Kinds.FindAll, and added in the order
// they were pasted, at most collect.MaxLinks of them. A link listed
// already counts as there, and one that cannot be added, or comes after
// the most, stays in Left, so the field keeps it and says why. wire is
// the Wires tab, where what is added is a wire from the start.
func (s *EtherTimes) AddSources(text string, wire bool) (AddedSources, error) {
	defer s.lookAtSetup()
	as := istore.Active
	if wire {
		as = istore.Wire
	}
	links := collect.Links(text)
	if links == nil {
		r, err := s.addSource(text, as)
		if err != nil {
			return AddedSources{}, err
		}
		return AddedSources{Added: 1, IDs: []int64{r.ID}}, nil
	}
	out := AddedSources{IDs: []int64{}}
	var left, why []string
	rest := links[min(len(links), collect.MaxLinks):]
	links = links[:len(links)-len(rest)]
	found, errs := s.kinds.FindAll(context.Background(), sources.Client(), links)
	for i, link := range links {
		err := errs[i]
		if err == nil {
			now := s.store.data.Now()
			var src istore.Source
			var suggested *istore.Source
			if src, suggested, err = s.kinds.Keep(s.store.data, found[i], as, now); err == nil {
				s.logSource(src.ID, suggested, &src, "")
				out.Added++
				out.IDs = append(out.IDs, src.ID)
				continue
			}
		}
		if errors.Is(err, collect.ErrThere) {
			out.There++
			continue
		}
		left = append(left, link)
		why = append(why, link+": "+err.Error()+".")
	}
	if len(rest) > 0 {
		left = append(left, rest...)
		why = append(why, collect.TooMany(len(rest)))
	}
	out.Left, out.Why = strings.Join(left, " "), strings.Join(why, " ")
	return out, nil
}

// SourceAddress is the address of the source what is typed in Sources'
// field names, written the one way its kind writes it, "" for text that
// names none, so the search finds an account however its link was
// pasted: from twitter.com, with a share's ?s=, with a slash at its end.
// It asks nothing on the web, so a feed's link no kind knows gives "".
func (s *EtherTimes) SourceAddress(text string) string {
	src, err := s.kinds.Recognise(text)
	if err != nil || src.Kind == "" {
		return ""
	}
	return src.Address
}

// NameSource gives the source id the name Tim typed over the one its row
// shows, see store.Data.NameSource, and logs it.
func (s *EtherTimes) NameSource(id int64, name string) error {
	var before, after istore.Source
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		link := ""
		if src := d.Source(id); src != nil {
			link = s.kinds.Unnamed(*src)
		}
		before, after, err = d.NameSource(id, name, link)
		return err
	})
	if err != nil {
		return err
	}
	s.logSource(id, &before, &after, "")
	return nil
}

// RemoveSource removes a source, see store.Data.RemoveSource, and logs
// it.
func (s *EtherTimes) RemoveSource(id int64) error {
	var before istore.Source
	asked := s.askedToRemove(id)
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		before, err = d.RemoveSource(id)
		return err
	})
	if err != nil {
		return err
	}
	s.logSource(id, &before, nil, asked)
	s.lookAtSetup()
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
	s.lookAtSetup()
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

// logSource writes an act on a source in the decision log, what it was
// before and after, see store.Source.Logged, and gives the line's number, 0
// when it could not be written.
func (s *EtherTimes) logSource(id int64, before, after *istore.Source, asked string) int64 {
	plain := func(src *istore.Source) json.RawMessage {
		if src == nil {
			return nil
		}
		return src.Logged()
	}
	// What the app proposed: why it suggested the source and how it was
	// found, which the user then added or removed, so the share of each
	// way of finding can be read from the log. asked is why it suggested
	// removing a source for its cost, which the user then removed or kept.
	// Search is the search that found it, so the share of each search
	// can be read too. A suggestion given a name is not answered yet.
	type proposal struct {
		Why    string `json:"why"`
		By     string `json:"by,omitempty"`
		Search string `json:"search,omitempty"`
	}
	var proposed json.RawMessage
	switch {
	case before != nil && before.State == istore.Suggested && before.Why != "" && (after == nil || after.State != before.State):
		proposed, _ = json.Marshal(proposal{before.Why, before.By, before.Search})
	case asked != "":
		proposed, _ = json.Marshal(proposal{asked, "Cost", ""})
	}
	d, err := s.store.data.Decisions().Append(istore.Decision{Act: istore.ActSource, Source: id, Proposed: proposed, Before: plain(before), After: plain(after)})
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("an act on a source could not be logged")
		return 0
	}
	return d.Seq
}
