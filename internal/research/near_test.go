package research

import (
	"context"
	"errors"
	"slices"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A run ends by picking the pages the drafts read whole, of all that the runs of
// the story read. Where there is nothing to pick them by, those picked before
// stay, and the run goes on.
func TestARunPicksThePagesToWriteFrom(t *testing.T) {
	t.Parallel()
	const before, now = "https://before.example", "https://client0.example/devnet"
	for _, c := range []struct {
		name   string
		near   func(context.Context, []store.ResearchPage) ([]string, error)
		want   string
		failed bool
	}{
		{"the closest", func(_ context.Context, pages []store.ResearchPage) ([]string, error) {
			if !slices.ContainsFunc(pages, func(p store.ResearchPage) bool { return p.Link == now }) {
				t.Errorf("the pages picked from are %+v, without the one this run read", pages)
			}
			return []string{now}, nil
		}, now, false},
		{"nothing to measure by", func(context.Context, []store.ResearchPage) ([]string, error) { return nil, stories.ErrUnmeasured }, before, false},
		{"a model that fails", func(context.Context, []store.ResearchPage) ([]string, error) { return nil, errors.New("gone") }, before, true},
		{"nobody to pick", nil, before, false},
	} {
		s, items, read, m := clients(1)
		s.Research = &store.Research{NewsPages: []string{before}}
		page := read[now]
		page.At = day
		read[now] = page
		var kept []store.ResearchPage
		res, got, err := Run{Model: m.ask, Read: read.read, Near: c.near,
			KeepPages: func(p []store.ResearchPage) { kept = append(kept, p...) },
			Pages:     func() []store.ResearchPage { return kept }}.Research(t.Context(), s, items)
		if err != nil || !slices.Equal(res.NewsPages, []string{c.want}) || got.NearFailed != c.failed {
			t.Errorf("%s: the pages picked are %q, failed %v, %v, want %q", c.name, res.NewsPages, got.NearFailed, err, c.want)
		}
		if !slices.ContainsFunc(kept, func(p store.ResearchPage) bool { return p.Link == now && p.Day.Equal(day) }) {
			t.Errorf("%s: the day of a page read is not kept: %+v", c.name, kept)
		}
	}
	// A page that never names whom the story is of is not among those to pick
	// from, however close it would lie.
	const other = "https://news.example/other"
	pages := []store.ResearchPage{{Link: other, Title: "A theft", Text: "It used malicious coding assignments."}, {Link: "https://news.example/own", Title: "A theft", Text: "Facehawk robbed 1,400 people."}}
	it := store.Item{ID: "a", URL: "https://news.example/theft", Title: "Facehawk theft grows", At: day}
	st := newState(&store.Research{}, store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, nil, nil)
	st.unnamed[other] = []string{"Facehawk"}
	run := Run{Pages: func() []store.ResearchPage { return pages }, Near: func(_ context.Context, pages []store.ResearchPage) ([]string, error) {
		var links []string
		for _, p := range pages {
			links = append(links, p.Link)
		}
		return links, nil
	}}
	if err := run.near(t.Context(), st, &Counts{}); err != nil || !st.res.NewsPicked || !slices.Equal(st.res.NewsPages, []string{"https://news.example/own"}) {
		t.Errorf("the pages picked from are %q, %v", st.res.NewsPages, err)
	}
	// A run stopped as it picks is a stopped run.
	s, items, read, m := clients(1)
	ctx, stop := context.WithCancel(t.Context())
	if _, _, err := (Run{Model: m.ask, Read: read.read, Pages: func() []store.ResearchPage { return nil }, Near: func(context.Context, []store.ResearchPage) ([]string, error) {
		stop()
		return nil, context.Canceled
	}}).Research(ctx, s, items); !errors.Is(err, context.Canceled) {
		t.Errorf("a run stopped as it picked gave %v", err)
	}
}

// A dashboard is a page of numbers of many things and never picked, however
// close: its number reaches the drafts as a finding, and the pages that say what
// it is of would find no place beside three of them.
func TestNoDashboardIsPickedToWriteFrom(t *testing.T) {
	t.Parallel()
	const docs = "https://docs.zksync.example/what-it-is"
	pages := []store.ResearchPage{{Link: "https://defillama.com/chain/zksync-era", Title: "ZKsync Era", Text: "ZKsync Era has $300 million."}, {Link: docs, Title: "ZKsync Era", Text: "ZKsync Era is a rollup."}}
	it := store.Item{ID: "f", Kind: "finding", Title: "Transactions on ZKsync Era up 77 % in a week", At: day}
	st := newState(&store.Research{}, store.Story{ID: "s", Items: []string{"f"}, Headline: it.Title}, []store.Item{it}, nil, nil)
	run := Run{Pages: func() []store.ResearchPage { return pages }, Near: func(_ context.Context, pages []store.ResearchPage) ([]string, error) {
		var links []string
		for _, p := range pages {
			links = append(links, p.Link)
		}
		return links, nil
	}}
	if err := run.near(t.Context(), st, &Counts{}); err != nil || !slices.Equal(st.res.NewsPages, []string{docs}) {
		t.Errorf("the pages picked are %q, %v, want the docs alone", st.res.NewsPages, err)
	}
}

// A run that is stopped before it picked the pages says so, and Write picks them
// from all that was read, though it finds and asks nothing. What there was
// before stays as it was until then.
func TestThePagesOfAStoppedRunArePickedLater(t *testing.T) {
	t.Parallel()
	const before, now = "https://before.example", "https://client0.example/devnet"
	s, items, read, m := clients(1)
	s.Research = &store.Research{NewsPages: []string{before}, NewsPicked: true}
	var kept []store.ResearchPage
	ctx, stop := context.WithCancel(t.Context())
	picks := func(context.Context, []store.ResearchPage) ([]string, error) { return []string{now}, nil }
	run := Run{Read: read.read, Near: picks, KeepPages: func(p []store.ResearchPage) { kept = append(kept, p...) }, Pages: func() []store.ResearchPage { return kept },
		Model: func(ctx context.Context, a stories.Ask) (string, error) {
			if a.Then == makerAsk {
				stop()
				return "", context.Canceled
			}
			return m.ask(ctx, a)
		}}
	res, _, err := run.Research(ctx, s, items)
	if !errors.Is(err, context.Canceled) || res.NewsPicked || !slices.Equal(res.NewsPages, []string{before}) {
		t.Fatalf("a stopped run picked %v and has %q, %v", res.NewsPicked, res.NewsPages, err)
	}
	got, c, err := Run{Near: picks, Pages: run.Pages}.Pick(t.Context(), s, items, res)
	if err != nil || !got.NewsPicked || !slices.Equal(got.NewsPages, []string{now}) || c.Near != 1 || got.Runs != res.Runs || len(got.Facts) != len(res.Facts) {
		t.Errorf("Write has the pages %q, picked %v, %v", got.NewsPages, got.NewsPicked, err)
	}
	if res.NewsPicked {
		t.Error("picking changed the research it was given")
	}
}
