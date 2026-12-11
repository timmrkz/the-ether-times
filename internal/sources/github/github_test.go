package github

import (
	"context"
	"embed"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Answers of GitHub's REST API in its shapes, written by hand, since the
// API is not reachable from where the tests are written.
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

// api answers each list with an ETag, a 304 when it comes back, and
// keeps what it was asked and with which token.
type api struct {
	*httptest.Server
	asked []*http.Request
}

func serve(t *testing.T) *api {
	t.Helper()
	a := &api{}
	a.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.asked = append(a.asked, r)
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
			return
		}
		if r.Header.Get("If-None-Match") == `"g1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"g1"`)
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases"):
			_, _ = w.Write(fixture(t, "releases.json"))
		case strings.HasSuffix(r.URL.Path, "/issues"):
			_, _ = w.Write(fixture(t, "issues.json"))
		case strings.HasSuffix(r.URL.Path, "/pulls"):
			_, _ = w.Write(fixture(t, "pulls.json"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *api) reader() Reader {
	c := sources.Client()
	c.Transport = a.Client().Transport
	return Reader{Client: c, API: a.URL}
}

func read(t *testing.T, a *api, address, cursor string) sources.Result {
	t.Helper()
	src := store.Source{ID: 4, Kind: store.KindGitHub, Address: address, Cursor: cursor, State: store.Active}
	res, err := a.reader().Read(context.Background(), sources.Request{Source: src, Key: "secret-token", Since: since})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func titles(items []store.Item) string {
	var out []string
	for _, it := range items {
		out = append(out, it.Title)
	}
	return strings.Join(out, " | ")
}

func TestReleasesPublishedInTheWindow(t *testing.T) {
	a := serve(t)
	res := read(t, a, "https://github.com/ethereum/go-ethereum", "")
	want := "ethereum/go-ethereum: v1.17.1 | ethereum/go-ethereum: Bucharest Rotor (v1.17.2)"
	if got := titles(res.Items); got != want {
		t.Fatalf("titles %q, want %q: oldest first, the tag when there is no name, no draft and nothing from November", got, want)
	}
	it := res.Items[1]
	if it.Kind != "release" || it.Author != "fjl" || it.Source != 4 || it.URL != "https://github.com/ethereum/go-ethereum/releases/tag/v1.17.2" {
		t.Errorf("item %+v", it)
	}
	if it.Text != "Geth v1.17.2 is a maintenance release. ### Fixes - Fusaka: a fix for blob pruning (#33012)" {
		t.Errorf("text %q", it.Text)
	}
	q := a.asked[0].URL
	if q.Path != "/repos/ethereum/go-ethereum/releases" || q.Query().Get("per_page") != "50" {
		t.Errorf("asked %s", q)
	}
}

// The spec's done-when: a second collection finds nothing new, and a 304
// costs nothing, which GitHub does not count against the token's limit.
func TestASecondReadFindsNothingNew(t *testing.T) {
	a := serve(t)
	first := read(t, a, "ethereum/go-ethereum/releases", "")
	second := read(t, a, "ethereum/go-ethereum/releases", first.Cursor)
	if !second.Unchanged || len(second.Items) != 0 || second.Cursor != first.Cursor {
		t.Errorf("second %+v: want a 304", second)
	}
	changed := strings.Replace(first.Cursor, `\"g1\"`, `\"g0\"`, 1)
	if third := read(t, a, "ethereum/go-ethereum/releases", changed); len(third.Items) != 0 {
		t.Errorf("third %+v: the list was read again and nothing in it is newer than the cursor", third)
	}
}

func TestTheAgendasOfEthereumPM(t *testing.T) {
	a := serve(t)
	res := read(t, a, "https://github.com/ethereum/pm/issues", "")
	if got := titles(res.Items); got != "ethereum/pm: Consensus Layer Call 171 | ethereum/pm: Execution Layer Meeting 225" {
		t.Errorf("titles %q: want the issues, not the pull request among them", got)
	}
	if q := a.asked[0].URL.Query(); q.Get("state") != "all" || q.Get("sort") != "created" {
		t.Errorf("asked %s", a.asked[0].URL)
	}
	if res.Items[1].Kind != "issue" || res.Items[1].Author != "timbeiko" {
		t.Errorf("item %+v", res.Items[1])
	}
}

func TestMergedPullRequests(t *testing.T) {
	a := serve(t)
	res := read(t, a, "https://github.com/ethereum/EIPs/pulls", "")
	if got := titles(res.Items); got != "ethereum/EIPs: Update EIP-7928: move to Last Call" {
		t.Errorf("titles %q: want only the one merged, with its own link", got)
	}
	if res.Items[0].Kind != "merged" || !res.Items[0].At.Equal(time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("item %+v: want dated when it was merged", res.Items[0])
	}
}

// The token goes in its header to the API alone, and never into an
// error.
func TestTheTokenStaysInItsHeader(t *testing.T) {
	a := serve(t)
	read(t, a, "ethereum/go-ethereum", "")
	if got := a.asked[0].Header.Get("Authorization"); got != "Bearer secret-token" {
		t.Errorf("Authorization %q", got)
	}
	if strings.Contains(a.asked[0].URL.String(), "secret") {
		t.Error("the token is in the address")
	}
	src := store.Source{Kind: store.KindGitHub, Address: "ethereum/go-ethereum"}
	_, err := a.reader().Read(context.Background(), sources.Request{Source: src, Key: "wrong-secret", Since: since})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error %v: want one that says the status and not the token", err)
	}
}

func TestParseAddress(t *testing.T) {
	for in, want := range map[string]Repo{
		"ethereum/go-ethereum":                                 {"ethereum", "go-ethereum", Releases},
		"https://github.com/ethereum/go-ethereum":              {"ethereum", "go-ethereum", Releases},
		"https://github.com/ethereum/go-ethereum.git":          {"ethereum", "go-ethereum", Releases},
		"https://github.com/ethereum/consensus-specs/releases": {"ethereum", "consensus-specs", Releases},
		"https://github.com/ethereum/pm/issues":                {"ethereum", "pm", Issues},
		"https://github.com/ethereum/ERCs/pulls":               {"ethereum", "ERCs", Merged},
	} {
		got, err := ParseAddress(in)
		if err != nil || got != want {
			t.Errorf("%s gave %+v, %v: want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"http://github.com/a/b", "https://gitlab.com/a/b", "ethereum", "https://github.com/a/../b", "https://github.com/a/b/wiki", "https://github.com/a b/c"} {
		if _, err := ParseAddress(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// Untrusted bytes: whatever the API says, the items are pages of the
// repository itself, after the cursor, with plain text of a bounded
// length.
func FuzzParse(f *testing.F) {
	for _, n := range []string{"releases.json", "issues.json", "pulls.json"} {
		f.Add(fixture(f, n), uint8(0))
	}
	whats := []string{Releases, Issues, Merged}
	f.Fuzz(func(t *testing.T, doc []byte, what uint8) {
		repo := Repo{"ethereum", "pm", whats[int(what)%len(whats)]}
		items, err := Parse(doc, repo, since)
		if err != nil {
			return
		}
		for _, it := range items {
			if !strings.HasPrefix(strings.ToLower(it.URL), "https://github.com/ethereum/pm/") || len(it.URL) > sources.MaxLink {
				t.Fatalf("link %q", it.URL)
			}
			if !it.At.After(since) || it.Title == "" || !utf8.ValidString(it.Title+it.Text+it.Author) || strings.ContainsAny(it.Text, "\n\r\t") {
				t.Fatalf("item %+v", it)
			}
			if utf8.RuneCountInString(it.Text) > sources.MaxText || utf8.RuneCountInString(it.Title) > sources.MaxTitle {
				t.Fatalf("text of %d runes", utf8.RuneCountInString(it.Text))
			}
		}
	})
}

// A link anywhere in a repository points at its releases, and a page of
// GitHub's own, or a link elsewhere, at none.
func TestCandidate(t *testing.T) {
	for link, want := range map[string]string{
		"https://github.com/newclient/node/pull/7":          "https://github.com/newclient/node",
		"https://www.github.com/newclient/node.git":         "https://github.com/newclient/node",
		"https://github.com/ethereum/EIPs/blob/master/a.md": "https://github.com/ethereum/EIPs",
		"https://github.com/newclient":                      "",
		"https://github.com/orgs/newclient/repositories":    "",
		"https://github.com/sponsors/someone":               "",
		"https://gitlab.com/newclient/node":                 "",
		"https://github.com/newclient/..":                   "",
		"not a link":                                        "",
	} {
		if got := Candidate(link); got != want {
			t.Errorf("Candidate(%q) = %q, want %q", link, got, want)
		}
	}
}

// Untrusted text: whatever link an item carries, Candidate gives nothing
// or the address of one repository on github.com, which Recognise takes.
func FuzzCandidate(f *testing.F) {
	for _, seed := range []string{"https://github.com/newclient/node/pull/7", "https://www.github.com/a/b.git", "https://github.com/orgs/a/b", "https://github.com/a/..", "github.com/a/b", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, link string) {
		got := Candidate(link)
		if got == "" {
			return
		}
		repo, ok := strings.CutPrefix(got, "https://github.com/")
		parts := strings.Split(repo, "/")
		if !ok || len(parts) != 2 || parts[0] == "" || parts[1] == "" || parts[1] == "." || parts[1] == ".." || !utf8.ValidString(got) {
			t.Fatalf("Candidate(%q) = %q, not one repository", link, got)
		}
		if again := Candidate(got); again != got {
			t.Fatalf("Candidate(%q) = %q, but of that %q", link, got, again)
		}
	})
}
