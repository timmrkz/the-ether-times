package x

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	// hidden is a post X no longer shows, left out of its answer.
	hidden int
	// folders are the folders by name, each with its posts, nil for an
	// account X shows none to. quiet has X stop at a folder's first page
	// with no word of more, and asked is each folder call.
	folders map[string][]int
	quiet   bool
	asked   []string
	// whole is a fixture answered in place of posts, when set.
	whole []byte
}

type shelved struct {
	id int
	at time.Time
}

func serveShelf(t *testing.T) *shelf {
	t.Helper()
	s := &shelf{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer user-token" || !strings.HasPrefix(r.URL.Path, "/2/users/42/bookmarks") {
			http.Error(w, `{"title":"Forbidden"}`, http.StatusForbidden)
			return
		}
		if folder, ok := strings.CutPrefix(r.URL.Path, "/2/users/42/bookmarks/folders"); ok {
			s.folder(w, strings.TrimPrefix(folder, "/"), r.URL.Query())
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
			data = append(data, map[string]any{"id": strconv.Itoa(p.id), "text": "post", "author_id": "7", "created_at": p.at})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "meta": meta})
	}))
	t.Cleanup(s.Close)
	return s
}

// folder answers for the folders, numbered from 1 by name, and for the
// posts of the one numbered id, a page of 20 from the token on.
func (s *shelf) folder(w http.ResponseWriter, id string, q url.Values) {
	s.asked = append(s.asked, id+q.Get("pagination_token"))
	if s.folders == nil {
		http.Error(w, `{"title":"Forbidden"}`, http.StatusForbidden)
		return
	}
	names := slices.Sorted(maps.Keys(s.folders))
	data := []map[string]string{}
	meta := map[string]string{}
	if id == "" {
		for i, name := range names {
			data = append(data, map[string]string{"id": strconv.Itoa(i + 1), "name": name})
		}
	} else {
		n, _ := strconv.Atoi(id)
		posts := s.folders[names[n-1]]
		from, _ := strconv.Atoi(strings.TrimPrefix(q.Get("pagination_token"), "from"))
		for _, p := range posts[from:min(from+20, len(posts))] {
			data = append(data, map[string]string{"id": strconv.Itoa(p)})
		}
		if from+20 < len(posts) && !s.quiet {
			meta["next_token"] = "from" + strconv.Itoa(from+20)
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "meta": meta})
}

func (s *shelf) read(t *testing.T, cursor string, b sources.Budget) (sources.Result, error) {
	t.Helper()
	s.sizes, s.asked = nil, nil
	c := sources.Client()
	c.Transport = s.Client().Transport
	r := Bookmarks{Client: c, API: s.URL, Now: func() time.Time { return night },
		Owner: func(context.Context) (Owner, error) { return Owner{User: "42", Token: "user-token"}, nil }}
	return r.Read(context.Background(), sources.Request{Source: store.Source{ID: 5, Kind: store.KindBookmarks, Address: BookmarksPage, Cursor: cursor}, Budget: b})
}

// put bookmarks the posts ids, the last one last, each posted at.
func (s *shelf) put(at time.Time, ids ...int) {
	for _, id := range ids {
		s.posts = slices.Insert(s.posts, 0, shelved{id, at})
	}
}

// The first read gives what was bookmarked of the last two days, each
// post with its author's page, its words and its link, and marked as
// Tim's pick, and leaves the bookmarks of long ago alone, for good. A
// post whose author X did not send is linked by its number.
func TestTheFirstReadOfTheBookmarksTakesTheFreshOnes(t *testing.T) {
	t.Parallel()
	s := serveShelf(t)
	s.whole = fixture(t, "bookmarks.json")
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
	want := []string{"https://x.com/i/status/2003000000000000002  ",
		"https://x.com/ethswarm/status/2003000000000000003 @ethswarm Swarm",
		"https://x.com/example_fi/status/2003000000000000004 @example_fi Example Fi"}
	if !slices.Equal(got, want) {
		t.Fatalf("the first read gave %q, want %q", got, want)
	}
	if l := res.Items[2]; len(l.Links) != 1 || l.Links[0] != "https://example.org/lending" || l.ID != sources.ItemID("x", "2003000000000000004") {
		t.Errorf("the post has %+v", l)
	}
	// Four posts and two authors.
	if b.spent != 4*PostCost+2*LookupCost {
		t.Errorf("it cost %d", b.spent)
	}
	if again, err := s.read(t, res.Cursor, b); err != nil || len(again.Items) != 0 {
		t.Errorf("read again it gave %+v, %v", again.Items, err)
	}
}

// With nothing new a read asks for two posts. A new bookmark is given
// once, however old its post is, and as many as were made since come
// at once. A bookmark removed brings none back, and one no longer known
// is no old one taken for new. An old one bookmarked again hides none
// made before it, and once a newest one X shows no more is read past, a
// read asks for two again.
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
		{"nothing new", 30, func(*shelf) {}, nil, []string{"2"}},
		{"one new, of an old post", 30, func(s *shelf) { s.put(old, 901) }, []string{"901"}, []string{"2", "10"}},
		{"twelve new", 30, func(s *shelf) { s.put(old, 901, 902, 903, 904, 905, 906, 907, 908, 909, 910, 911, 912) },
			[]string{"901", "902", "903", "904", "905", "906", "907", "908", "909", "910", "911", "912"}, []string{"2", "10", "50"}},
		{"the newest removed", 30, func(s *shelf) { s.posts = s.posts[1:] }, nil, []string{"2", "10"}},
		{"the newest shown no more", 30, func(s *shelf) { s.hidden = s.posts[0].id }, nil, []string{"2", "10"}},
		{"an old one again over a new one", 30, func(s *shelf) {
			s.put(old, 901)
			again := s.posts[5]
			s.posts = slices.Insert(slices.Delete(s.posts, 5, 6), 0, again)
		}, []string{"901"}, []string{"2", "10"}},
		{"an old one again over many new ones", 90, func(s *shelf) {
			s.put(old, 901, 902, 903, 904, 905, 906, 907, 908, 909, 910, 911)
			again := s.posts[12]
			s.posts = slices.Insert(slices.Delete(s.posts, 12, 13), 0, again)
		}, []string{"901", "902", "903", "904", "905", "906", "907", "908", "909", "910", "911"}, []string{"2", "10", "50"}},
		{"every known one removed", 90, func(s *shelf) { s.posts = s.posts[firstAsk:] }, nil, []string{"2", "10", "50"}},
		{"the first one ever", 0, func(s *shelf) { s.put(old, 901) }, []string{"901"}, []string{"2", "10"}},
		{"all removed, then one", 3, func(s *shelf) { s.posts = nil; s.put(old, 901) }, []string{"901"}, []string{"2", "10"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := serveShelf(t)
			for i := range c.had {
				s.put(old, 100+i)
			}
			b := &budget{room: 10 * store.Micros}
			first, err := s.read(t, "", b)
			if err != nil || len(first.Items) != 0 {
				t.Fatalf("the first read gave %+v, %v, want no post that old", first.Items, err)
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
			if last, err := s.read(t, res.Cursor, b); err != nil || len(last.Items) != 0 || !slices.Equal(s.sizes, []string{"2"}) {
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
	s.put(old, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112)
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
	if third, err := s.read(t, second.Cursor, b); err != nil || len(third.Items) != 50 {
		t.Errorf("the third read gave %d, %v, want the 50 of one read", len(third.Items), err)
	}
}

// Once the account has a folder Brief, only the bookmarks in it are
// picks, however old their posts. A folder X shows only a part of, or
// not at all, loses none: what may be in it counts as it did without
// one. With nothing new no folder is asked for.
func TestOnlyTheFolderForTheBriefIsPicked(t *testing.T) {
	t.Parallel()
	old, fresh := night.Add(-90*24*time.Hour), night.Add(-time.Hour)
	long := make([]int, 0, 41)
	for i := range 40 {
		long = append(long, 1000+i)
	}
	for _, c := range []struct {
		name    string
		folders map[string][]int
		quiet   bool
		first   []string
		second  []string
		asked   []string
	}{
		{"in Brief and beside it", map[string][]int{"Read later": {102, 202}, "brief ": {101, 201}}, false, []string{"101"}, []string{"201"}, []string{"", "2"}},
		{"none in Brief", map[string][]int{"Brief": {}}, false, nil, nil, []string{"", "1"}},
		{"no such folder", map[string][]int{"Read later": {101}}, false, []string{"102"}, []string{"201", "202"}, []string{""}},
		{"X shows no folders", nil, false, []string{"102"}, []string{"201", "202"}, []string{""}},
		{"on a later page of Brief", map[string][]int{"Brief": append(slices.Clone(long), 201)}, false, nil, []string{"201"}, []string{"", "1", "1from20", "1from40"}},
		{"X quiet about the rest of Brief", map[string][]int{"Brief": append(slices.Clone(long), 201)}, true, []string{"102"}, []string{"201", "202"}, []string{"", "1"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := serveShelf(t)
			s.folders, s.quiet = c.folders, c.quiet
			s.put(old, 101)
			s.put(fresh, 102)
			b := &budget{room: 10 * store.Micros}
			first, err := s.read(t, "", b)
			if err != nil || !slices.Equal(shown(first.Items), c.first) {
				t.Errorf("the first read gave %v, %v, want %v", shown(first.Items), err, c.first)
			}
			s.put(fresh, 201, 202)
			second, err := s.read(t, first.Cursor, b)
			if err != nil || !slices.Equal(shown(second.Items), c.second) || !slices.Equal(s.asked, c.asked) {
				t.Errorf("the second read gave %v, %v, asking %q, want %v, asking %q", shown(second.Items), err, s.asked, c.second, c.asked)
			}
			if last, err := s.read(t, second.Cursor, b); err != nil || len(last.Items) != 0 || len(s.asked) != 0 {
				t.Errorf("with nothing new it gave %v, %v, asking %q", shown(last.Items), err, s.asked)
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

// With too little room for the folders nothing is read and the cursor
// stays, so the bookmarks wait for the budget and none is lost.
func TestNoRoomForTheFolderKeepsTheBookmarksNew(t *testing.T) {
	t.Parallel()
	s := serveShelf(t)
	s.put(night.Add(-time.Hour), 901)
	b := &spentAfter{budget: budget{room: store.Micros}, holds: 1}
	if res, err := s.read(t, "", b); !errors.Is(err, store.ErrOverBudget) || res.Cursor != "" {
		t.Errorf("it gave %+v, %v", res, err)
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
	if _, err := s.read(t, "", &budget{room: PostCost}); !errors.Is(err, store.ErrOverBudget) || len(s.sizes) != 0 {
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

// Whatever X answers about the folders, only numbers come out, never
// more than it gave.
func FuzzParseFolder(f *testing.F) {
	f.Add([]byte(`{"data":[{"id":"1","name":"Brief"}],"meta":{"result_count":1}}`))
	f.Add([]byte(`{"data":[{"id":"2003000000000000004"},{"id":"../7"}],"meta":{"next_token":"9"}}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		l, err := parseFolder(doc)
		if len(l.Data) > l.returned || err != nil && len(l.Data) > 0 {
			t.Fatalf("%d of %d returned, %v", len(l.Data), l.returned, err)
		}
		for _, d := range l.Data {
			if !number.MatchString(d.ID) {
				t.Fatalf("%q is no number", d.ID)
			}
		}
	})
}
