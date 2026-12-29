package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// asksHeard is a model that keeps what it is asked, but for the judge's asks,
// which read the new story of a source taken out, and holds the first ask of
// the kind holds says, telling held, until its work is ended.
type asksHeard struct {
	mu    sync.Mutex
	since []string
	holds string
	held  chan struct{}
	once  sync.Once
}

func (m *asksHeard) ask(ctx context.Context, a stories.Ask) (string, error) {
	m.mu.Lock()
	if a.Name != "the judgement of a story" {
		m.since = append(m.since, a.User)
	}
	m.mu.Unlock()
	hold := false
	if m.holds != "" && strings.Contains(a.Schema, m.holds) {
		m.once.Do(func() { hold = true })
	}
	if hold {
		close(m.held)
		<-ctx.Done()
		return "", ctx.Err()
	}
	if strings.Contains(a.Schema, `"line"`) {
		if strings.Contains(a.User, "fee floor") {
			return `{"facts":[{"line":1,"answers":[1]}],"links":[{"n":1,"for":[2]}],"note":"the change itself"}`, nil
		}
		return `{"facts":[],"links":[],"note":"nothing"}`, nil
	}
	return standInModel(ctx, a)
}

// from forgets what was asked before.
func (m *asksHeard) from() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.since = nil
}

// name says how many of the asks since from name word, of how many.
func (m *asksHeard) name(word string) (naming, all int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.since {
		if strings.Contains(a, word) {
			naming++
		}
	}
	return naming, len(m.since)
}

const firstPage, nextPage = "https://github.com/example/rollup/pull/7", "https://github.com/example/rollup/pull/8"

// toldFromFirst gives the story id drafts of its first source alone, which links
// firstPage, and says what that source says.
func toldFromFirst(t *testing.T, s *EtherTimes, brief, id, item string) string {
	t.Helper()
	words := ""
	if err := s.store.data.UpdateBrief(brief, func(b *istore.Brief) error {
		at := slices.IndexFunc(b.Items, func(it istore.Item) bool { return it.ID == item })
		b.Items[at].Links, words = []string{firstPage}, b.Items[at].Title
		for i := range b.Stories {
			if b.Stories[i].ID == id {
				b.Stories[i].Drafts = []istore.Draft{{Headline: "Of the wrong source", Blurb: b.Items[at].Title + " " + b.Items[at].Text}}
				b.Stories[i].Round, b.Stories[i].Picked, b.Stories[i].Research = 0, 0, nil
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return words
}

// A source taken out while Research or a Write works on its story ends what was
// made from it, a page research read of it in a turn before too, and the work
// goes on by itself from the source the story has left. The press answers once
// that is done, and no draft and no fact of the source taken out lands.
func TestWorkBeginsAgainWithoutASourceTakenOut(t *testing.T) {
	for _, c := range []struct {
		name string
		// holds is the ask the first run is held at, "" at the second page.
		holds string
		press func(s *EtherTimes, id string) error
	}{
		{"research on its first page", `"line"`, func(s *EtherTimes, id string) error { _, err := s.Research(id); return err }},
		{"research in its second turn", "", func(s *EtherTimes, id string) error { _, err := s.Research(id); return err }},
		{"a Write", `"drafts"`, func(s *EtherTimes, id string) error { _, err := s.Redraft(id, ""); return err }},
	} {
		s, idle, brief, id, items := twoSourced(t)
		gone := toldFromFirst(t, s, brief, id, items[0])
		m := &asksHeard{holds: c.holds, held: make(chan struct{})}
		s.askModel = m.ask
		s.pages = func(ctx context.Context, link string) (istore.Linked, error) {
			switch link {
			case firstPage:
				return istore.Linked{Title: "Lower the fee floor", Text: "This change lowers the fee floor of the rollup to a tenth of what it was.", Links: []string{nextPage}}, nil
			case nextPage:
				if c.holds == "" {
					close(m.held)
					<-ctx.Done()
					return istore.Linked{}, ctx.Err()
				}
			}
			return istore.Linked{}, errors.New("not found")
		}
		pressed := make(chan error, 1)
		go func() { pressed <- c.press(s, id) }()
		<-m.held
		m.from()
		if _, err := s.Split(id, items[0], review.GroupLeftOut); err != nil {
			t.Fatal(c.name, err)
		}
		if err := <-pressed; err != nil {
			t.Errorf("%s: the press failed: %v", c.name, err)
		}
		s.researchRuns.Wait()
		ended(t, s, idle)
		if n, all := m.name(gone); all == 0 {
			t.Errorf("%s: nothing went on without the source", c.name)
		} else if n > 0 {
			t.Errorf("%s: %d of %d asks still read the source taken out", c.name, n, all)
		}
		if n, _ := m.name("fee floor"); n > 0 {
			t.Errorf("%s: %d asks read the page only the source taken out led to", c.name, n)
		}
		b, err := s.store.data.Brief(brief)
		if err != nil {
			t.Fatal(err)
		}
		st := b.Stories[slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == id })]
		if len(st.Drafts) != 1 || st.Drafts[0].Headline == "Of the wrong source" || len(st.Shown()) != 1 {
			t.Errorf("%s: the drafts are %+v, want those written after", c.name, st.Drafts)
		}
		if found := st.Found(); found != nil && slices.ContainsFunc(found.Facts, func(f istore.Fact) bool { return f.Page == firstPage }) {
			t.Errorf("%s: research kept a fact of the source taken out", c.name)
		}
	}
}

// Undo gives the source back to a story that a Research the user pressed works
// on, and the research begins again from every source, so what lands is of them.
func TestUndoOfASplitGivesResearchItsSourceBack(t *testing.T) {
	s, idle, brief, id, items := twoSourced(t)
	gone := toldFromFirst(t, s, brief, id, items[0])
	first := &asksHeard{holds: `"line"`, held: make(chan struct{})}
	second := &asksHeard{holds: `"drafts"`, held: make(chan struct{})}
	third := &asksHeard{}
	var mu sync.Mutex
	now := first
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		mu.Lock()
		m := now
		mu.Unlock()
		return m.ask(ctx, a)
	}
	turnTo := func(m *asksHeard) {
		mu.Lock()
		defer mu.Unlock()
		now = m
	}
	pressed := make(chan error, 1)
	go func() { _, err := s.Research(id); pressed <- err }()
	<-first.held
	turnTo(second)
	if _, err := s.Split(id, items[0], review.GroupLeftOut); err != nil {
		t.Fatal(err)
	}
	<-second.held
	turnTo(third)
	if _, err := s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	if err := <-pressed; err != nil {
		t.Errorf("the research failed: %v", err)
	}
	s.researchRuns.Wait()
	ended(t, s, idle)
	if n, _ := third.name(gone); n == 0 {
		t.Error("the research went on without the source Undo gave back")
	}
	b, err := s.store.data.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	st := b.Stories[slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == id })]
	if len(st.Items) != 2 || len(st.Drafts) != 2 || s.redrafts.any() {
		t.Errorf("the story has %d sources and %d drafts, work left on it %v, want 2, the draft before and the new one, and none", len(st.Items), len(st.Drafts), s.redrafts.any())
	}
}
