package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rs/zerolog"

	"ethertimes/internal/research"
	"ethertimes/internal/review"
	"ethertimes/internal/sources/data"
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
		Told: func(t research.Turn) {
			theLog.line(zerolog.InfoLevel, "research").Int("turn", t.Turn).Int("pages", t.Pages).Int("dead", t.Dead).Int("failed", t.Failed).
				Int("facts", t.Facts).Int("closed", t.Closed).Bool("explore", t.Explore).Msg("a turn of research ended")
		},
	}
	// A finding is read with what its series says, worked out in Go, so
	// research notes the numbers of a data story and the model writes
	// none of its own. The brief keeps the item as it was.
	for i, it := range items {
		if it.Kind == "finding" && it.Series != nil {
			if told := data.Told(it.Author, *it.Series); told != "" {
				items[i].Text = strings.TrimSpace(it.Text + "\n\n" + told)
			}
		}
	}
	earlier, err := s.earlierStories(brief)
	if err != nil {
		return review.Today{}, err
	}
	run.Earlier = research.Related(context.Background(), e.Embed, story, items, earlier)
	theLog.line(zerolog.InfoLevel, "research").Int("items", len(items)).Bool("again", story.Research != nil).
		Int("earlier_stories", len(earlier)).Int("earlier_related", len(run.Earlier)).Msg("research starts")
	res, c, err := run.Research(context.Background(), story, items)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("research failed")
		if errors.Is(err, research.ErrNoFit) {
			return review.Today{}, errors.New("the language model's answers did not keep to their form. Try Research again")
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
	round, _, took, err := e.Redraft(context.Background(), brief, id, "")
	theLog.line(zerolog.InfoLevel, "research").Int("draft_asks", took.DraftAsks).Int("off_words", took.OffWords).Int("fact_checks", took.FactChecks).Int("fact_check_fails", took.FactCheckFails).Msg("the drafts from the research file ended")
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("the drafts from the research file failed")
		if errors.Is(err, stories.ErrNoFit) {
			return review.Today{}, errors.New("research is kept, but the language model's drafts did not keep to the rules. Press Draft")
		}
		return review.Today{}, err
	}
	return s.acted(s.review.Redrafted(brief, id, round, ""))
}

// earlierBriefs is how many briefs that went out before research reads
// for what they told about a story, about six weeks of them.
const earlierBriefs = 30

// earlierStories is the stories the briefs that went out before brief
// ran, in the words they went out in, the newest brief first.
func (s *EtherTimes) earlierStories(brief string) ([]research.Earlier, error) {
	ids, err := s.store.data.Briefs()
	if err != nil {
		return nil, err
	}
	var out []research.Earlier
	read := 0
	at := slices.Index(ids, brief)
	if at < 0 {
		at = len(ids)
	}
	for i := at - 1; i >= 0 && read < earlierBriefs; i-- {
		b, err := s.store.data.Brief(ids[i])
		if err != nil || !b.Out() {
			continue
		}
		read++
		for _, st := range b.Stories {
			d, ok := st.Chosen()
			if !ok || !slices.Contains(b.Order, st.ID) {
				continue
			}
			out = append(out, research.Earlier{Brief: b.ID, Story: st.ID, Headline: d.Headline, Blurb: d.Blurb, File: stories.ResearchFile(st.Research)})
		}
	}
	return out, nil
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
