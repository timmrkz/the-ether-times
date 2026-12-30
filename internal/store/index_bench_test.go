package store

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// BenchmarkTheCountsAfterALaunch is what a Collect reads of the briefs
// before the open one, the first time after the app opens: a month of
// briefs of 570 items, each with the 1,500 letters a post or an article
// often has. Issue 402: every brief was read whole for it.
func BenchmarkTheCountsAfterALaunch(b *testing.B) {
	s, files, c := open(b)
	day := c.now()
	for i := range 30 {
		at := day.Add(time.Duration(i) * 24 * time.Hour)
		br, err := s.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			b.Fatal(err)
		}
		err = s.UpdateBrief(br.ID, func(br *Brief) error {
			for n := range 570 {
				id := fmt.Sprintf("x:%d-%d", i, n)
				br.Items = append(br.Items, Item{ID: id, Source: int64(n % 90), At: at, Kind: "post", Title: "A title of a post", Text: strings.Repeat("a word of it ", 115)})
				if n%3 == 0 {
					br.Stories = append(br.Stories, Story{ID: "s" + id, Items: []string{id}, Score: 1 + n%5, Headline: "A headline of a story"})
				}
			}
			for _, st := range br.Stories[:10] {
				br.Order = append(br.Order, st.ID)
			}
			br.Step = StepSent
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	since := day.Add(-24 * time.Hour)
	counts := func() {
		s, err := Open(files, "/app", c.now)
		if err != nil {
			b.Fatal(err)
		}
		_, err1 := s.Sent()
		_, err2 := s.Bars(since)
		_, err3 := s.PlaceCounts(since)
		_, err4 := s.ItemIDs(since)
		_, _, _, _, err5 := s.toForget(since)
		for _, err := range []error{err1, err2, err3, err4, err5} {
			if err != nil {
				b.Fatal(err)
			}
		}
	}
	counts()
	for b.Loop() {
		counts()
	}
}
