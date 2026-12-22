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
}

type shelved struct {
	id int
	at time.Time
	// by is its author's user ID, 7 when empty.
	by string
}

func serveShelf(t *testing.T) *shelf {
	t.Helper()
	s := &shelf{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer user-token" || r.URL.Path != "/2/users/42/bookmarks" && r.URL.Path != "/2/users" {
			http.Error(w, `{"title":"Forbidden"}`, http.StatusForbidden)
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
			data = append(data, map[string]any{"id": strconv.Itoa(p.id), "text": "post", "author_id": cmp.Or(p.by, "7"), "created_at": p.at})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "meta": meta})
	}))
	t.Cleanup(s.Close)
	return s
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
	s.sizes, s.asked = nil, nil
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

// The first read goes on past the four newest only as long as their
// posts are recent, and leaves the bookmarks of long ago alone for good.
func TestTheFirstReadLeavesOldBookmarksAlone(t *testing.T) {
	t.Parallel()
	s := serveShelf(t)
	s.put(night.Add(-90*24*time.Hour), 101, 102, 103, 104, 105, 106, 107, 108, 109, 110)
	s.put(night.Add(-time.Hour), 201, 202, 203, 204, 205, 206)
	b := &budget{room: 10 * store.Micros}
	res, err := s.read(t, "", b)
	if got := shown(res.Items); err != nil || !slices.Equal(got, []string{"201", "202", "203", "204", "205", "206"}) || !slices.Equal(s.sizes, []string{"4", "5", "6", "7"}) {
		t.Errorf("it gave %v, %v, asking for %v", got, err, s.sizes)
	}
	if b.spent != 7*PostCost {
		t.Errorf("it cost %d, want each of the 7 posts once", b.spent)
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
	s.put(night.Add(-time.Hour), 101, 102, 103, 104, 105)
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
	step("the first read", 5*PostCost+LookupCost, []string{"7"}, "@someone", "@someone", "@someone", "@someone", "@someone")
	step("a second Collect that day", 0, nil)
	s.now = night.Add(24 * time.Hour)
	step("the day after", PostCost, nil)
	step("a second Collect the day after", 0, nil)
	s.now = night.Add(48 * time.Hour)
	s.posts = slices.Insert(s.posts, 0, shelved{901, night, "70"}, shelved{902, night, "7"})
	step("two new of authors it knows", 3*PostCost, nil, "@a_source", "@someone")
	s.posts = slices.Insert(s.posts, 0, shelved{903, night, "8"})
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

// With nothing new a read asks for one post. A new bookmark is given
// once, however old its post is, and as many as were made since come at
// once, one more asked for only while all so far are new. A bookmark
// removed brings none back, and one no longer known is no old one taken
// for new. An old one bookmarked again hides none made before it.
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
		{"four new", 30, func(s *shelf) { s.put(old, 901, 902, 903, 904) }, []string{"901", "902", "903", "904"}, []string{"1", "2", "3", "4", "5"}},
		{"twelve new", 30, func(s *shelf) { s.put(old, 901, 902, 903, 904, 905, 906, 907, 908, 909, 910, 911, 912) },
			[]string{"901", "902", "903", "904", "905", "906", "907", "908", "909", "910", "911", "912"}, []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13"}},
		{"the newest removed", 30, func(s *shelf) { s.posts = s.posts[1:] }, nil, []string{"1", "2"}},
		{"the newest shown no more", 30, func(s *shelf) { s.hidden = s.posts[0].id }, nil, []string{"1", "2", "3"}},
		{"an old one again over a new one", 30, func(s *shelf) {
			s.put(old, 901)
			s.again(3)
		}, []string{"901"}, []string{"1", "2", "3"}},
		{"an old one again under new ones and over others", 30, func(s *shelf) {
			s.put(old, 901, 902)
			s.again(5)
			s.put(old, 903, 904, 905)
		}, []string{"901", "902", "903", "904", "905"}, []string{"1", "2", "3", "4", "5", "6", "7"}},
		{"every known one removed", 90, func(s *shelf) { s.posts = s.posts[few:] }, nil, []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15", "16", "17", "18", "19", "20"}},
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
			if err != nil || len(first.Items) != min(c.had, few) {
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

// Once every bookmark is known it stays so while new ones come, so when
// the known ones are all taken off, one of an old post is still new.
func TestEveryBookmarkStaysKnown(t *testing.T) {
	t.Parallel()
	old := night.Add(-90 * 24 * time.Hour)
	s := serveShelf(t)
	s.put(old, 101, 102, 103)
	b := &budget{room: 10 * store.Micros}
	first, err := s.read(t, "", b)
	if err != nil {
		t.Fatal(err)
	}
	s.put(old, 201)
	second, err := s.read(t, first.Cursor, b)
	if err != nil || len(second.Items) != 1 {
		t.Fatalf("the second read gave %+v, %v", second.Items, err)
	}
	s.posts = nil
	for i := range 60 {
		s.put(old, 301+i)
	}
	if third, err := s.read(t, second.Cursor, b); err != nil || len(third.Items) != most {
		t.Errorf("the third read gave %d, %v, want the %d of one read", len(third.Items), err, most)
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
	other := kept{User: "41", Known: []string{"901"}, All: true}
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
