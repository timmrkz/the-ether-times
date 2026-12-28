package lab

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The ways a story is drafted, each letting facts meet in fewer places than the
// one before: all that research found, the pages about the story, one page, and
// one sentence of one page.
const (
	fromResearch  = "As today"
	fromPages     = "The story's own pages"
	fromOnePage   = "One page a draft"
	fromSentences = "One sentence at a time"
)

const (
	// ownPages and closePages are the most pages the story's own items and the
	// other pages about it give.
	ownPages, closePages = 5, 3
	// pageWords is how many words a page needs for a draft of its own.
	pageWords = 15
	// draftsEach is how many drafts the last two ways write.
	draftsEach = 4
)

// pages tries how false statements are kept from being written at all. Write
// reads the facts research took out of many pages, thirty of them side by side,
// and on 27 December 2026 the drafts mixed them up, told those of pages about
// something else, and lacked what the story's own article said. So each story
// is drafted from what Write reads today and in three other ways, all with the
// model and the fact check of Write, and the first three with its prompt. What
// is right and wrong in them is counted afterwards by reading, not by the model,
// which is as sure of a false sentence as of a right one.
var pages = Test{
	Key: "pages", Tab: "False statements",
	Name:  "Which way of writing makes the fewest false statements?",
	Does:  "Writes the drafts of 8 past stories in four ways, from the research and the pages the app kept, and not from your note. Your stories stay as they are, and there is nothing to judge: send the report.",
	Costs: "Costs nothing.", Seconds: 240,
	Says: Words{Told: "Written", Whole: "No pages kept"}, Head: "Pages read",
	Means: "Written is a story with its drafts in all four ways, under the table: from the research as today, from the story's own pages and the three closest to it, each draft from one page alone, and each sentence from one sentence of a page. No pages kept is a story whose pages are gone.",
	Cases: []Case{
		{No: 1, Brief: "2026-12-27", Story: "0e8112d86976a3a0"},
		{No: 2, Brief: "2026-12-27", Story: "de82e1981fcad6c0"},
		{No: 3, Brief: "2026-12-27", Story: "1f2fd8da1f04040b"},
		{No: 4, Brief: "2026-12-25", Story: "36e9674963dcad9f"},
		{No: 5, Brief: "2026-12-24", Story: "e6a13666f03558c8"},
		{No: 6, Brief: "2026-12-27", Story: "bc56abc3dfa95ad4"},
		{No: 7, Brief: "2026-12-27", Story: "95fd06f1f738bd13"},
		{No: 8, Brief: "2026-12-27", Story: "8dd668ca8e64c999"},
	},
	Try: tryPages,
}

func tryPages(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
	// The user's note was written on drafts that went wrong, so with it a story
	// would be tried as no new one is.
	a.Story.Note = ""
	kept, err := l.keptPages(a)
	if err != nil {
		return Outcome{}, err
	}
	own, near, err := l.pagesOf(ctx, a, kept)
	if err != nil {
		return Outcome{}, err
	}
	if len(own)+len(near) == 0 {
		return Outcome{Came: Whole}, nil
	}
	today, err := l.Afresh(ctx, a.Story, a.Items, kept)
	if err != nil {
		return Outcome{}, err
	}
	researched := a.Story
	researched.Research = &today
	all := slices.Concat(own, near)
	alone := slices.DeleteFunc(slices.Clone(all), func(it store.Item) bool { return len(strings.Fields(it.Text)) < pageWords })
	if len(alone) == 0 {
		alone = all
	}
	// each is a draft from each angle, by write, of one page alone.
	each := func(write func(one store.Story, page store.Item, angle int) ([]Written, error)) ([]Written, error) {
		var out []Written
		var none error
		for i := range draftsEach {
			page := alone[i%len(alone)]
			drafts, err := write(from(a.Story, []store.Item{page}), page, i)
			if err != nil && !noDraft(err) {
				return out, err
			}
			if err != nil {
				none = fmt.Errorf("%s: %w", page.URL, err)
			}
			for _, d := range drafts {
				d.From = page.URL
				out = append(out, d)
			}
		}
		return out, none
	}
	o := Outcome{Came: Told, Said: fmt.Sprintf("%d of its own, %d close to it", len(own), len(near))}
	for _, w := range []struct {
		name  string
		read  []store.Item
		write func() ([]Written, error)
	}{
		{fromResearch, nil, func() ([]Written, error) { return l.written(ctx, a, researched, a.Items, nil) }},
		{fromPages, all, func() ([]Written, error) { return l.written(ctx, a, from(a.Story, all), all, nil) }},
		{fromOnePage, nil, func() ([]Written, error) {
			return each(func(one store.Story, page store.Item, angle int) ([]Written, error) {
				return l.written(ctx, a, one, []store.Item{page}, stories.Angles[angle:angle+1])
			})
		}},
		{fromSentences, nil, func() ([]Written, error) {
			taken := map[string][]string{}
			return each(func(one store.Story, page store.Item, angle int) ([]Written, error) {
				d, picked, err := l.Sentences(ctx, one, page, stories.Angles[angle], taken[page.ID])
				if err != nil {
					return nil, err
				}
				taken[page.ID] = append(taken[page.ID], picked[1:]...)
				w := writtenOf(d)
				w.Picked = picked
				return []Written{w}, nil
			})
		}},
	} {
		began := l.Store.Now()
		drafts, err := w.write()
		way := Way{Name: w.name, Drafts: drafts, Ms: l.Store.Now().Sub(began).Milliseconds()}
		for _, it := range w.read {
			way.Read = append(way.Read, it.URL)
		}
		if err != nil {
			way.Why = err.Error()
		}
		o.Ways = append(o.Ways, way)
		// A way that finds no draft is an answer about it. A model that is gone
		// is none.
		if err != nil && !noDraft(err) {
			return o, err
		}
	}
	return o, nil
}

// noDraft says err is the model's answers not fitting or a page that says
// nothing, and not work that went wrong.
func noDraft(err error) bool {
	return errors.Is(err, stories.ErrNoFit) || errors.Is(err, stories.ErrNothingSaid)
}

// from is s told from items alone: no research beside them, and no number the
// app has of Ethereum's share.
func from(s store.Story, items []store.Item) store.Story {
	s.Research, s.Share, s.Main, s.Beside, s.Items = nil, nil, "", nil, nil
	for _, it := range items {
		s.Items = append(s.Items, it.ID)
	}
	return s
}

// written is a round of drafts of s, as a told it, see stories.Editor.Trial.
func (l *Lab) written(ctx context.Context, a Asked, s store.Story, items []store.Item, angles []stories.Angle) ([]Written, error) {
	drafts, err := l.Draft(ctx, a.Brief, s, items, a.Day, angles)
	var out []Written
	for _, d := range drafts {
		out = append(out, writtenOf(d))
	}
	return out, err
}

func writtenOf(d store.Draft) Written {
	return Written{Headline: d.Headline, Blurb: d.Blurb, Red: d.Unstated}
}

// pagesOf is what the story of a says itself, each item with the whole of its
// page where research kept it, and the pages about the story among the others
// research kept, the closest first. Our own earlier briefs are none: they held
// the news before this one, and what they say is told already.
func (l *Lab) pagesOf(ctx context.Context, a Asked, kept []store.ResearchPage) (own, near []store.Item, err error) {
	linked := map[string]bool{}
	for _, it := range a.Items {
		if !slices.Contains(a.Story.Told(), it.ID) || it.Kind == "finding" {
			continue
		}
		link := store.PageLink(it.URL)
		linked[link] = true
		if len(own) == ownPages {
			continue
		}
		if i := slices.IndexFunc(kept, func(p store.ResearchPage) bool { return p.Link == link }); i >= 0 && len(kept[i].Text) > len(it.Text) {
			it.Kind, it.Title, it.Text, it.Linked = stories.PageKind, kept[i].Title, kept[i].Text, nil
		}
		if strings.TrimSpace(it.Title+it.Text) != "" {
			own = append(own, it)
		}
	}
	var texts []string
	kept = slices.DeleteFunc(slices.Clone(kept), func(p store.ResearchPage) bool {
		return linked[p.Link] || !strings.HasPrefix(p.Link, "https://") || len(strings.Fields(p.Text)) < pageWords
	})
	for _, p := range kept {
		texts = append(texts, p.Title+"\n"+p.Text)
	}
	if len(kept) == 0 {
		return own, nil, nil
	}
	closes, err := stories.Close(ctx, l.Embed, a.Items, a.Story, texts)
	if err != nil {
		return nil, nil, err
	}
	order := make([]int, len(kept))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int { return cmp.Compare(closes[j], closes[i]) })
	for _, i := range order {
		if closes[i] < stories.CloseFrom || len(near) == closePages {
			break
		}
		near = append(near, store.Item{ID: fmt.Sprintf("page-%d", i), Kind: stories.PageKind, URL: kept[i].Link, Title: kept[i].Title, Text: kept[i].Text})
	}
	return own, near, nil
}

// keptPages is every page research kept for the story of a, in its brief and in
// those it came from, each once, as it was read last. A story carried on leaves
// the pages of its first days where they were read.
func (l *Lab) keptPages(a Asked) ([]store.ResearchPage, error) {
	briefs, err := l.Store.Briefs()
	if err != nil {
		return nil, err
	}
	var out []store.ResearchPage
	for _, brief := range slices.Backward(briefs) {
		for _, p := range l.Store.Pages(brief, a.Story.ID) {
			if !slices.ContainsFunc(out, func(had store.ResearchPage) bool { return had.Link == p.Link }) {
				out = append(out, p)
			}
		}
	}
	return out, nil
}
