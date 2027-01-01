package x

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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
	// largest is the most one Hold asked for.
	largest int64
}

func (b *budget) Hold(most int64) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.holds++
	b.largest = max(b.largest, most)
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
	if long.Text != "A long post that X cut short in its text field, and whose whole words are in note_tweet.\nIt explains the fork's timeline in detail." {
		t.Errorf("text %q: want the whole long post in its lines", long.Text)
	}
	if out.URL != "https://x.com/example_client/status/1866000000000000003" || out.Author != "@example_client" || out.Name != "Example Client" || out.Kind != "post" || out.Source != 9 {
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
	// The account's own name came with the lookup, and is kept with its
	// user ID, so the next read's posts carry it too.
	if res.Cursor != `{"user":"1491234567890123456","name":"Example Client","since":"1866000000000000003"}` {
		t.Errorf("cursor %s", res.Cursor)
	}
}

// A thread is its author's replies to their own posts, and the reply
// often holds the link, so a reply carries on the post it answers and is
// grouped with it, as Tim asked on 16 December 2026. A reply to someone
// else carries nothing on. X is asked for no more posts than before.
func TestAnAuthorsReplyToTheirOwnPostCarriesItOn(t *testing.T) {
	t.Parallel()
	page, err := ParsePosts(fixture(t, "thread.json"), "example_client", MaxPosts)
	items := page.Items
	if err != nil || page.Returned != 3 || len(items) != 3 {
		t.Fatalf("%d items of %d returned, %v", len(items), page.Returned, err)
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
		page, err := ParsePosts(doc, "example_client", most)
		if err != nil {
			return
		}
		items := page.Items
		if len(items) > most || len(items) > page.Returned || (page.Newest != "" && !number.MatchString(page.Newest)) || (page.Oldest == "") != (page.Newest == "") {
			t.Fatalf("%d items of %d returned, at most %d, newest %q, oldest %q", len(items), page.Returned, most, page.Newest, page.Oldest)
		}
		if page.Next != "" && !pageToken.MatchString(page.Next) {
			t.Fatalf("next page %q", page.Next)
		}
		for _, it := range items {
			if !strings.HasPrefix(it.URL, "https://x.com/example_client/status/") || !number.MatchString(strings.TrimPrefix(it.URL, "https://x.com/example_client/status/")) {
				t.Fatalf("link %q", it.URL)
			}
			if c := strings.TrimPrefix(it.Continues, "https://x.com/example_client/status/"); it.Continues != "" && (c == it.Continues || !number.MatchString(c)) {
				t.Fatalf("carries on %q", it.Continues)
			}
			if it.Text == "" || !utf8.ValidString(it.Text) || utf8.RuneCountInString(it.Text) > sources.MaxText || strings.ContainsAny(it.OneLine(), "\n\r\t") {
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
		id, name, err := ParseUser(doc)
		if err == nil && !number.MatchString(id) {
			t.Fatalf("user ID %q", id)
		}
		if name != store.AccountName(name) || utf8.RuneCountInString(name) > store.MaxTagName {
			t.Fatalf("name %q is not one plain line of at most %d letters", name, store.MaxTagName)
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

// timeline is X's API for one account's posts, as many as a test gives,
// answering since_id, until_id, max_results and pagination_token the way
// X does: the newest first, a page at a time.
type timeline struct {
	*httptest.Server
	mu    sync.Mutex
	posts []int64
	asked int
	// refuse says X answers an ask with until_id with a 400.
	refuse bool
}

func (tl *timeline) add(from, to int64) {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	for id := from; id <= to; id++ {
		tl.posts = append(tl.posts, id)
	}
}

func newTimeline(t *testing.T) *timeline {
	t.Helper()
	tl := &timeline{}
	tl.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tl.mu.Lock()
		defer tl.mu.Unlock()
		tl.asked++
		q := r.URL.Query()
		if tl.refuse && q.Get("until_id") != "" {
			http.Error(w, `{"title":"Invalid Request"}`, http.StatusBadRequest)
			return
		}
		num := func(k string, or int64) int64 {
			if q.Get(k) == "" {
				return or
			}
			n, err := strconv.ParseInt(q.Get(k), 10, 64)
			if err != nil {
				t.Errorf("%s=%q", k, q.Get(k))
			}
			return n
		}
		since, until, most := num("since_id", 0), num("until_id", 1<<62), num("max_results", 10)
		if most < MinPosts || most > MaxPosts {
			t.Errorf("max_results=%d", most)
		}
		var in []int64
		for i := len(tl.posts) - 1; i >= 0; i-- {
			if id := tl.posts[i]; id > since && id < until {
				in = append(in, id)
			}
		}
		from := 0
		if p := q.Get("pagination_token"); p != "" {
			n, err := strconv.Atoi(strings.TrimPrefix(p, "p"))
			if err != nil {
				t.Errorf("pagination_token=%q", p)
			}
			from = n
		}
		page := in[min(from, len(in)):min(from+int(most), len(in))]
		var data []string
		for _, id := range page {
			at := postedAt(id)
			data = append(data, fmt.Sprintf(`{"id":"%d","text":"Post %d","created_at":%q}`, id, id, at.Format(time.RFC3339)))
		}
		meta := fmt.Sprintf(`"result_count":%d`, len(page))
		if len(page) > 0 {
			meta += fmt.Sprintf(`,"newest_id":"%d","oldest_id":"%d"`, page[0], page[len(page)-1])
		}
		if from+len(page) < len(in) {
			meta += fmt.Sprintf(`,"next_token":"p%d"`, from+len(page))
		}
		_, _ = fmt.Fprintf(w, `{"data":[%s],"meta":{%s}}`, strings.Join(data, ","), meta)
	}))
	t.Cleanup(tl.Close)
	return tl
}

func (tl *timeline) read(t *testing.T, cursor string, b sources.Budget) sources.Result {
	t.Helper()
	return tl.readFrom(t, since, cursor, b)
}

// readFrom is read for a brief whose window starts at from.
func (tl *timeline) readFrom(t *testing.T, from time.Time, cursor string, b sources.Budget) sources.Result {
	t.Helper()
	c := sources.Client()
	c.Transport = tl.Client().Transport
	res, err := Reader{Client: c, API: tl.URL}.Read(context.Background(), sources.Request{Source: account(cursor), Key: "x-secret", Since: from, Budget: b})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// readMost is read with a cut-off of most posts, see sources.Request.Most.
func (tl *timeline) readMost(t *testing.T, cursor string, b sources.Budget, most int) sources.Result {
	t.Helper()
	c := sources.Client()
	c.Transport = tl.Client().Transport
	res, err := Reader{Client: c, API: tl.URL}.Read(context.Background(), sources.Request{Source: account(cursor), Key: "x-secret", Since: since, Budget: b, Most: most})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// postedAt is when the timeline's post id was posted, a minute apart.
func postedAt(id int64) time.Time {
	return time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC).Add(time.Duration(id) * time.Minute)
}

// numbers are the posts items are, by their number.
func numbers(items []store.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, strings.TrimPrefix(it.URL, "https://x.com/example_client/status/"))
	}
	return out
}

func span(from, to int) []string {
	var out []string
	for id := from; id <= to; id++ {
		out = append(out, strconv.Itoa(id))
	}
	return out
}

// A read the budget cut short reads the posts it had no room for the
// next time, before the newer ones, and pays for no post twice, issue
// 216. Posts that came in meanwhile are read too.
func TestAReadCutShortByTheBudgetSkipsNoPost(t *testing.T) {
	t.Parallel()
	tl := newTimeline(t)
	tl.add(1001, 1012)
	b := &budget{room: MinPosts * PostCost}
	first := tl.read(t, `{"user":"1491234567890123456","since":"1000"}`, b)
	if got := numbers(first.Items); !slices.Equal(got, span(1008, 1012)) || !first.Left {
		t.Fatalf("the first read gave %v, left %v, want the five newest and the rest left", got, first.Left)
	}
	tl.add(1013, 1015)
	b.room = store.Micros
	second := tl.read(t, first.Cursor, b)
	if got := numbers(second.Items); !slices.Equal(got, append(span(1001, 1007), span(1013, 1015)...)) || second.Left {
		t.Fatalf("the second read gave %v, left %v, want the seven it had no room for, the three new ones and none left", got, second.Left)
	}
	if b.spent != 15*PostCost {
		t.Errorf("paid for %d posts, want each of the 15 once", b.spent/PostCost)
	}
	asked := tl.asked
	third := tl.read(t, second.Cursor, b)
	if len(third.Items) != 0 || b.spent != 15*PostCost || tl.asked != asked+1 {
		t.Errorf("a read with nothing new gave %v, paid for %d posts in all, asked %d times: want one ask for nothing", numbers(third.Items), b.spent/PostCost, tl.asked-asked)
	}
}

// An account with more new posts than X gives at once is read page by
// page, every post once, issue 216.
func TestMorePostsThanAPageAreAllRead(t *testing.T) {
	t.Parallel()
	tl := newTimeline(t)
	tl.add(1001, 1250)
	b := &budget{room: 10 * store.Micros}
	res := tl.read(t, `{"user":"1491234567890123456","since":"1000"}`, b)
	if got := numbers(res.Items); !slices.Equal(got, span(1001, 1250)) {
		t.Fatalf("read %d posts, from %v to %v: want the 250 new ones, oldest first", len(got), got[0], got[len(got)-1])
	}
	if b.spent != 250*PostCost || parseCursor(res.Cursor) != (cursor{User: "1491234567890123456", Since: "1250"}) {
		t.Errorf("paid for %d posts, cursor %s: want 250 and the newest read", b.spent/PostCost, res.Cursor)
	}
}

// A gap read in turns keeps its newest end, and closes only once read
// whole, the cursor then at the newest post read.
func TestAGapReadInTurnsClosesOnce(t *testing.T) {
	t.Parallel()
	tl := newTimeline(t)
	tl.add(1001, 1020)
	b := &budget{room: MinPosts * PostCost}
	cur := `{"user":"1491234567890123456","since":"1000"}`
	var all []string
	for range 4 {
		res := tl.read(t, cur, b)
		all = append(numbers(res.Items), all...)
		cur = res.Cursor
		b.room = MinPosts * PostCost
	}
	if !slices.Equal(all, span(1001, 1020)) {
		t.Fatalf("four reads of five gave %v, want the 20 posts once each", all)
	}
	if c := parseCursor(cur); c.Upto != "" || c.Newest != "" || c.Since != "1020" {
		t.Errorf("cursor %s after the gap was read: want no gap, since the newest post", cur)
	}
}

// X charges for every post it returned, so an answer this build cannot
// read whole still counts them, issue 218.
func TestPostsXReturnedAreCountedThoughTheyDoNotParse(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"1001","text":"a","created_at":"today"},{"id":"1002","text":"b","created_at":"today"},{"id":"1003","text":"c","created_at":"today"}],"meta":{"result_count":3}}`))
	}))
	t.Cleanup(srv.Close)
	c := sources.Client()
	c.Transport = srv.Client().Transport
	b := &budget{room: store.Micros}
	_, err := Reader{Client: c, API: srv.URL}.Read(context.Background(), sources.Request{Source: account(`{"user":"1491234567890123456","since":"1000"}`), Key: "x-secret", Since: since, Budget: b})
	if !errors.Is(err, ErrNotX) {
		t.Fatalf("error %v, want X's answer not read", err)
	}
	if b.spent != 3*PostCost {
		t.Errorf("paid %d, want the three posts X returned", b.spent)
	}
}

// An account X says it has none of is looked up once a month, not on
// every Collect, issue 218. Another name is looked up at once.
func TestAnAccountXHasNoneOfIsPaidForOnceAMonth(t *testing.T) {
	t.Parallel()
	var asked atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte(`{"errors":[{"detail":"Could not find user with username: [example_client].","title":"Not Found Error"}]}`))
	}))
	t.Cleanup(srv.Close)
	c := sources.Client()
	c.Transport = srv.Client().Transport
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	r := Reader{Client: c, API: srv.URL, Now: func() time.Time { return now }}
	b := &budget{room: store.Micros}
	read := func(address, cursor string) sources.Result {
		t.Helper()
		src := account(cursor)
		src.Address = address
		res, err := r.Read(context.Background(), sources.Request{Source: src, Key: "x-secret", Since: since, Budget: b})
		if !errors.Is(err, ErrNoAccount) {
			t.Fatalf("error %v, want no such account", err)
		}
		return res
	}
	first := read("https://x.com/example_client", "")
	second := read("https://x.com/example_client", first.Cursor)
	if asked.Load() != 1 || b.spent != LookupCost || second.Cursor != first.Cursor {
		t.Errorf("asked %d times, paid %d, cursor %q then %q: want one lookup paid, the answer kept", asked.Load(), b.spent, first.Cursor, second.Cursor)
	}
	read("https://x.com/other_client", first.Cursor)
	if asked.Load() != 2 {
		t.Errorf("another name was asked %d times in all, want looked up at once", asked.Load())
	}
	now = time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC) // 00:30 on 1 January in Berlin
	read("https://x.com/example_client", first.Cursor)
	if asked.Load() != 3 || b.spent != 3*LookupCost {
		t.Errorf("asked %d times, paid %d: want the account looked up again in the new month", asked.Load(), b.spent)
	}
}

// An account with a backlog older than the brief's window, after a month
// the budget ran out, pages back only as far as the window: one page,
// not every post since the cursor.
func TestPagingStopsAtTheWindow(t *testing.T) {
	t.Parallel()
	tl := newTimeline(t)
	tl.add(1001, 1500)
	b := &budget{room: 10 * store.Micros}
	res := tl.readFrom(t, postedAt(1450), `{"user":"1491234567890123456","since":"1000"}`, b)
	if got := numbers(res.Items); !slices.Equal(got, span(1401, 1500)) {
		t.Fatalf("read %v, want the one page that reaches back past the window", got)
	}
	if b.spent != 100*PostCost || parseCursor(res.Cursor) != (cursor{User: "1491234567890123456", Since: "1500"}) {
		t.Errorf("paid for %d posts, cursor %s: want one page and no gap", b.spent/PostCost, res.Cursor)
	}
	// A gap older than the window is closed after a page too.
	gap := tl.readFrom(t, postedAt(1450), `{"user":"1491234567890123456","since":"1000","upto":"1301","newest":"1500"}`, b)
	if got := numbers(gap.Items); !slices.Equal(got, span(1201, 1300)) || parseCursor(gap.Cursor) != (cursor{User: "1491234567890123456", Since: "1500"}) {
		t.Errorf("a gap older than the window gave %d posts, cursor %s: want one page and the gap closed", len(got), gap.Cursor)
	}
}

// An answer that pages on without older posts, the same posts again or
// none, ends the ask: it neither loops nor spends the month.
func TestAnAnswerThatPagesOnWithNothingNewEnds(t *testing.T) {
	t.Parallel()
	for name, page := range map[string]string{
		"the same posts": `{"id":"1002","text":"b","created_at":"2026-12-10T12:00:00Z"},{"id":"1001","text":"a","created_at":"2026-12-10T11:00:00Z"}`,
		"no posts":       ``,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var asked atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				n := asked.Add(1)
				meta := fmt.Sprintf(`"next_token":"p%d"`, n)
				if page != "" {
					meta += `,"newest_id":"1002","oldest_id":"1001"`
				}
				_, _ = fmt.Fprintf(w, `{"data":[%s],"meta":{%s}}`, page, meta)
			}))
			t.Cleanup(srv.Close)
			c := sources.Client()
			c.Transport = srv.Client().Transport
			b := &budget{room: 10 * store.Micros}
			_, err := Reader{Client: c, API: srv.URL}.Read(context.Background(), sources.Request{Source: account(`{"user":"1491234567890123456","since":"1000"}`), Key: "x-secret", Since: since, Budget: b})
			if err != nil {
				t.Fatal(err)
			}
			if asked.Load() > 2 || b.spent > 4*PostCost {
				t.Errorf("asked %d times, paid %d: want the ask ended", asked.Load(), b.spent)
			}
		})
	}
}

// A gap X will not read, a 400 to until_id, is given up, so the account
// is read on rather than refused on every Collect.
func TestAGapXRefusesIsGivenUp(t *testing.T) {
	t.Parallel()
	tl := newTimeline(t)
	tl.add(1001, 1020)
	tl.refuse = true
	b := &budget{room: store.Micros}
	res := tl.read(t, `{"user":"1491234567890123456","since":"1000","upto":"1011","newest":"1015"}`, b)
	if got := numbers(res.Items); !slices.Equal(got, span(1016, 1020)) {
		t.Fatalf("read %v, want the posts since the gap's newest end", got)
	}
	if parseCursor(res.Cursor) != (cursor{User: "1491234567890123456", Since: "1020"}) {
		t.Errorf("cursor %s, want the gap gone", res.Cursor)
	}
}

// An account that posts far more than usual is read only as far as its
// cut-off, the newest posts, in one ask for no more than that: the rest
// of the burst is never read or paid for, and the next read carries on
// from the newest post as usual. Tim asked for it on 19 December 2026.
func TestABurstIsReadOnlyToItsCutOff(t *testing.T) {
	t.Parallel()
	tl := newTimeline(t)
	tl.add(1001, 1100)
	b := &budget{room: 10 * store.Micros}
	burst := tl.readMost(t, `{"user":"1491234567890123456","since":"1000"}`, b, 7)
	if got := numbers(burst.Items); !slices.Equal(got, span(1094, 1100)) {
		t.Fatalf("the burst gave %v, want the seven newest", got)
	}
	if !burst.More || tl.asked != 1 || b.spent != 7*PostCost || b.largest != 7*PostCost {
		t.Errorf("more %v, %d asks, paid for %d posts, held up to %d: want more, one ask, and seven posts paid and held", burst.More, tl.asked, b.spent/PostCost, b.largest/PostCost)
	}
	if c := parseCursor(burst.Cursor); c.Since != "1100" || c.Upto != "" || c.Newest != "" {
		t.Errorf("cursor %s: want the newest post and no gap, so the rest is never read", burst.Cursor)
	}
	tl.add(1101, 1102)
	next := tl.readMost(t, burst.Cursor, b, 7)
	if got := numbers(next.Items); !slices.Equal(got, span(1101, 1102)) || next.More {
		t.Errorf("the next read gave %v, more %v: want the two new posts and nothing cut", got, next.More)
	}
	if b.spent != 9*PostCost {
		t.Errorf("paid for %d posts in all, want 9", b.spent/PostCost)
	}
}

// A cut-off below the fewest posts X returns asks for those few, and a
// gap a budget left is given up once the cut-off is reached in it, the
// next read asking for what came after the newest post known.
func TestACutOffInAGapGivesTheGapUp(t *testing.T) {
	t.Parallel()
	tl := newTimeline(t)
	tl.add(1001, 1030)
	b := &budget{room: 10 * store.Micros}
	res := tl.readMost(t, `{"user":"1491234567890123456","since":"1000","upto":"1011","newest":"1020"}`, b, 2)
	if got := numbers(res.Items); !slices.Equal(got, span(1006, 1010)) || !res.More {
		t.Fatalf("read %v, more %v: want the gap's five newest, the fewest X returns, and more", got, res.More)
	}
	if c := parseCursor(res.Cursor); c.Since != "1020" || c.Upto != "" || c.Newest != "" {
		t.Errorf("cursor %s: want the gap given up and the newest post known", res.Cursor)
	}
}
