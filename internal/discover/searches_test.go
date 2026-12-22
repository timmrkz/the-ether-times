package discover

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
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
	// A story's words stay in its brief, not in ethertimes.json.
	if blob.Words != "" || blob.From != "" || blob.Way != store.SearchStory || blob.Pages != 2 || blob.Failed != "" || !blob.Added.Equal(now) {
		t.Errorf("the story's search is kept as %+v", blob)
	}
	list, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(list.Rows, func(r Row) bool { return r.Key == "sy0" }); i < 0 || list.Rows[i].Words != "Blob streaming" || list.Rows[i].From != "Blob streaming" || list.Rows[i].Found != 1 || !list.Rows[i].Asked.Equal(now) {
		t.Errorf("Searches shows %+v, want the story's words read from its brief", list.Rows)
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
// takes its place, and Searches lists first what the next run asks, in
// the order it asks them, the user's own first, then the stories, then
// the sites like those read, and the paused last.
func TestAPausedSearchIsNotAskedAndNextSaysTheOrder(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, _ := started(t, e, "40")
	err := st.Update(func(d *store.Data) error {
		if _, _, err := d.PauseSearch(store.Search{Key: "sy0", Words: "Blob streaming", Way: store.SearchStory}, true, now); err != nil {
			return err
		}
		_, err := d.AddSearch("release notes of Ethereum consensus clients", now)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	for _, r := range list.Rows {
		words = append(words, fmt.Sprintf("%s %v %v: %s", r.Way, r.Next, r.Paused, r.Words))
	}
	if !slices.Equal(words, []string{"yours true false: release notes of Ethereum consensus clients", "story true false: New client", "story false true: Blob streaming"}) {
		t.Errorf("Searches lists %q", words)
	}
	if list.All != 3 || list.Paused != 1 {
		t.Errorf("counted %d, %d paused", list.All, list.Paused)
	}
	if len(e.asked) != 0 {
		t.Errorf("Searches asked %q, want nothing", e.asked)
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.asked, []string{"release notes of Ethereum consensus clients", "New client"}) {
		t.Errorf("the run asked %q, want what Searches said", e.asked)
	}
	// Resumed, the story is asked by the next run.
	err = st.Update(func(d *store.Data) error {
		_, _, err := d.PauseSearch(store.Search{Key: "sy0"}, false, now)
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

// A story waiting in Queued is in the brief of its day, one that never
// went out, and in the next day's. Its search and those of its gaps are
// on Searches once and asked once, as the newest brief has the story, so
// one rejected since is not asked. The user's report of 22 December 2026
// showed the page empty: a list with one key twice draws nothing.
func TestAStoryOfTwoBriefsIsSearchedForOnce(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, _ := started(t, e, "40")
	m := &modelStandIn{verdicts: map[string]stories.Verdict{}, firstHand: true, origin: true}
	f.Model = func() stories.Model { return m.ask }
	const share = "What share of blobs do rollups post?"
	today, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(today.ID, func(b *store.Brief) error {
		for _, id := range []string{"waits", "rejected since"} {
			b.Items = append(b.Items, store.Item{ID: id, Source: 3, URL: "https://x.com/Someone/status/" + id, At: now.Add(-time.Hour), Kind: "post"})
			b.Stories = append(b.Stories, store.Story{ID: "s " + id, Items: []string{id}, Headline: id, State: store.StateQueued,
				Research: &store.Research{Questions: []store.Question{{ID: 1, Text: share + " " + id, State: store.QuestionUnfound, Own: true}}}})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	next, err := st.OpenBrief(now.Add(24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Stories) != 2 || next.ID == today.ID {
		t.Fatalf("the next day's brief %s starts with %d stories, want the two queued", next.ID, len(next.Stories))
	}
	err = st.UpdateBrief(next.ID, func(b *store.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == "s rejected since" {
				b.Stories[i].State = store.StateReject
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]int{}
	for _, r := range list.Rows {
		keys[r.Key]++
	}
	gap := gapKey("s waits", store.Question{Text: share + " waits"})
	if keys["s waits"] != 1 || keys[gap] != 1 || keys["s rejected since"] != 0 || len(keys) != len(list.Rows) {
		t.Errorf("Searches lists %v, want each search once and none of the story rejected since", keys)
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	// Exa is paid by the search, so none is asked twice.
	if want := []string{share + " waits", "waits", "Blob streaming", "New client"}; !slices.Equal(e.asked, want) {
		t.Errorf("the run asked %q, want %q", e.asked, want)
	}
}

// A story of two briefs counts once and keeps what the earlier brief did
// with it: one that went out and is only proposed again is still the one
// that went out, with what research left open, one taken up again since
// is the newer one and still one Tim put in a brief, and one that only
// waited in the earlier brief is as the newer has it, gone where it was
// left there. A site they point at weighs one story, not two.
func TestAStoryOfTwoBriefsCountsOnceAsItWasRun(t *testing.T) {
	now := time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC)
	brief := func(id string, at time.Time, order []string, ss ...store.Story) store.Brief {
		b := store.Brief{ID: id, Window: store.Window{From: at.Add(-24 * time.Hour), To: at}, Order: order, Stories: ss}
		for i, s := range ss {
			b.Items = append(b.Items, store.Item{ID: s.ID, Source: 1, URL: "https://example.org/" + s.ID, At: now.Add(-48 * time.Hour)})
			ss[i].Items = []string{s.ID}
		}
		return b
	}
	sent := brief("2026-12-21", now.Add(-24*time.Hour), []string{"back", "taken up"},
		store.Story{ID: "back", State: store.StateBrief, Research: &store.Research{}}, store.Story{ID: "taken up", State: store.StateBrief})
	sent.Link = "https://example.org/brief"
	unsent := brief("2026-12-21-2", now.Add(-20*time.Hour), nil,
		store.Story{ID: "waited", State: store.StateQueued}, store.Story{ID: "left", State: store.StateQueued})
	today := brief("2026-12-22", now, nil,
		store.Story{ID: "back", Score: 4}, store.Story{ID: "taken up", State: store.StateQueued},
		store.Story{ID: "waited", State: store.StateQueued}, store.Story{ID: "left"})

	ks := kept([]store.Brief{sent, unsent, today}, now)
	type as struct {
		brief       string
		out, chosen bool
	}
	got := map[string]as{}
	for _, k := range ks {
		got[k.story.ID] = as{k.brief, k.out, k.chosen}
	}
	want := map[string]as{"back": {sent.ID, true, true}, "taken up": {today.ID, false, true}, "waited": {today.ID, false, false}}
	if len(ks) != len(want) || !maps.Equal(got, want) {
		t.Errorf("kept %d stories as %+v, want %+v", len(ks), got, want)
	}
	have := []store.Source{{ID: 1, Kind: store.KindFeed, Address: "https://example.org/feed", State: store.Active}}
	if traced := (kinds{}).trace(ks, have, nil); traced.Stories != 2 {
		t.Errorf("%d stories Tim put in a brief are traced, want the 2, each once", traced.Stories)
	}
}

// The sites the user leaves out on Searches are what Exa is told to
// leave out and what a story's own links skip, and how many links each
// took is kept with how the run ended.
func TestTheSitesLeftOutAreTheUsers(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, _ := started(t, e, "40")
	if err := st.Update(func(d *store.Data) error {
		d.Excluded = store.Exclusions{Removed: slices.Clone(sources.Retellers[1:]), Added: []string{"mirror.xyz"}}
		return nil
	}); err != nil {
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
	if end == nil {
		t.Fatal("the run kept no end")
	}
	list, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Excluded) != 2 || list.Excluded[0].Site != "x.com" || list.Excluded[1].Site != "mirror.xyz" {
		t.Errorf("Searches shows %+v left out", list.Excluded)
	}
}

// The searches the runs made go once Looked forgets them, a month after
// they were asked, and the user's stay. One that failed, and a story's
// paused, stay for a month, and a wider search goes with its source.
func TestSearchesGoWithWhatLookedForgets(t *testing.T) {
	d := &store.Data{Looked: map[string]time.Time{"origin s1": now}}
	d.Asked(store.Search{Key: "s1", Way: store.SearchStory}, now)
	d.Asked(store.Search{Key: "s2", Way: store.SearchStory}, now)
	d.Asked(store.Search{Key: "s3", Way: store.SearchStory}, now)
	d.Asked(store.Search{Key: "s4", Way: store.SearchStory, Failed: "Exa answered 500"}, now)
	d.Asked(store.Search{Key: "s5", Way: store.SearchStory, Failed: "Exa answered 500"}, now.Add(-Accepted-time.Hour))
	d.Asked(store.Search{Key: "s6", Way: store.SearchStory}, now.Add(-Accepted-time.Hour))
	if _, _, err := d.PauseSearch(store.Search{Key: "s6", Way: store.SearchStory}, true, now); err != nil {
		t.Fatal(err)
	}
	d.Looked[originKey("like feed gone")] = now
	d.Asked(store.Search{Key: "like feed gone", Way: store.SearchLike, Paused: true}, now)
	d.Search("like feed gone").Paused = true
	if _, _, err := d.PauseSearch(store.Search{Key: "s3"}, true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddSearch("words", now); err != nil {
		t.Fatal(err)
	}
	d.ForgetSearches(now.Add(-Accepted), func(s store.Search) bool { return s.Key == "like feed gone" })
	var left []string
	for _, s := range d.Searches {
		left = append(left, s.Key)
	}
	if len(left) != 4 || left[0] != "s1" || left[1] != "s3" || left[2] != "s4" || !strings.HasPrefix(left[3], "yours ") {
		t.Errorf("kept %q, want the asked, the paused, the one failed this month and the user's", left)
	}
}

// What Searches costs to open: it reads the briefs of the last month,
// 30 of 20 stories each with 5 posts, traces them and plans the run.
// The store is in memory, so the disk is not timed.
func BenchmarkSearches(b *testing.B) {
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
					it := store.Item{ID: fmt.Sprintf("%s-%d", id, p), Title: fmt.Sprintf("Post %s-%d", id, p), URL: fmt.Sprintf("https://x.com/a/status/%s%d", id, p), At: at, Kind: "post",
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
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(http.DefaultClient)}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := f.Searches(); err != nil {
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

// The searches the app comes with are asked after the user's and before
// the stories, the words of this version, but one the user removed, and
// they are listed, those removed not. Once asked, a built-in search
// waits store.ProbationBriefs briefs, as the user's do, and a run made
// no more of it: it stays listed with what it gave.
func TestTheBuiltInSearchesAreAskedAfterTheUsers(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{
		"A proprietary AMM on Ethereum": {{Link: "https://propamm.example/blog/one", At: now.Add(-48 * time.Hour)}, {Link: "https://other.example/two", At: now.Add(-24 * time.Hour)}},
	}}
	f, st, _ := started(t, e, "40")
	f.BuiltIn = []store.Search{
		{Key: "built prop-amms", Words: "A proprietary AMM on Ethereum", From: "Prop AMMs", Way: store.SearchBuilt},
		{Key: "built gone", Words: "Removed by the user", From: "Gone", Way: store.SearchBuilt},
	}
	err := st.Update(func(d *store.Data) error {
		if _, err := d.RemoveSearch(f.BuiltIn[1], now); err != nil {
			return err
		}
		_, err := d.AddSearch("release notes of Ethereum consensus clients", now)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.asked, []string{"release notes of Ethereum consensus clients", "A proprietary AMM on Ethereum", "Blob streaming", "New client"}) {
		t.Errorf("the run asked %q, want the user's, the built-in one, then the stories", e.asked)
	}
	list, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list.Rows, func(r Row) bool { return r.Key == "built prop-amms" })
	if i < 0 || list.Rows[i].Next || list.Rows[i].Asked.IsZero() || list.Rows[i].From != "Prop AMMs" {
		t.Fatalf("Searches lists %+v, want the built-in search asked and not next", list.Rows)
	}
	if list.Rows[i].Pages != 2 {
		t.Errorf("the built-in search lists %d pages, want the 2 Exa gave", list.Rows[i].Pages)
	}
	if slices.ContainsFunc(list.Rows, func(r Row) bool { return r.Key == "built gone" }) {
		t.Error("a built-in search the user removed is listed")
	}
	e.asked = nil
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(e.asked, "A proprietary AMM on Ethereum") {
		t.Errorf("the next run asked %q, want the built-in search to wait its briefs", e.asked)
	}
}
