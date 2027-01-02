package exa

import (
	"context"
	"embed"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// An answer of Exa's search in its shape, written by hand, since the API
// is not reachable from where the tests are written.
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

// searched is when the tests search.
var searched = time.Date(2026, 12, 9, 7, 0, 0, 0, time.UTC)

type budget struct {
	mu          sync.Mutex
	room, spent int64
}

func (b *budget) Hold(most int64) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	take := min(most, b.room)
	b.room -= take
	return take
}

func (b *budget) Spend(held, spent int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.room += held - spent
	b.spent += spent
}

func (b *budget) Once(held, spent int64) { b.Spend(held, spent) }

type api struct {
	*httptest.Server
	bodies []request
	// answer is the fixture each search is answered with, news.json
	// when "".
	answer string
}

func serve(t *testing.T) *api {
	t.Helper()
	a := &api{}
	a.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/search" || r.Header.Get("X-Api-Key") != "exa-secret" {
			http.Error(w, `{"error":"no"}`, http.StatusUnauthorized)
			return
		}
		var body request
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("the search sent %s", raw)
		}
		a.bodies = append(a.bodies, body)
		answer := a.answer
		if answer == "" {
			answer = "news.json"
		}
		_, _ = w.Write(fixture(t, answer))
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *api) read(address, cursor string, b sources.Budget) (sources.Result, error) {
	c := sources.Client()
	c.Transport = a.Client().Transport
	src := store.Source{ID: 6, Kind: store.KindExa, Address: address, Cursor: cursor, State: store.Active}
	return Reader{Client: c, API: a.URL, Now: func() time.Time { return searched }}.Read(context.Background(), sources.Request{Source: src, Key: "exa-secret", Since: since, Budget: b})
}

func TestANewsSearchOfTheWindow(t *testing.T) {
	a := serve(t)
	b := &budget{room: store.Micros}
	res, err := a.read("Ethereum protocol upgrades", "", b)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("%d items, want the one from December with a date and a page", len(res.Items))
	}
	it := res.Items[0]
	if it.Title != "Fusaka goes live on Ethereum mainnet" || it.Author != "Jane Writer" || it.Kind != "article" || it.Source != 6 || it.Text != "Ethereum's Fusaka upgrade activated on mainnet on Monday.\nIt raised the blob target." {
		t.Errorf("item %+v", it)
	}
	if b.spent != 7_000 {
		t.Errorf("spent %d, want what Exa said it cost", b.spent)
	}
	body := a.bodies[0]
	if body.Query != "Ethereum protocol upgrades" || body.Category != "news" || body.StartPublishedDate != "2026-12-01T00:00:00.000Z" || body.NumResults != Results {
		t.Errorf("sent %+v", body)
	}
	if !body.Contents.Text || it.Uncut != it.Text {
		t.Errorf("asked for the whole text: %v, kept %q", body.Contents.Text, it.Uncut)
	}
	second, _ := a.read("Ethereum protocol upgrades", res.Cursor, b)
	if a.bodies[1].StartPublishedDate != "2026-12-08T16:20:00.000Z" || len(second.Items) != 0 {
		t.Errorf("the second search sent %+v and found %d: want it to start after the newest found", a.bodies[1], len(second.Items))
	}
}

// A result Exa dated in the future, like an event page dated the day of
// the event, never moves the search's cursor: it stays after the newest
// result dated before the search. Before, the cursor stood in 2028, and every search after asked
// only for what is newer than that, found nothing and was paid for.
// A cursor already past now, kept by an earlier build, reads from the
// window again.
func TestADateAheadNeverStopsASearch(t *testing.T) {
	a := serve(t)
	a.answer = "ahead.json"
	b := &budget{room: store.Micros}
	res, err := a.read("Devconnect", "", b)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("%d items, want both", len(res.Items))
	}
	if _, err := a.read("Devconnect", res.Cursor, b); err != nil {
		t.Fatal(err)
	}
	if got := a.bodies[1].StartPublishedDate; got != "2026-12-08T16:20:00.000Z" {
		t.Errorf("the search after one dated 2028 starts at %s, want after the newest result dated before it", got)
	}
	ahead := sources.Cursor{After: time.Date(2028, 11, 1, 0, 0, 0, 0, time.UTC)}.String()
	if _, err := a.read("Devconnect", ahead, b); err != nil {
		t.Fatal(err)
	}
	if got := a.bodies[2].StartPublishedDate; got != "2026-12-01T00:00:00.000Z" {
		t.Errorf("a cursor kept in 2028 searched from %s, want the window's start", got)
	}
}

func TestATweetSearch(t *testing.T) {
	a := serve(t)
	res, err := a.read("Tweets: Ethereum client releases", "", &budget{room: store.Micros})
	if err != nil {
		t.Fatal(err)
	}
	if a.bodies[0].Category != "tweet" || a.bodies[0].Query != "Ethereum client releases" || res.Items[0].Kind != "post" {
		t.Errorf("sent %+v, got %+v", a.bodies[0], res.Items)
	}
}

// The spec's done-when: the budget stops calls.
func TestTheBudgetStopsSearches(t *testing.T) {
	a := serve(t)
	b := &budget{room: SearchCost - 1}
	if _, err := a.read("Ethereum", "", b); err != store.ErrOverBudget {
		t.Errorf("error %v, want the budget spent", err)
	}
	if len(a.bodies) != 0 || b.room != SearchCost-1 {
		t.Errorf("searched %d times, room %d", len(a.bodies), b.room)
	}
}

func TestParseAddress(t *testing.T) {
	if _, err := ParseAddress("   "); err == nil {
		t.Error("an empty search was taken")
	}
	if _, err := ParseAddress(strings.Repeat("a ", MaxQuery)); err == nil {
		t.Error("a search too long was taken")
	}
	if s, err := ParseAddress("tweets:"); err == nil {
		t.Errorf("a search of no words was taken: %+v", s)
	}
}

// Untrusted bytes: whatever Exa says, a result is a page on the web from
// after the window started, with plain text of a bounded length, and a
// cost that is no more than a search can be.
func FuzzParse(f *testing.F) {
	f.Add(fixture(f, "news.json"))
	f.Fuzz(func(t *testing.T, doc []byte) {
		items, cost, err := Parse(doc, Search{Query: "q", Category: "news"}, since)
		if err != nil {
			return
		}
		if cost < 0 || cost >= 100*store.Micros {
			t.Fatalf("cost %d", cost)
		}
		for _, it := range items {
			if !(strings.HasPrefix(it.URL, "https://") || strings.HasPrefix(it.URL, "http://")) || len(it.URL) > sources.MaxLink || !it.At.After(since) {
				t.Fatalf("item %+v", it)
			}
			if !utf8.ValidString(it.Title+it.Text) || utf8.RuneCountInString(it.Text) > sources.MaxText || strings.ContainsAny(it.Flat()+it.Title, "\n\r\t") {
				t.Fatalf("item %+v", it)
			}
		}
	})
}
