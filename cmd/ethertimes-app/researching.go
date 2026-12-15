package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/research"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Research researches a story, as Tim asked on its pane, and then drafts
// it from what research found, his act, which Z takes back like a
// redraft. Like Draft, it takes a story from Queued or Rejected into the
// brief the moment it is pressed, and its button says it works
// meanwhile, minutes on his Mac. What it found stays on the story, so
// Research again goes on from there. His note is read before every turn,
// so a note he writes while it runs steers it, see research.Run.Note.
func (s *EtherTimes) Research(id string) (review.Today, error) {
	brief, err := s.open()
	if err != nil {
		return review.Today{}, err
	}
	if brief == "" {
		return review.Today{}, errors.New("there is no brief yet")
	}
	e := s.editor()
	if e.Model == nil {
		return review.Today{}, errors.New("research needs the language model. Download it in Settings")
	}
	done := s.redrafts.begin(brief, id)
	defer done()
	moved, err := s.review.DraftTakesIn(brief, id)
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("an act on a story could not be kept")
		return review.Today{}, err
	}
	if moved {
		s.storiesChanged()
	}
	// One research at a time: they share the one model, so two at once
	// each wait behind the other's asks and both end late. A run waiting
	// its turn shows the rule's waiting strokes, and the story is read
	// once its turn comes, with what changed meanwhile.
	waited := time.Now()
	defer s.researchTurn.take()()
	tell := func(f float64) { researchEvent.to(s.tell, Researching{Brief: brief, Story: id, Fraction: f}) }
	tell(0)
	story, items, err := s.storyOf(brief, id)
	if err != nil {
		return review.Today{}, err
	}
	var questions string
	s.store.data.Read(func(d *istore.Data) { questions = d.Text(istore.ResearchQuestions) })
	run := research.Run{
		Model:     e.Model,
		Read:      s.readPage,
		Questions: research.Questions(questions),
		Note: func() string {
			now, _, err := s.storyOf(brief, id)
			if err != nil {
				return story.Note
			}
			return now.Note
		},
		// The rule fills by the pages read, out of the most the run may
		// read, up to researchShare, and the drafts fill the rest.
		Progress: func(read, most int) { tell(researchShare * float64(read) / float64(most)) },
		Told: func(t research.Turn) {
			theLog.line(zerolog.InfoLevel, "research").Int("turn", t.Turn).Int("pages", t.Pages).Int("dead", t.Dead).Int("failed", t.Failed).
				Int("facts", t.Facts).Int("closed", t.Closed).Bool("explore", t.Explore).Msg("a turn of research ended")
		},
	}
	earlier, err := s.earlierStories(brief)
	if err != nil {
		return review.Today{}, err
	}
	run.Earlier = research.Related(context.Background(), e.Embed, story, items, earlier)
	theLog.line(zerolog.InfoLevel, "research").Int("items", len(items)).Bool("again", story.Found() != nil).Int64("waited_ms", time.Since(waited).Milliseconds()).
		Int("earlier_stories", len(earlier)).Int("earlier_related", len(run.Earlier)).Msg("research starts")
	res, c, err := run.Research(context.Background(), story, items)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Int("turns", c.Turns).Msg("research failed")
		// What the whole turns before found is kept, so Research again
		// goes on from there.
		if c.Turns > 0 {
			if _, kept := s.acted(s.review.Researched(brief, id, res)); kept != nil {
				return review.Today{}, kept
			}
		}
		if errors.Is(err, research.ErrNoFit) {
			return review.Today{}, errors.New("the language model's answers did not keep to their form. What research found so far is kept. Try Research again")
		}
		return review.Today{}, err
	}
	open := 0
	for _, q := range res.Questions {
		if q.State == istore.QuestionOpen {
			open++
		}
	}
	theLog.line(zerolog.InfoLevel, "research").Int("turns", c.Turns).Int("pages", c.Pages).Int("dead", c.Dead).Int("failed", c.Failed).
		Int("facts_added", c.Facts).Int("facts", len(res.Facts)).Int("closed", c.Closed).Int("open", open).Int("frontier", len(res.Frontier)).
		Str("stopped", c.Stopped).Msg("research ended")
	if _, err := s.acted(s.review.Researched(brief, id, res)); err != nil {
		return review.Today{}, err
	}
	tell(researchShare)
	round, _, took, err := e.Redraft(context.Background(), brief, id, "")
	theLog.line(zerolog.InfoLevel, "research").Int("draft_asks", took.DraftAsks).Int("off_words", took.OffWords).Int("fact_checks", took.FactChecks).Int("fact_check_fails", took.FactCheckFails).Msg("the drafts from the research file ended")
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("the drafts from the research file failed")
		if errors.Is(err, stories.ErrNoFit) {
			return review.Today{}, errors.New("research is kept, but the language model's drafts did not keep to the rules. Press Draft")
		}
		return review.Today{}, err
	}
	tell(1)
	return s.acted(s.review.ResearchDrafted(brief, id, round))
}

// turn lets one piece of work run at a time, the rest waiting theirs.
type turn struct {
	mu sync.Mutex
	// waits hears a piece of work that found the turn taken, before it
	// waits, so a test knows it waits.
	waits func()
}

// take waits for the turn and gives what hands it on.
func (t *turn) take() func() {
	if !t.mu.TryLock() {
		if t.waits != nil {
			t.waits()
		}
		t.mu.Lock()
	}
	return t.mu.Unlock
}

// Researching is how far the research of a story has come, from 0 to 1,
// what its button's rule shows.
type Researching struct {
	Brief    string  `json:"brief"`
	Story    string  `json:"story"`
	Fraction float64 `json:"fraction"`
}

// researchShare is the part of the rule research fills, the drafts
// after it the rest: a run of 16 pages reads for about 3 minutes and
// drafts for about 40 s, by the times in the log of 15 December 2026.
const researchShare = 0.8

// earlierStories is the stories the briefs that went out before brief
// ran, see research.EarlierFrom, each brief read from disk only as it is
// reached.
func (s *EtherTimes) earlierStories(brief string) ([]research.Earlier, error) {
	ids, err := s.store.data.Briefs()
	if err != nil {
		return nil, err
	}
	at := slices.Index(ids, brief)
	if at < 0 {
		at = len(ids)
	}
	return research.EarlierFrom(func(yield func(istore.Brief) bool) {
		for i := at - 1; i >= 0; i-- {
			b, err := s.store.data.Brief(ids[i])
			if err != nil {
				continue
			}
			if !yield(b) {
				return
			}
		}
	}), nil
}

// storyOf is the story id of brief and its items.
func (s *EtherTimes) storyOf(brief, id string) (istore.Story, []istore.Item, error) {
	b, err := s.store.data.Brief(brief)
	if err != nil {
		return istore.Story{}, nil, err
	}
	i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == id })
	if i < 0 {
		return istore.Story{}, nil, fmt.Errorf("%s: the brief has no such story", id)
	}
	st := b.Stories[i]
	var items []istore.Item
	for _, it := range b.Items {
		if slices.Contains(st.Items, it.ID) {
			items = append(items, it)
		}
	}
	return st, items, nil
}

// readPage reads a page for research through the page reader every link
// of the app is read through, its links with it.
func (s *EtherTimes) readPage(ctx context.Context, link string) (research.Page, error) {
	l, err := s.pages(ctx, link)
	if err != nil {
		return research.Page{}, err
	}
	return research.Page{Link: link, Title: l.Title, Text: l.Text, Links: l.Links}, nil
}
