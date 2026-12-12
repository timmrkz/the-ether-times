package discover

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/collect"
	ikeys "ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// keyring has the keys it was given.
type keyring map[ikeys.Kind]string

func (k keyring) Get(kind ikeys.Kind) (string, error) {
	if v, ok := k[kind]; ok {
		return v, nil
	}
	return "", ikeys.ErrNoKey
}

// exaStandIn is Exa as a run asks it where a story started: an answer
// for each story's words, each search costing 0.7 cents, and the words
// and windows it was asked.
type exaStandIn struct {
	mu      sync.Mutex
	answers map[string][]sources.Origin
	asked   []string
	windows [][2]time.Time
}

func (e *exaStandIn) origins(ctx context.Context, key string, b sources.Budget, words string, from, to time.Time) ([]sources.Origin, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if key != "exa-secret" {
		return nil, errors.New("no key")
	}
	held := b.Hold(7_000)
	if held < 7_000 {
		b.Spend(held, 0)
		return nil, store.ErrOverBudget
	}
	b.Spend(held, held)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = append(e.asked, words)
	e.windows = append(e.windows, [2]time.Time{from, to})
	return e.answers[words], nil
}

// started is the fixture with headlines on the stories of the brief that
// went out, a finder that asks e where they started, and a month of Exa
// of budget dollars.
func started(t *testing.T, e *exaStandIn, budget string) (*Finder, *store.Store, string) {
	t.Helper()
	srv, _ := site(t)
	st, _ := fixture(t, srv.URL)
	briefs, err := st.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(briefs[0], func(b *store.Brief) error {
		b.Stories[0].Headline = "Blob streaming"
		b.Stories[1].Headline = "New client"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(d *store.Data) error { return d.SetSetting(store.ExaBudget, []byte(budget), now) }); err != nil {
		t.Fatal(err)
	}
	table := collect.Readers(srv.Client())
	exa := table[store.KindExa]
	exa.Origins = e.origins
	table[store.KindExa] = exa
	f := &Finder{Store: st, Kinds: table, Client: srv.Client(), Keys: keyring{ikeys.Exa: "exa-secret"}, Budgets: &collect.Budgets{Store: st}}
	return f, st, srv.URL
}

// Each story of a brief that went out is asked where it started, from
// three days before its first item to a day after. The earliest page's
// site is asked what it is and suggested as found by Exa, ahead of the
// briefs' own links to it, and a repository is suggested as it is. A
// story that started at a source the app reads suggests nothing. What
// the searches cost is kept with how the run ended.
func TestWhereAStoryStartedIsSuggested(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, blog := started(t, e, "40")
	e.answers["Blob streaming"] = []sources.Origin{
		{Link: blog + "/posts/started-here", At: now.Add(-3 * 24 * time.Hour)},
		{Link: "https://later.example.org/retold", At: now.Add(-2 * 24 * time.Hour)},
	}
	e.answers["New client"] = []sources.Origin{{Link: "https://github.com/origin/client/releases/tag/v1.0.0", At: now.Add(-2 * 24 * time.Hour)}}
	var told []Progress
	res, err := f.Find(context.Background(), func(p Progress) { told = append(told, p) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(e.asked, "|") != "Blob streaming|New client" {
		t.Errorf("asked %q, want each story of the brief in its order", e.asked)
	}
	first := now.Add(-24 * time.Hour)
	if w := e.windows[0]; !w[0].Equal(first.Add(-3*24*time.Hour)) || !w[1].Equal(first.Add(24*time.Hour)) {
		t.Errorf("window %v, want three days before the first item to a day after", w)
	}
	got := suggested(st)
	why := "Where a story of the brief of 9 December started"
	for _, key := range []string{"feed " + strings.ToLower(blog) + "/feed.xml", "github https://github.com/origin/client"} {
		s, ok := got[key]
		if !ok {
			t.Errorf("%s was not suggested, got %v", key, keys(got))
			continue
		}
		if s.By != ByExa || s.Why != why {
			t.Errorf("%s: found by %q, why %q", key, s.By, s.Why)
		}
	}
	if s := got["github https://github.com/newclient/node"]; s.By != ByBriefs {
		t.Errorf("the briefs' repository is found by %q", s.By)
	}
	if res.Searched != 2 || res.Spent != 14_000 {
		t.Errorf("result %+v, want two searches of 0.7 cents", res)
	}
	var end *store.FindEnd
	var spent int64
	st.Read(func(d *store.Data) { end, spent = d.Found, d.SpentIn(store.PaidExa, now) })
	if end == nil || end.Spent != 14_000 || spent != 14_000 {
		t.Errorf("the run ended %+v with the month at %d, want 14000 kept in both", end, spent)
	}
	if told[0] != (Progress{Step: StepExa, Done: 0, Total: 2}) {
		t.Errorf("told %v, want the searches first", told)
	}
	// A story is asked once: the next run searches nothing.
	again, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.asked) != 2 || again.Spent != 0 {
		t.Errorf("the second run asked %q and spent %d", e.asked[2:], again.Spent)
	}
}

// A month of Exa with no room left, or no key saved, asks no search:
// the briefs' links are still followed, and nothing is noted as asked,
// so the stories are asked once there is room.
func TestNoRoomOrNoKeyAsksNoSearch(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		budget string
		keys   keyring
	}{{"no room", "0", keyring{ikeys.Exa: "exa-secret"}}, {"no key", "40", keyring{}}} {
		e := &exaStandIn{}
		f, st, _ := started(t, e, c.budget)
		f.Keys = c.keys
		res, err := f.Find(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var looked int
		st.Read(func(d *store.Data) {
			for k := range d.Looked {
				if strings.HasPrefix(k, "origin ") {
					looked++
				}
			}
		})
		if len(e.asked) != 0 || res.Searched != 0 || res.Spent != 0 || looked != 0 || len(res.Suggested) != 2 {
			t.Errorf("%s: asked %q, %+v, %d stories noted: want no search and the briefs' two", c.name, e.asked, res, looked)
		}
	}
}

// Stopped while it searched, a run keeps what it found and notes only
// the stories it asked, so Continue asks the rest.
func TestAStopWhileSearchingAsksTheRestNextTime(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, _, _ := started(t, e, "40")
	ctx, stop := context.WithCancel(context.Background())
	_, err := f.Find(ctx, func(p Progress) {
		if p.Step == StepExa && p.Done == 1 {
			stop()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(e.asked) != 1 {
		t.Fatalf("asked %q before the stop, want one", e.asked)
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if strings.Join(e.asked, "|") != "Blob streaming|New client" {
		t.Errorf("asked %q, want the second story asked by the next run", e.asked)
	}
}

// What a story is asked about: the wording that went out, then its
// headline, then its first item's title.
func TestAStoryIsAskedAboutInTheWordsThatWentOut(t *testing.T) {
	first := store.Item{ID: "i", Title: "Client v2.3 released"}
	st := &store.Story{}
	if got := wordsOf(st, first); got != "Client v2.3 released" {
		t.Errorf("words %q", got)
	}
	st.Headline = "Client v2.3"
	if got := wordsOf(st, first); got != "Client v2.3" {
		t.Errorf("words %q", got)
	}
	st.Drafts = []store.Draft{{Headline: "Client ships", Blurb: "What changes for node operators."}}
	if got := wordsOf(st, first); got != "Client ships. What changes for node operators." {
		t.Errorf("words %q, want the chosen draft's headline and blurb", got)
	}
}
