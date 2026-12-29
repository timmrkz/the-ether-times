package main

import (
	"cmp"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/quality"
	istore "ethertimes/internal/store"
	"ethertimes/internal/timings"
	"ethertimes/updates"
)

// The Performance page: how the app is doing, read back from timings.log
// each time the page asks, see internal/timings and
// docs/decisions/2026-12-25-the-performance-page-reads-the-timings.md. The
// timings hold IDs alone, so what a source and a story are called is added
// here, for the window and nowhere else.

// PerformancePage is what the Performance page shows.
type PerformancePage struct {
	timings.Page
	// Sources are the names of the sources, and Stories the headlines of
	// the stories the runs were for, by their IDs. One that is gone is in
	// neither.
	Sources map[int64]string  `json:"sources"`
	Stories map[string]string `json:"stories"`
	// Lost are the sources no Collect could read for days, the one longest
	// without an answer first, see store.Source.Lost: what is wrong now and the
	// user can do something about.
	Lost []LostSource `json:"lost"`
}

// LostSource is a source no Collect could read for days: when it was last read
// whole, 0 where nobody knows, how many Collects in a row failed on it, and what
// the last of them said.
type LostSource struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Read  int64  `json:"read"`
	Times int    `json:"times"`
	Why   string `json:"why"`
}

// performanceDays are the most days the page looks at, about as long as
// the timings are kept.
const performanceDays = 30

// Performance is the Performance page of the last days days.
func (s *EtherTimes) Performance(days int) (PerformancePage, error) {
	from := s.store.data.Now().AddDate(0, 0, -min(max(days, 1), performanceDays))
	reading := timings.New(theLog.run, from)
	if err := theLog.readTimings(reading.Read); err != nil {
		return PerformancePage{}, err
	}
	page := PerformancePage{Page: reading.Page(), Sources: s.sourceNames(), Lost: s.lostSources()}
	var ids []string
	for _, r := range page.Runs {
		if r.Story != "" && !slices.Contains(ids, r.Story) {
			ids = append(ids, r.Story)
		}
	}
	var err error
	page.Stories, err = s.storyNames(ids, from)
	return page, err
}

// BriefQuality is how good the briefs that went out in the last days days
// are, for the tab Briefs, see internal/quality.
func (s *EtherTimes) BriefQuality(days int) (quality.Page, error) {
	return s.quality.Page(s.store.data, days)
}

// OpenBuildChanges opens on GitHub what one build has that the one before it
// has not, in the browser. The interface names the two by their versions,
// and nothing opens but that page of this repository.
func (s *EtherTimes) OpenBuildChanges(from, build string) error {
	u := updates.ChangesURL(from, build)
	if u == "" {
		return errors.New("one of these builds was made with make and has no commit")
	}
	return s.openWeb(u)
}

// readTimings hands each file of the timings to read, the oldest first,
// unpacked. A file removed or packed by the log in between is passed over.
func (l *appLog) readTimings(read func(io.Reader) error) error {
	for _, path := range l.timings() {
		if err := readUnpacked(path, read); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func readUnpacked(path string, read func(io.Reader) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if !strings.HasSuffix(path, ".gz") {
		return read(f)
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer z.Close()
	return read(z)
}

// sourceNames is what every source is called on Sources, by its ID.
func (s *EtherTimes) sourceNames() map[int64]string {
	names := map[int64]string{}
	s.store.data.Read(func(d *istore.Data) {
		for _, src := range d.Sources {
			names[src.ID] = s.kinds.Title(*src)
		}
	})
	return names
}

// lostSources are the sources no Collect could read for days.
func (s *EtherTimes) lostSources() []LostSource {
	lost, now := []LostSource{}, s.store.data.Now()
	s.store.data.Read(func(d *istore.Data) {
		for _, src := range d.Sources {
			if src.Lost(now) {
				l := LostSource{ID: src.ID, Name: s.kinds.Title(*src), Times: src.Errors, Why: src.Failure()}
				if !src.ReadTo.IsZero() {
					l.Read = src.ReadTo.UnixMilli()
				}
				lost = append(lost, l)
			}
		}
	})
	slices.SortStableFunc(lost, func(a, b LostSource) int { return cmp.Compare(a.Read, b.Read) })
	return lost
}

// storyNames is the headlines of the stories ids, from the briefs of the
// days since from, the newest first. A brief is read whole for it, once
// after it changed, and only while a story has not been found, so the page
// mostly reads none.
func (s *EtherTimes) storyNames(ids []string, from time.Time) (map[string]string, error) {
	names := map[string]string{}
	briefs, err := s.store.data.Briefs()
	if err != nil {
		return nil, err
	}
	briefs = slices.DeleteFunc(briefs, func(id string) bool { return id < istore.DayOf(from) })
	s.headlines.Keep(briefs)
	for _, brief := range slices.Backward(briefs) {
		if len(ids) == 0 {
			break
		}
		of, err := s.headlines.Of(s.store.data, brief, func(b istore.Brief) map[string]string {
			of := make(map[string]string, len(b.Stories))
			for i := range b.Stories {
				of[b.Stories[i].ID] = b.Stories[i].Headline
			}
			return of
		})
		if err != nil {
			return nil, err
		}
		ids = slices.DeleteFunc(ids, func(id string) bool {
			if of[id] != "" {
				names[id] = of[id]
			}
			return of[id] != ""
		})
	}
	return names, nil
}
