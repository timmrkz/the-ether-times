package exa

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

var (
	originFrom = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	originTo   = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
)

func origins(t *testing.T, b sources.Budget) ([]sources.Origin, []originsRequest) {
	t.Helper()
	return originsIn(t, b, originFrom, originTo)
}

// originsIn is origins asked between from and to.
func originsIn(t *testing.T, b sources.Budget, from, to time.Time) ([]sources.Origin, []originsRequest) {
	t.Helper()
	var sent []originsRequest
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/search" || r.Header.Get("X-Api-Key") != "exa-secret" {
			http.Error(w, `{"error":"no"}`, http.StatusUnauthorized)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body originsRequest
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("the search sent %s", raw)
		}
		if from.IsZero() && strings.Contains(string(raw), "PublishedDate") {
			t.Errorf("a search of any time asked for dates: %s", raw)
		}
		if strings.Contains(string(raw), `"category"`) {
			t.Errorf("the search asked for a category: %s", raw)
		}
		sent = append(sent, body)
		_, _ = w.Write(fixture(t, "origins.json"))
	}))
	t.Cleanup(srv.Close)
	c := sources.Client()
	c.Transport = srv.Client().Transport
	got, err := Reader{Client: c, API: srv.URL}.Origins(context.Background(), "exa-secret", b, "Example Client v2.3. What changes for node operators", from, to, sources.Retellers)
	if err != nil {
		t.Fatal(err)
	}
	return got, sent
}

// Where a story started: the pages of its window, earliest first, with
// X, Farcaster and the sites that retell news left out, even one Exa
// let through.
func TestWhereAStoryStartedIsTheEarliestPageOfItsWindow(t *testing.T) {
	b := &budget{room: store.Micros}
	got, sent := origins(t, b)
	var links []string
	for _, o := range got {
		links = append(links, o.Link)
	}
	want := []string{"https://github.com/example/client/releases/tag/v2.3.0", "https://blog.example-client.dev/posts/v2-3"}
	if !slices.Equal(links, want) {
		t.Errorf("origins %v, want %v", links, want)
	}
	if got[0].Title != "Release v2.3.0" || !got[0].At.Equal(time.Date(2026, 12, 6, 18, 30, 0, 0, time.UTC)) {
		t.Errorf("first origin %+v", got[0])
	}
	// The page's text, which the model judges it by, plain.
	if got[0].Text != "We are releasing v2.3.0 of the client. It changes how node operators sync." || got[1].Text != "" {
		t.Errorf("the pages' texts %q and %q", got[0].Text, got[1].Text)
	}
	// Each page keeps the place Exa gave it, the closest first.
	if got[0].Rank <= got[1].Rank {
		t.Errorf("ranked %d and %d, want the blog post before the release, as Exa had them", got[0].Rank, got[1].Rank)
	}
	body := sent[0]
	if body.StartPublishedDate != "2026-12-04T09:00:00.000Z" || body.EndPublishedDate != "2026-12-08T09:00:00.000Z" || body.NumResults != Results || body.Contents.Text.MaxCharacters != PageText {
		t.Errorf("sent %+v", body)
	}
	for _, d := range []string{"x.com", "farcaster.xyz", "theblock.co"} {
		if !slices.Contains(body.ExcludeDomains, d) {
			t.Errorf("the search did not leave out %s", d)
		}
	}
	if b.spent != 7_000 {
		t.Errorf("spent %d, want what Exa said it cost", b.spent)
	}
}

// A search of any time, a maker's own site, asks for no dates, and
// gives every page, the undated one too, in Exa's order, the closest
// first, still without the sites that retell news.
func TestASearchOfAnyTimeGivesEveryPageInExasOrder(t *testing.T) {
	got, _ := originsIn(t, &budget{room: store.Micros}, time.Time{}, time.Time{})
	var links []string
	for _, o := range got {
		links = append(links, o.Link)
	}
	want := []string{"https://blog.example-client.dev/posts/v2-3", "https://github.com/example/client/releases/tag/v2.3.0", "https://example.org/old", "https://example.org/undated"}
	if !slices.Equal(links, want) || !got[3].At.IsZero() {
		t.Errorf("origins %v, want %v, the last undated", links, want)
	}
}

func TestTheBudgetStopsSearchesForWhereAStoryStarted(t *testing.T) {
	b := &budget{room: OriginCost - 1}
	_, err := Reader{API: "https://127.0.0.1:1"}.Origins(context.Background(), "exa-secret", b, "words", originFrom, originTo, sources.Retellers)
	if err != store.ErrOverBudget || b.room != OriginCost-1 {
		t.Errorf("error %v, room %d: want the budget spent and nothing held", err, b.room)
	}
}

// Untrusted bytes: whatever Exa says, an origin is a page on the web
// published in the window and outside sources.Retellers, with a plain title of
// a bounded length, earliest first, and a cost no more than a search
// can be.
func FuzzParseOrigins(f *testing.F) {
	f.Add(fixture(f, "origins.json"))
	f.Add(fixture(f, "news.json"))
	f.Fuzz(func(t *testing.T, doc []byte) {
		got, cost, err := ParseOrigins(doc, originFrom, originTo, sources.Retellers)
		if err != nil {
			return
		}
		if cost < 0 || cost >= 100*store.Micros {
			t.Fatalf("cost %d", cost)
		}
		for i, o := range got {
			if !(strings.HasPrefix(o.Link, "https://") || strings.HasPrefix(o.Link, "http://")) || len(o.Link) > sources.MaxLink || retold(o.Link) {
				t.Fatalf("origin %+v", o)
			}
			if o.At.Before(originFrom) || o.At.After(originTo) || (i > 0 && o.At.Before(got[i-1].At)) {
				t.Fatalf("origin %+v out of its window or order", o)
			}
			if !utf8.ValidString(o.Title) || utf8.RuneCountInString(o.Title) > sources.MaxTitle || strings.ContainsAny(o.Title, "\n\r\t") {
				t.Fatalf("origin %+v", o)
			}
		}
		// A search of any time gives as many pages or more, each a page
		// outside the sites left out, whatever its date.
		all, _, err := ParseOrigins(doc, time.Time{}, time.Time{}, sources.Retellers)
		if err != nil || len(all) < len(got) {
			t.Fatalf("any time gave %d pages, %v, and the window %d", len(all), err, len(got))
		}
		for _, o := range all {
			if !(strings.HasPrefix(o.Link, "https://") || strings.HasPrefix(o.Link, "http://")) || len(o.Link) > sources.MaxLink || retold(o.Link) {
				t.Fatalf("origin of any time %+v", o)
			}
		}
	})
}

// retold says whether link is of a site the default list leaves out.
func retold(link string) bool {
	_, r := sources.Retold(link, sources.Retellers)
	return r
}
