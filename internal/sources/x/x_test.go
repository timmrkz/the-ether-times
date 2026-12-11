package x

import (
	"context"
	"embed"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Answers of X's API in its shapes, written by hand, since the API is
// not reachable from where the tests are written.
//
//go:embed testdata
var testdata embed.FS

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

var since = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// budget is a month with room left, counting what was held and spent.
type budget struct {
	mu                sync.Mutex
	room, spent, once int64
	holds             int
}

func (b *budget) Hold(most int64) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.holds++
	take := min(most, b.room)
	b.room -= take
	return take
}

func (b *budget) Spend(held, spent int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if spent > held {
		panic("spent more than was held")
	}
	b.room += held - spent
	b.spent += spent
}

func (b *budget) Once(held, spent int64) {
	b.Spend(held, spent)
	b.mu.Lock()
	b.once += spent
	b.mu.Unlock()
}

// api is X's API: the account, and its posts, none after the newest.
type api struct {
	*httptest.Server
	asked []*http.Request
}

func serve(t *testing.T) *api {
	t.Helper()
	a := &api{}
	a.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.asked = append(a.asked, r)
		if r.Header.Get("Authorization") != "Bearer x-secret" {
			http.Error(w, `{"title":"Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/2/users/by/username/example_client":
			_, _ = w.Write(fixture(t, "user.json"))
		case "/2/users/1491234567890123456/tweets":
			if r.URL.Query().Get("since_id") == "1866000000000000003" {
				_, _ = w.Write(fixture(t, "none.json"))
				return
			}
			_, _ = w.Write(fixture(t, "posts.json"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *api) read(src store.Source, b sources.Budget) (sources.Result, error) {
	c := sources.Client()
	c.Transport = a.Client().Transport
	return Reader{Client: c, API: a.URL}.Read(context.Background(), sources.Request{Source: src, Key: "x-secret", Since: since, Budget: b})
}

func account(cursor string) store.Source {
	return store.Source{ID: 9, Kind: store.KindX, Address: "@example_client", Cursor: cursor, State: store.Active}
}

func TestTheFirstReadLooksTheAccountUpOnceAndReadsItsPosts(t *testing.T) {
	a := serve(t)
	b := &budget{room: store.Micros}
	res, err := a.read(account(""), b)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("%d items, want the two posts with words", len(res.Items))
	}
	long, out := res.Items[0], res.Items[1]
	if !strings.HasPrefix(long.Text, "A long post that X cut short in its text field") {
		t.Errorf("text %q: want the whole long post", long.Text)
	}
	if out.URL != "https://x.com/example_client/status/1866000000000000003" || out.Author != "@example_client" || out.Kind != "post" || out.Source != 9 {
		t.Errorf("item %+v", out)
	}
	if len(out.Links) != 1 || out.Links[0] != "https://github.com/example/client/releases/tag/v2.4.0" {
		t.Errorf("links %v: want the t.co link where X unwound it, without its tracking", out.Links)
	}
	want := []store.Linked{{URL: out.Links[0], Title: "Release v2.4.0 · example/client", Text: "Fork-ready release & mainnet date."}}
	if !slices.Equal(out.Linked, want) {
		t.Errorf("linked %+v: want the title and description X sent beside the link", out.Linked)
	}
	if len(long.Linked) != 0 {
		t.Errorf("a post without links has linked %+v", long.Linked)
	}
	if b.spent != LookupCost+3*PostCost || b.once != LookupCost {
		t.Errorf("spent %d, %d of it once, want a lookup paid once and the three posts X returned", b.spent, b.once)
	}
	q := a.asked[1].URL.Query()
	if q.Get("exclude") != "replies,retweets" || q.Get("max_results") != "100" || q.Get("start_time") != "2026-12-01T00:00:00Z" || q.Get("since_id") != "" {
		t.Errorf("asked %s", a.asked[1].URL)
	}
	if res.Cursor != `{"user":"1491234567890123456","since":"1866000000000000003"}` {
		t.Errorf("cursor %s", res.Cursor)
	}
}

// The spec's done-when: no post is read twice, and a second collection
// that finds nothing costs nothing.
func TestASecondReadAsksOnlyForNewerPosts(t *testing.T) {
	a := serve(t)
	b := &budget{room: store.Micros}
	first, _ := a.read(account(""), b)
	spent := b.spent
	second, err := a.read(account(first.Cursor), b)
	if err != nil || len(second.Items) != 0 || second.Cursor != first.Cursor {
		t.Errorf("%+v, %v", second, err)
	}
	if b.spent != spent {
		t.Errorf("the second read cost %d", b.spent-spent)
	}
	if len(a.asked) != 3 || a.asked[2].URL.Query().Get("since_id") != "1866000000000000003" {
		t.Errorf("asked %d times, last %s: want no lookup and the since_id", len(a.asked), a.asked[len(a.asked)-1].URL)
	}
}

// The spec's done-when: the budget stops calls. With room for fewer
// posts than X returns at the least, nothing is asked, and a lookup paid
// for is kept.
func TestTheBudgetStopsCalls(t *testing.T) {
	a := serve(t)
	b := &budget{room: LookupCost + (MinPosts-1)*PostCost}
	res, err := a.read(account(""), b)
	if err != store.ErrOverBudget {
		t.Fatalf("error %v, want the budget spent", err)
	}
	if len(a.asked) != 1 || b.spent != LookupCost || !strings.Contains(res.Cursor, `"user":"1491234567890123456"`) {
		t.Errorf("asked %d, spent %d, cursor %q: want the lookup alone, kept", len(a.asked), b.spent, res.Cursor)
	}
	b.room = 20 * PostCost
	if _, err := a.read(account(res.Cursor), b); err != nil {
		t.Fatal(err)
	}
	if got := a.asked[1].URL.Query().Get("max_results"); got != "20" {
		t.Errorf("max_results %s, want as many as the budget had room for", got)
	}
	if b.room+b.spent != 20*PostCost+LookupCost {
		t.Errorf("room %d and spent %d: what was held and not spent goes back", b.room, b.spent)
	}
}

func TestRepliesCanBeLetIn(t *testing.T) {
	a := serve(t)
	src := account(`{"user":"1491234567890123456"}`)
	src.Replies = true
	if _, err := a.read(src, &budget{room: store.Micros}); err != nil {
		t.Fatal(err)
	}
	if got := a.asked[0].URL.Query().Get("exclude"); got != "retweets" {
		t.Errorf("exclude %q", got)
	}
}

func TestTheTokenIsNeverInAnError(t *testing.T) {
	a := serve(t)
	c := sources.Client()
	c.Transport = a.Client().Transport
	_, err := Reader{Client: c, API: a.URL}.Read(context.Background(), sources.Request{Source: account(""), Key: "wrong-secret", Since: since, Budget: &budget{room: store.Micros}})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error %v", err)
	}
}

func TestHandle(t *testing.T) {
	for in, want := range map[string]string{
		"@example_client":                       "example_client",
		"example_client":                        "example_client",
		"https://x.com/example_client":          "example_client",
		"https://twitter.com/example_client/":   "example_client",
		"https://x.com/example_client/status/1": "example_client",
	} {
		if got, err := Handle(in); err != nil || got != want {
			t.Errorf("%s gave %q, %v", in, got, err)
		}
	}
	// X's own pages, like a post linked as x.com/i/web/status/1, name no
	// account.
	for _, bad := range []string{"@", "@a-b", "@sixteen_letters_", "https://evil.example/x", "http://x.com/a", "../a", "https://x.com/i/web/status/1", "https://x.com/search?q=eth", "https://x.com/I/article/2"} {
		if _, err := Handle(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// Untrusted bytes: whatever X says, a post is a page of the account on
// x.com with plain text of a bounded length, at most as many as asked.
func FuzzParsePosts(f *testing.F) {
	f.Add(fixture(f, "posts.json"), 5)
	f.Add(fixture(f, "none.json"), 5)
	f.Fuzz(func(t *testing.T, doc []byte, most int) {
		most = max(1, most%(MaxPosts+1))
		items, newest, returned, err := ParsePosts(doc, "example_client", most)
		if err != nil {
			return
		}
		if len(items) > most || len(items) > returned || (newest != "" && !number.MatchString(newest)) {
			t.Fatalf("%d items of %d returned, at most %d, newest %q", len(items), returned, most, newest)
		}
		for _, it := range items {
			if !strings.HasPrefix(it.URL, "https://x.com/example_client/status/") || !number.MatchString(strings.TrimPrefix(it.URL, "https://x.com/example_client/status/")) {
				t.Fatalf("link %q", it.URL)
			}
			if it.Text == "" || !utf8.ValidString(it.Text) || utf8.RuneCountInString(it.Text) > sources.MaxText || strings.ContainsAny(it.Text, "\n\r\t") {
				t.Fatalf("text %q", it.Text)
			}
			for _, l := range it.Links {
				if len(l) > sources.MaxLink || !(strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://")) {
					t.Fatalf("link %q", l)
				}
			}
		}
	})
}

func FuzzParseUser(f *testing.F) {
	f.Add(fixture(f, "user.json"))
	f.Fuzz(func(t *testing.T, doc []byte) {
		id, err := ParseUser(doc)
		if err == nil && !number.MatchString(id) {
			t.Fatalf("user ID %q", id)
		}
	})
}

// A post names the accounts written with an @ at the start of a word,
// each once whatever its case, and an email address names nobody.
func TestMentions(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"Great thread by @Talked, and @twice agrees with @talked", []string{"@Talked", "@twice"}},
		{"(@a_b) said:@c.", []string{"@a_b", "@c"}},
		{"mail me@example.org or @@double", nil},
		{"@sixteen_letters_ is too long", nil},
		{"", nil},
	} {
		if got := Mentions(c.text); !slices.Equal(got, c.want) {
			t.Errorf("Mentions(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

// Untrusted text: whatever a post says, its mentions are X handles, each
// once in any letters.
func FuzzMentions(f *testing.F) {
	for _, seed := range []string{"Great thread by @Talked, and @twice agrees", "me@example.org", "@a@b @c_d1 @@e", "@ünïcode @x​@y", ""} {
		f.Add(seed)
	}
	handle := regexp.MustCompile(`^@[A-Za-z0-9_]{1,15}$`)
	f.Fuzz(func(t *testing.T, text string) {
		seen := map[string]bool{}
		for _, m := range Mentions(text) {
			if !handle.MatchString(m) || seen[strings.ToLower(m)] {
				t.Fatalf("Mentions(%q) gave %q", text, m)
			}
			seen[strings.ToLower(m)] = true
		}
	})
}
