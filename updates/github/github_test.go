package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

// answering is a GitHub that answers every address with its own path, an
// ETag, and an answer of no change to a request that names it.
func answering(t *testing.T) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		etag := `"` + r.URL.Path + `"`
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		if r.URL.Query().Get("state") == "open" {
			_, _ = w.Write(openPulls)
			return
		}
		_, _ = w.Write([]byte(r.URL.Path))
	}))
	t.Cleanup(srv.Close)
	return &Client{
		API:  srv.URL + "/repos/timmrkz/the-ether-times",
		Repo: ours,
		HTTP: srv.Client(),
		Key:  func() string { return "a-token" },
		Now:  func() time.Time { return time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC) },
	}
}

// The app owns one client and asks it from the look of the Updates page
// and from a build here at once, so everything it does is done from
// several goroutines at the same time, under the race detector: the
// open pull requests, other addresses that fill and empty what is kept,
// and answers of no change.
func TestTheClientIsAskedFromSeveralGoroutinesAtOnce(t *testing.T) {
	c := answering(t)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for n := range 20 {
				if _, err := c.Open(context.Background()); err != nil {
					t.Error(err)
				}
				path := "pulls/" + strconv.Itoa(g*100+n%(maxSeen/4))
				data, err := c.get(context.Background(), path, path)
				if err != nil || string(data) != "/repos/timmrkz/the-ether-times/"+path {
					t.Errorf("%s answered %q, %v", path, data, err)
				}
			}
		})
	}
	wg.Wait()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.seen) > maxSeen {
		t.Errorf("kept %d answers", len(c.seen))
	}
}

// At most maxSeen answers are kept, the ones read longest ago going
// first, so an app left open for days does not keep every address it
// ever asked.
func TestOnlyTheNewestAnswersAreKept(t *testing.T) {
	c := answering(t)
	at := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return at }
	for n := range maxSeen + 10 {
		at = at.Add(time.Second)
		if _, err := c.get(context.Background(), "pulls/"+strconv.Itoa(n+1), "a pull request"); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.seen) != maxSeen {
		t.Errorf("kept %d answers", len(c.seen))
	}
	for _, gone := range []string{"pulls/1", "pulls/10"} {
		if _, ok := c.seen[gone]; ok {
			t.Errorf("%s, among the oldest, was kept", gone)
		}
	}
	if _, ok := c.seen["pulls/"+strconv.Itoa(maxSeen+10)]; !ok {
		t.Error("the newest answer was not kept")
	}
}
