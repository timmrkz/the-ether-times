package discover

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
// the wider ones, and the paused last.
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
// went out, and in the next day's. Its search and the one for its open
// question are on Searches once, and none is asked twice, as the newest
// brief has the story, so one rejected since is not asked. The user's
// report of 22 December 2026 showed the page empty: a list with one key
// twice draws nothing.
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
	// Research searched for the question of each.
	err = st.Update(func(d *store.Data) error {
		for _, id := range []string{"waits", "rejected since"} {
			key := gapKey("s "+id, store.Question{Text: share + " " + id})
			d.Asked(store.Search{Key: key, Way: store.SearchGap, Pages: 1}, now)
			d.Looked[originKey(key)] = now
			d.OpenSearched(7_000, now)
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
	if want := []string{"waits", "Blob streaming", "New client"}; !slices.Equal(e.asked, want) {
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
// paused, stay for a month, and a wider search goes once it is weak.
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
	d.Looked[originKey("like weak")] = now
	d.Asked(store.Search{Key: "like weak", Way: store.SearchLike, Paused: true}, now)
	d.Search("like weak").Paused = true
	if _, _, err := d.PauseSearch(store.Search{Key: "s3"}, true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddSearch("words", now); err != nil {
		t.Fatal(err)
	}
	d.ForgetSearches(now.Add(-Accepted), func(s store.Search) bool { return s.Key == "like weak" })
	var left []string
	for _, s := range d.Searches {
		left = append(left, s.Key)
	}
	if len(left) != 4 || left[0] != "s1" || left[1] != "s3" || left[2] != "s4" || !strings.HasPrefix(left[3], "yours ") {
		t.Errorf("kept %q, want the asked, the paused, the one failed this month and the user's", left)
	}
}

// wholes is a file system that counts the briefs read whole.
type wholes struct {
	afero.Fs
	read atomic.Int64
}

func (w *wholes) Open(name string) (afero.File, error) {
	if filepath.Base(name) == store.BriefFile {
		w.read.Add(1)
	}
	return w.Fs.Open(name)
}

// since is the briefs read whole since it was asked last.
func (w *wholes) since() int64 { return w.read.Swap(0) }

// Issue 479: finding sources after a Collect and the Searches page read
// each brief of the month whole every time. Each is now read once, and
// again only when it was written since, and what they say of it is what
// they said of it read again.
func TestABriefIsReadOnceForFindingSources(t *testing.T) {
	t.Parallel()
	files := &wholes{Fs: afero.NewMemMapFs()}
	st, err := store.Open(files, "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for day := range 4 {
		at := now.Add(-time.Duration(3-day) * 24 * time.Hour)
		b, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
		err = st.UpdateBrief(b.ID, func(b *store.Brief) error {
			for i := range 6 {
				id := fmt.Sprintf("%d-%d", day, i)
				b.Items = append(b.Items, store.Item{ID: id, URL: "https://x.com/a/status/" + id, Title: "Post " + id, Text: "Words of " + id, At: at, Kind: "post",
					Links: []string{fmt.Sprintf("https://blog%d.org/p", i)}})
				b.Stories = append(b.Stories, store.Story{ID: "s" + id, Items: []string{id}, Headline: "Story " + id})
			}
			// The first story is in the brief, the second is Queued, the
			// judge proposes the third, and nobody keeps the rest.
			b.Order = []string{b.Stories[0].ID}
			b.Stories[1].State = store.StateQueued
			b.Stories[2].Score = 5
			if day < 3 {
				b.Step, b.Sent = store.StepSent, &store.Email{HTML: "<p>the email</p>"}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	f := &Finder{Store: st, Kinds: collect.Readers(http.DefaultClient)}
	step := func(when string, want int64) {
		t.Helper()
		files.since()
		got, err := f.Searches()
		if err != nil {
			t.Fatal(err)
		}
		if n := files.since(); n != want {
			t.Errorf("%s, Searches read %d briefs whole, want %d", when, n, want)
		}
		again, err := (&Finder{Store: st, Kinds: f.Kinds}).Searches()
		if err != nil || len(got.Rows) == 0 || !reflect.DeepEqual(got, again) {
			t.Errorf("%s, Searches says\n%+v, want what a first look says\n%+v, %v", when, got, again, err)
		}
	}
	step("the first time", 4)
	step("opened again", 0)
	if _, err := f.briefsFrom(now.Add(-24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	step("after a look at a few days", 0)
	err = st.UpdateBrief(ids[3], func(b *store.Brief) error {
		b.Stories[0].Headline = "Another headline"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	step("with one written", 1)
	// Memory lets go of a brief once it is older than the month: asked
	// for by itself afterwards, it is read again.
	if _, err := f.briefs(now.Add(Accepted)); err != nil {
		t.Fatal(err)
	}
	step("after a month it had left", 3)

	// Searches open while a Collect writes the brief, twice at once.
	var wg sync.WaitGroup
	for i := range 3 {
		wg.Go(func() {
			if i == 0 {
				if err := st.UpdateBrief(ids[3], func(b *store.Brief) error { b.Stories[0].Headline = "A third"; return nil }); err != nil {
					t.Error(err)
				}
			}
			if _, err := f.Searches(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	step("after all of it", 0)

	// The words of the stories it may work from stay, for the model to
	// write a search from, and memory holds nobody else's.
	briefs, err := f.briefs(now)
	if err != nil {
		t.Fatal(err)
	}
	for day, b := range briefs {
		var said []string
		for _, it := range b.Items {
			if it.Title == "" || len(it.Links) == 0 {
				t.Errorf("%s of %s lost its title or its links", it.ID, b.ID)
			}
			if it.Text != "" {
				said = append(said, it.ID)
			}
		}
		want := []string{fmt.Sprintf("%d-0", day)}
		if day == 3 {
			want = []string{"3-0", "3-1", "3-2"}
		}
		if !slices.Equal(said, want) || b.Sent != nil {
			t.Errorf("of %s memory holds the words of %v and the email %v, want those of %v", b.ID, said, b.Sent, want)
		}
	}
}

// What Searches costs to open: it reads the briefs of the last month,
// 30 of 20 stories each with 5 posts, traces them and plans the run.
// Each post has the 1,500 letters an article often has. MB-kept is what
// the finder holds in memory between two of them. The store is in memory,
// so the disk is not timed.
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
					it := store.Item{ID: fmt.Sprintf("%s-%d", id, p), Title: fmt.Sprintf("Post %s-%d", id, p), URL: fmt.Sprintf("https://x.com/a/status/%s%d", id, p), At: at, Kind: "post", Text: strings.Repeat("a word of it ", 115),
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
	held := func() float64 {
		var m runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m)
		return float64(m.HeapAlloc)
	}
	before := held()
	if _, err := f.Searches(); err != nil {
		b.Fatal(err)
	}
	kept := held() - before
	b.ReportAllocs()
	for b.Loop() {
		if _, err := f.Searches(); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(kept/1e6, "MB-kept")
}

// A search of the user's takes its turn again once 20 briefs went out
// since it was asked, whatever it brought, never by the days gone, and
// forget keeps when it was asked however long ago, a wider one's too.
func TestASearchAskedAgainWaitsTwentyBriefs(t *testing.T) {
	asked := now.Add(-90 * 24 * time.Hour)
	looked := map[string]time.Time{originKey("yours 1"): asked, originKey("like s1"): asked}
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
	if !again(looked, sent, "like s1") || again(looked, sent[:1], "like s1") || !again(looked, nil, "never asked") {
		t.Error("a wider search has the same 20 briefs")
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

// A story asked about and rejected since still names its search, by its
// headline or, when it never got one, by what Exa was asked, and one gone
// from every brief with no words left is not listed: Searches showed
// empty quotes and rows called a story of a past brief. Again says which
// searches a later run asks, so which can be paused.
func TestEverySearchListedSaysWhatItIsAbout(t *testing.T) {
	t.Parallel()
	f, st, _ := started(t, &exaStandIn{}, "40")
	f.BuiltIn = []store.Search{{Key: "built prop-amms", Words: "Prop AMM volume by venue", From: "Prop AMMs", Way: store.SearchBuilt}}
	ids, err := st.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(ids[0], func(b *store.Brief) error {
		b.Items = append(b.Items, store.Item{ID: "link", Title: "https://t.co/abc", At: now}, store.Item{ID: "post", Title: "A post", At: now})
		b.Stories = append(b.Stories,
			store.Story{ID: "rejected", Items: []string{"post"}, Headline: "Teams share one verifier", State: store.StateReject},
			store.Story{ID: "unnamed", Items: []string{"link"}, State: store.StateReject})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	asked := []store.Search{
		{Key: "rejected", Way: store.SearchStory, Opening: "We are building a shared verifier"},
		{Key: "unnamed", Way: store.SearchStory, Opening: "Today we are releasing V2"},
		{Key: "gone", Way: store.SearchStory},
		{Key: "gone since", Way: store.SearchStory, Opening: "We found a flaw"},
		{Key: store.LikeKey("rejected"), Way: store.SearchLike, Opening: "We share a verifier"},
		{Key: "yours zk", Way: store.SearchYours, Words: "zk proofs"},
		{Key: "built prop-amms", Way: store.SearchBuilt},
	}
	err = st.Update(func(d *store.Data) error {
		d.Looked = map[string]time.Time{}
		for _, s := range asked {
			d.Asked(s, now)
			d.Looked[store.LookedKey(s.Key)] = now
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
	got := map[string]string{}
	for _, r := range list.Rows {
		if !r.Next {
			got[r.Key] = fmt.Sprintf("%s | %s | %v", r.From, r.Words, r.Again)
		}
	}
	want := map[string]string{
		"rejected":                "Teams share one verifier | We are building a shared verifier | false",
		"unnamed":                 " | Today we are releasing V2 | false",
		"gone since":              " | We found a flaw | false",
		store.LikeKey("rejected"): "Teams share one verifier | We share a verifier | false",
		"yours zk":                " | zk proofs | true",
		"built prop-amms":         "Prop AMMs | Prop AMM volume by venue | true",
	}
	if !maps.Equal(got, want) {
		t.Errorf("Searches lists %q, want %q", got, want)
	}
}
