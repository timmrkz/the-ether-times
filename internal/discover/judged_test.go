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
	err       error
	asked     []string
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
	e.answers["Version 1.0.0 of our client is out."] = []sources.Origin{{Link: release, Title: "v1.0.0", At: now.Add(-2 * 24 * time.Hour)}}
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
