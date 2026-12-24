package store

import (
	"errors"
	"slices"
	"time"

	"github.com/spf13/afero"
)

// Posts are public, but their authors are people, so the words of an
// item are kept 60 days from its collection, and after that only an
// item a brief ran keeps them, see CLAUDE.md's Careful with people.

// Forget takes the words of other people out of every brief whose
// window ended before before, but for the items of the stories a brief
// that went out ran: an item's title, text, author, link, the links in
// it and what they lead to, and the numbers of a finding, and the
// headline of a story it did not run, which grouping took from its
// items' words, see stories.Head, and what research found for
// a story it did not run, which quotes the pages it read, and the pages
// research read, see PagesDir. A story of
// Tim's own keeps
// its headline, and every story keeps its note and drafts. What is left
// is the app's own count of it, its ID, so a later collection still
// knows it, and its source, its time, its kind and its place, which the
// counts of a source's life read, see SourceCounts. The newest brief is
// left alone while it has not gone out, since it is the one Today works
// on. A brief that was set aside loses all that is in its file. A brief whose items have nothing left to forget is not read, its
// index says so, see briefIndex.Words, so a collection pays for this only once a brief
// is old. It gives how many items it emptied, for the app's log.
func (s *Store) Forget(before time.Time) (int, error) {
	old, pages, aside, err := s.toForget(before)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range old {
		err := s.UpdateBrief(id, func(b *Brief) error {
			n += b.forget()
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
		errs = append(errs, s.forgetPages(id))
	}
	for _, id := range aside {
		errs = append(errs, s.forgetAside(id))
	}
	return n, errors.Join(errs...)
}

// forgetPages takes the pages research read for brief away.
func (s *Store) forgetPages(brief string) error {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.removePages(brief)
}

// toForget is the briefs with words of an item Forget takes out, those
// with pages research read, which a brief whose items an older build
// emptied, or that holds only stories of Tim's own, may keep though no item
// has words left, and those set aside whose file still holds what was in
// it, see DamagedFile.
func (s *Store) toForget(before time.Time) (words, pages, aside []string, err error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	ids, err := s.everyBrief()
	if err != nil {
		return nil, nil, nil, err
	}
	newest := true
	for _, id := range slices.Backward(ids) {
		x, err := s.indexOf(id)
		if err != nil {
			return nil, nil, nil, err
		}
		if x.Damaged {
			if size, _, err := s.isAside(id); x.To.Before(before) && err == nil && size > 0 {
				aside = append(aside, id)
			}
			continue
		}
		open := newest && !x.Out
		newest = false
		if !x.To.Before(before) || open {
			continue
		}
		if x.Words {
			words = append(words, id)
		}
		if dir, err := s.pagesDir(id); err == nil {
			if has, _ := afero.DirExists(s.files, dir); has {
				pages = append(pages, id)
			}
		}
	}
	return words, pages, aside, nil
}

// ran is the items of the stories b ran, see Brief.Ran.
func (b *Brief) ran() map[string]bool {
	ran := map[string]bool{}
	for _, st := range b.Ran() {
		for _, id := range st.Told() {
			ran[id] = true
		}
	}
	return ran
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
// took from an item, of a story b did not run.
func (b *Brief) told(st Story) bool {
	return st.Headline != "" && !st.Own() && !(b.Out() && slices.Contains(b.Order, st.ID))
}

// forget empties the items of b it did not run and the headlines of its
// stories it did not run, see Forget, and gives how many items it
// emptied.
func (b *Brief) forget() int {
	ran := b.ran()
	n := 0
	for i, it := range b.Items {
		if ran[it.ID] || !it.words() {
			continue
		}
		b.Items[i] = Item{ID: it.ID, Source: it.Source, At: it.At, Kind: it.Kind, Place: it.Place}
		n++
	}
	for i, st := range b.Stories {
		if b.told(st) {
			b.Stories[i].Headline = ""
		}
		if b.researched(st) {
			b.Stories[i].Research = nil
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
	ran := b.ran()
	for _, it := range b.Items {
		if !ran[it.ID] && it.words() {
			return true
		}
	}
	return slices.ContainsFunc(b.Stories, func(st Story) bool { return b.told(st) || b.researched(st) })
}

// researched says st keeps what research found, the words of the pages
// it read among it, of a story b did not run.
func (b *Brief) researched(st Story) bool {
	return st.Research != nil && !(b.Out() && slices.Contains(b.Order, st.ID))
}
