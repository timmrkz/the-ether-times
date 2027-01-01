package farcaster

import (
	"context"
	"embed"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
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

type api struct {
	*httptest.Server
	asked []*http.Request
}

func serve(t *testing.T) *api {
	t.Helper()
	a := &api{}
	a.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.asked = append(a.asked, r)
		if r.Header.Get("X-Api-Key") != "neynar-secret" {
			http.Error(w, `{"message":"Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("channel_ids") == "busy" {
			switch r.URL.Query().Get("cursor") {
			case "":
				_, _ = w.Write(fixture(t, "busy-1.json"))
			case "page-2":
				_, _ = w.Write(fixture(t, "busy-2.json"))
			default:
				http.NotFound(w, r)
			}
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
	res, err := Reader{Client: c, API: a.URL}.Read(context.Background(), sources.Request{Source: src, Key: "neynar-secret", Since: since})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestAChannelsCastsOfTheWindow(t *testing.T) {
	a := serve(t)
	res := a.read(t, "https://farcaster.xyz/~/channel/ethereum", "")
	if len(res.Items) != 2 {
		t.Fatalf("%d items, want two: not the one without words or links, not the one from November", len(res.Items))
	}
	link, post := res.Items[0], res.Items[1]
	if link.Text != "" || len(link.Links) != 1 || link.URL != "https://explorer.neynar.com/0x1a2b3c4d5e6f708192a3b4c5d6e7f80912345678" {
		t.Errorf("a cast of only a link %+v", link)
	}
	if len(link.Linked) != 1 || !reflect.DeepEqual(link.Linked[0], store.Linked{URL: link.Links[0], Title: "Fault proofs are live on Base", Text: "Withdrawals no longer wait on a single proposer."}) {
		t.Errorf("linked %+v: want the card Neynar read from the page", link.Linked)
	}
	if len(post.Linked) != 0 {
		t.Errorf("an embed Neynar read nothing of gives linked %+v", post.Linked)
	}
	if post.Author != "@vitalik.eth" || post.Name != "Vitalik Buterin" || post.Kind != "cast" || post.Source != 5 || post.Text != "New post\nOn lowering the cost of running a node." {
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

// Untrusted bytes: whatever Neynar says, a cast is its page on Neynar's
// explorer, by its whole hash, after the cursor, with plain text of a
// bounded length.
func FuzzParseCasts(f *testing.F) {
	f.Add(fixture(f, "casts.json"))
	f.Fuzz(func(t *testing.T, doc []byte) {
		items, err := ParseCasts(doc, since)
		if err != nil {
			return
		}
		for _, it := range items {
			if h, ok := strings.CutPrefix(it.URL, Explorer); !ok || !hash.MatchString(h) || len(it.URL) > sources.MaxLink {
				t.Fatalf("link %q", it.URL)
			}
			if !it.At.After(since) || !utf8.ValidString(it.Text) || utf8.RuneCountInString(it.Text) > sources.MaxText || strings.ContainsAny(it.OneLine(), "\n\r\t") {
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

// A busy channel with more new casts than one page holds loses none of
// them: the reader follows Neynar's cursor until a page reaches back to
// the brief's window, issue 217. One page of the newest moved the
// cursor past the rest for good.
func TestABusyChannelIsReadBackToTheWindow(t *testing.T) {
	a := serve(t)
	res := a.read(t, "https://farcaster.xyz/~/channel/busy", "")
	var texts []string
	for _, it := range res.Items {
		texts = append(texts, it.Text)
	}
	if got := strings.Join(texts, ","); got != "Cast 2,Cast 3,Cast 4,Cast 5" {
		t.Errorf("casts %q, want 2 to 5, each once, oldest first, none from before the window", got)
	}
	var pages []string
	for _, r := range a.asked {
		pages = append(pages, r.URL.Query().Get("cursor"))
	}
	if got := strings.Join(pages, ","); got != ",page-2" {
		t.Errorf("asked with cursors %q, want the first page and page-2, and none past the window", got)
	}
}

// A channel that casts far more than usual is read only as far as its
// cut-off, the newest casts, with no further page asked.
func TestABurstOnAChannelKeepsTheNewest(t *testing.T) {
	a := serve(t)
	c := sources.Client()
	c.Transport = a.Client().Transport
	src := store.Source{ID: 5, Kind: store.KindFarcaster, Address: "https://farcaster.xyz/~/channel/busy", State: store.Active}
	res, err := Reader{Client: c, API: a.URL}.Read(context.Background(), sources.Request{Source: src, Key: "neynar-secret", Since: since, Most: 2})
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, it := range res.Items {
		texts = append(texts, it.Text)
	}
	if got := strings.Join(texts, ","); got != "Cast 4,Cast 5" || !res.More || len(a.asked) != 1 {
		t.Errorf("casts %q, more %v, %d pages asked: want 4 and 5, more, and one page", got, res.More, len(a.asked))
	}
}
