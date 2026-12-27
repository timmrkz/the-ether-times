package forum

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/feed"
	"ethertimes/internal/store"
)

// twoWays is a forum with its list and its feed, of which those in down
// answer nothing but an error, and what it was asked.
func twoWays(t *testing.T, down map[string]bool) (r Reader, address string, asked *[]string) {
	t.Helper()
	asked = &[]string{}
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.RequestURI())
		tag := `"` + r.URL.Path + `"`
		switch {
		case down[r.URL.Path]:
			http.Error(w, "down", http.StatusBadGateway)
			return
		case r.Header.Get("If-None-Match") == tag:
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", tag)
		switch r.URL.Path {
		case "/latest.json":
			_, _ = w.Write(fixture(t, "latest.json"))
		case "/latest.rss":
			_, _ = w.Write(bytes.ReplaceAll(fixture(t, "latest.rss"), []byte("https://FORUM"), []byte(srv.URL)))
		case "/t/24117.json", "/t/24120.json":
			_, _ = w.Write(fixture(t, "topic-"+strings.TrimPrefix(r.URL.Path, "/t/")))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return Reader{Client: srv.Client()}, srv.URL, asked
}

// The Flashbots forum's list answered nothing in seven Collects from 24
// December 2026 on. A forum whose list failed twice is read through its feed,
// which gives the same topics as the same items, and the feed is asked until
// it fails twice itself.
func TestAForumWhoseListFailsIsReadThroughItsFeed(t *testing.T) {
	down := map[string]bool{}
	r, address, asked := twoWays(t, down)
	src := store.Source{ID: 3, Kind: store.KindForum, Address: address, State: store.Active}
	// read is one Collect: what it gave, with the source's failures in a row
	// and its cursor kept as the collection keeps them.
	read := func() sources.Result {
		t.Helper()
		*asked = nil
		res, err := r.Read(context.Background(), sources.Request{Source: src, Since: since})
		if err != nil {
			src.Errors++
			return res
		}
		src.Errors, src.Cursor = 0, res.Cursor
		return res
	}
	byList := read()
	fresh := src.Cursor
	src.Cursor = ""

	const list, rss = "/latest.json?order=created", "/latest.rss?order=created"
	down["/latest.json"] = true
	for n := range turn {
		if read(); !slices.Equal(*asked, []string{list}) {
			t.Errorf("read %d with a list that is down asked %v, want the list alone", n+1, *asked)
		}
	}
	got := read()
	if !slices.Equal(*asked, []string{rss}) || got.By != ByFeed || got.More {
		t.Errorf("after %d failures it asked %v, by %q, want the feed alone", turn, *asked, got.By)
	}
	if len(got.Items) != 2 || len(byList.Items) != 2 {
		t.Fatalf("the feed gave %d items and the list %d, want 2", len(got.Items), len(byList.Items))
	}
	for i, it := range got.Items {
		want := byList.Items[i]
		want.At = want.At.Truncate(time.Second)
		if it.ID != want.ID || it.URL != want.URL || it.Title != want.Title || it.Text != want.Text || it.Author != want.Author || it.Kind != want.Kind || it.Source != want.Source || !it.At.Equal(want.At) {
			t.Errorf("the feed gave %+v, the list %+v", it, want)
		}
	}
	if again := read(); !again.Unchanged || !slices.Equal(*asked, []string{rss}) {
		t.Errorf("the next read asked %v, unchanged %v, want the feed's 304", *asked, again.Unchanged)
	}

	// The list is back, and the feed goes: twice, and the list is asked.
	down["/latest.json"], down["/latest.rss"] = false, true
	read()
	read()
	if res := read(); (*asked)[0] != list || res.By != "" || res.Unchanged {
		t.Errorf("with the feed down it asked %v, want the list, as if for the first time", *asked)
	}
	if src.Cursor != fresh {
		t.Errorf("the cursor is %s, want the list's, %s", src.Cursor, fresh)
	}
}

// A feed has no pages, so one whose every topic is new says it may have had
// more.
func TestAFeedOfNewTopicsAloneSaysItMayHaveMore(t *testing.T) {
	r, address, _ := twoWays(t, nil)
	src := store.Source{ID: 3, Kind: store.KindForum, Address: address, Cursor: cursor{Feed: true}.String()}
	res, err := r.Read(context.Background(), sources.Request{Source: src, Since: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil || len(res.Items) != 3 || !res.More {
		t.Errorf("it gave %d items, more %v, %v", len(res.Items), res.More, err)
	}
	res, err = r.Read(context.Background(), sources.Request{Source: src, Since: since, Most: 1})
	if err != nil || len(res.Items) != 1 || !res.More || res.Items[0].Title != "Proposer lookahead in practice" {
		t.Errorf("held to one it gave %+v, more %v, %v", res.Items, res.More, err)
	}
}

func FuzzTopicOf(f *testing.F) {
	f.Add(bytes.ReplaceAll(fixture(f, "latest.rss"), []byte("FORUM"), []byte("ethresear.ch")))
	f.Add([]byte(`<rss><channel><item><title>a</title><link>https://ethresear.ch/t/../7</link></item></channel></rss>`))
	base, _ := url.Parse("https://ethresear.ch")
	f.Fuzz(func(t *testing.T, doc []byte) {
		posts, err := feed.Parse(doc, base)
		if err != nil {
			return
		}
		for _, p := range posts {
			it, ok := topicOf(p, base)
			if !ok {
				continue
			}
			u, err := url.Parse(it.URL)
			if err != nil || u.Host != "ethresear.ch" || !strings.HasPrefix(u.Path, "/t/") || strings.Contains(u.Path, "/../") {
				t.Fatalf("link %q is no topic of the forum", it.URL)
			}
			if it.Title == "" || !utf8.ValidString(it.Title+it.Author+it.Text) || utf8.RuneCountInString(it.Text) > sources.MaxText {
				t.Fatalf("item %+v", it)
			}
		}
	})
}
