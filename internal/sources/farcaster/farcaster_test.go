package farcaster

import (
	"cmp"
	"context"
	"embed"
	"encoding/json"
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

// Answers of Neynar's API in the shapes its references give, written by
// hand, since neither the API nor its docs are reachable from where the
// tests are written. A real collection on Tim's Mac checks them first.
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

// api is Neynar's API and farcaster.xyz's own beside it. farcaster.xyz
// shows every cast but those in hide, which it answers the way it
// answered Tim on 17 December 2026, testdata/hidden.json, answers every
// cast with that answer about the cast named in says, when it names one,
// and answers nothing at all while down.
type api struct {
	*httptest.Server
	mu    sync.Mutex
	asked []*http.Request
	// app are the calls farcaster.xyz was asked.
	app  []*http.Request
	hide map[string]bool
	says string
	down bool
}

func serve(t *testing.T) *api {
	t.Helper()
	a := &api{}
	a.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if r.URL.Path == Shown {
			a.app = append(a.app, r)
			h := r.URL.Query().Get("castHash")
			switch {
			case a.down:
				http.Error(w, "", http.StatusServiceUnavailable)
			case a.hide[h] || a.says != "":
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(strings.ReplaceAll(string(fixture(t, "hidden.json")), "0x9f3a6b1c2d4e5f60718293a4b5c6d7e8f9012345", cmp.Or(a.says, h))))
			default:
				_, _ = w.Write([]byte(`{"result":{"casts":[{"hash":"` + h + `"}]}}`))
			}
			return
		}
		a.asked = append(a.asked, r)
		if r.Header.Get("X-Api-Key") != "neynar-secret" {
			http.Error(w, `{"message":"Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v2/farcaster/user/by_username":
			_, _ = w.Write(fixture(t, "user.json"))
		case "/v2/farcaster/feed/user/casts", "/v2/farcaster/feed/channels":
			_, _ = w.Write(fixture(t, "casts.json"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *api) read(t *testing.T, address, cursor string) sources.Result {
	t.Helper()
	c := sources.Client()
	c.Transport = a.Client().Transport
	src := store.Source{ID: 5, Kind: store.KindFarcaster, Address: address, Cursor: cursor, State: store.Active}
	res, err := Reader{Client: c, API: a.URL, App: a.URL}.Read(context.Background(), sources.Request{Source: src, Key: "neynar-secret", Since: since})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// A cast farcaster.xyz hides is left out, since its link opens only an
// error, as Tim found on 17 December 2026, issue #48. The cursor passes
// it all the same, so it is not asked about again. Only farcaster.xyz
// saying so hides a cast: a 404 about another cast, or farcaster.xyz
// down, keeps every cast. Neynar's key never goes to farcaster.xyz.
func TestACastFarcasterHidesIsLeftOut(t *testing.T) {
	t.Parallel()
	post, link := "0x9f3a6b1c2d4e5f60718293a4b5c6d7e8f9012345", "0x1a2b3c4d5e6f708192a3b4c5d6e7f80912345678"
	a := serve(t)
	a.hide = map[string]bool{post: true}
	res := a.read(t, "https://farcaster.xyz/~/channel/ethereum", "")
	if len(res.Items) != 1 || res.Items[0].URL != "https://farcaster.xyz/jessepollak/0x1a2b3c4d" {
		t.Fatalf("items %+v, want only the cast farcaster.xyz shows", res.Items)
	}
	if want := `{"after":"2026-12-09T12:00:00Z"}`; res.Cursor != want {
		t.Errorf("cursor %s, want %s, past the hidden cast", res.Cursor, want)
	}
	asked := map[string]bool{}
	for _, r := range a.app {
		asked[r.URL.Query().Get("castHash")] = true
		if r.Header.Get("X-Api-Key") != "" {
			t.Error("Neynar's key was sent to farcaster.xyz")
		}
	}
	if len(a.app) != 2 || !asked[post] || !asked[link] {
		t.Errorf("farcaster.xyz was asked about %v, want the two casts of the window", asked)
	}

	other := serve(t)
	other.says = "0x0000000000000000000000000000000000000002"
	if res := other.read(t, "https://farcaster.xyz/~/channel/ethereum", ""); len(res.Items) != 2 {
		t.Errorf("%d items with every 404 naming another cast, want both kept", len(res.Items))
	}
	down := serve(t)
	down.down = true
	if res := down.read(t, "https://farcaster.xyz/~/channel/ethereum", ""); len(res.Items) != 2 {
		t.Errorf("%d items with farcaster.xyz down, want both kept", len(res.Items))
	}
}

// Only the answer that names the cast asked about hides it.
func TestHidden(t *testing.T) {
	t.Parallel()
	h := "0x9f3a6b1c2d4e5f60718293a4b5c6d7e8f9012345"
	for _, c := range []struct {
		doc  string
		want bool
	}{
		{string(fixture(t, "hidden.json")), true},
		{`{"errors":[{"message":"cast 0x9F3A6B1C2D4E5F60718293A4B5C6D7E8F9012345 IS NOT AVAILABLE"}]}`, true},
		{`{"errors":[{"message":"Cast 0x1a2b3c4d5e6f708192a3b4c5d6e7f80912345678 is not available"}]}`, false},
		{`{"errors":[{"message":"Not found"}]}`, false},
		{`<html>404</html>`, false},
		{`{"result":{"casts":[]}}`, false},
		{``, false},
	} {
		if got := Hidden([]byte(c.doc), h); got != c.want {
			t.Errorf("%s hides the cast %v, want %v", c.doc, got, c.want)
		}
	}
}

// Untrusted bytes: whatever farcaster.xyz answers, reading it never
// fails, and only an answer in JSON hides a cast.
func FuzzHidden(f *testing.F) {
	f.Add(fixture(f, "hidden.json"), "0x9f3a6b1c2d4e5f60718293a4b5c6d7e8f9012345")
	f.Add([]byte(`{"errors":[{"message":"Not found"}]}`), "0x1a")
	f.Fuzz(func(t *testing.T, doc []byte, hash string) {
		if Hidden(doc, hash) && !json.Valid(doc) {
			t.Fatalf("%q hides %q without being JSON", doc, hash)
		}
	})
}

func TestAChannelsCastsOfTheWindow(t *testing.T) {
	a := serve(t)
	res := a.read(t, "https://farcaster.xyz/~/channel/ethereum", "")
	if len(res.Items) != 2 {
		t.Fatalf("%d items, want two: not the one without words or links, not the one from November", len(res.Items))
	}
	link, post := res.Items[0], res.Items[1]
	if link.Text != "" || len(link.Links) != 1 || link.URL != "https://farcaster.xyz/jessepollak/0x1a2b3c4d" {
		t.Errorf("a cast of only a link %+v", link)
	}
	if len(link.Linked) != 1 || !reflect.DeepEqual(link.Linked[0], store.Linked{URL: link.Links[0], Title: "Fault proofs are live on Base", Text: "Withdrawals no longer wait on a single proposer."}) {
		t.Errorf("linked %+v: want the card Neynar read from the page", link.Linked)
	}
	if len(post.Linked) != 0 {
		t.Errorf("an embed Neynar read nothing of gives linked %+v", post.Linked)
	}
	if post.Author != "@vitalik.eth" || post.Kind != "cast" || post.Source != 5 || post.Text != "New post on lowering the cost of running a node." {
		t.Errorf("cast %+v", post)
	}
	q := a.asked[0].URL
	if q.Path != "/v2/farcaster/feed/channels" || q.Query().Get("channel_ids") != "ethereum" {
		t.Errorf("asked %s", q)
	}
	if res.Cursor != `{"after":"2026-12-09T12:00:00Z"}` {
		t.Errorf("cursor %s", res.Cursor)
	}
}

// The spec's done-when: a second collection finds nothing new.
func TestAnAccountIsLookedUpOnceAndReadFromItsCursor(t *testing.T) {
	a := serve(t)
	first := a.read(t, "https://farcaster.xyz/vitalik.eth", "")
	if a.asked[0].URL.Query().Get("username") != "vitalik.eth" || a.asked[1].URL.Query().Get("fid") != "5650" || a.asked[1].URL.Query().Get("include_replies") != "false" {
		t.Errorf("asked %s then %s", a.asked[0].URL, a.asked[1].URL)
	}
	second := a.read(t, "https://farcaster.xyz/vitalik.eth", first.Cursor)
	if len(second.Items) != 0 || second.Cursor != first.Cursor {
		t.Errorf("second %+v", second)
	}
	if len(a.asked) != 3 {
		t.Errorf("asked %d times, want the lookup once", len(a.asked))
	}
}

func TestTheKeyIsNeverInAnError(t *testing.T) {
	a := serve(t)
	c := sources.Client()
	c.Transport = a.Client().Transport
	src := store.Source{Kind: store.KindFarcaster, Address: "https://farcaster.xyz/~/channel/ethereum"}
	_, err := Reader{Client: c, API: a.URL}.Read(context.Background(), sources.Request{Source: src, Key: "wrong-secret", Since: since})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error %v", err)
	}
}

// An account or a channel is its link. An @ or a / means nothing, as
// Tim asked on 17 December 2026.
func TestParseAddress(t *testing.T) {
	for in, want := range map[string]Feed{
		"https://farcaster.xyz/~/channel/ethereum": {Channel: "ethereum"},
		"https://warpcast.com/~/channel/base":      {Channel: "base"},
		"https://farcaster.xyz/dwr":                {User: "dwr"},
	} {
		if got, err := ParseAddress(in); err != nil || got != want {
			t.Errorf("%s gave %+v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"ethereum", "/ethereum", "@vitalik.eth", "@", "/", "https://evil.example/~/channel/x", "http://farcaster.xyz/dwr", "https://farcaster.xyz/", "https://farcaster.xyz/~/channel/"} {
		if _, err := ParseAddress(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// A build before 17 December 2026 kept an account as @name and a
// channel as /name, which are written as their links once, and nothing
// else is.
func TestAnOlderAddressIsItsLink(t *testing.T) {
	for in, want := range map[string]string{
		"/ethereum":                 "https://farcaster.xyz/~/channel/ethereum",
		"@Vitalik.eth":              "https://farcaster.xyz/vitalik.eth",
		"ethereum":                  "",
		"@a/b":                      "",
		"https://farcaster.xyz/dwr": "",
	} {
		if got := Older(in); got != want {
			t.Errorf("%q is %q, want %q", in, got, want)
		}
	}
}

// Untrusted bytes: whatever Neynar says, a cast is a page on
// farcaster.xyz, after the cursor, with plain text of a bounded length.
func FuzzParseCasts(f *testing.F) {
	f.Add(fixture(f, "casts.json"))
	f.Fuzz(func(t *testing.T, doc []byte) {
		items, err := ParseCasts(doc, since)
		if err != nil {
			return
		}
		for _, it := range items {
			if !strings.HasPrefix(it.URL, Web+"/") || strings.Count(it.URL, "/") != 4 || len(it.URL) > sources.MaxLink {
				t.Fatalf("link %q", it.URL)
			}
			if !it.At.After(since) || !utf8.ValidString(it.Text) || utf8.RuneCountInString(it.Text) > sources.MaxText || strings.ContainsAny(it.Text, "\n\r\t") {
				t.Fatalf("item %+v", it)
			}
		}
	})
}

func FuzzParseUser(f *testing.F) {
	f.Add(fixture(f, "user.json"))
	f.Fuzz(func(t *testing.T, doc []byte) {
		if fid, err := ParseUser(doc); err == nil && fid <= 0 {
			t.Fatalf("fid %d", fid)
		}
	})
}
