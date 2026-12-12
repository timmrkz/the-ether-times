package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
)

// SearchesPage is what the Searches tab of Sources shows, ported from
// Speaker Trail's Searches screen: every search Find sources asks Exa,
// in the order the next run takes them, with the counts over the list,
// and the sites the searches leave out, see
// docs/decisions/2026-12-12-an-engine-for-primary-sources.md.
type SearchesPage struct {
	Searches []SearchRow `json:"searches"`
	// All is how many searches there are, Added how many found a source
	// the user added, and Paused how many are paused.
	All    int `json:"all"`
	Added  int `json:"added"`
	Paused int `json:"paused"`
	// Excluded are the sites left out, in the order the user keeps them.
	Excluded []ExcludedSite `json:"excluded"`
}

// SearchRow is one search as its row shows it.
type SearchRow struct {
	Key   string `json:"key"`
	Words string `json:"words"`
	// Way is how it came to be, story, like or yours, and From what it
	// was made from, see store.Search.
	Way  string `json:"way"`
	From string `json:"from"`
	// Next says the next run asks it.
	Next bool `json:"next"`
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
}

// ExcludedSite is one site the searches leave out, with how many links of
// the stories the last run left out for it.
type ExcludedSite struct {
	Site string `json:"site"`
	Left int    `json:"left"`
}

// Searches is the Searches tab: the searches the next run asks first, in
// its order, then the others by when they were last asked, the newest
// first, then the paused ones.
func (s *EtherTimes) Searches() (SearchesPage, error) {
	var next []istore.Search
	if s.nextSearches != nil {
		var err error
		if next, err = s.nextSearches(); err != nil {
			return SearchesPage{}, err
		}
	}
	page := SearchesPage{Searches: []SearchRow{}, Excluded: []ExcludedSite{}}
	s.store.data.Read(func(d *istore.Data) {
		yields := d.SearchYields()
		row := func(x istore.Search, isNext bool) SearchRow {
			y := yields[x.Key]
			r := SearchRow{Key: x.Key, Words: x.Words, Way: string(x.Way), From: x.From, Next: isNext,
				Pages: x.Pages, Failed: x.Failed, Paused: x.Paused, Found: y.Found, Added: y.Added}
			if at, ok := d.Looked["origin "+x.Key]; ok {
				r.Asked = &at
			}
			return r
		}
		taken := map[string]bool{}
		for _, x := range next {
			if kept := d.Search(x.Key); kept != nil {
				x.Pages, x.Failed = kept.Pages, kept.Failed
			}
			taken[x.Key] = true
			page.Searches = append(page.Searches, row(x, true))
		}
		var rest []SearchRow
		for _, x := range d.Searches {
			if !x.Removed && !taken[x.Key] {
				rest = append(rest, row(*x, false))
			}
		}
		slices.SortStableFunc(rest, func(a, b SearchRow) int {
			if a.Paused != b.Paused {
				if a.Paused {
					return 1
				}
				return -1
			}
			return cmp.Compare(asked(b), asked(a))
		})
		page.Searches = append(page.Searches, rest...)
		for _, r := range page.Searches {
			page.All++
			if r.Added > 0 {
				page.Added++
			}
			if r.Paused {
				page.Paused++
			}
		}
		var left map[string]int
		if d.Found != nil {
			left = d.Found.Left
		}
		for _, site := range sources.Leave(d.Excluded) {
			page.Excluded = append(page.Excluded, ExcludedSite{Site: site, Left: left[site]})
		}
	})
	return page, nil
}

// asked is when a row was last asked, in seconds, 0 for never.
func asked(r SearchRow) int64 {
	if r.Asked == nil {
		return 0
	}
	return r.Asked.Unix()
}

// AddSearch adds a search of the user's, of the words they typed, which
// the next run asks, and logs it.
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
// logs it. A search the next run would ask is kept from now on, so the
// pause holds for it.
func (s *EtherTimes) PauseSearch(key string, paused bool) error {
	target := istore.Search{Key: key}
	var kept bool
	s.store.data.Read(func(d *istore.Data) { kept = d.Search(key) != nil })
	if !kept && s.nextSearches != nil {
		next, err := s.nextSearches()
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(next, func(x istore.Search) bool { return x.Key == key }); i >= 0 {
			target = next[i]
		}
	}
	var before, after istore.Search
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		before, err = d.PauseSearch(target, paused, s.store.data.Now())
		if err == nil {
			after = *d.Search(key)
		}
		return err
	})
	if err != nil {
		return err
	}
	s.logSearch(&before, &after)
	return nil
}

// RemoveSearch removes a search of the user's, and logs it.
func (s *EtherTimes) RemoveSearch(key string) error {
	var before istore.Search
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		before, err = d.RemoveSearch(key)
		return err
	})
	if err != nil {
		return err
	}
	s.logSearch(&before, nil)
	return nil
}

// PutBackSearch brings a removed search of the user's back, and logs it.
func (s *EtherTimes) PutBackSearch(key string) error {
	var after istore.Search
	err := s.store.data.Update(func(d *istore.Data) (err error) {
		after, err = d.PutBackSearch(key)
		return err
	})
	if err != nil {
		return err
	}
	s.logSearch(nil, &after)
	return nil
}

// errExcluded is a site typed to leave out that is none.
var errExcluded = errors.New("type a site to leave out, like coindesk.com")

// AddExcluded leaves the site typed out of the searches and of a story's
// own links, and gives it as kept. The first change keeps the whole list,
// see sources.Leave.
func (s *EtherTimes) AddExcluded(typed string) (string, error) {
	site, ok := sources.Excluded(typed)
	if !ok {
		return "", errExcluded
	}
	err := s.store.data.Update(func(d *istore.Data) error {
		list := slices.Clone(sources.Leave(d.Excluded))
		if slices.Contains(list, site) {
			return fmt.Errorf("%s is left out already", site)
		}
		d.Excluded = append(list, site)
		return nil
	})
	if err != nil {
		return "", err
	}
	s.logExcluded("", site)
	return site, nil
}

// RemoveExcluded lets the searches find the site again, and logs it.
func (s *EtherTimes) RemoveExcluded(site string) error {
	err := s.store.data.Update(func(d *istore.Data) error {
		list := sources.Leave(d.Excluded)
		i := slices.Index(list, site)
		if i < 0 {
			return fmt.Errorf("%s is not left out", site)
		}
		d.Excluded = slices.Delete(slices.Clone(list), i, i+1)
		return nil
	})
	if err != nil {
		return err
	}
	s.logExcluded(site, "")
	return nil
}

// logSearch writes an act on a search in the decision log, the search
// before and after.
func (s *EtherTimes) logSearch(before, after *istore.Search) {
	plain := func(x *istore.Search) json.RawMessage {
		if x == nil {
			return nil
		}
		b, _ := json.Marshal(x)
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
