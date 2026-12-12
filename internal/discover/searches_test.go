package discover

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// keptSearches is the searches the store keeps, by key.
func keptSearches(st *store.Store) map[string]store.Search {
	out := map[string]store.Search{}
	st.Read(func(d *store.Data) {
		for _, s := range d.Searches {
			out[s.Key] = *s
		}
	})
	return out
}

// Every search a run asks is kept for Searches with its words, what it
// was made from and how many pages it gave, and what it found names it,
// so Searches counts what each search found. A search that failed is
// kept with why, and asked again by the next run.
func TestEverySearchAskedIsKeptWithWhatItFound(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}, fails: map[string]error{"New client": errors.New("Exa answered 500")}}
	f, st, blog := started(t, e, "40")
	e.answers["Blob streaming"] = []sources.Origin{
		{Link: blog + "/posts/started-here", At: now.Add(-3 * 24 * time.Hour)},
		{Link: "https://later.example.org/retold", At: now.Add(-2 * 24 * time.Hour)},
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	got := keptSearches(st)
	blob, failed := got["sy0"], got["sy1"]
	if blob.Words != "Blob streaming" || blob.Way != store.SearchStory || blob.From != "Blob streaming" || blob.Pages != 2 || blob.Failed != "" || !blob.Added.Equal(now) {
		t.Errorf("the story's search is kept as %+v", blob)
	}
	if failed.Failed != "Exa answered 500" || failed.Pages != 0 {
		t.Errorf("the failed search is kept as %+v, want why it failed", failed)
	}
	feed := suggested(st)["feed "+strings.ToLower(blog)+"/feed.xml"]
	if feed.Search != "sy0" {
		t.Errorf("the source the search found names %q, want sy0", feed.Search)
	}
	var yields map[string]store.SearchYield
	st.Read(func(d *store.Data) { yields = d.SearchYields() })
	if yields["sy0"] != (store.SearchYield{Found: 1}) {
		t.Errorf("the search found %+v, want one suggested and none added yet", yields["sy0"])
	}
	// The failed one is asked again, and kept as it went then.
	e.fails = nil
	e.answers["New client"] = []sources.Origin{{Link: "https://github.com/origin/client/releases/tag/v1.0.0", At: now.Add(-2 * 24 * time.Hour)}}
	e.asked = nil
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.asked, []string{"New client"}) {
		t.Errorf("the next run asked %q, want the failed search again", e.asked)
	}
	if again := keptSearches(st)["sy1"]; again.Failed != "" || again.Pages != 1 || !again.Added.Equal(now) {
		t.Errorf("the search asked again is kept as %+v", again)
	}
}

// A search paused on Searches is not asked, the next not yet asked
// takes its place, and Next says the searches the next run asks in the
// order it asks them, the stories first, then the user's own, then the
// sites like those read.
func TestAPausedSearchIsNotAskedAndNextSaysTheOrder(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, _ := started(t, e, "40")
	err := st.Update(func(d *store.Data) error {
		if _, err := d.PauseSearch(store.Search{Key: "sy0", Words: "Blob streaming", Way: store.SearchStory}, true, now); err != nil {
			return err
		}
		_, err := d.AddSearch("release notes of Ethereum consensus clients", now)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	next, err := f.Next()
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	for _, s := range next {
		words = append(words, string(s.Way)+": "+s.Words)
	}
	if !slices.Equal(words, []string{"story: New client", "yours: release notes of Ethereum consensus clients"}) {
		t.Errorf("the next run asks %q", words)
	}
	if len(e.asked) != 0 {
		t.Errorf("Next asked %q, want nothing", e.asked)
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.asked, []string{"New client", "release notes of Ethereum consensus clients"}) {
		t.Errorf("the run asked %q, want what Next said", e.asked)
	}
	// Resumed, the story is asked by the next run.
	err = st.Update(func(d *store.Data) error {
		_, err := d.PauseSearch(store.Search{Key: "sy0"}, false, now)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	e.asked = nil
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.asked, []string{"Blob streaming"}) {
		t.Errorf("after the resume the run asked %q", e.asked)
	}
}

// The sites the user leaves out on Searches are what Exa is told to
// leave out and what a story's own links skip, and how many links each
// took is kept with how the run ended.
func TestTheSitesLeftOutAreTheUsers(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, _ := started(t, e, "40")
	if err := st.Update(func(d *store.Data) error { d.Excluded = []string{"x.com", "mirror.xyz"}; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.left, []string{"x.com", "mirror.xyz"}) {
		t.Errorf("Exa was told to leave out %q", e.left)
	}
	var end *store.FindEnd
	st.Read(func(d *store.Data) { end = d.Found })
	if end == nil || end.Left["x.com"] < 2 || end.Left["mirror.xyz"] != 0 {
		t.Errorf("the run ended %+v, want the posts on X counted", end)
	}
}

// The searches the runs made go once Looked forgets them, a month after
// they were asked, and the paused ones and the user's stay. One that
// failed stays to say why, for a month.
func TestSearchesGoWithWhatLookedForgets(t *testing.T) {
	d := &store.Data{Looked: map[string]time.Time{"origin s1": now}}
	d.Asked(store.Search{Key: "s1", Way: store.SearchStory}, now)
	d.Asked(store.Search{Key: "s2", Way: store.SearchStory}, now)
	d.Asked(store.Search{Key: "s3", Way: store.SearchStory}, now)
	d.Asked(store.Search{Key: "s4", Way: store.SearchStory, Failed: "Exa answered 500"}, now)
	d.Asked(store.Search{Key: "s5", Way: store.SearchStory, Failed: "Exa answered 500"}, now.Add(-Accepted-time.Hour))
	if _, err := d.PauseSearch(store.Search{Key: "s3"}, true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddSearch("words", now); err != nil {
		t.Fatal(err)
	}
	d.ForgetSearches(now.Add(-Accepted))
	var left []string
	for _, s := range d.Searches {
		left = append(left, s.Key)
	}
	if len(left) != 4 || left[0] != "s1" || left[1] != "s3" || left[2] != "s4" || !strings.HasPrefix(left[3], "yours ") {
		t.Errorf("kept %q, want the asked, the paused, the one failed this month and the user's", left)
	}
}

// What Searches costs to open: Next reads the briefs of the last month,
// 30 of 20 stories each with 5 posts, traces them and plans the run.
// The store is in memory, so the disk is not timed.
func BenchmarkNext(b *testing.B) {
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		b.Fatal(err)
	}
	if err := st.Update(func(d *store.Data) error {
		for i := range 60 {
			d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: fmt.Sprintf("https://blog%d.org/feed.xml", i), State: store.Active})
		}
		return nil
	}); err != nil {
		b.Fatal(err)
	}
	for day := range 30 {
		at := now.Add(-time.Duration(day+1) * 24 * time.Hour)
		brief, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			b.Fatal(err)
		}
		err = st.UpdateBrief(brief.ID, func(br *store.Brief) error {
			for s := range 20 {
				id := fmt.Sprintf("%d-%d", day, s)
				var ids []string
				for p := range 5 {
					it := store.Item{ID: fmt.Sprintf("%s-%d", id, p), URL: fmt.Sprintf("https://x.com/a/status/%s%d", id, p), At: at, Kind: "post",
						Links: []string{fmt.Sprintf("https://blog%d.org/p/%s", s%90, id), fmt.Sprintf("https://github.com/o%d/r/pull/%d", p, s), "https://www.coindesk.com/a"}}
					br.Items = append(br.Items, it)
					ids = append(ids, it.ID)
				}
				br.Stories = append(br.Stories, store.Story{ID: "s" + id, Items: ids, Headline: "Story " + id})
				br.Order = append(br.Order, "s"+id)
			}
			br.Step = store.StepSent
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	f := &Finder{Store: st, Kinds: collect.Readers(http.DefaultClient)}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := f.Next(); err != nil {
			b.Fatal(err)
		}
	}
}

// A search asked more than once, one of the user's or a wider one, takes
// its turn again once 20 briefs went out since it was asked, never by
// the days gone, and forget keeps when it was asked however long ago.
func TestASearchAskedAgainWaitsTwentyBriefs(t *testing.T) {
	asked := now.Add(-90 * 24 * time.Hour)
	looked := map[string]time.Time{originKey("yours 1"): asked, originKey("like feed x"): asked}
	forget(looked, now)
	if len(looked) != 2 {
		t.Fatalf("forget took %v, want both kept", looked)
	}
	var sent []time.Time
	for i := range store.ProbationBriefs {
		sent = append(sent, asked.Add(time.Duration(i+1)*time.Hour))
	}
	mine := []store.Search{{Key: "yours 1", Words: "w", Way: store.SearchYours}}
	if got := yoursAsk(mine, looked, sent[:store.ProbationBriefs-1], now, 1); len(got) != 0 {
		t.Errorf("asked again after %d briefs", store.ProbationBriefs-1)
	}
	if got := yoursAsk(mine, looked, sent, now, 1); len(got) != 1 {
		t.Errorf("not asked again after %d briefs", store.ProbationBriefs)
	}
	if !again(looked, sent, "like feed x") || again(looked, sent[:1], "like feed x") || !again(looked, nil, "never asked") {
		t.Error("a wider search waits the same 20 briefs")
	}
}
