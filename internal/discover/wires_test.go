package discover

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// A wire's feed carries its articles without their links, as all six of
// the user's did on 16 December 2026, so a run reads the page of each
// wire item with none, the newest first, and keeps the links of its
// article that lead off the wire's site, as https, once each, in its
// brief, but the buttons that share the page. A page read, with links or not, is not read again within the
// month, and an item of a source that is no wire is not read.
func TestAWiresPagesAreReadForTheirLinks(t *testing.T) {
	t.Parallel()
	html, err := testdata.ReadFile("testdata/wire.html")
	if err != nil {
		t.Fatal(err)
	}
	var asked atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/bare" {
			_, _ = w.Write([]byte("<html><body><article><p>Nothing cited here at all.</p></article></body></html>"))
			return
		}
		_, _ = w.Write(html)
	}))
	t.Cleanup(srv.Close)
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.NewBrief(now, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	day := now.Add(-time.Hour)
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{
			{ID: "told", Source: 1, At: day, URL: srv.URL + "/told"},
			{ID: "bare", Source: 1, At: day.Add(-time.Minute), URL: srv.URL + "/bare"},
			{ID: "linked", Source: 1, At: day, URL: srv.URL + "/linked", Links: []string{"https://other.example/a"}},
			{ID: "primary", Source: 2, At: day, URL: srv.URL + "/primary"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	have := []store.Source{{ID: 1, State: store.Wire}, {ID: 2, State: store.Active}}
	f := &Finder{Store: st, Client: srv.Client()}
	briefs, err := f.briefs(now)
	if err != nil {
		t.Fatal(err)
	}
	probed := map[string]time.Time{}
	briefs, n := f.wirePages(context.Background(), briefs, have, nil, probed, now)
	if n != 2 || asked.Load() != 2 {
		t.Fatalf("read %d pages, asked %d, want the two wire items with no links", n, asked.Load())
	}
	// A link on http is read as https, as every link the app opens.
	want := []string{"https://blog.client.example/fork-date", "https://github.com/client/node/releases/tag/v2.0.0", "https://insecure.example/page"}
	saved, err := st.Brief(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, bs := range [][]store.Item{briefs[0].Items, saved.Items} {
		links := map[string][]string{}
		for _, it := range bs {
			links[it.ID] = it.Links
		}
		if !slices.Equal(links["told"], want) || links["bare"] != nil || links["primary"] != nil || !slices.Equal(links["linked"], []string{"https://other.example/a"}) {
			t.Errorf("links %v, want the told page's three links out and nothing else changed", links)
		}
	}
	for _, page := range []string{"/told", "/bare"} {
		if !probed[wirePageKey(srv.URL+page)].Equal(now) {
			t.Errorf("%s not noted as read: %v", page, probed)
		}
	}
	// The next run within the month reads none of them again.
	if _, n := f.wirePages(context.Background(), briefs, have, probed, map[string]time.Time{}, now.Add(time.Hour)); n != 0 || asked.Load() != 2 {
		t.Errorf("read %d pages again, asked %d", n, asked.Load())
	}
}

// A run reads at most MaxWirePages pages, the newest items first.
func TestAtMostMaxWirePagesAreReadTheNewestFirst(t *testing.T) {
	t.Parallel()
	var (
		mu    sync.Mutex
		paths []string
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body><p>A story.</p></body></html>"))
	}))
	t.Cleanup(srv.Close)
	b := store.Brief{ID: "2026-12-10", Window: store.Window{From: now.Add(-24 * time.Hour), To: now}}
	for i := range MaxWirePages + 4 {
		b.Items = append(b.Items, store.Item{ID: string(rune('a' + i)), Source: 1, At: now.Add(-time.Duration(i) * time.Minute), URL: srv.URL + "/" + string(rune('a'+i))})
	}
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	f := &Finder{Store: st, Client: srv.Client()}
	_, n := f.wirePages(context.Background(), []store.Brief{b}, []store.Source{{ID: 1, State: store.Wire}}, nil, map[string]time.Time{}, now)
	slices.Sort(paths)
	var want []string
	for i := range MaxWirePages {
		want = append(want, "/"+string(rune('a'+i)))
	}
	if n != MaxWirePages || strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Errorf("read %d pages %v, want the %d newest %v", n, paths, MaxWirePages, want)
	}
}
