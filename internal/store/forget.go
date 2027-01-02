package store

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// What the app works with every day, each brief with its items, goes back 60 days,
// so it does not grow without end: research searches it and Today reads it. After
// that only the items of the stories in a brief keep their words there. What the
// sources said is among the brief's texts first, see TextsFile. Of a story no brief
// took in goes its headline and what research made of its pages, which can be made
// again. A brief is never taken away, nor are its stories, with their items, their
// drafts, their facts and the pages those are from, whether it went out or not, as the user asked on 2 January 2027: "what should never be deleted
// are the briefs that we generate."

// Forget takes the words of other people out of every brief whose
// window ended before before, but for the stories in it, its Order:
// of every other an item's title, text, author, link, the links in
// it and what they lead to, and the numbers of a finding, and the
// headline, which grouping took from its items' words, see stories.Head,
// and what research found for it, which quotes the pages it read, and the
// pages themselves, see PagesDir. What the items and those pages say is
// kept with the brief's texts first. A story of Tim's own keeps
// its headline, and every story keeps its note and drafts. What is left
// is the app's own count of an item, its ID, so a later collection still
// knows it, and its source, its time, its kind and its place, which the
// counts of a source's life read, see SourceCounts. The newest brief is
// left alone while it has not gone out, since it is the one Today works
// on, and a damaged one always. A brief whose items
// have nothing left to forget is not read, its index says so, see
// briefIndex.Words, so a collection pays for this only once a brief is old.
// What came of the tests of the Laboratory goes too, once it is as old,
// see LabName, and so does a sentence held against a question of any brief once the page
// it is of is as old: memory brings those of 60 days, and they go with their own.
// It gives how many items it emptied, for the app's log.
func (s *Store) Forget(before time.Time) (int, error) {
	old, held, pages, briefed, err := s.toForget(before)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range old {
		if err := s.keepWords(id); err != nil {
			return n, err
		}
	}
	for _, id := range slices.Concat(old, held) {
		err := s.UpdateBrief(id, func(b *Brief) error {
			b.forgetHeld(before)
			if slices.Contains(old, id) {
				n += b.forget()
			}
			return nil
		})
		if err != nil {
			return n, err
		}
	}
	// The pages go after the words, so a folder that cannot be removed
	// keeps no item's words, and is tried again on the next Collect.
	var errs []error
	for _, id := range pages {
		errs = append(errs, s.forgetPages(id, briefed))
	}
	errs = append(errs, s.forgetLab(before))
	return n, errors.Join(errs...)
}

// keepWords keeps what the items of brief say with its texts, but for those
// that are among them, as all are since 2 January 2027.
func (s *Store) keepWords(brief string) error {
	b, err := s.Brief(brief)
	if err != nil {
		return err
	}
	var texts []Text
	for _, it := range b.Items {
		if !it.words() {
			continue
		}
		texts = append(texts, TextsOf(it, time.Time{})...)
		for _, l := range it.Linked {
			if l.Followed {
				texts = append(texts, TextOfPage(l, time.Time{}))
			}
		}
	}
	return s.addMissingTexts(brief, texts)
}

// forgetPages takes the pages in brief of every story but those of briefed away, once
// its texts have what they say.
func (s *Store) forgetPages(brief string, briefed map[string]bool) error {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	var errs []error
	for _, path := range s.otherPages(brief, briefed) {
		var texts []Text
		read := s.readPages(path)
		if len(read) == 0 {
			// It is damaged, and what it says is nowhere else.
			continue
		}
		for _, p := range read {
			// What a brief told is the app's own words, no source.
			if !strings.HasPrefix(p.Link, "http") {
				continue
			}
			p.Uncut = p.Text
			texts = append(texts, TextsOfPages([]ResearchPage{p})...)
		}
		if err := s.addMissingTexts(brief, texts); err != nil {
			return err
		}
		errs = append(errs, s.files.Remove(path))
		s.wrote(brief) // what was made of its pages and kept in memory is made again, see Writes
	}
	return errors.Join(errs...)
}

// briefedStories is every story in a brief, whether it went out or not, and whichever
// brief it was read for, since one queued is in a later one. With the briefs lock held.
func (s *Store) briefedStories(ids []string) (map[string]bool, error) {
	briefed := map[string]bool{}
	for _, id := range ids {
		x, err := s.indexOf(id)
		if err != nil {
			return nil, err
		}
		for _, t := range x.Told {
			briefed[t.Story] = true
		}
	}
	return briefed, nil
}

// toForget is the briefs with words of an item Forget takes out, those
// with a sentence that is only held, and those with pages research read for a story
// no brief took in, which a brief whose items an older build
// emptied, or that holds only stories of Tim's own, may keep though no item
// has words left, and the stories that are in one. None is a damaged one.
func (s *Store) toForget(before time.Time) (words, held, pages []string, briefed map[string]bool, err error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	ids, err := s.everyBrief()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if briefed, err = s.briefedStories(ids); err != nil {
		return nil, nil, nil, nil, err
	}
	newest := true
	for _, id := range slices.Backward(ids) {
		x, err := s.indexOf(id)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if x.Damaged {
			continue
		}
		open := newest && !x.Out
		newest = false
		old := x.To.Before(before) && !open
		if old && x.Words {
			words = append(words, id)
		} else if !x.Held.IsZero() && x.Held.Before(before) {
			held = append(held, id)
		}
		if old && len(s.otherPages(id, briefed)) > 0 {
			pages = append(pages, id)
		}
	}
	return words, held, pages, briefed, nil
}

// briefed is every item of the stories in b, whether it went out or not.
func (b *Brief) briefed() map[string]bool {
	in := map[string]bool{}
	for _, st := range b.Stories {
		if slices.Contains(b.Order, st.ID) {
			for _, id := range st.Items {
				in[id] = true
			}
		}
	}
	return in
}

// Ran is the stories b ran, those in its order, once it went out, and
// none before.
func (b *Brief) Ran() []Story {
	if !b.Out() {
		return nil
	}
	var out []Story
	for _, st := range b.Stories {
		if slices.Contains(b.Order, st.ID) {
			out = append(out, st)
		}
	}
	return out
}

// told says the headline of st is words Forget takes out: one grouping
// took from an item, of a story not in b.
func (b *Brief) told(st Story) bool {
	return st.Headline != "" && !st.Own() && !slices.Contains(b.Order, st.ID)
}

// forget empties the items of no story in b and the headlines of the
// stories not in it, see Forget, and gives how many items it
// emptied.
func (b *Brief) forget() int {
	briefed := b.briefed()
	n := 0
	for i, it := range b.Items {
		if briefed[it.ID] || !it.words() {
			continue
		}
		b.Items[i] = Item{ID: it.ID, Source: it.Source, At: it.At, Kind: it.Kind, Place: it.Place}
		n++
	}
	for i, st := range b.Stories {
		if b.told(st) {
			b.Stories[i].Headline, b.Stories[i].News = "", ""
		}
		if b.researched(st) {
			b.Stories[i].Research = nil
		}
		if found := b.Stories[i].Research; found != nil {
			for j, q := range found.Questions {
				found.Questions[j].Held = slices.DeleteFunc(slices.Clone(q.Held), found.only)
			}
		}
	}
	return n
}

// Forgotten says Forget took the words of the item out, so it has
// nothing to offer again.
func (it Item) Forgotten() bool { return !it.words() }

// words says the item holds anything Forget takes out.
func (it Item) words() bool {
	return it.Title != "" || it.Text != "" || it.Author != "" || it.Name != "" || it.URL != "" || len(it.Links) > 0 || len(it.Linked) > 0 || it.Series != nil
}

// unforgotten says b has an item with words Forget would take out.
func (b *Brief) unforgotten() bool {
	briefed := b.briefed()
	for _, it := range b.Items {
		if !briefed[it.ID] && it.words() {
			return true
		}
	}
	return slices.ContainsFunc(b.Stories, func(st Story) bool {
		return b.told(st) || b.researched(st) || st.Research != nil && slices.ContainsFunc(st.Research.Questions, func(q Question) bool { return slices.ContainsFunc(q.Held, st.Research.only) })
	})
}

// oldestHeld is the day of the oldest sentence of b that is only held, zero for none.
func (b *Brief) oldestHeld() time.Time {
	var oldest time.Time
	for _, st := range b.Stories {
		for _, q := range st.asks() {
			for _, s := range q.Held {
				if !s.Day.IsZero() && (oldest.IsZero() || s.Day.Before(oldest)) && st.Research.only(s) {
					oldest = s.Day
				}
			}
		}
	}
	return oldest
}

// forgetHeld takes those of before before away.
func (b *Brief) forgetHeld(before time.Time) {
	for _, st := range b.Stories {
		for i, q := range st.asks() {
			st.Research.Questions[i].Held = slices.DeleteFunc(slices.Clone(q.Held), func(s Sentence) bool {
				return !s.Day.IsZero() && s.Day.Before(before) && st.Research.only(s)
			})
		}
	}
}

func (st Story) asks() []Question {
	if st.Research == nil {
		return nil
	}
	return st.Research.Questions
}

// only says s was no more than held against a question: no fact of r has it, and it
// may be of a story that is none of the reader's.
func (r *Research) only(s Sentence) bool { return !slices.ContainsFunc(r.Facts, s.In) }

// researched says st keeps what research found, the words of the pages
// it read among it, of a story not in b.
func (b *Brief) researched(st Story) bool {
	return st.Research != nil && !slices.Contains(b.Order, st.ID)
}
