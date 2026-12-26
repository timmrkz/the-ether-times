package main

import (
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
}

// TimedRun is one run, step by step.
type TimedRun struct {
	Steps   []timings.Step   `json:"steps"`
	Sources map[int64]string `json:"sources"`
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
	page := PerformancePage{Page: reading.Page(), Sources: s.sourceNames()}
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
// are, for the tab Briefs, see internal/quality. What is usual is said over
// the most days the page looks at, whichever are shown. Each brief is read
// whole for it once after it changed.
func (s *EtherTimes) BriefQuality(days int) (quality.Page, error) {
	srcs := map[int64]istore.Source{}
	s.store.data.Read(func(d *istore.Data) {
		for _, src := range d.Sources {
			srcs[src.ID] = *src
		}
	})
	all, err := s.store.data.BriefDays()
	if err != nil {
		return quality.Page{}, err
	}
	all = slices.DeleteFunc(all, func(b istore.BriefDay) bool { return !b.Out })
	now := s.store.data.Now()
	// first is where the briefs of the last days days start.
	first := func(days int) int {
		from := istore.DayOf(now.AddDate(0, 0, -days))
		at := slices.IndexFunc(all, func(b istore.BriefDay) bool { return istore.DayOf(b.Day) >= from })
		if at < 0 {
			return len(all)
		}
		return at
	}
	shown := len(all) - first(min(max(days, 1), performanceDays))
	all = all[max(0, first(performanceDays)-quality.Recent):]
	ids := make([]string, len(all))
	briefs := make([]quality.Brief, 0, len(all))
	for i, b := range all {
		ids[i] = b.ID
		counted, err := s.briefsCounted.Of(s.store.data, b.ID, func(b istore.Brief) quality.Brief {
			return quality.Of(&b, func(source int64) bool { return srcs[source].Kind == istore.KindBookmarks })
		})
		if err != nil {
			return quality.Page{}, err
		}
		briefs = append(briefs, counted)
	}
	s.briefsCounted.Keep(ids)
	return quality.PageOf(briefs, srcs, shown), nil
}

// TimedRun is the run named key, one of PerformancePage's, step by step.
// began is when it began, which its steps are told from.
func (s *EtherTimes) TimedRun(key string, began int64) (TimedRun, error) {
	run := TimedRun{Steps: []timings.Step{}, Sources: s.sourceNames()}
	err := theLog.readTimings(func(r io.Reader) error {
		steps, err := timings.Steps(r, key, time.UnixMilli(began))
		run.Steps = append(run.Steps, steps...)
		return err
	})
	return run, err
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
