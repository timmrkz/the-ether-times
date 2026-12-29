package x

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// night is when the bookmarks are read, some hours after the posts of
// testdata/bookmarks.json.
var night = time.Date(2026, 12, 22, 0, 30, 0, 0, time.UTC)

// shelf is X's API with one account's bookmarks, the newest first, as
// X lists them: a post by its number and when it was posted.
type shelf struct {
	*httptest.Server
	posts []shelved
	sizes []string
	// now is when it is read, night when zero.
	now time.Time
	// hidden is a post X no longer shows, left out of its answer.
	hidden int
	// authors is the accounts X knows, by user ID, each a handle, and
	// asked which of them it was asked for.
	authors map[string]string
	asked   []string
	// whole is a fixture answered in place of posts, when set.
	whole []byte
	// others is the author's user ID of each post X has that nobody
	// bookmarked, by its number, and looked which posts were asked for.
	others map[string]string
	looked []string
	// down is how many asks for posts by their numbers it refuses yet.
	down int
}

type shelved struct {
	id int
	at time.Time
	// by is its author's user ID, 7 when empty, and to the number of the
	// post it answers.
	by, to string
}

func serveShelf(t *testing.T) *shelf {
	t.Helper()
	s := &shelf{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer user-token" || !slices.Contains([]string{"/2/users/42/bookmarks", "/2/users", "/2/tweets"}, r.URL.Path) {
			http.Error(w, `{"title":"Forbidden"}`, http.StatusForbidden)
			return
		}
		if r.URL.Path == "/2/tweets" {
			s.tweets(w, r.URL.Query().Get("ids"))
			return
		}
		if r.URL.Path == "/2/users" {
			s.users(w, r.URL.Query().Get("ids"))
			return
		}
		s.sizes = append(s.sizes, r.URL.Query().Get("max_results"))
		if s.whole != nil {
			_, _ = w.Write(s.whole)
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("max_results"))
		meta := map[string]any{}
		if n < len(s.posts) {
			meta["next_token"] = "more"
		}
		var data []map[string]any
		for _, p := range s.posts[:min(n, len(s.posts))] {
			if p.id == s.hidden {
				continue
			}
			post := map[string]any{"id": strconv.Itoa(p.id), "text": "post", "author_id": cmp.Or(p.by, "7"), "created_at": p.at}
			if p.to != "" {
				post["in_reply_to_user_id"], post["referenced_tweets"] = cmp.Or(s.others[p.to], "7"), []ref{{"replied_to", p.to}}
			}
			data = append(data, post)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "meta": meta})
	}))
	t.Cleanup(s.Close)
	return s
}

// tweets answers a lookup of the posts ids, as X does with no meta, and
// with errors for those it has not.
func (s *shelf) tweets(w http.ResponseWriter, ids string) {
	s.looked = append(s.looked, ids)
	if s.down > 0 {
		s.down--
		http.Error(w, `{"title":"Service Unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	out := map[string]any{}
	var data []map[string]any
	for id := range strings.SplitSeq(ids, ",") {
		if by := s.others[id]; by != "" {
			data = append(data, map[string]any{"id": id, "text": "cut …", "note_tweet": map[string]string{"text": "the whole post"}, "author_id": by, "created_at": night.Add(-48 * time.Hour)})
		} else {
			out["errors"] = []map[string]string{{"title": "Not Found Error", "value": id}}
		}
	}
	if data != nil {
		out["data"] = data
	}
	_ = json.NewEncoder(w).Encode(out)
}

// users answers a lookup of the accounts ids, 403 when it knows none.
func (s *shelf) users(w http.ResponseWriter, ids string) {
	s.asked = append(s.asked, ids)
	if s.authors == nil {
		http.Error(w, `{"title":"Forbidden"}`, http.StatusForbidden)
		return
	}
	var data []map[string]string
	for id := range strings.SplitSeq(ids, ",") {
		if h := s.authors[id]; h != "" {
			data = append(data, map[string]string{"id": id, "username": h, "name": strings.ToUpper(h)})
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func (s *shelf) read(t *testing.T, cursor string, b sources.Budget) (sources.Result, error) {
	t.Helper()
	s.sizes, s.asked, s.looked = nil, nil, nil
	c := sources.Client()
	c.Transport = s.Client().Transport
	r := Bookmarks{Client: c, API: s.URL, Now: func() time.Time { return s.now },
		Owner:   func(context.Context) (Owner, error) { return Owner{User: "42", Token: "user-token"}, nil },
		Authors: func() map[string]Author { return map[string]Author{"70": {Handle: "a_source", Name: "A Source"}} }}
	if s.now.IsZero() {
		s.now = night
	}
	return r.Read(context.Background(), sources.Request{Source: store.Source{ID: 5, Kind: store.KindBookmarks, Address: BookmarksPage, Cursor: cursor}, Budget: b})
}

// put bookmarks the posts ids, the last one last, each posted at.
func (s *shelf) put(at time.Time, ids ...int) {
	for _, id := range ids {
		s.posts = slices.Insert(s.posts, 0, shelved{id: id, at: at})
	}
}

// again takes the bookmark at i off and puts it on again.
func (s *shelf) again(i int) {
	p := s.posts[i]
	s.posts = slices.Insert(slices.Delete(s.posts, i, i+1), 0, p)
}

// The first read gives the four newest bookmarks however old their
// posts, each post with its author's page, its words and its link, and
// marked as Tim's pick. A post whose author X did not give is linked by
// its number.
func TestTheFirstReadOfTheBookmarksTakesTheNewestFour(t *testing.T) {
	t.Parallel()
	s := serveShelf(t)
	s.whole = fixture(t, "bookmarks.json")
	s.authors = map[string]string{"71": "example_fi", "72": "ethswarm"}
	b := &budget{room: store.Micros}
	res, err := s.read(t, "", b)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range res.Items {
		got = append(got, fmt.Sprint(it.URL, " ", it.Author, " ", it.Name))
		if !it.Bookmarked || it.Source != 5 || it.Kind != "post" {
			t.Errorf("%+v is not a post Tim bookmarked", it)
		}
	}
	want := []string{"https://x.com/example_fi/status/1990000000000000001 @example_fi EXAMPLE_FI",
		"https://x.com/i/status/2003000000000000002  ",
		"https://x.com/ethswarm/status/2003000000000000003 @ethswarm ETHSWARM",
		"https://x.com/example_fi/status/2003000000000000004 @example_fi EXAMPLE_FI"}
	if !slices.Equal(got, want) {
		t.Fatalf("the first read gave %q, want %q", got, want)
	}
	if l := res.Items[3]; len(l.Links) != 1 || l.Links[0] != "https://example.org/lending" || l.ID != sources.ItemID("x", "2003000000000000004") {
		t.Errorf("the post has %+v", l)
	}
	// Four posts and the two authors X gave.
	if b.spent != 4*PostCost+2*LookupCost {
		t.Errorf("it cost %d", b.spent)
	}
}

// The first read asks for the four newest at once and for no fifth, and
// leaves the bookmarks under them alone for good.
func TestTheFirstReadLeavesOldBookmarksAlone(t *testing.T) {
	t.Parallel()
	s := serveShelf(t)
	s.put(night.Add(-time.Hour), 101, 102, 201, 202, 203, 204)
	b := &budget{room: 10 * store.Micros}
	res, err := s.read(t, "", b)
	if got := shown(res.Items); err != nil || !slices.Equal(got, []string{"201", "202", "203", "204"}) || !slices.Equal(s.sizes, []string{"4"}) || b.spent != 4*PostCost {
		t.Errorf("it gave %v, %v, asking for %v at %d", got, err, s.sizes, b.spent)
	}
	if again, err := s.read(t, res.Cursor, b); err != nil || len(again.Items) != 0 {
		t.Errorf("read again it gave %+v, %v", again.Items, err)
	}
}

// With nothing new a read looks at one bookmark, which costs half a
// cent a day however often Collect runs. An author the app knows, from
// its sources or from an earlier bookmark, is never asked for again.
func TestOnlyWhatIsNewIsPaidFor(t *testing.T) {
	t.Parallel()
	s := serveShelf(t)
	s.authors = map[string]string{"7": "someone", "8": "newcomer"}
	s.put(night.Add(-time.Hour), 101, 102, 103, 104)
	b := &budget{room: store.Micros}
	cursor := ""
	step := func(name string, cost int64, asked []string, want ...string) {
		t.Helper()
		before := b.spent
		res, err := s.read(t, cursor, b)
		if err != nil {
			t.Fatal(name, err)
		}
		cursor = res.Cursor
		var got []string
		for _, it := range res.Items {
			got = append(got, it.Author)
		}
		if !slices.Equal(got, want) || !slices.Equal(s.asked, asked) || b.spent-before != cost {
			t.Errorf("%s gave posts of %q, asked for %q and cost %d, want %q, %q and %d", name, got, s.asked, b.spent-before, want, asked, cost)
		}
	}
	step("the first read", 4*PostCost+LookupCost, []string{"7"}, "@someone", "@someone", "@someone", "@someone")
	step("a second Collect that day", 0, nil)
	s.now = night.Add(24 * time.Hour)
	step("the day after", PostCost, nil)
	step("a second Collect the day after", 0, nil)
	s.now = night.Add(48 * time.Hour)
	s.posts = slices.Insert(s.posts, 0, shelved{id: 901, at: night, by: "70"}, shelved{id: 902, at: night})
	step("two new of authors it knows", 3*PostCost, nil, "@a_source", "@someone")
	s.posts = slices.Insert(s.posts, 0, shelved{id: 903, at: night, by: "8"})
	step("one more, of an author it does not know", PostCost+LookupCost, []string{"8"}, "@newcomer")
}

// An account the app read as a source is known by the user ID its first
// read gave, whatever other sources say.
func TestTheAuthorsOfTheSourcesAreKnown(t *testing.T) {
	t.Parallel()
	got := AuthorsOf([]*store.Source{
		{Kind: store.KindX, Address: "https://x.com/growthepie_eth", Cursor: `{"user":"11","name":"growthepie"}`},
		{Kind: store.KindX, Address: "https://x.com/never_read"},
		{Kind: store.KindFeed, Address: "https://example.org/feed", Cursor: `{"user":"12"}`},
	})
	if want := map[string]Author{"11": {Handle: "growthepie_eth", Name: "growthepie"}}; !maps.Equal(got, want) {
		t.Errorf("the authors are %v, want %v", got, want)
	}
}

// Each post of an author counts once, however often it is bookmarked,
// and so does the one an author was looked up for by a build that did
// not keep its posts. One X did not name at first counts from its first
// post once it does. An account the app reads is none of them, and of an
// author bookmarked very often the cursor keeps the ten newest posts.
func TestThePostsBookmarkedOfAnAuthorAreCounted(t *testing.T) {
	t.Parallel()
	s := serveShelf(t)
	s.authors = map[string]string{"71": "example_fi", "72": "ethswarm"}
	b := &budget{room: store.Micros}
	cursor := `{"user":"42","known":["1"],"authors":{"72":{"handle":"ethswarm"}}}`
	s.posts = []shelved{{id: 1, at: night, by: "72"}}
	for _, step := range []struct {
		what string
		do   func()
		want map[string]int
	}{
		{"a post of an author X was asked for", func() { s.posts = slices.Insert(s.posts, 0, shelved{id: 2, at: night, by: "71"}) },
			map[string]int{"https://x.com/example_fi": 1, "https://x.com/ethswarm": 1}},
		{"a second post of the author of before", func() { s.posts = slices.Insert(s.posts, 0, shelved{id: 3, at: night, by: "72"}) },
			map[string]int{"https://x.com/example_fi": 1, "https://x.com/ethswarm": 2}},
		{"a post of an account the app reads", func() { s.posts = slices.Insert(s.posts, 0, shelved{id: 4, at: night, by: "70"}) },
			map[string]int{"https://x.com/example_fi": 1, "https://x.com/ethswarm": 2}},
		{"another account signed in, with one of the posts", func() {
			cursor = strings.Replace(cursor, `"user":"42"`, `"user":"43"`, 1)
			s.posts = []shelved{{id: 2, at: night, by: "71"}}
		}, map[string]int{"https://x.com/example_fi": 1, "https://x.com/ethswarm": 2}},
		{"a post whose author X does not name", func() {
			cursor = strings.Replace(cursor, `"user":"43"`, `"user":"42"`, 1)
			s.posts = slices.Insert(s.posts, 0, shelved{id: 5, at: night, by: "73"})
		}, map[string]int{"https://x.com/example_fi": 1, "https://x.com/ethswarm": 2}},
		{"a second one, once X names the author", func() {
			s.authors["73"] = "named_late"
			s.posts = slices.Insert(s.posts, 0, shelved{id: 6, at: night, by: "73"})
		}, map[string]int{"https://x.com/example_fi": 1, "https://x.com/ethswarm": 2, "https://x.com/named_late": 2}},
		{"the eleventh post of an author", func() {
			cursor = `{"user":"42","known":["6"],"authors":{"72":{"handle":"ethswarm"}},"posts":{"72":["20","21","22","23","24","25","26","27","28","29"]}}`
			s.posts = slices.Insert(s.posts, 0, shelved{id: 30, at: night, by: "72"})
		}, map[string]int{"https://x.com/ethswarm": 10}},
	} {
		step.do()
		res, err := s.read(t, cursor, b)
		if err != nil || len(res.Items) != 1 {
			t.Fatalf("%s: read %+v, %v, want the one post", step.what, res.Items, err)
		}
		cursor = res.Cursor
		if got := Picks(store.Source{Cursor: cursor}); !maps.Equal(got, step.want) {
			t.Errorf("%s: the picks are %v, want %v", step.what, got, step.want)
		}
	}
}

// With nothing new a read asks for one post. A new bookmark is given
// once, however old its post is, one more asked for only while all so far
// are new, up to four and never a fifth. A bookmark removed brings none
// back, and an old one bookmarked again hides none made before it.
func TestABookmarkIsGivenOnce(t *testing.T) {
	t.Parallel()
	old := night.Add(-90 * 24 * time.Hour)
	for _, c := range []struct {
		name  string
		had   int
		then  func(s *shelf)
		want  []string
		sizes []string
	}{
		{"nothing new", 30, func(*shelf) {}, nil, []string{"1"}},
		{"one new, of an old post", 30, func(s *shelf) { s.put(old, 901) }, []string{"901"}, []string{"1", "2"}},
		{"four new", 30, func(s *shelf) { s.put(old, 901, 902, 903, 904) }, []string{"901", "902", "903", "904"}, []string{"1", "2", "3", "4"}},
		{"five new", 30, func(s *shelf) { s.put(old, 901, 902, 903, 904, 905) }, []string{"902", "903", "904", "905"}, []string{"1", "2", "3", "4"}},
		{"the newest removed", 30, func(s *shelf) { s.posts = s.posts[1:] }, nil, []string{"1", "2"}},
		{"the newest shown no more", 30, func(s *shelf) { s.hidden = s.posts[0].id }, nil, []string{"1", "2", "3"}},
		{"an old one again over a new one", 30, func(s *shelf) {
			s.put(old, 901)
			s.again(3)
		}, []string{"901"}, []string{"1", "2", "3"}},
		{"an old one again under new ones and over others", 30, func(s *shelf) {
			s.put(old, 901)
			s.again(3)
			s.put(old, 902)
		}, []string{"901", "902"}, []string{"1", "2", "3", "4"}},
		{"the first one ever", 0, func(s *shelf) { s.put(old, 901) }, []string{"901"}, []string{"1", "2"}},
		{"all removed, then one", 3, func(s *shelf) { s.posts = nil; s.put(old, 901) }, []string{"901"}, []string{"1", "2"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := serveShelf(t)
			for i := range c.had {
				s.put(old, 100+i)
			}
			b := &budget{room: 10 * store.Micros}
			first, err := s.read(t, "", b)
			if err != nil || len(first.Items) != min(c.had, most) {
				t.Fatalf("the first read gave %+v, %v, want the newest four", first.Items, err)
			}
			c.then(s)
			res, err := s.read(t, first.Cursor, b)
			if err != nil {
				t.Fatal(err)
			}
			got := shown(res.Items)
			if !slices.Equal(got, c.want) || !slices.Equal(s.sizes, c.sizes) {
				t.Errorf("gave %v asking for %v, want %v asking for %v", got, s.sizes, c.want, c.sizes)
			}
			if last, err := s.read(t, res.Cursor, b); err != nil || len(last.Items) != 0 {
				t.Errorf("the read after gave %+v, %v, asking for %v", last.Items, err, s.sizes)
			}
		})
	}
}

// spentAfter is a budget other accounts have spent once it was held from
// holds times.
type spentAfter struct {
	budget
	holds int
}

func (b *spentAfter) Hold(most int64) int64 {
	if b.holds == 0 {
		return 0
	}
	b.holds--
	return b.budget.Hold(most)
}

// An author X does not give, or there is no money for, costs the post
// its name and nothing else: the bookmark is given.
func TestABookmarkWithNoAuthorIsGiven(t *testing.T) {
	t.Parallel()
	for name, b := range map[string]sources.Budget{
		"X refuses": &budget{room: store.Micros},
		"no room":   &spentAfter{budget: budget{room: store.Micros}, holds: 1},
	} {
		s := serveShelf(t)
		s.put(night.Add(-time.Hour), 901)
		if res, err := s.read(t, "", b); err != nil || len(res.Items) != 1 || res.Items[0].URL != "https://x.com/i/status/901" {
			t.Errorf("%s: it gave %+v, %v", name, res.Items, err)
		}
	}
}

// A bookmarked reply brings the post it answers, whole, which is no
// bookmark and counts for nobody's posts bookmarked. Each is paid for once
// a day, and a post that answers none costs nothing more.
func TestABookmarkedReplyBringsThePostItAnswers(t *testing.T) {
	t.Parallel()
	const reply = 2 * PostCost // The reply, and the bookmark under it.
	for _, c := range []struct {
		name    string
		new     []shelved
		others  map[string]string
		looked  []string
		want    map[string]string // Each post given, and the one it carries on.
		cost    int64
		refused bool
	}{
		{"a post", []shelved{{id: 901}}, nil, nil, map[string]string{"901": ""}, reply, false},
		{"a reply to another account", []shelved{{id: 901, to: "800"}}, map[string]string{"800": "70"}, []string{"800"},
			map[string]string{"901": "800", "800": ""}, reply + PostCost, false},
		{"a later post of a thread", []shelved{{id: 901, to: "800"}}, map[string]string{"800": "7"}, []string{"800"},
			map[string]string{"901": "800", "800": ""}, reply + PostCost, false},
		{"two replies to one post", []shelved{{id: 901, to: "800"}, {id: 902, to: "800"}}, map[string]string{"800": "70"}, []string{"800"},
			map[string]string{"901": "800", "902": "800", "800": ""}, reply + 2*PostCost, false},
		{"a reply to a post he bookmarked too", []shelved{{id: 901}, {id: 902, to: "901"}}, nil, nil,
			map[string]string{"901": "", "902": "901"}, reply + PostCost, false},
		{"a reply to a post that is gone", []shelved{{id: 901, by: "70", to: "800"}}, nil, []string{"800"}, map[string]string{"901": ""}, reply, false},
		{"a reply with no money left for the post", []shelved{{id: 901, by: "70", to: "800"}}, map[string]string{"800": "7"}, nil, map[string]string{"901": "800"}, reply, true},
	} {
		s := serveShelf(t)
		s.authors = map[string]string{"7": "someone"}
		s.others = c.others
		s.put(night.Add(-time.Hour), 101, 102, 103, 104)
		first, err := s.read(t, "", &budget{room: store.Micros})
		if err != nil {
			t.Fatal(err)
		}
		s.now = night.Add(24 * time.Hour)
		for _, p := range c.new {
			p.at = s.now
			s.posts = slices.Insert(s.posts, 0, p)
		}
		b := &budget{room: store.Micros}
		var paid sources.Budget = b
		if c.refused {
			spent := &spentAfter{budget: budget{room: store.Micros}, holds: 2}
			b, paid = &spent.budget, spent
		}
		res, err := s.read(t, first.Cursor, paid)
		if err != nil {
			t.Fatal(c.name, err)
		}
		got := map[string]string{}
		for _, it := range res.Items {
			id, _, _ := Post(it.URL)
			on, _, _ := Post(it.Continues)
			got[id] = on
			_, other := c.others[id]
			if it.Bookmarked == other || it.Answered != slices.Contains(slices.Collect(maps.Values(c.want)), id) {
				t.Errorf("%s: post %s is bookmarked %v and answered %v", c.name, id, it.Bookmarked, it.Answered)
			}
			if other && it.Text != "the whole post" {
				t.Errorf("%s: the post it answers says %q, want all of it", c.name, it.Text)
			}
		}
		if !maps.Equal(got, c.want) || !slices.Equal(s.looked, c.looked) || b.spent != c.cost {
			t.Errorf("%s: gave %v, looked up %v and cost %d, want %v, %v and %d", c.name, got, s.looked, b.spent, c.want, c.looked, c.cost)
		}
		if n := Picks(store.Source{Cursor: res.Cursor}); len(n) != 1 || n["https://x.com/someone"] < 4 {
			t.Errorf("%s: the posts bookmarked are counted as %v", c.name, n)
		}
	}
}

// A post answered that X could not be asked for is asked for once more, at the
// next read of the same day, and one that is gone never again.
func TestAPostAnsweredIsAskedForOnceMore(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		others map[string]string
		// down is how many asks for it X refuses, and later when the reads
		// after the first are.
		down  int
		later time.Duration
		// looked is how often each read after the first asked for it, and
		// given how often it came.
		looked, given []int
	}{
		{"X down once", map[string]string{"800": "70"}, 1, time.Hour, []int{1, 0}, []int{1, 0}},
		{"X down twice", map[string]string{"800": "70"}, 2, time.Hour, []int{1, 0}, []int{0, 0}},
		{"a post that is gone", nil, 0, time.Hour, []int{0, 0}, []int{0, 0}},
		{"the next day", map[string]string{"800": "70"}, 1, 24 * time.Hour, []int{0, 0}, []int{0, 0}},
	} {
		s := serveShelf(t)
		s.others, s.down = c.others, c.down
		s.posts = []shelved{{id: 901, by: "70", to: "800", at: night}}
		res, err := s.read(t, "", &budget{room: store.Micros})
		if err != nil || len(res.Items) != 1 || !slices.Equal(s.looked, []string{"800"}) {
			t.Fatalf("%s: the first read gave %+v, %v, and asked for %v", c.name, res.Items, err, s.looked)
		}
		on, _, _ := Post(res.Items[0].Continues)
		if want := c.down > 0; (on == "800") != want {
			t.Errorf("%s: the reply names the post it answers as %q", c.name, on)
		}
		for i := range c.looked {
			s.now = s.now.Add(c.later)
			b := &budget{room: store.Micros}
			if res, err = s.read(t, res.Cursor, b); err != nil {
				t.Fatal(c.name, err)
			}
			if len(s.looked) != c.looked[i] || len(res.Items) != c.given[i] {
				t.Errorf("%s: read %d asked for it %d times and gave %+v, want %d and %d", c.name, i+2, len(s.looked), res.Items, c.looked[i], c.given[i])
			}
			for _, it := range res.Items {
				if id, _, _ := Post(it.URL); id != "800" || !it.Answered || it.Bookmarked || it.Author != "@a_source" {
					t.Errorf("%s: it gave %+v, want the post answered", c.name, it)
				}
			}
		}
	}
}

// shown is the posts of items by their numbers, sorted.
func shown(items []store.Item) []string {
	var ids []string
	for _, it := range items {
		id, _, _ := Post(it.URL)
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// Another account signed in is read as if for the first time, a budget
// with no room for an ask asks nothing, and with no sign-in, or one X
// refuses, nothing is read and the cursor stays.
func TestTheBookmarksAreReadOnlyAsTheAccountSignedIn(t *testing.T) {
	t.Parallel()
	s := serveShelf(t)
	s.put(night.Add(-time.Hour), 901)
	other := kept{User: "41", Known: []string{"901"}}
	raw, _ := json.Marshal(other)
	if res, err := s.read(t, string(raw), &budget{room: store.Micros}); err != nil || len(res.Items) != 1 {
		t.Errorf("another account's bookmarks gave %+v, %v", res.Items, err)
	}
	if _, err := s.read(t, "", &budget{room: PostCost / 2}); !errors.Is(err, store.ErrOverBudget) || len(s.sizes) != 0 {
		t.Errorf("with no room X was asked %v, %v", s.sizes, err)
	}
	var not sources.NotAsked
	if _, err := (Bookmarks{}).Read(context.Background(), sources.Request{Budget: &budget{}}); !errors.As(err, &not) {
		t.Errorf("with no sign-in the read gave %v", err)
	}
	b := &budget{room: store.Micros}
	refused := Bookmarks{Client: s.Client(), API: s.URL, Owner: func(context.Context) (Owner, error) { return Owner{User: "42", Token: "gone"}, nil }}
	if res, err := refused.Read(context.Background(), sources.Request{Budget: b}); err == nil || res.Cursor != "" || b.spent != 0 {
		t.Errorf("a refused read gave %+v, %v, and spent %d", res, err, b.spent)
	}
}

func TestOnlyTheBookmarksPageIsTheBookmarks(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"https://x.com/i/bookmarks":        BookmarksPage,
		"https://twitter.com/i/bookmarks/": BookmarksPage,
		"https://x.com/bookmarks":          "",
		"https://example.org/i/bookmarks":  "",
		"bookmarks":                        "",
	} {
		if got, err := RecogniseBookmarks(text); got != want || err != nil {
			t.Errorf("%q is %q, %v, want %q", text, got, err, want)
		}
	}
}

// Whatever X answers, a post of any account is a post on x.com with a
// number, and never more posts than were asked for.
func FuzzParseBookmarks(f *testing.F) {
	f.Add(fixture(f, "bookmarks.json"), 20)
	f.Add([]byte(`{"meta":{"result_count":0}}`), 1)
	f.Add([]byte(`{"data":[{"id":"1","text":"a","author_id":"2"}],"includes":{"users":[{"id":"2","username":"../i"}]},"meta":{}}`), 5)
	f.Fuzz(func(t *testing.T, doc []byte, most int) {
		most = min(max(most, 1), MaxPosts)
		page, err := parsePosts(doc, "", most)
		if err != nil {
			return
		}
		if len(page.Items) > most || len(page.IDs) > page.Returned {
			t.Fatalf("%d posts and %d numbers of %d returned, at most %d asked", len(page.Items), len(page.IDs), page.Returned, most)
		}
		for _, it := range page.Items {
			if id, _, named := Post(it.URL); id == "" || named != (it.Author != "") {
				t.Fatalf("%+v is no post on X", it)
			}
		}
	})
}

// Whatever X answers about accounts, only handles come out.
func FuzzParseAuthors(f *testing.F) {
	f.Add([]byte(`{"data":[{"id":"71","name":"Example Fi","username":"example_fi"}]}`))
	f.Add([]byte(`{"data":[{"id":"71","username":"../i"}],"errors":[{"value":"72"}]}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		authors, err := parseAuthors(doc)
		if len(authors) > returned(doc) || err != nil && len(authors) > 0 {
			t.Fatalf("%v, %v", authors, err)
		}
		for id, a := range authors {
			if !number.MatchString(id) || !handle.MatchString(a.Handle) {
				t.Fatalf("%q is %+v", id, a)
			}
		}
	})
}
