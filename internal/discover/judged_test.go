package discover

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/collect"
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
	// notNews reads every site as notes or opinion, not news.
	notNews bool
	// homes are the pages that are their maker's own site, by address.
	homes map[string]bool
	// origin reads a page it has no verdict for as where its story
	// started, see fitting.
	origin bool
	// noCrypto reads every site as not about crypto.
	noCrypto bool
	// noPage is a word of a question research could not answer that
	// the model reads as one no page would answer, see stories.NoPage.
	noPage string
	// picks are the words of the links each page cites, by its address,
	// for the trail question, and chains the other chain each page's
	// news is about.
	picks  map[string][]string
	chains map[string]string
	err    error
	asked  []string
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
		if m.noPage != "" && strings.Contains(a.Schema, stories.NoPage) && strings.Contains(a.User, m.noPage) {
			return answer(map[string]string{"maker": "", "kind": stories.NoPage, "opening": ""})
		}
		for word, lines := range m.openings {
			if strings.Contains(a.User, word) {
				return answer(map[string]string{"maker": "the team", "kind": "blog post", "opening": lines})
			}
		}
		return answer(map[string]string{"maker": "", "kind": "blog post", "opening": ""})
	case strings.Contains(a.Schema, `"cites"`):
		link := line(a.User, "Address: ")
		m.asked = append(m.asked, "trail "+link)
		v, ok := m.verdicts[link]
		if !ok {
			v = stories.Retelling
		}
		cites := []int{}
		links := a.User[strings.Index(a.User, "The page's links\n")+1:]
		for _, words := range m.picks[link] {
			for l := range strings.Lines(links) {
				n, said, ok := strings.Cut(l, ". ")
				var i int
				// A link's own words are the last in brackets.
				own := said[max(0, strings.LastIndex(said, "[")):]
				if _, err := fmt.Sscan(n, &i); ok && err == nil && strings.Contains(own, words) && !slices.Contains(cites, i) {
					cites = append(cites, i)
				}
			}
		}
		return answer(map[string]any{"chain": m.chains[link], "verdict": string(v), "by": "a news site", "sentence": line(a.User, "Title: "), "cites": cites})
	case strings.Contains(a.Schema, `"verdict"`):
		link := line(a.User, "Address: ")
		m.asked = append(m.asked, "page "+link)
		v, ok := m.verdicts[link]
		if !ok && m.origin {
			v = stories.Origin
		}
		sentence := line(a.User, "Title: ")
		if sentence == "" {
			sentence = "A page with no title."
		}
		by := "the Newclient team"
		if m.origin {
			by = ""
		}
		return answer(map[string]string{"verdict": string(v), "by": by, "sentence": sentence})
	case strings.Contains(a.Schema, `"own"`):
		link := line(a.User, "Address: ")
		m.asked = append(m.asked, "home "+link)
		return answer(map[string]any{"sentence": line(a.User, "Title: "), "own": m.homes[link]})
	default:
		m.asked = append(m.asked, "site")
		return answer(map[string]any{"firsthand": m.firstHand, "ethereum": true, "crypto": !m.noCrypto, "news": !m.notNews, "shows": line(a.User, "- ")})
	}
}

// fitting is the model of the tests about something other than the
// model, since Find sources asks nothing without one: it writes no
// opening, so a story is searched by its headline, reads the first page
// a search gives as where the story started, and every site as
// first-hand, about Ethereum and news.
func fitting() func() stories.Model {
	m := &modelStandIn{verdicts: map[string]stories.Verdict{}, firstHand: true, origin: true}
	return func() stories.Model { return m.ask }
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
	return f, st, blog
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

// A site the model reads as first-hand and about Ethereum is still not
// suggested when its posts are notes or opinion, not news, as a
// researcher's site of notes about many chains was on 16 December.
func TestASiteThatPublishesNoNewsIsNotSuggested(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{openings: map[string]string{}, verdicts: map[string]stories.Verdict{}, firstHand: true, notNews: true}
	f, st, blog := judging(t, e, m)
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.asked, "site") {
		t.Fatalf("the model was asked %q, want the blog judged by its titles", m.asked)
	}
	feed := strings.ToLower(blog) + "/feed.xml"
	if _, ok := suggested(st)["feed "+feed]; ok {
		t.Error("a site the model read as no news was suggested")
	}
	// It is in the result with the test it failed, for the log, so a
	// report shows what the tests left out.
	i := slices.IndexFunc(res.LeftOut, func(l LeftOut) bool { return strings.EqualFold(l.Source.Address, feed) })
	if i < 0 || !slices.Equal(res.LeftOut[i].Failed, []string{"news"}) {
		t.Errorf("left out %+v, want the blog with the news test failed", res.LeftOut)
	}
}

// With no model the run asks nothing and suggests nothing, since every
// site is read by the model before it is suggested, and says so with how
// it ended. Nothing is noted as asked, so a run with the model asks it.
func TestWithNoModelARunAsksNothingAndSaysSo(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, blog := judging(t, e, nil)
	f.Model = func() stories.Model { return nil }
	e.answers["Blob streaming"] = []sources.Origin{{Link: blog + "/posts/started-here", At: now.Add(-3 * 24 * time.Hour)}}
	var before map[string]time.Time
	st.Read(func(d *store.Data) { before = maps.Clone(d.Looked) })
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.asked) != 0 || len(suggested(st)) != 0 {
		t.Errorf("asked %q and suggested %v, want nothing", e.asked, keys(suggested(st)))
	}
	if res.End == nil || !res.End.Unjudged || res.End.Nothing {
		t.Errorf("the run ended %+v, want it said there was no model", res.End)
	}
	st.Read(func(d *store.Data) {
		if !maps.Equal(d.Looked, before) {
			t.Errorf("noted as asked %v, want nothing new", d.Looked)
		}
	})
}

// A model that fails, not an answer that does not fit, is named once
// with how the run ended. The run asks Exa nothing more and suggests no
// site unread: what it found is left for the next run.
func TestAModelThatFailsIsNamedOnceAndNothingIsSuggestedUnread(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{err: errors.New("llama-server is not running")}
	f, st, blog := judging(t, e, m)
	e.answers["Blob streaming"] = []sources.Origin{{Link: blog + "/posts/started-here", At: now.Add(-3 * 24 * time.Hour)}}
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.asked) != 0 || !slices.Equal(res.Failed, []string{ByModel}) {
		t.Errorf("asked %q, failed %v, want nothing asked and the model named once", e.asked, res.Failed)
	}
	if len(suggested(st)) != 0 {
		t.Errorf("suggested %v unread, want nothing", keys(suggested(st)))
	}
	// The model goes while a site is read: it is left for the next run.
	e2 := &exaStandIn{answers: map[string][]sources.Origin{}}
	m2 := &modelStandIn{openings: map[string]string{}, verdicts: map[string]stories.Verdict{}}
	f2, st2, _ := judging(t, e2, m2)
	f2.Model = func() stories.Model {
		return func(ctx context.Context, a stories.Ask) (string, error) {
			if strings.Contains(a.Schema, `"firsthand"`) {
				return "", errors.New("llama-server is not running")
			}
			return m2.ask(ctx, a)
		}
	}
	res, err = f2.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(suggested(st2)) != 0 || !slices.Equal(res.Failed, []string{ByModel}) {
		t.Errorf("suggested %v and failed %v, want nothing suggested and the model named", keys(suggested(st2)), res.Failed)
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

// A site the briefs point at is suggested when it is first-hand and
// about Ethereum. One a wire's trail reached is suggested when it writes
// about crypto at all, first-hand or not, as the user asked on 16
// December 2026: a regulator, or another wire, whose links the trail
// goes on from.
func TestASiteOnAWiresTrailFitsWhenItWritesAboutCrypto(t *testing.T) {
	t.Parallel()
	f := &Finder{Kinds: collect.Readers(http.DefaultClient)}
	titles := []string{"Oversight of prudential regulators", "Stablecoin rules, a hearing"}
	for _, c := range []struct {
		by       string
		noCrypto bool
		want     bool
	}{
		{ByWires, false, true},
		{ByWires, true, false},
		{ByBriefs, false, false},
	} {
		m := (&modelStandIn{noCrypto: c.noCrypto}).ask
		model := stories.Model(m)
		src := store.Source{Kind: store.KindSite, Address: "https://senate.example.com/hearings", By: c.by}
		if got := len(f.fits(context.Background(), &model, src, titles, &Result{})) == 0; got != c.want {
			t.Errorf("found by %q, not about crypto %v: fits %v, want %v", c.by, c.noCrypto, got, c.want)
		}
	}
}
