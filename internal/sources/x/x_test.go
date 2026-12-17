package x

import (
	"context"
	"embed"
	"net/http"
	"net/http/httptest"
	"reflect"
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
	return store.Source{ID: 9, Kind: store.KindX, Address: "https://x.com/example_client", Cursor: cursor, State: store.Active}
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
	if !reflect.DeepEqual(out.Linked, want) {
		t.Errorf("linked %+v: want the title and description X sent beside the link", out.Linked)
	}
	if len(long.Linked) != 0 {
		t.Errorf("a post without links has linked %+v", long.Linked)
	}
	if b.spent != LookupCost+3*PostCost || b.once != LookupCost {
		t.Errorf("spent %d, %d of it once, want a lookup paid once and the three posts X returned", b.spent, b.once)
	}
	q := a.asked[1].URL.Query()
	if q.Get("exclude") != "replies,retweets" || q.Get("max_results") != "100" || q.Get("start_time") != "2026-12-01T00:00:00Z" || q.Get("since_id") != "" ||
		!strings.Contains(q.Get("tweet.fields"), "in_reply_to_user_id") || q.Has("expansions") {
		t.Errorf("asked %s", a.asked[1].URL)
	}
	if res.Cursor != `{"user":"1491234567890123456","since":"1866000000000000003"}` {
		t.Errorf("cursor %s", res.Cursor)
	}
}

// A thread is its author's replies to their own posts, and the reply
// often holds the link, so a reply carries on the post it answers and is
// grouped with it, as Tim asked on 16 December 2026. A reply to someone
// else carries nothing on. X is asked for no more posts than before.
func TestAnAuthorsReplyToTheirOwnPostCarriesItOn(t *testing.T) {
	t.Parallel()
	items, _, returned, err := ParsePosts(fixture(t, "thread.json"), "example_client", MaxPosts)
	if err != nil || returned != 3 || len(items) != 3 {
		t.Fatalf("%d items of %d returned, %v", len(items), returned, err)
	}
	first, reply, other := items[0], items[1], items[2]
	if first.Continues != "" {
		t.Errorf("the thread's first post carries on %q", first.Continues)
	}
	if reply.Continues != first.URL {
		t.Errorf("the author's reply carries on %q, want %s", reply.Continues, first.URL)
	}
	if other.Continues != "" {
		t.Errorf("a reply to someone else carries on %q", other.Continues)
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

func TestTheTokenIsNeverInAnError(t *testing.T) {
	a := serve(t)
	c := sources.Client()
	c.Transport = a.Client().Transport
	_, err := Reader{Client: c, API: a.URL}.Read(context.Background(), sources.Request{Source: account(""), Key: "wrong-secret", Since: since, Budget: &budget{room: store.Micros}})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error %v", err)
	}
}

// An account is its link. An @ means nothing, so @name and a bare name
// are no account, as Tim asked on 17 December 2026.
func TestHandle(t *testing.T) {
	for in, want := range map[string]string{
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
	for _, bad := range []string{"@example_client", "example_client", "@", "https://x.com/a-b", "https://x.com/sixteen_letters_", "https://evil.example/x", "http://x.com/a", "../a", "https://x.com/i/web/status/1", "https://x.com/search?q=eth", "https://x.com/I/article/2"} {
		if _, err := Handle(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// A build before 17 December 2026 kept an account as @name, which is
// written as its link once, and nothing else is.
func TestAnOlderAccountIsItsLink(t *testing.T) {
	for in, want := range map[string]string{
		"@example_client":              "https://x.com/example_client",
		"example_client":               "",
		"@a-b":                         "",
		"https://x.com/example_client": "",
	} {
		if got := Older(in); got != want {
			t.Errorf("%q is %q, want %q", in, got, want)
		}
	}
}

// Untrusted bytes: whatever X says, a post is a page of the account on
// x.com with plain text of a bounded length, at most as many as asked.
func FuzzParsePosts(f *testing.F) {
	f.Add(fixture(f, "posts.json"), 5)
	f.Add(fixture(f, "none.json"), 5)
	f.Add(fixture(f, "thread.json"), 5)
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
			if c := strings.TrimPrefix(it.Continues, "https://x.com/example_client/status/"); it.Continues != "" && (c == it.Continues || !number.MatchString(c)) {
				t.Fatalf("carries on %q", it.Continues)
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

// A link to a post names the post by its number however it is written,
// with the account when the link names one, so a quote, a link to its
// picture and the post itself are one post. A page of the account, of
// X's own, or of another site is no post.
func TestALinkToAPostNamesThePost(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		link, id, page string
		named          bool
	}{
		{"https://x.com/VitalikButerin/status/2131050822008263015", "2131050822008263015", "https://x.com/VitalikButerin/status/2131050822008263015", true},
		{"https://twitter.com/ethlabs_org/status/21?s=20", "21", "https://x.com/ethlabs_org/status/21", true},
		{"https://www.x.com/ethlabs_org/status/21/photo/1", "21", "https://x.com/ethlabs_org/status/21", true},
		{"http://x.com/ethlabs_org/status/21", "21", "https://x.com/ethlabs_org/status/21", true},
		{"https://x.com/i/status/21", "21", "https://x.com/i/status/21", false},
		{"https://x.com/i/web/status/21", "21", "https://x.com/i/status/21", false},
		{"https://x.com/ethlabs_org", "", "", false},
		{"https://x.com/search/status/21", "", "", false},
		{"https://x.com/ethlabs_org/status/abc", "", "", false},
		{"https://x.com/a-b/status/21", "", "", false},
		{"https://example.org/ethlabs_org/status/21", "", "", false},
		{"ftp://x.com/ethlabs_org/status/21", "", "", false},
	} {
		id, page, named := Post(c.link)
		if id != c.id || page != c.page || named != c.named {
			t.Errorf("Post(%q) = %q, %q, %v, want %q, %q, %v", c.link, id, page, named, c.id, c.page, c.named)
		}
	}
}

// Untrusted text: a link from anybody's post names a post only by a
// number, as a link to x.com with nothing else in it.
func FuzzPost(f *testing.F) {
	f.Add("https://x.com/ethlabs_org/status/21/photo/1")
	f.Add("https://x.com/i/web/status/21")
	f.Fuzz(func(t *testing.T, link string) {
		id, page, named := Post(link)
		if id == "" {
			if page != "" || named {
				t.Fatalf("no post but %q, %v", page, named)
			}
			return
		}
		again, same, alike := Post(page)
		if !number.MatchString(id) || again != id || same != page || alike != named {
			t.Fatalf("%q gave %q, %q, %v, read again %q, %q, %v", link, id, page, named, again, same, alike)
		}
		if !strings.HasPrefix(page, "https://x.com/") || !strings.HasSuffix(page, "/status/"+id) {
			t.Fatalf("page %q", page)
		}
	})
}
