package discover

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/collect"
	ikeys "ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/exa"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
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
// for each story's words, an error before Exa answers, which costs
// nothing, or an answer that cannot be read, each search Exa answers
// costing 0.7 cents, and the words and windows it was asked, and the
// sites it was told to leave out last.
type exaStandIn struct {
	mu         sync.Mutex
	answers    map[string][]sources.Origin
	fails      map[string]error
	unreadable map[string]bool
	asked      []string
	windows    [][2]time.Time
	left       []string
	// paid, when set, is called as Exa is paid for an answer, before the
	// answer reaches the run.
	paid func(words string)
}

func (e *exaStandIn) origins(ctx context.Context, key string, b sources.Budget, words string, from, to time.Time, leave []string) ([]sources.Origin, error) {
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
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = append(e.asked, words)
	e.windows = append(e.windows, [2]time.Time{from, to})
	e.left = leave
	if err := e.fails[words]; err != nil {
		b.Spend(held, 0)
		return nil, err
	}
	b.Spend(held, held)
	if e.paid != nil {
		e.paid(words)
	}
	if e.unreadable[words] {
		return nil, exa.ErrNotExa
	}
	// A page with no title is given one, so the model has a sentence to
	// quote when it reads it, see fitting.
	got := slices.Clone(e.answers[words])
	for i := range got {
		if got[i].Title == "" && got[i].Text == "" {
			got[i].Title = "The page at " + got[i].Link
		}
	}
	return got, nil
}

// started is the fixture with two more stories in the brief that went
// out, posts on X with no link, so their own links do not tell where
// they started and Exa is asked, a finder that asks e, and a month of
// Exa of budget dollars. The fixture's own stories link to where they
// started, so Exa is not asked about them.
func started(t *testing.T, e *exaStandIn, budget string) (*Finder, *store.Store, string) {
	t.Helper()
	srv, _ := site(t)
	st, _ := fixture(t, srv.URL)
	briefs, err := st.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(briefs[0], func(b *store.Brief) error {
		at := now.Add(-24 * time.Hour)
		for i, headline := range []string{"Blob streaming", "New client"} {
			id := fmt.Sprintf("y%d", i)
			b.Items = append(b.Items, store.Item{ID: id, Source: 3, URL: "https://x.com/Someone/status/" + id, At: at, Kind: "post"})
			b.Stories = append(b.Stories, store.Story{ID: "s" + id, Items: []string{id}, Headline: headline, State: store.StateBrief, Score: 4})
			b.Order = append(b.Order, "s"+id)
		}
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
	f := &Finder{Model: fitting(), Store: st, Kinds: table, Client: srv.Client(), Keys: keyring{ikeys.Exa: "exa-secret"}, Budgets: &collect.Budgets{Store: st}}
	// The sites like those read were asked this month, so these tests
	// see the stories alone. The wider search has a test of its own.
	err = st.Update(func(d *store.Data) error {
		var have []store.Source
		for _, s := range d.Sources {
			have = append(have, *s)
		}
		if d.Looked == nil {
			d.Looked = map[string]time.Time{}
		}
		for _, a := range f.likeAsk(have, nil, nil, nil, nil, now, len(have)) {
			d.Looked[originKey(a.story)] = now
		}
		// The fixture's first story, one post with one link, was asked
		// before, so these tests see the two added.
		d.Looked[originKey("s1")] = now
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, st, srv.URL
}

// A run that has room left after the stories asks Exa for sites like
// the free sources the app reads, one search each, and suggests up to
// MaxLike sites of each answer that the app does not read, said as like
// the source. A source asked takes its turn again 20 briefs later, and an
// X account, a paid kind, is never asked about.
func TestTheRoomLeftGoesToSitesLikeThoseRead(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, blog := started(t, e, "40")
	// The stories are asked first, and answer nothing.
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	// The sites like those read are due again.
	if err := st.Update(func(d *store.Data) error {
		for k := range d.Looked {
			if strings.HasPrefix(k, originKey("like ")) {
				delete(d.Looked, k)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	like := "Ethereum sources that publish first-hand news, like https://ethresear.ch"
	e.answers[like] = []sources.Origin{
		{Link: blog + "/posts/one", At: now.Add(-2 * 24 * time.Hour)},
		{Link: blog + "/posts/two", At: now.Add(-24 * time.Hour)},
		{Link: "https://github.com/like/repo/releases/tag/v1", At: now.Add(-24 * time.Hour)},
	}
	e.asked = nil
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(e.asked, like) || slices.ContainsFunc(e.asked, func(w string) bool { return strings.Contains(w, "x.com") }) {
		t.Errorf("asked %q, want the forum's like and no X account's", e.asked)
	}
	got := suggested(st)
	s, ok := got["github https://github.com/like/repo"]
	if !ok || s.Why != "Like ethresear.ch, which you read" || s.By != ByExa {
		t.Errorf("suggested %v, want the repository like the forum", keys(got))
	}
	if res.End == nil || res.End.Nothing {
		t.Errorf("the run ended %+v, want it had something to ask", res.End)
	}
	// Asked once in 20 briefs: the next run asks nothing again.
	e.asked = nil
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(e.asked) != 0 {
		t.Errorf("the next run asked %q again", e.asked)
	}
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
	for key, why := range map[string]string{
		"feed " + strings.ToLower(blog) + "/feed.xml": "“Blob streaming” started here, in the brief of 9 December",
		"github https://github.com/origin/client":     "“New client” started here, in the brief of 9 December",
	} {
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
	// How many searches the money bought is kept with the end, so the
	// line under Find sources says it.
	if end.Searched != 2 {
		t.Errorf("the run ended with %d searches kept, want 2", end.Searched)
	}
	// The fixture's forum topic is where its story started, read by the
	// app itself, and that is kept with the end.
	if res.Traced < 1 || res.Yours < 1 || end.Traced != res.Traced || end.Yours != res.Yours {
		t.Errorf("traced %d, %d at sources read, kept as %d and %d", res.Traced, res.Yours, end.Traced, end.Yours)
	}
	// Each step it went through is timed and kept, for the next run's
	// rule. The test's clock stands still, so each took nothing.
	if _, exa := end.Took[string(StepExa)]; !exa {
		t.Errorf("the run kept the times %v, want the searches among them", end.Took)
	}
	// The trails behind the wires come first, with none to follow here,
	// then the searches.
	if len(told) < 2 || told[0] != (Progress{Step: StepTrail, Total: MaxTrailPages}) || told[1] != (Progress{Step: StepExa, Done: 0, Total: 2}) {
		t.Errorf("told %v, want the trails, then the searches", told)
	}
	// A story is asked once: the next run searches nothing.
	again, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.asked) != 2 || again.Spent != 0 {
		t.Errorf("the second run asked %q and spent %d", e.asked[2:], again.Spent)
	}
	// It had nothing new to ask, and says so rather than only none found.
	if again.End == nil || !again.End.Nothing || end.Nothing {
		t.Errorf("the second run ended %+v, the first %+v, want only the second with nothing to ask", again.End, end)
	}
}

// A month of Exa with no room left, or no key saved, asks no search:
// the briefs' links are still followed, and nothing is noted as asked,
// so the stories are asked once there is room.
func TestNoRoomOrNoKeyAsksNoSearch(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		budget  string
		keys    keyring
		unasked string
	}{{"no room", "0", keyring{ikeys.Exa: "exa-secret"}, store.SearchSpent}, {"no key", "40", keyring{}, store.NoSearchKey}} {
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
				if strings.HasPrefix(k, "origin ") && !strings.HasPrefix(k, originKey("like ")) && k != originKey("s1") {
					looked++
				}
			}
		})
		if len(e.asked) != 0 || res.Searched != 0 || res.Spent != 0 || looked != 0 || len(res.Suggested) != 3 {
			t.Errorf("%s: asked %q, %+v, %d stories noted: want no search and the briefs' three", c.name, e.asked, res, looked)
		}
		// The run says why, beside Find sources.
		var end *store.FindEnd
		st.Read(func(d *store.Data) { end = d.Found })
		if end == nil || end.Unasked != c.unasked {
			t.Errorf("%s: the run ended %+v, want it to say %q", c.name, end, c.unasked)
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

// items is a reader that gives what each address has, nothing for the
// rest, and how often it was asked.
type items struct {
	mu    sync.Mutex
	has   map[string][]store.Item
	asked []string
}

func (r *items) Read(_ context.Context, req sources.Request) (sources.Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = append(r.asked, req.Source.Address)
	return sources.Result{Items: r.has[req.Source.Address]}, nil
}

// reading is the fixture with the key of GitHub saved and the
// repositories read by r.
func reading(t *testing.T, r *items) (*Finder, *store.Store) {
	t.Helper()
	srv, _ := site(t)
	st, _ := fixture(t, srv.URL)
	table := collect.Readers(srv.Client())
	gh := table[store.KindGitHub]
	gh.Reader = r
	table[store.KindGitHub] = gh
	return &Finder{Model: fitting(), Store: st, Kinds: table, Reading: table, Client: srv.Client(), Keys: keyring{ikeys.GitHub: "gh-secret"}, Budgets: &collect.Budgets{Store: st}}, st
}

// A repository the briefs point at is read once from 90 days back and
// suggested with its newest, and the other repositories of the team of
// one the app reads are not asked for: they were test suites and
// libraries, not news, as Tim chose on 16 December 2026.
func TestARepositoryIsFoundByTheBriefsNotByItsTeam(t *testing.T) {
	t.Parallel()
	r := &items{has: map[string][]store.Item{
		"https://github.com/ethereum/execution-specs": {{ID: "a", Title: "ethereum/execution-specs: v1.2.0", At: now.Add(-2 * 24 * time.Hour)}},
		"https://github.com/newclient/node":           {{ID: "c", Title: "newclient/node: v0.9", At: now.Add(-24 * time.Hour)}},
	}}
	f, st := reading(t, r)
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	got := suggested(st)
	if node := got["github https://github.com/newclient/node"]; node.Newest == nil || node.By != ByBriefs {
		t.Errorf("the briefs' repository is %+v, want it read and found by the briefs", node)
	}
	for k, s := range got {
		if strings.HasPrefix(s.Why, "Same team") || k == "github https://github.com/ethereum/execution-specs" {
			t.Errorf("%s was suggested for its team: %q", k, s.Why)
		}
	}
}

// Stopped while it reads what it found, a run keeps what it read and
// takes back what it noted of the rest, so the next run finds and reads
// it again rather than a month later.
func TestAStopWhileReadingFindsTheRestNextTime(t *testing.T) {
	t.Parallel()
	r := &items{has: map[string][]store.Item{
		"https://github.com/ethereum/execution-specs": {{ID: "a", Title: "Version 1.0.0 is out", At: now.Add(-time.Hour)}},
		"https://github.com/newclient/node":           {{ID: "c", Title: "Version 0.9.0 is out", At: now.Add(-time.Hour)}},
	}}
	f, st := reading(t, r)
	ctx, stop := context.WithCancel(context.Background())
	if _, err := f.Find(ctx, func(p Progress) {
		if p.Step == StepRead && p.Done == 1 {
			stop()
		}
	}); err != nil {
		t.Fatal(err)
	}
	first := len(suggested(st))
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	got := suggested(st)
	for _, want := range []string{"feed", "github https://github.com/newclient/node"} {
		if !slices.ContainsFunc(keys(got), func(k string) bool { return strings.HasPrefix(k, want) }) {
			t.Errorf("%s was not suggested after Continue, got %v", want, keys(got))
		}
	}
	if first >= len(got) {
		t.Errorf("the stopped run suggested %d, the next %d more", first, len(got)-first)
	}
	var end *store.FindEnd
	st.Read(func(d *store.Data) { end = d.Found })
	if end == nil || end.Stopped {
		t.Errorf("the run ended %+v, want it ended whole", end)
	}
}

// seen is a client's way out that keeps every host asked and reaches
// nothing.
type seen struct {
	mu    sync.Mutex
	hosts []string
}

func (s *seen) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hosts = append(s.hosts, r.URL.Host)
	return nil, errors.New("reaches nothing")
}

// A source found is read before the user adds it, from an address in
// other people's posts, so it is read through the finder's own client,
// which reaches only the internet, never through the app's readers.
func TestWhatIsFoundIsReadThroughTheFindersClient(t *testing.T) {
	t.Parallel()
	srv, _ := site(t)
	st, _ := fixture(t, srv.URL)
	// Neither way out reaches anything: the app's readers and the
	// finder's own.
	app, out := &seen{}, &seen{}
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(&http.Client{Transport: app}), Client: &http.Client{Transport: out}, Keys: keyring{ikeys.GitHub: "gh-secret"}}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(out.hosts, "api.github.com") {
		t.Errorf("the finder's client asked %v, want the found repository read through it", out.hosts)
	}
	if len(app.hosts) != 0 {
		t.Errorf("the app's readers asked %v, want nothing", app.hosts)
	}
	// An account on X costs money to read and is suggested unread, so
	// it is the one suggestion.
	if got := suggested(st); len(got) != 1 || got["x https://x.com/newvoice"].Address != "https://x.com/NewVoice" {
		t.Errorf("suggested %v, want only the account on X, since nothing else could be read", keys(got))
	}
}

// A site only Exa named that a run did not get to ask, stopped before
// it, takes back the story it was found for: the next run asks Exa
// again and suggests the site, rather than losing what Exa was paid
// for.
func TestAStopBeforeExasSiteIsAskedAsksTheStoryAgain(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, _ := started(t, e, "40")
	other, _ := site(t)
	e.answers["Blob streaming"] = []sources.Origin{{Link: other.URL + "/posts/started-here", At: now.Add(-3 * 24 * time.Hour)}}
	ctx, stop := context.WithCancel(context.Background())
	if _, err := f.Find(ctx, func(p Progress) {
		if p.Step == StepSites && p.Done == 0 {
			stop()
		}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(strings.Join(e.asked, "|"), "Blob streaming"); n != 2 {
		t.Errorf("asked %q, want the story asked again after the stop", e.asked)
	}
	s, ok := suggested(st)["feed "+strings.ToLower(other.URL)+"/feed.xml"]
	if !ok || s.By != ByExa {
		t.Errorf("the site Exa named is %+v, suggested %v", s, keys(suggested(st)))
	}
}

// A stop by hand that lands after Exa answered, before the run follows
// the pages it gave, leaves the search asked, as a quit does: asked
// again, Exa would be paid twice for the same answer. Its pages go
// unread, and the next run asks Exa nothing for the story.
func TestAStopAsExaAnswersLeavesTheSearchAsked(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, _ := started(t, e, "40")
	other, _ := site(t)
	e.answers["Blob streaming"] = []sources.Origin{{Link: other.URL + "/posts/started-here", At: now.Add(-3 * 24 * time.Hour)}}
	ctx, stop := context.WithCancel(context.Background())
	e.paid = func(words string) {
		if words == "Blob streaming" {
			stop()
		}
	}
	if _, err := f.Find(ctx, nil); err != nil {
		t.Fatal(err)
	}
	e.paid = nil
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(strings.Join(e.asked, "|"), "Blob streaming"); n != 1 {
		t.Errorf("asked %q, want the story asked once", e.asked)
	}
	if s, ok := suggested(st)["feed "+strings.ToLower(other.URL)+"/feed.xml"]; ok {
		t.Errorf("the site of a page never followed is suggested: %+v", s)
	}
}

// What a run notes that no longer counts goes when a run writes: a
// story asked where it started once its brief is past the month the
// briefs are read for, and what an older version noted of a source asked
// for its related, which nothing asks any more. A site asked stays,
// however long ago, since it waits in briefs.
func TestWhatNoLongerCountsIsForgotten(t *testing.T) {
	looked := map[string]time.Time{
		"origin old":    now.Add(-Accepted - time.Hour),
		"origin new":    now.Add(-time.Hour),
		"related old":   now.Add(-90 * 24 * time.Hour),
		"related new":   now.Add(-time.Hour),
		"feed site.org": now.Add(-365 * 24 * time.Hour),
	}
	forget(looked, now)
	var left []string
	for k := range looked {
		left = append(left, k)
	}
	slices.Sort(left)
	if strings.Join(left, "|") != "feed site.org|origin new" {
		t.Errorf("left %v", left)
	}
}

// A site asked whether it is a source is asked again once 20 briefs went
// out since, as the user asked on 12 December 2026, never by the days
// gone: not after 19 briefs, though it was asked a year ago, and after
// 20, all within a day of when it was asked. A kind that never asked it
// asks it at once.
func TestASiteAskedWaitsTwentyBriefsNotDays(t *testing.T) {
	table := collect.Readers(nil)
	site := Site{Site: "blog.example.org", Weight: 99}
	asked := now.Add(-365 * 24 * time.Hour)
	looked := map[string]time.Time{}
	for _, kind := range (kinds{table}).probing() {
		looked[lookedKey(kind, site.Site)] = asked
	}
	var sent []time.Time
	for i := range store.ProbationBriefs {
		sent = append(sent, asked.Add(time.Duration(i+1)*time.Hour))
	}
	if got := (kinds{table}).due([]Site{site}, looked, sent[:store.ProbationBriefs-1], MaxProbes); len(got) != 0 {
		t.Errorf("asked %v a year later after %d briefs, want none before %d", got, store.ProbationBriefs-1, store.ProbationBriefs)
	}
	if got := (kinds{table}).due([]Site{site}, looked, sent, MaxProbes); len(got) != 1 {
		t.Errorf("asked %v after %d briefs within a day, want the site", got, store.ProbationBriefs)
	}
	delete(looked, lookedKey(store.KindFeed, site.Site))
	if !(kinds{table}).dueSite(site, looked, nil) {
		t.Error("a kind that never asked the site waits for briefs")
	}
}

// What Exa found was paid for, so no cap of a run cuts it: every site it
// named is asked, past MaxProbes, and every source it found is read and
// suggested, past MaxRead and MaxNew, however little it is pointed at.
// The next run then has nothing to ask Exa again.
func TestWhatExaFoundIsNeverCutByTheCapsOfARun(t *testing.T) {
	t.Parallel()
	var sites []Site
	for i := range MaxProbes + 3 {
		sites = append(sites, Site{Site: fmt.Sprintf("site%d.example.org", i), Weight: 99})
	}
	for i := range 3 {
		sites = append(sites, Site{Site: fmt.Sprintf("exa%d.example.org", i), Weight: 99, By: ByExa})
	}
	table := collect.Readers(nil)
	due := kinds{table}.due(sites, nil, nil, MaxProbes)
	exa := 0
	for _, s := range due {
		if s.By == ByExa {
			exa++
		}
	}
	if len(due) != MaxProbes+3 || exa != 3 {
		t.Errorf("asked %d sites, %d of them Exa's, want MaxProbes and all 3 of Exa's", len(due), exa)
	}

	r := &items{has: map[string][]store.Item{}}
	f, _ := reading(t, r)
	var found []Candidate
	for i := range MaxRead + 5 {
		address := fmt.Sprintf("https://github.com/briefs/r%d", i)
		r.has[address] = []store.Item{{ID: "a", Title: "Version 1.0.0 is out", At: now.Add(-time.Hour)}}
		found = append(found, Candidate{Source: store.Source{Kind: store.KindGitHub, Address: address}, Weight: 9})
	}
	for i := range 3 {
		address := fmt.Sprintf("https://github.com/exa/r%d", i)
		r.has[address] = []store.Item{{ID: "a", Title: "Version 1.0.0 is out", At: now.Add(-time.Hour)}}
		found = append(found, Candidate{Source: store.Source{Kind: store.KindGitHub, Address: address, By: ByExa}, Weight: 1, noted: []string{"origin " + address}})
	}
	probed := map[string]time.Time{}
	for _, c := range found {
		for _, n := range c.noted {
			probed[n] = now
		}
	}
	m := fitting()()
	keep, _ := f.readFound(context.Background(), &m, found, nil, probed, MaxRead, &Result{}, nil)
	paid := 0
	for _, s := range keep {
		if s.By == ByExa {
			paid++
		}
	}
	if paid != 3 || len(keep) != MaxNew+3 {
		t.Errorf("suggested %d, %d of them Exa's, want MaxNew and all 3 of Exa's", len(keep), paid)
	}
	if len(probed) != 3 {
		t.Errorf("%d of Exa's stories are left to ask again, want none", 3-len(probed))
	}
}

// Of a brief that did not go out, like Today's, every story in the brief
// or in Queued, and every story the judge proposes, is asked
// where it started, the brief's first, so each collection brings stories
// to ask. A story rejected or left out is not asked, nor one asked
// before.
// Of a brief that went out, only the stories it ran.
func TestTodaysStoriesAreAskedTooButNotThoseRejected(t *testing.T) {
	at := now.Add(-time.Hour)
	day := func(id string, link string, ss ...store.Story) store.Brief {
		b := store.Brief{ID: id, Link: link, Window: store.Window{From: at.Add(-24 * time.Hour), To: at}}
		for _, s := range ss {
			b.Items = append(b.Items, store.Item{ID: s.ID, Title: s.ID, At: at})
			s.Items = []string{s.ID}
			b.Stories = append(b.Stories, s)
		}
		return b
	}
	sent := day("2026-12-10", "https://example.org/brief", store.Story{ID: "ran"}, store.Story{ID: "not run"})
	sent.Order = []string{"ran"}
	today := day("2026-12-11", "",
		store.Story{ID: "open", Score: 4},
		store.Story{ID: "queued", State: store.StateQueued},
		store.Story{ID: "picked", State: store.StateBrief, Score: 4},
		store.Story{ID: "rejected", Score: 4, State: store.StateReject},
		store.Story{ID: "left out"},
		store.Story{ID: "asked", Score: 4, State: store.StateQueued})
	today.Order = []string{"picked"}
	looked := map[string]time.Time{originKey("asked"): now}
	var got []string
	for _, a := range toAsk(kept([]store.Brief{sent, today}, now), looked, nil, nil, MaxOrigins) {
		got = append(got, a.words)
		if a.out != (a.brief == sent.ID) {
			t.Errorf("%s is said as out %v", a.words, a.out)
		}
	}
	if want := []string{"picked", "open", "queued", "ran"}; !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
	if why := startedAt(today.ID, "Blob streaming", false); why != "“Blob streaming” started here, in the stories of 11 December" {
		t.Errorf("why %q", why)
	}
}

// Only a free source that proved itself, an active one, is asked for
// sites like it: sites like a source on probation were more news wires,
// as the user's report of 15 December 2026 showed, and so are sites like
// an X account, which is paid.
func TestOnlyAnActiveFreeSourceIsAskedForSitesLikeIt(t *testing.T) {
	t.Parallel()
	f := &Finder{Kinds: collect.Readers(nil)}
	have := []store.Source{
		{ID: 1, Kind: store.KindForum, Address: "https://ethresear.ch", State: store.Active},
		{ID: 2, Kind: store.KindFeed, Address: "https://wire.example.org/feed.xml", State: store.Probation},
		{ID: 3, Kind: store.KindX, Address: "someone", State: store.Active},
		{ID: 4, Kind: store.KindFeed, Address: "https://gone.example.org/feed.xml", State: store.Retired},
	}
	var got []string
	for _, a := range f.likeAsk(have, nil, nil, nil, nil, now, len(have)) {
		got = append(got, a.story)
	}
	if want := []string{"like " + keyOf(store.KindForum, "https://ethresear.ch")}; !slices.Equal(got, want) {
		t.Errorf("asked for sites like %q, want %q", got, want)
	}
}

// A post dated months ahead says nothing of when a site last published:
// it is not the site's newest, it is not among the titles the model
// reads, and a site that gave only such posts is not suggested, as a
// site of notes dated April 2027 was on 16 December 2026. A post a few
// hours ahead, a time zone written wrong, still counts, dated now as
// Collect dates it.
func TestAPostDatedMonthsAheadDoesNotMakeASiteLookAlive(t *testing.T) {
	t.Parallel()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	later := store.Item{ID: "later", Title: "NEAR", At: time.Date(2027, 4, 27, 0, 0, 0, 0, time.UTC)}
	soon := store.Item{ID: "soon", Title: "Lodestar v1.31", At: now.Add(5 * time.Hour)}
	past := store.Item{ID: "past", Title: "Lodestar v1.30", At: now.Add(-3 * 24 * time.Hour)}
	r := &items{has: map[string][]store.Item{
		"https://notes.example.org/index.xml": {later},
		"https://blog.example.org/feed.xml":   {past, later, soon},
	}}
	f := &Finder{Store: st, Reading: collect.Kinds{store.KindFeed: {Reader: r}}}

	newest, titles, _, worth := f.newest(context.Background(), store.Source{Kind: store.KindFeed, Address: "https://notes.example.org/index.xml"})
	if worth || newest != nil || len(titles) != 0 {
		t.Errorf("a site of posts dated months ahead: newest %+v, titles %q, worth %v, want it not worth suggesting", newest, titles, worth)
	}
	newest, titles, _, worth = f.newest(context.Background(), store.Source{Kind: store.KindFeed, Address: "https://blog.example.org/feed.xml"})
	if !worth || newest == nil || newest.Title != "Lodestar v1.31" || !newest.At.Equal(now) || !slices.Equal(titles, []string{"Lodestar v1.31", "Lodestar v1.30"}) {
		t.Errorf("newest %+v, titles %q, worth %v, want the post hours ahead newest, dated now, and the one months ahead left out", newest, titles, worth)
	}
	if len(r.asked) != 2 {
		t.Errorf("read %q, want each site read once", r.asked)
	}
}

// A run reads MaxRead sources found and stops, however many of them the
// model leaves out: it reads none more to make up for them, and the
// next run reads the rest, as the user asked on 16 December 2026.
func TestARunReadsNoMoreSitesForThoseLeftOut(t *testing.T) {
	t.Parallel()
	r := &items{has: map[string][]store.Item{}}
	f, _ := reading(t, r)
	var found []Candidate
	for i := range MaxRead + 5 {
		address := fmt.Sprintf("https://github.com/briefs/r%d", i)
		r.has[address] = []store.Item{{ID: "a", Title: "Notes on restaking", At: now.Add(-time.Hour)}}
		found = append(found, Candidate{Source: store.Source{Kind: store.KindGitHub, Address: address}, Weight: 9, noted: []string{"origin " + address}})
	}
	probed := map[string]time.Time{}
	for _, c := range found {
		probed[c.noted[0]] = now
	}
	notes := &modelStandIn{verdicts: map[string]stories.Verdict{}, firstHand: true, notNews: true}
	var m stories.Model = notes.ask
	res := &Result{}
	keep, reached := f.readFound(context.Background(), &m, found, nil, probed, MaxRead, res, nil)
	if len(res.LeftOut) != 10 || !slices.Equal(res.LeftOut[0].Failed, []string{"news"}) {
		t.Errorf("left out %+v, want the 10 read, each for news", res.LeftOut)
	}
	if len(keep) != 0 {
		t.Errorf("suggested %d sites the model read as no news", len(keep))
	}
	if len(r.asked) != 10 || reached != 10 {
		t.Errorf("read %d sites and reached %d, want 10, none more for those left out", len(r.asked), reached)
	}
	if len(probed) != 10 {
		t.Errorf("%d sites are noted as asked, want the 10 read, the 5 unread left for the next run", len(probed))
	}
}

// A source found that gave nothing recent, only posts dated months
// ahead, is left out as quiet, and the log says so.
func TestAQuietSourceIsLeftOutAsQuiet(t *testing.T) {
	t.Parallel()
	r := &items{has: map[string][]store.Item{
		"https://github.com/briefs/later": {{ID: "a", Title: "NEAR", At: time.Date(2027, 4, 27, 0, 0, 0, 0, time.UTC)}},
	}}
	f, _ := reading(t, r)
	found := []Candidate{{Source: store.Source{Kind: store.KindGitHub, Address: "https://github.com/briefs/later"}, Weight: 9}}
	m := fitting()()
	res := &Result{}
	keep, _ := f.readFound(context.Background(), &m, found, nil, map[string]time.Time{}, MaxRead, res, nil)
	if len(keep) != 0 || len(res.LeftOut) != 1 || !slices.Equal(res.LeftOut[0].Failed, []string{Quiet}) {
		t.Errorf("kept %v, left out %+v, want it left out as quiet", keep, res.LeftOut)
	}
}

// A source found whose posts lead to the pages a source the app reads
// gave already is a copy, left out, as a feed of the Ethereum
// Foundation's blog at another address was suggested on 19 December
// 2026, issue 313. Only a page of the source that gave it counts: a
// first-hand site whose pages an Exa search found, or a post linked, is
// suggested. One that carries a post the app read among its own is
// suggested, and so is one whose posts are all older than the briefs.
func TestACopyOfASourceTheAppReadsIsLeftOut(t *testing.T) {
	t.Parallel()
	post := func(id, link string, age time.Duration) store.Item {
		return store.Item{ID: id, Title: "Notes on restaking, part " + id, URL: link, At: now.Add(-age)}
	}
	day := 24 * time.Hour
	briefs := []store.Brief{{Items: []store.Item{
		{ID: "feed:1", Source: 8, Title: "Notes on restaking, part 1", URL: "https://blog.ethereum.org/en/2026/12/18/fusaka-update/"},
		{ID: "feed:2", Source: 8, Title: "Notes on restaking, part 2", URL: "https://blog.ethereum.org/en/2026/12/15/esp-allocation"},
		{ID: "feed:3", Source: 8, Title: "Notes on restaking, part 3", URL: "https://blog.ethereum.org/en/2026/12/10/devcon"},
		// Pages an Exa search found, and a post linking a site's page:
		// none is a page of the source that carried it.
		{ID: "exa:1", Source: 9, URL: "https://small.example.org/first-hand-1"},
		{ID: "exa:2", Source: 9, URL: "https://small.example.org/first-hand-2"},
		{ID: "feed:4", Source: 8, URL: "https://small.example.org/first-hand-3"},
	}}}
	have := []store.Source{
		{ID: 8, Kind: store.KindFeed, Address: "https://blog.ethereum.org/feed.xml"},
		{ID: 9, Kind: store.KindExa, Address: "Restaking research"},
	}
	r := &items{has: map[string][]store.Item{
		// Another address of the same posts, one of them new since.
		"https://github.com/linkcast/eth-blog": {
			post("1", "https://www.blog.ethereum.org/en/2026/12/18/fusaka-update", day),
			post("2", "https://blog.ethereum.org/en/2026/12/15/esp-allocation", 4*day),
			post("3", "https://blog.ethereum.org/en/2026/12/10/devcon", 9*day),
			post("4", "https://blog.ethereum.org/en/2026/12/19/new", time.Hour),
		},
		// A first-hand site whose pages an Exa search found.
		"https://github.com/small/site": {
			post("10", "https://small.example.org/first-hand-1", day),
			post("11", "https://small.example.org/first-hand-2", 2*day),
			post("12", "https://small.example.org/first-hand-3", 3*day),
		},
		// A team's own posts, and one that links the blog.
		"https://github.com/team/notes": {
			post("5", "https://team.example.org/a", day),
			post("6", "https://team.example.org/b", 2*day),
			post("7", "https://blog.ethereum.org/en/2026/12/18/fusaka-update", 3*day),
		},
		// The same blog's posts, but older than any brief.
		"https://github.com/old/archive": {
			post("8", "https://blog.ethereum.org/en/2026/12/18/fusaka-update", 40*day),
			post("9", "https://blog.ethereum.org/en/2026/12/15/esp-allocation", 45*day),
		},
	}}
	f, _ := reading(t, r)
	var found []Candidate
	for _, a := range []string{"https://github.com/linkcast/eth-blog", "https://github.com/small/site", "https://github.com/team/notes", "https://github.com/old/archive"} {
		found = append(found, Candidate{Source: store.Source{Kind: store.KindGitHub, Address: a}, Weight: 9})
	}
	m := fitting()()
	res := &Result{}
	keep, _ := f.readFound(context.Background(), &m, found, readPosts(briefs, have), map[string]time.Time{}, MaxRead, res, nil)
	var kept []string
	for _, k := range keep {
		kept = append(kept, k.Address)
	}
	slices.Sort(kept)
	if want := []string{"https://github.com/old/archive", "https://github.com/small/site", "https://github.com/team/notes"}; !slices.Equal(kept, want) {
		t.Errorf("suggested %q, want %q", kept, want)
	}
	var left []string
	for _, l := range res.LeftOut {
		if slices.Equal(l.Failed, []string{Copy}) {
			left = append(left, l.Source.Address)
		}
	}
	slices.Sort(left)
	if want := []string{"https://github.com/linkcast/eth-blog"}; len(res.LeftOut) != 1 || !slices.Equal(left, want) {
		t.Errorf("left out %+v, want the copy, as a copy", res.LeftOut)
	}
}

// A search Exa answered is written as asked the moment it is answered,
// with what it gave for Searches, so a run the app quits in, which never
// reaches its end, pays for none of its searches again. One whose answer
// could not be read is asked too, since Exa was paid for it, and
// Searches says why it failed. Issue 219.
func TestASearchExaAnsweredIsNeverPaidForAgain(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}, unreadable: map[string]bool{"New client": true}}
	f, st, _ := started(t, e, "40")
	// What the store holds once the first search is answered and before
	// the second is asked, which is what a quit then leaves.
	var looked map[string]time.Time
	var kept map[string]store.Search
	_, err := f.Find(context.Background(), func(p Progress) {
		if p.Step == StepExa && p.Done == 1 {
			st.Read(func(d *store.Data) { looked = maps.Clone(d.Looked) })
			kept = keptSearches(st)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(e.asked, "|") != "Blob streaming|New client" {
		t.Fatalf("asked %q, want both stories", e.asked)
	}
	if _, ok := looked[originKey("sy0")]; !ok {
		t.Errorf("a quit after the first search left it unasked: %v", looked)
	}
	if s, ok := kept["sy0"]; !ok || s.Failed != "" {
		t.Errorf("a quit after the first search left Searches with %+v", kept)
	}
	if s := keptSearches(st)["sy1"]; s.Failed != exa.ErrNotExa.Error() || s.Pages != 0 {
		t.Errorf("the unreadable search is kept as %+v, want why it failed", s)
	}
	e.asked = nil
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(e.asked) != 0 {
		t.Errorf("the next run asked %q again, which Exa was paid for", e.asked)
	}
	var spent int64
	st.Read(func(d *store.Data) { spent = d.SpentIn(store.PaidExa, now) })
	if spent != 14_000 {
		t.Errorf("the month spent %d, want two searches of 0.7 cents", spent)
	}
}

// What readPosts costs a run of Find sources: a month of briefs of 1000
// items each, every item a page of its own source's site.
func BenchmarkReadPosts(b *testing.B) {
	var have []store.Source
	for i := range 50 {
		have = append(have, store.Source{ID: int64(i), Kind: store.KindFeed, Address: fmt.Sprintf("https://site%d.example.org/feed.xml", i)})
	}
	var briefs []store.Brief
	for d := range 30 {
		var br store.Brief
		for i := range 1000 {
			br.Items = append(br.Items, store.Item{Source: int64(i % 50), URL: fmt.Sprintf("https://site%d.example.org/en/2026/12/%d/post-%d", i%50, d, i)})
		}
		briefs = append(briefs, br)
	}
	for b.Loop() {
		readPosts(briefs, have)
	}
}
