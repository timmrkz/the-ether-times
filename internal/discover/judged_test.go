package discover

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// modelStandIn is the local model as a run of Find sources asks it: the
// opening of each story by a word of its posts, a verdict on each page
// by its address, quoting its title, and one verdict on every site,
// quoting its first title. It keeps what it was asked, by question.
type modelStandIn struct {
	mu        sync.Mutex
	openings  map[string]string
	verdicts  map[string]stories.Verdict
	firstHand bool
	// homes are the pages that are their maker's own site, by address.
	homes map[string]bool
	err   error
	asked []string
}

func (m *modelStandIn) ask(_ context.Context, a stories.Ask) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return "", m.err
	}
	answer := func(v any) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	}
	switch {
	case strings.Contains(a.Schema, `"opening"`):
		m.asked = append(m.asked, "opening")
		for word, lines := range m.openings {
			if strings.Contains(a.User, word) {
				return answer(map[string]string{"maker": "the team", "kind": "blog post", "opening": lines})
			}
		}
		return answer(map[string]string{"maker": "", "kind": "blog post", "opening": ""})
	case strings.Contains(a.Schema, `"verdict"`):
		link := line(a.User, "Address: ")
		m.asked = append(m.asked, "page "+link)
		return answer(map[string]string{"verdict": string(m.verdicts[link]), "by": "the Newclient team", "sentence": line(a.User, "Title: ")})
	case strings.Contains(a.Schema, `"own"`):
		link := line(a.User, "Address: ")
		m.asked = append(m.asked, "home "+link)
		return answer(map[string]any{"sentence": line(a.User, "Title: "), "own": m.homes[link]})
	default:
		m.asked = append(m.asked, "site")
		return answer(map[string]any{"firsthand": m.firstHand, "ethereum": true, "shows": line(a.User, "- ")})
	}
}

// line is what follows the first line of text that starts with prefix.
func line(text, prefix string) string {
	for l := range strings.Lines(text) {
		if rest, ok := strings.CutPrefix(l, prefix); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// judging is the fixture of started, with words in the two stories'
// posts for the model to read, and a finder that asks m.
func judging(t *testing.T, e *exaStandIn, m *modelStandIn) (*Finder, *store.Store, string) {
	t.Helper()
	f, st, blog := started(t, e, "40")
	briefs, err := st.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(briefs[0], func(b *store.Brief) error {
		for i := range b.Items {
			switch b.Items[i].ID {
			case "y0":
				b.Items[i].Text = "Blob streaming is live"
			case "y1":
				b.Items[i].Text = "A new client is out"
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if m != nil {
		f.Model = func() stories.Model { return m.ask }
	}
	// The comparison ran before, so these tests see the runs after it.
	// It has tests of its own, see comparing.
	if err := st.Update(func(d *store.Data) error { d.Compared = now.Add(-time.Hour); return nil }); err != nil {
		t.Fatal(err)
	}
	return f, st, blog
}

// comparing is judging before the comparison ran: the model's opening
// of the first story finds the blog's post, its headline a release, and
// both searches of the second find the release, see compareAsk.
func comparing(t *testing.T, firstHand bool) (*Finder, *store.Store, *exaStandIn, *modelStandIn, string) {
	t.Helper()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{
		openings:  map[string]string{"Blob streaming": "Today we turn on blob streaming in our node.", "new client": "Version 1.0.0 of our client is out."},
		verdicts:  map[string]stories.Verdict{},
		firstHand: firstHand,
	}
	f, st, blog := judging(t, e, m)
	if err := st.Update(func(d *store.Data) error { d.Compared = time.Time{}; return nil }); err != nil {
		t.Fatal(err)
	}
	origin, release := blog+"/posts/started-here", "https://github.com/origin/client/releases/tag/v1.0.0"
	m.verdicts[origin], m.verdicts[release] = stories.Origin, stories.Origin
	e.answers["Today we turn on blob streaming in our node."] = []sources.Origin{{Link: origin, Title: "Our node ships blob streaming", At: now.Add(-2 * 24 * time.Hour)}}
	e.answers["Blob streaming"] = []sources.Origin{{Link: release, Title: "Version 1.0.0 of the client", At: now.Add(-3 * 24 * time.Hour)}}
	e.answers["Version 1.0.0 of our client is out."] = []sources.Origin{{Link: release, Title: "Version 1.0.0 of the client", At: now.Add(-2 * 24 * time.Hour)}}
	return f, st, e, m, blog
}

// compared is the suggestions of a run by which search of the
// comparison found them, the blog's feed as "blog" and the release's
// repository as "release".
func compared(st *store.Store, blog string) map[string]string {
	out := map[string]string{}
	for k, s := range suggested(st) {
		switch {
		case k == "feed "+strings.ToLower(blog)+"/feed.xml":
			out["blog"] = s.Compared
		case k == "github https://github.com/origin/client":
			out["release"] = s.Compared
		}
	}
	return out
}

// The first run with the model asks each story both ways, with the
// opening the model wrote and with the headline as before, says under
// each suggestion which search found it, and counts the stories. It runs
// once: the next run asks as every run does.
func TestTheFirstRunWithTheModelAsksEachStoryBothWaysOnce(t *testing.T) {
	t.Parallel()
	f, st, e, _, blog := comparing(t, true)
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Today we turn on blob streaming in our node.", "Blob streaming", "Version 1.0.0 of our client is out.", "New client"}
	if !slices.Equal(e.asked, want) {
		t.Errorf("Exa was asked %q, want each story by its opening, then by its headline", e.asked)
	}
	if got := compared(st, blog); got["blog"] != store.CompareModel || got["release"] != store.CompareBoth {
		t.Errorf("suggested %v, want the blog found by the model's search and the release by both", got)
	}
	if res.End == nil || res.End.Compared != 2 || res.End.Searched != 4 {
		t.Errorf("the run ended %+v, want 2 stories compared in 4 searches", res.End)
	}
	var c *store.Comparison
	st.Read(func(d *store.Data) { c = d.Comparison() })
	if c == nil || c.Model.Found != 2 || c.Headline.Found != 1 {
		t.Errorf("the comparison stands %+v, want 2 found by the model's search and 1 by the headline's", c)
	}
	// The stories were asked, so a run with new ones would ask them
	// once, the opening alone.
	if err := st.Update(func(d *store.Data) error {
		for k := range d.Looked {
			if strings.HasPrefix(k, originKey("sy")) {
				delete(d.Looked, k)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.asked = nil
	if res, err = f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.asked, []string{want[0], want[2]}) || res.End.Compared != 0 {
		t.Errorf("the next run asked %q and ended %+v, want each story once, by its opening", e.asked, res.End)
	}
}

// The headline's search of the comparison suggests as Find sources did
// before the model, its sites unread by the model: a site both searches
// found that the model reads as not first-hand is suggested by the
// headline's alone.
func TestTheHeadlinesSearchSuggestsAsBeforeTheModel(t *testing.T) {
	t.Parallel()
	f, st, e, _, blog := comparing(t, false)
	e.answers["Blob streaming"] = e.answers["Today we turn on blob streaming in our node."]
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if got := compared(st, blog); got["blog"] != store.CompareHeadline {
		t.Errorf("suggested %v, want the blog by the headline's search alone", got)
	}
}

// With the model a story is searched with the opening of the page that
// would have told it first, the pages Exa gives are read earliest first
// until one is where the story started, and a retelling that came
// earlier is passed over. The why says who wrote it.
func TestTheModelWritesTheSearchAndPicksThePageWhereTheStoryStarted(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{
		openings:  map[string]string{"Blob streaming": "Today we turn on blob streaming in our node.", "new client": "Version 1.0.0 of our client is out."},
		verdicts:  map[string]stories.Verdict{},
		firstHand: true,
	}
	f, st, blog := judging(t, e, m)
	retold, origin := "https://news.example.org/blobs", blog+"/posts/started-here"
	e.answers["Today we turn on blob streaming in our node."] = []sources.Origin{
		{Link: retold, Title: "Blob streaming goes live, reports say", At: now.Add(-3 * 24 * time.Hour)},
		{Link: origin, Title: "Our node ships blob streaming", At: now.Add(-2 * 24 * time.Hour)},
	}
	m.verdicts[retold], m.verdicts[origin] = stories.Retelling, stories.Origin
	release := "https://github.com/origin/client/releases/tag/v1.0.0"
	e.answers["Version 1.0.0 of our client is out."] = []sources.Origin{{Link: release, Title: "Version 1.0.0 of the client", At: now.Add(-2 * 24 * time.Hour)}}
	m.verdicts[release] = stories.Origin
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.asked, []string{"Today we turn on blob streaming in our node.", "Version 1.0.0 of our client is out."}) {
		t.Errorf("Exa was asked %q, want the openings the model wrote", e.asked)
	}
	if i, j := slices.Index(m.asked, "page "+retold), slices.Index(m.asked, "page "+origin); i < 0 || j < i {
		t.Errorf("the model was asked %q, want the earlier retelling read before the origin", m.asked)
	}
	got := suggested(st)
	feed := got["feed "+strings.ToLower(blog)+"/feed.xml"]
	if feed.Why != "“Blob streaming” started here, in the brief of 9 December, by the Newclient team" {
		t.Errorf("the blog was suggested as %q, got %v", feed.Why, keys(got))
	}
	if !slices.Contains(m.asked, "site") {
		t.Errorf("the model was asked %q, want the blog judged by its titles before it was suggested", m.asked)
	}
	if res.End == nil || res.End.Unjudged || len(res.Failed) != 0 {
		t.Errorf("the run ended %+v, failed %v, want it judged", res.End, res.Failed)
	}
}

// A page the model reads as a retelling is never where a story started,
// even with nothing better in Exa's answer, and a site it reads as not
// first-hand is not suggested.
func TestARetellingOrASiteNotFirstHandIsNotSuggested(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{openings: map[string]string{"Blob streaming": "We stream blobs."}, verdicts: map[string]stories.Verdict{}}
	f, st, blog := judging(t, e, m)
	page := blog + "/posts/retold"
	e.answers["We stream blobs."] = []sources.Origin{{Link: page, Title: "Our node ships blob streaming", At: now.Add(-2 * 24 * time.Hour)}}
	m.verdicts[page] = stories.Retelling
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	for k, s := range suggested(st) {
		if s.By == ByExa {
			t.Errorf("%s was suggested as where a story started, from a retelling", k)
		}
	}
	// The blog is still pointed at by the brief's own links: read, its
	// titles say it is not first-hand, so it is left out.
	if _, ok := suggested(st)["feed "+strings.ToLower(blog)+"/feed.xml"]; ok {
		t.Error("a site the model read as not first-hand was suggested")
	}
}

// With no model the run asks as it did before, the story's headline and
// the earliest page, and says so with how it ended.
func TestWithNoModelARunAsksAsBeforeAndSaysSo(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, blog := judging(t, e, nil)
	f.Model = func() stories.Model { return nil }
	e.answers["Blob streaming"] = []sources.Origin{{Link: blog + "/posts/started-here", At: now.Add(-3 * 24 * time.Hour)}}
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.asked, []string{"Blob streaming", "New client"}) {
		t.Errorf("asked %q, want the headlines", e.asked)
	}
	if _, ok := suggested(st)["feed "+strings.ToLower(blog)+"/feed.xml"]; !ok || res.End == nil || !res.End.Unjudged {
		t.Errorf("the run ended %+v, want the earliest page suggested and the run unjudged", res.End)
	}
}

// A model that fails, not an answer that does not fit, is named once
// with how the run ended, and the run asks the rest as it would with
// none, so the searches Exa was paid for still suggest.
func TestAModelThatFailsIsNamedOnceAndTheRunGoesOnWithout(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{err: errors.New("llama-server is not running")}
	f, st, blog := judging(t, e, m)
	e.answers["Blob streaming"] = []sources.Origin{{Link: blog + "/posts/started-here", At: now.Add(-3 * 24 * time.Hour)}}
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.asked, []string{"Blob streaming", "New client"}) || !slices.Equal(res.Failed, []string{ByModel}) {
		t.Errorf("asked %q, failed %v, want the headlines and the model named once", e.asked, res.Failed)
	}
	if _, ok := suggested(st)["feed "+strings.ToLower(blog)+"/feed.xml"]; !ok {
		t.Errorf("suggested %v, want the earliest page's site as before", keys(suggested(st)))
	}
}

// With the model the wider search asks with the opening of a page
// another maker like a source would publish, written from the titles
// that source gave, not with a description of sources, which finds
// lists of them.
func TestTheWiderSearchAsksWithAnOpeningWrittenFromASourcesTitles(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{openings: map[string]string{"- Sharding blobs, a proposal\n": "We propose a new way to shard blobs."}, verdicts: map[string]stories.Verdict{}}
	f, st, _ := judging(t, e, m)
	briefs, err := st.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(briefs[0], func(b *store.Brief) error {
		for i := range b.Items {
			if b.Items[i].ID == "f1" {
				b.Items[i].Title = "Sharding blobs, a proposal"
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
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
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(e.asked, "We propose a new way to shard blobs.") {
		t.Errorf("Exa was asked %q, want the forum's wider search in the opening the model wrote", e.asked)
	}
}

// A comparison the model left is no comparison: each story is asked
// once, as with no model, nothing says it was found by a search of the
// comparison, and the next run asks it again.
func TestAComparisonTheModelLeftCountsNothingAndIsAskedAgain(t *testing.T) {
	t.Parallel()
	f, st, e, m, blog := comparing(t, true)
	m.err = errors.New("llama-server is not running")
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.asked, []string{"Blob streaming", "New client"}) {
		t.Errorf("Exa was asked %q, want each headline once", e.asked)
	}
	for k, c := range compared(st, blog) {
		if c != "" {
			t.Errorf("%s is counted as found by the %s search of a comparison the model left", k, c)
		}
	}
	var ran time.Time
	st.Read(func(d *store.Data) { ran = d.Compared })
	if !ran.IsZero() || res.End == nil || res.End.Compared != 0 {
		t.Errorf("the comparison ran at %v, the run ended %+v, want it left for the next run", ran, res.End)
	}
}

// A run stopped while the model answers ends as stopped, and does not
// say the model failed.
func TestARunStoppedWhileTheModelAnswersDoesNotBlameTheModel(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	ctx, stop := context.WithCancel(context.Background())
	m := &modelStandIn{openings: map[string]string{}, verdicts: map[string]stories.Verdict{}}
	f, _, _ := judging(t, e, m)
	f.Model = func() stories.Model {
		return func(context.Context, stories.Ask) (string, error) {
			stop()
			return "", ctx.Err()
		}
	}
	res, err := f.Find(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.End == nil || !res.End.Stopped || slices.Contains(res.Failed, ByModel) {
		t.Errorf("the run ended %+v, failed %v, want it stopped and the model not named", res.End, res.Failed)
	}
}

// Searches shows what Exa was asked: the opening the model wrote, not
// the story's headline it was written from.
func TestSearchesShowsTheOpeningExaWasAsked(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{openings: map[string]string{"Blob streaming": "Today we turn on blob streaming in our node."}, verdicts: map[string]stories.Verdict{}}
	f, _, _ := judging(t, e, m)
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	list, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list.Rows, func(r Row) bool { return r.Key == "sy0" })
	if i < 0 || list.Rows[i].Words != "Today we turn on blob streaming in our node." || list.Rows[i].From != "Blob streaming" {
		t.Errorf("Searches shows %+v, want the opening asked, made from the headline", list.Rows)
	}
}

// homes is judging with two stories searched before whose maker the
// model named as Gattaca, and one as Lambda, and Exa's answer for
// Gattaca's own site: a news page about it first, then its blog.
func homes(t *testing.T, m *modelStandIn) (*Finder, *store.Store, *exaStandIn, string) {
	t.Helper()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, blog := judging(t, e, m)
	err := st.Update(func(d *store.Data) error {
		for _, s := range []store.Search{{Key: "old1", Way: store.SearchStory, Maker: "Gattaca"}, {Key: "old2", Way: store.SearchStory, Maker: "the Gattaca team"}, {Key: "old3", Way: store.SearchStory, Maker: "Lambda"}} {
			d.Asked(s, now.Add(-24*time.Hour))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	news, own := "https://news.example.org/gattaca", blog+"/posts/about"
	e.answers[homeWords("Gattaca")] = []sources.Origin{
		{Link: news, Title: "What Gattaca is building", At: now.Add(-4 * 24 * time.Hour)},
		{Link: own, Title: "We are Gattaca, block builders", At: now.Add(-3 * 24 * time.Hour)},
	}
	if m != nil {
		m.homes = map[string]bool{own: true}
	}
	return f, st, e, blog
}

// homeWords is what Exa is asked for the own site of name.
func homeWords(name string) string {
	return "The official site of " + name + ", with its blog, announcements, research and releases"
}

// A maker the model named for two stories gets a search for its own
// site, however its name was written, and the page the model reads as
// its own is suggested, a page about it passed over. A maker of one
// story is not searched for. The model's maker of each story searched
// is kept with its search.
func TestAMakerOfTwoStoriesHasItsOwnSiteSearchedFor(t *testing.T) {
	t.Parallel()
	m := &modelStandIn{openings: map[string]string{"Blob streaming": "We stream blobs."}, verdicts: map[string]stories.Verdict{}, firstHand: true}
	f, st, e, blog := homes(t, m)
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(e.asked, homeWords("Gattaca")) || slices.Contains(e.asked, homeWords("Lambda")) {
		t.Errorf("Exa was asked %q, want Gattaca's site, not Lambda's", e.asked)
	}
	if i, j := slices.Index(m.asked, "home https://news.example.org/gattaca"), slices.Index(m.asked, "home "+blog+"/posts/about"); i < 0 || j < i {
		t.Errorf("the model was asked %q, want the news page read before the blog", m.asked)
	}
	feed := suggested(st)["feed "+strings.ToLower(blog)+"/feed.xml"]
	if feed.Why != "Home of Gattaca, who made 2 stories you kept" || feed.Search != "home gattaca" {
		t.Errorf("the blog was suggested as %+v, want Gattaca's home", feed)
	}
	var kept *store.Search
	st.Read(func(d *store.Data) {
		if s := d.Search("sy0"); s != nil {
			c := *s
			kept = &c
		}
	})
	if kept == nil || kept.Maker != "the team" {
		t.Errorf("the story's search was kept as %+v, want the maker the model named", kept)
	}
}

// With no model no maker's site is searched for: only the model tells
// a maker's own page from a page about it.
func TestWithNoModelNoMakersSiteIsSearchedFor(t *testing.T) {
	t.Parallel()
	f, _, e, _ := homes(t, nil)
	f.Model = func() stories.Model { return nil }
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(e.asked, homeWords("Gattaca")) {
		t.Errorf("Exa was asked %q with no model there", e.asked)
	}
}
