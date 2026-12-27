package discover

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

const (
	japanese = "国内初の信託型円建てステーブルコインの取扱いを開始します"
	english  = "The first yen stablecoin on Ethereum is open to every wallet"
)

// A source found that writes in another language is left out as such,
// before the model is asked anything of it, and one that wrote in one
// once, among posts in English, is not.
func TestASourceInAnotherLanguageIsLeftOut(t *testing.T) {
	t.Parallel()
	at := now.Add(-time.Hour)
	r := &items{has: map[string][]store.Item{
		"https://ja.example.org": {{ID: "a", Title: "お知らせ", Text: japanese, At: at}},
		"https://en.example.org": {{ID: "b", Title: "Notes on a yen stablecoin", Text: english, At: at}, {ID: "c", Title: "お知らせ", At: at.Add(-time.Hour)}},
	}}
	f, _ := reading(t, r)
	found := []Candidate{
		{Source: store.Source{Kind: store.KindForum, Address: "https://ja.example.org"}, Weight: 9},
		{Source: store.Source{Kind: store.KindForum, Address: "https://en.example.org"}, Weight: 8},
	}
	m := fitting()()
	res := &Result{}
	probed := map[string]time.Time{}
	keep, _ := f.readFound(context.Background(), &m, found, nil, probed, MaxRead, res, nil)
	if len(keep) != 1 || keep[0].Address != "https://en.example.org" {
		t.Errorf("kept %+v, want the one in English", keep)
	}
	if len(res.LeftOut) != 1 || !slices.Equal(res.LeftOut[0].Failed, []string{NotEnglish}) {
		t.Errorf("left out %+v, want the one in Japanese, for its language", res.LeftOut)
	}
	// It is not read again until as many briefs went out as a site waits.
	if left := (kinds{f.Kinds}).unlessNotEnglish(found, probed, nil); len(left) != 1 || left[0].Source.Address != "https://en.example.org" {
		t.Errorf("the next run reads %+v, want only the one in English", left)
	}
	sent := make([]time.Time, store.ProbationBriefs)
	for i := range sent {
		sent[i] = now.Add(time.Duration(i+1) * time.Hour)
	}
	if left := (kinds{f.Kinds}).unlessNotEnglish(found, probed, sent); len(left) != 2 {
		t.Errorf("%d briefs later a run reads %+v, want both", len(sent), left)
	}
}

// postsStandIn gives posts by their link, as X does free of charge, and
// notes those asked. A link it does not have fails.
type postsStandIn struct {
	mu    sync.Mutex
	texts map[string]string
	asked []string
}

func (*postsStandIn) Follows(link string) bool { return strings.Contains(link, "/status/") }

func (p *postsStandIn) Follow(_ context.Context, link, _ string) (store.Linked, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, link)
	text, ok := p.texts[link]
	if !ok {
		return store.Linked{}, errors.New("no such post")
	}
	return store.Linked{Text: text}, nil
}

// An account on X is suggested unread, since it costs money to read, so
// its language is told by the posts that led to it, taken together. One
// whose posts cannot be read is suggested as before, and one the user
// bookmarked the posts of is not checked.
func TestAnAccountIsLeftOutByTheLanguageOfThePostsThatLedToIt(t *testing.T) {
	t.Parallel()
	post := func(n string) string { return "https://x.com/yen/status/" + n }
	for name, c := range map[string]struct {
		texts map[string]string
		by    string
		posts []string
		keeps bool
		asked int
	}{
		"in Japanese":       {map[string]string{post("1"): japanese, post("2"): japanese}, "", []string{post("1"), post("2")}, false, 2},
		"one of three":      {map[string]string{post("1"): "お知らせ", post("2"): english, post("3"): english}, "", []string{post("1"), post("2"), post("3")}, true, 3},
		"posts not read":    {nil, "", []string{post("1")}, true, 1},
		"no post led to it": {nil, "", nil, true, 0},
		"bookmarked":        {map[string]string{post("1"): japanese}, ByPicks, []string{post("1")}, true, 0},
	} {
		given := &postsStandIn{texts: c.texts}
		f, st := reading(t, &items{})
		x := f.Reading[store.KindX]
		x.Follow, x.FollowsFree = given, true
		f.Reading[store.KindX] = x
		if err := st.Update(func(d *store.Data) error { return d.SetSetting(store.XBudget, []byte("40"), now) }); err != nil {
			t.Fatal(err)
		}
		m := fitting()()
		res := &Result{}
		keep, _ := f.readFound(context.Background(), &m, []Candidate{{Source: store.Source{Kind: store.KindX, Address: "https://x.com/yen", By: c.by}, Weight: 9, posts: c.posts}},
			nil, map[string]time.Time{}, MaxRead, res, nil)
		if (len(keep) == 1) != c.keeps || len(given.asked) != c.asked {
			t.Errorf("%s: kept %+v, left out %+v, asked %q", name, keep, res.LeftOut, given.asked)
		}
		if !c.keeps && (len(res.LeftOut) != 1 || !slices.Equal(res.LeftOut[0].Failed, []string{NotEnglish})) {
			t.Errorf("%s: left out %+v, want it for its language", name, res.LeftOut)
		}
	}
}

// An account found in two ways is told by the posts of both, and by one
// post alone it is left out of that run only, since the next may know more
// of it.
func TestAnAccountFoundTwiceIsToldByAllItsPosts(t *testing.T) {
	t.Parallel()
	post := func(n string) string { return "https://x.com/Yen/status/" + n }
	ja, en1, en2 := post("1"), post("2"), post("3")
	for name, c := range map[string]struct {
		texts map[string]string
		by    [][]string
		keeps bool
		noted bool
	}{
		"one Japanese post of three": {map[string]string{ja: "お知らせ", en1: english, en2: english}, [][]string{{ja}, {en1, en2}}, true, false},
		"two Japanese posts":         {map[string]string{ja: japanese, en1: japanese}, [][]string{{ja}, {en1}}, false, true},
		"one post alone":             {map[string]string{ja: japanese}, [][]string{{ja}, {ja}}, false, false},
	} {
		f, st := reading(t, &items{})
		x := f.Reading[store.KindX]
		x.Follow, x.FollowsFree = &postsStandIn{texts: c.texts}, true
		f.Reading[store.KindX] = x
		if err := st.Update(func(d *store.Data) error { return d.SetSetting(store.XBudget, []byte("40"), now) }); err != nil {
			t.Fatal(err)
		}
		var found []Candidate
		for i, posts := range c.by {
			found = append(found, Candidate{Source: store.Source{Kind: store.KindX, Address: "https://x.com/Yen"}, Weight: 9 - i, posts: posts})
		}
		m := fitting()()
		probed := map[string]time.Time{}
		keep, _ := f.readFound(context.Background(), &m, found, nil, probed, MaxRead, &Result{}, nil)
		// The next run may meet the account written another way.
		next := (kinds{f.Kinds}).unlessNotEnglish([]Candidate{{Source: store.Source{Kind: store.KindX, Address: "https://x.com/yen"}}}, probed, nil)
		if (len(keep) == 1) != c.keeps || (len(next) == 0) != c.noted {
			t.Errorf("%s: kept %+v, the next run reads %+v", name, keep, next)
		}
	}
}

// A run does not look again at an account an earlier one left out for its
// language, so the room of X's budget goes to the next, but one whose
// posts the user bookmarked since is suggested.
func TestTheNextRunPassesOverAnAccountLeftOut(t *testing.T) {
	t.Parallel()
	f, st := reading(t, &items{})
	posted := []string{"https://x.com/NewVoice/status/1866", "https://x.com/NewVoice/status/1867"}
	given := &postsStandIn{texts: map[string]string{posted[0]: japanese, posted[1]: japanese}}
	x := f.Reading[store.KindX]
	x.Follow, x.FollowsFree = given, true
	f.Reading[store.KindX] = x
	ids, err := st.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if err := st.UpdateBrief(id, func(b *store.Brief) error {
			for i := range b.Items {
				if b.Items[i].ID == "x1" {
					b.Items[i].Links = append(b.Items[i].Links, posted[1])
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for run := range 2 {
		if _, err := f.Find(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		if _, ok := suggested(st)["x https://x.com/newvoice"]; ok || len(given.asked) != 2 {
			t.Fatalf("run %d: suggested %v, asked %q, want the account left out by its two posts once", run+1, keys(suggested(st)), given.asked)
		}
	}
	if err := st.Update(func(d *store.Data) error {
		d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindBookmarks, Address: "https://x.com/i/bookmarks", State: store.Active, Added: now, Since: now,
			Cursor: `{"user":"42","authors":{"8":{"handle":"NewVoice"}},"posts":{"8":["2","3"]}}`})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if s, ok := suggested(st)["x https://x.com/newvoice"]; !ok || s.By != ByPicks {
		t.Errorf("suggested %v, want the account whose posts the user bookmarked", keys(suggested(st)))
	}
}

// One post in another language among many in English does not speak for a
// source, though it is the newest.
func TestASourceIsToldByItsItemsTogether(t *testing.T) {
	t.Parallel()
	list := []store.Item{{ID: "0", Title: japanese}}
	for i := range 6 {
		list = append(list, store.Item{ID: fmt.Sprint(i + 1), Title: english})
	}
	if inOther(list) {
		t.Error("a source of six posts in English and one in Japanese is in another language")
	}
	if !inOther(list[:1]) {
		t.Error("a source of one post in Japanese is in English")
	}
}

// The posts that point at an account come with it, those of the brief's
// stories and the one a story started at, each once and at most MaxPosts.
func TestAnAccountComesWithThePostsThatLedToIt(t *testing.T) {
	t.Parallel()
	table := collect.Readers(nil)
	link := func(n string) string { return "https://x.com/yen/status/" + n }
	b := store.Brief{ID: "2026-12-25", Step: store.StepSent, Window: store.Window{To: now}, Order: []string{"s"},
		Stories: []store.Story{{ID: "s", State: store.StateBrief, Items: []string{"post", "article"}}},
		Items: []store.Item{
			{ID: "post", Kind: "post", URL: link("1"), At: now, Links: []string{link("2")}},
			{ID: "article", Kind: "article", URL: "https://blog.example.org/a", At: now, Links: []string{"https://x.com/yen", link("1"), link("3"), link("4")}},
		}}
	got := Candidates(table, nil, []store.Brief{b}, nil, now).Sources
	if len(got) != 1 || got[0].Source.Address != "https://x.com/yen" {
		t.Fatalf("found %+v, want the account", got)
	}
	if len(got[0].posts) == 0 || got[0].posts[0] != link("1") || len(got[0].posts) > MaxPosts {
		t.Errorf("its posts are %q, want the story's own first, at most %d", got[0].posts, MaxPosts)
	}
	start, ok := (kinds{table}).start(link("7"), "why", ByBriefs, now, 2)
	if !ok || start.source == nil || !slices.Equal(start.source.posts, []string{link("7")}) {
		t.Errorf("a story that started at a post gives %+v, want the account with that post", start.source)
	}
}

// A home of a maker that writes in another language is not added, and
// the reason goes with it, for the log.
func TestAHomeInAnotherLanguageIsNotAdded(t *testing.T) {
	t.Parallel()
	client, _ := makers(t)
	st, _ := fieldStore(t)
	table := collect.Readers(client)
	feed, forum := table[store.KindFeed], table[store.KindForum]
	feed.Reader = everyone{{ID: "a", Title: japanese, At: now.Add(-time.Hour)}}
	forum.Reader = everyone{{ID: "b", Title: english, At: now.Add(-time.Hour)}}
	table[store.KindFeed], table[store.KindForum] = feed, forum
	f := &Finder{Store: st, Kinds: table, Reading: table, Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	res, err := f.Field(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 1 || res.Added[0].Kind != store.KindForum {
		t.Errorf("added %+v, want the forum in English alone", res.Added)
	}
	if len(res.LeftOut) != 1 || res.LeftOut[0].Source.Kind != store.KindFeed || !slices.Equal(res.LeftOut[0].Failed, []string{NotEnglish}) {
		t.Errorf("left out %+v, want the feed in Japanese, for its language", res.LeftOut)
	}
}

// everyone is a reader that gives every source the same items.
type everyone []store.Item

func (e everyone) Read(context.Context, sources.Request) (sources.Result, error) {
	return sources.Result{Items: e}, nil
}
