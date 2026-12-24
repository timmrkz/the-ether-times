package main

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/discover"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
)

// SearchesPage is what the Searches page shows, ported from
// Speaker Trail's Searches screen: every search Find sources asks Exa,
// in the order the next run takes them, with the counts over the list,
// and the sites the searches leave out, see discover.Listed and
// docs/decisions/2026-12-12-an-engine-for-primary-sources.md.
type SearchesPage struct {
	Searches []SearchRow `json:"searches"`
	// All is how many searches for sources there are, Added how many found
	// one the user added, and Paused how many are paused.
	All    int `json:"all"`
	Added  int `json:"added"`
	Paused int `json:"paused"`
	// Open is what searching the questions research left open brings.
	Open OpenQuestions `json:"open"`
	// Excluded are the sites left out, in the order they are kept.
	Excluded []ExcludedSite `json:"excluded"`
}

// OpenQuestions is what searching the web for the questions research
// left open brought and cost, week by week, the oldest first and the last
// the seven days up to today, as the user asked on 23 December 2026, see
// store.Data.OpenByWeek. Money is in millionths of a dollar.
type OpenQuestions struct {
	Weeks []OpenWeek `json:"weeks"`
	// Spent is what the searches spent this month, of Budget, their share
	// of Exa's.
	Spent  int64 `json:"spent"`
	Budget int64 `json:"budget"`
	// Few is how many a day are searched while hardly any are answered, 0
	// while enough are, see store.Data.OpenAnswersFew.
	Few int `json:"few"`
}

// OpenWeek is one week of OpenQuestions, its days like 2026-12-24.
type OpenWeek struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Searched int    `json:"searched"`
	Answered int    `json:"answered"`
	Drafted  int    `json:"drafted"`
	Micros   int64  `json:"micros"`
}

// openQuestions is what searching the open questions did by now.
func openQuestions(d *istore.Data, now time.Time) OpenQuestions {
	out := OpenQuestions{Weeks: []OpenWeek{}, Spent: d.OpenSpent(now), Budget: d.OpenBudget(istore.PaidExa)}
	if d.OpenAnswersFew() {
		out.Few = istore.OpenFew
	}
	for _, w := range d.OpenByWeek(now) {
		out.Weeks = append(out.Weeks, OpenWeek(w))
	}
	return out
}

// SearchRow is one search as its row shows it.
type SearchRow struct {
	Key   string `json:"key"`
	Words string `json:"words"`
	// Way is how it came to be, story, like, yours, built or home, and
	// From what it was made from, see store.Search.
	Way  string `json:"way"`
	From string `json:"from"`
	// Next says the next run asks it, and Again that a later run does.
	Next  bool `json:"next"`
	Again bool `json:"again"`
	// Asked is when it was last asked, null before the first time.
	Asked *time.Time `json:"asked"`
	// Pages is how many pages Exa gave it then, and Failed why it failed.
	Pages  int    `json:"pages"`
	Failed string `json:"failed"`
	Paused bool   `json:"paused"`
	// Found is how many sources it suggested, and Added how many of those
	// the user added.
	Found int `json:"found"`
	Added int `json:"added"`
	// Data says research wants a number over time no page gave, see
	// store.Search.Data.
	Data bool `json:"data"`
	// Day is the day in Berlin a question left open was searched, like
	// 2026-12-24, which says its week in OpenQuestions, "" for any other
	// search. Answered says a page the search found answered it, and Told
	// that a draft tells the answer.
	Day      string `json:"day"`
	Answered bool   `json:"answered"`
	Told     bool   `json:"told"`
}

// ExcludedSite is one site the searches leave out, with how many stories
// of the last run had a post that linked to it.
type ExcludedSite struct {
	Site string `json:"site"`
	Left int    `json:"left"`
}

// listed is the Searches page as discover.Finder works it out, an empty
// one when the app has no finder.
func (s *EtherTimes) listed() (discover.Listed, error) {
	if s.searches == nil {
		return discover.Listed{}, nil
	}
	return s.searches()
}

// Searches is the Searches page, see discover.Finder.Searches.
func (s *EtherTimes) Searches() (SearchesPage, error) {
	l, err := s.listed()
	if err != nil {
		return SearchesPage{}, err
	}
	page := SearchesPage{Searches: make([]SearchRow, 0, len(l.Rows)), All: l.All, Added: l.Added, Paused: l.Paused,
		Excluded: make([]ExcludedSite, 0, len(l.Excluded))}
	for _, r := range l.Rows {
		row := SearchRow{Key: r.Key, Words: r.Words, Way: string(r.Way), From: r.From, Next: r.Next, Again: r.Again,
			Pages: r.Pages, Failed: r.Failed, Paused: r.Paused, Found: r.Found, Added: r.Added, Data: r.Data}
		if !r.Asked.IsZero() {
			at := r.Asked
			row.Asked = &at
			if r.Way == istore.SearchGap {
				row.Day, row.Answered, row.Told = istore.DayOf(at), r.Answered, r.Told
			}
		}
		page.Searches = append(page.Searches, row)
	}
	s.store.data.Read(func(d *istore.Data) { page.Open = openQuestions(d, s.store.data.Now()) })
	for _, e := range l.Excluded {
		page.Excluded = append(page.Excluded, ExcludedSite{Site: e.Site, Left: e.Left})
	}
	return page, nil
}

// AddSearch adds a search of the user's, of the words they typed, which
// the next run asks first, and logs it.
func (s *EtherTimes) AddSearch(words string) (SearchRow, error) {
	var added istore.Search
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		added, err = d.AddSearch(words, s.store.data.Now())
		return err
	})
	if err != nil {
		return SearchRow{}, err
	}
	s.logSearch(nil, &added)
	return SearchRow{Key: added.Key, Words: added.Words, Way: string(added.Way)}, nil
}

// PauseSearch pauses the search of key, paused true, or resumes it, and
// logs it. A search the runs have not asked yet is taken as the tab
// lists it, so the pause holds for a story the next run would ask.
func (s *EtherTimes) PauseSearch(key string, paused bool) error {
	target, err := s.listedSearch(key)
	if err != nil {
		return err
	}
	var before, after istore.Search
	err = s.store.data.Update(func(d *istore.Data) (err error) {
		before, after, err = d.PauseSearch(target, paused, s.store.data.Now())
		return err
	})
	if err != nil {
		return err
	}
	s.logSearch(&before, &after)
	return nil
}

// RemoveSearch removes a search of the user's or a built-in one, and
// logs it.
func (s *EtherTimes) RemoveSearch(key string) error {
	target, err := s.listedSearch(key)
	if err != nil {
		return err
	}
	var before istore.Search
	err = s.store.data.Update(func(d *istore.Data) (err error) {
		before, err = d.RemoveSearch(target, s.store.data.Now())
		return err
	})
	if err != nil {
		return err
	}
	s.logSearch(&before, nil)
	return nil
}

// listedSearch is the search of key as the store keeps it, or as the tab
// lists it when the store keeps none yet, a story the next run asks or a
// built-in search.
func (s *EtherTimes) listedSearch(key string) (istore.Search, error) {
	target := istore.Search{Key: key}
	var kept bool
	s.store.data.Read(func(d *istore.Data) { kept = d.Search(key) != nil })
	if kept {
		return target, nil
	}
	l, err := s.listed()
	if err != nil {
		return target, err
	}
	if i := slices.IndexFunc(l.Rows, func(r discover.Row) bool { return r.Key == key }); i >= 0 {
		target = l.Rows[i].Search
	}
	return target, nil
}

// PutBackSearch brings a removed search of the user's back, and logs it
// as the undo of its removal.
func (s *EtherTimes) PutBackSearch(key string) error {
	err := s.store.data.Update(func(d *istore.Data) error {
		_, err := d.PutBackSearch(key)
		return err
	})
	if err != nil {
		return err
	}
	s.undoRemoval(istore.ActSearch, func(before json.RawMessage) bool {
		var x istore.Search
		return json.Unmarshal(before, &x) == nil && x.Key == key
	})
	return nil
}

// errExcluded is a site typed to leave out that is none.
var errExcluded = errors.New("type a site to leave out, like coindesk.com")

// AddExcluded leaves the site typed out of the searches and of a story's
// own links, and gives it as kept, see store.Exclusions.
func (s *EtherTimes) AddExcluded(typed string) (string, error) {
	site, ok := sources.Excluded(typed)
	if !ok {
		return "", errExcluded
	}
	err := s.store.data.Update(func(d *istore.Data) error {
		return d.AddExcluded(site, sources.Retellers)
	})
	if err != nil {
		return "", err
	}
	s.logExcluded("", site)
	return site, nil
}

// RemoveExcluded lets the searches find the site again, logs it, and
// gives where it stood, for PutBackExcluded.
func (s *EtherTimes) RemoveExcluded(site string) (int, error) {
	var at int
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		at, err = d.RemoveExcluded(site, sources.Retellers)
		return err
	})
	if err != nil {
		return 0, err
	}
	s.logExcluded(site, "")
	return at, nil
}

// PutBackExcluded leaves a site out again where it stood, at as
// RemoveExcluded gave it, and logs it as the undo of its removal.
func (s *EtherTimes) PutBackExcluded(site string, at int) error {
	err := s.store.data.Update(func(d *istore.Data) error {
		return d.PutBackExcluded(site, at, sources.Retellers)
	})
	if err != nil {
		return err
	}
	s.undoRemoval(istore.ActExcluded, func(before json.RawMessage) bool {
		var x string
		return json.Unmarshal(before, &x) == nil && x == site
	})
	return nil
}

// undoRemoval logs the undo of the last line of act that removed what
// is, a line with no After whose Before is, the way PutBackSource does.
func (s *EtherTimes) undoRemoval(act string, is func(before json.RawMessage) bool) {
	log := s.store.data.Decisions()
	all, err := log.All()
	if err == nil {
		for i := len(all) - 1; i >= 0; i-- {
			if d := all[i]; d.Act == act && d.After == nil && is(d.Before) {
				_, err = log.Undo(d.Seq, "")
				break
			}
		}
	}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("putting something back could not be logged")
	}
}

// logSearch writes an act on a search in the decision log, the search
// before and after, as the user acted on it: its key, its way, whether
// it is paused or removed, and the words only of one of their own. What
// the model wrote of a story, its opening and its maker, is never in the
// log, see CLAUDE.md's Careful with people.
func (s *EtherTimes) logSearch(before, after *istore.Search) {
	plain := func(x *istore.Search) json.RawMessage {
		if x == nil {
			return nil
		}
		l := istore.Search{Key: x.Key, Way: x.Way, Paused: x.Paused, Removed: x.Removed}
		if x.Way == istore.SearchYours {
			l.Words = x.Words
		}
		b, _ := json.Marshal(l)
		return b
	}
	if _, err := s.store.data.Decisions().Append(istore.Decision{Act: istore.ActSearch, Before: plain(before), After: plain(after)}); err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("an act on a search could not be logged")
	}
}

// logExcluded writes a site left out, after, or let in again, before, in
// the decision log.
func (s *EtherTimes) logExcluded(before, after string) {
	plain := func(site string) json.RawMessage {
		if site == "" {
			return nil
		}
		b, _ := json.Marshal(site)
		return b
	}
	if _, err := s.store.data.Decisions().Append(istore.Decision{Act: istore.ActExcluded, Before: plain(before), After: plain(after)}); err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("a site left out could not be logged")
	}
}
