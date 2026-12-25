package github

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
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
// keeps what it was asked and with which token. A repository's lists
// are asked at once, so what it was asked is held behind a lock.
type api struct {
	*httptest.Server
	mu    sync.Mutex
	asked []*http.Request
}

func serve(t testing.TB) *api {
	t.Helper()
	a := &api{}
	a.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.asked = append(a.asked, r)
		a.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
			return
		}
		// GitHub sends the old name of a renamed repository on to its
		// number, and answers with links to its new name.
		if rest, ok := strings.CutPrefix(r.URL.Path, "/repos/old/client"); ok {
			http.Redirect(w, r, "/repositories/42"+rest, http.StatusMovedPermanently)
			return
		}
		if r.Header.Get("If-None-Match") == `"g1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"g1"`)
		switch r.URL.Path {
		case "/repositories/42":
			_, _ = w.Write([]byte(`{"id":42,"name":"go-ethereum","full_name":"ethereum/go-ethereum"}`))
			return
		case "/repos/example/busy/issues", "/repos/example/busy/pulls":
			page := r.URL.Query().Get("page")
			if page == "" {
				page = "1"
			}
			_, _ = w.Write(fixture(t, "busy-"+strings.TrimPrefix(r.URL.Path, "/repos/example/busy/")+"-"+page+".json"))
			return
		case "/repos/ethereum/go-ethereum/issues":
			_, _ = w.Write(fixture(t, "go-ethereum-issues.json"))
			return
		case "/repos/ethereum/go-ethereum/pulls":
			_, _ = w.Write(fixture(t, "go-ethereum-pulls.json"))
			return
		case "/repos/example/refused/security-advisories":
			http.Error(w, `{"message":"Resource not accessible by personal access token"}`, http.StatusForbidden)
			return
		case "/repos/example/broken/releases":
			http.Error(w, `{"message":"Server Error"}`, http.StatusInternalServerError)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/security-advisories"):
			_, _ = w.Write(fixture(t, "advisories.json"))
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
	// HTTP/2, as api.github.com answers, which asks a repository's lists
	// over one connection.
	a.EnableHTTP2 = true
	a.StartTLS()
	t.Cleanup(a.Close)
	return a
}

func (a *api) reader() Reader {
	c := sources.Client()
	c.Transport = a.Client().Transport
	return Reader{Client: c, API: a.URL}
}

func read(t testing.TB, a *api, address, cursor string) sources.Result {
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
	res.Items = slices.DeleteFunc(res.Items, func(it store.Item) bool { return it.Kind != "release" })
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
	i := slices.IndexFunc(a.asked, func(r *http.Request) bool { return r.URL.Path == "/repos/ethereum/go-ethereum/releases" })
	if i < 0 || a.asked[i].URL.Query().Get("per_page") != "50" {
		t.Errorf("asked %v, want the releases, 50 of them", a.asked)
	}
}

// The spec's done-when: a second collection finds nothing new, and a 304
// costs nothing, which GitHub does not count against the token's limit.
func TestASecondReadFindsNothingNew(t *testing.T) {
	a := serve(t)
	first := read(t, a, "ethereum/go-ethereum", "")
	second := read(t, a, "ethereum/go-ethereum", first.Cursor)
	if !second.Unchanged || len(second.Items) != 0 || second.Cursor != first.Cursor {
		t.Errorf("second %+v: want a 304", second)
	}
	changed := strings.ReplaceAll(first.Cursor, `\"g1\"`, `\"g0\"`)
	if third := read(t, a, "ethereum/go-ethereum", changed); len(third.Items) != 0 {
		t.Errorf("third %+v: the list was read again and nothing in it is newer than the cursor", third)
	}
}

// Tim adds a repository by its address and it brings its releases and
// its security advisories, each list asked once, oldest first, with one
// cursor for each, and none of its issues or merged pull requests, which
// Tim found useless on 21 December 2026: 1,215 of them in ten briefs
// led to one story of a brief.
func TestARepositoryReadsItsReleasesAndAdvisories(t *testing.T) {
	a := serve(t)
	res := read(t, a, "https://github.com/ethereum/go-ethereum", "")
	want := "release ethereum/go-ethereum: v1.17.1 | release ethereum/go-ethereum: Bucharest Rotor (v1.17.2) | " +
		"advisory ethereum/go-ethereum: Remote crash of a node through a crafted blob transaction"
	var got []string
	for _, it := range res.Items {
		kind := it.Kind
		if it.Code {
			kind += " code"
		}
		got = append(got, kind+" "+it.Title)
		if it.Source != 4 {
			t.Errorf("item %+v is not of its source", it)
		}
	}
	if strings.Join(got, " | ") != want {
		t.Fatalf("items %q,\nwant %q", strings.Join(got, " | "), want)
	}
	var paths []string
	for _, r := range a.asked {
		paths = append(paths, r.URL.Path)
	}
	slices.Sort(paths)
	if strings.Join(paths, " ") != "/repos/ethereum/go-ethereum/releases /repos/ethereum/go-ethereum/security-advisories" {
		t.Errorf("asked %v, want each list once", paths)
	}
	for _, what := range []string{`"releases":`, `"advisories":`} {
		if !strings.Contains(res.Cursor, what) {
			t.Errorf("cursor %s has no %s", res.Cursor, what)
		}
	}
}

// An advisory is news with its link, its severity and its CVE, dated
// when it was published, and one withdrawn or older than the window is
// left out.
func TestAnAdvisory(t *testing.T) {
	a := serve(t)
	res := read(t, a, "https://github.com/ethereum/go-ethereum", "")
	i := slices.IndexFunc(res.Items, func(it store.Item) bool { return it.Kind == "advisory" })
	if i < 0 {
		t.Fatalf("items %q: no advisory", titles(res.Items))
	}
	it := res.Items[i]
	if it.URL != "https://github.com/ethereum/go-ethereum/security/advisories/GHSA-9wv6-jhgh-q8mx" || it.Code || it.Author != "fjl" ||
		!it.At.Equal(time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("advisory %+v", it)
	}
	if want := "Severity: high. CVE-2026-41877. A peer can send a blob transaction whose proofs make the node run out of memory. ### Patches Fixed in v1.17.2."; it.Text != want {
		t.Errorf("text %q,\nwant %q", it.Text, want)
	}
	if n := len(slices.DeleteFunc(slices.Clone(res.Items), func(it store.Item) bool { return it.Kind != "advisory" })); n != 1 {
		t.Errorf("items %q: want the one advisory published in the window, not withdrawn", titles(res.Items))
	}
	j := slices.IndexFunc(a.asked, func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/security-advisories") })
	if q := a.asked[j].URL.Query(); q.Get("state") != "published" || q.Get("sort") != "published" || q.Get("direction") != "desc" {
		t.Errorf("asked %s, want the published ones, the newest first", a.asked[j].URL)
	}
}

// A repository that read only its releases before keeps their cursor, so
// they are not brought again, and its advisories start from the window.
func TestACursorOfItsReleasesCarriesOver(t *testing.T) {
	a := serve(t)
	old := sources.Cursor{Validators: sources.Validators{ETag: `"g1"`}, After: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)}
	res := read(t, a, "ethereum/go-ethereum", old.String())
	for _, it := range res.Items {
		if it.Kind == "release" {
			t.Errorf("release %q brought again", it.Title)
		}
	}
	if len(res.Items) != 1 || res.Items[0].Kind != "advisory" || res.Unchanged {
		t.Errorf("items %q, want the advisory", titles(res.Items))
	}
	for _, r := range a.asked {
		if strings.HasSuffix(r.URL.Path, "/releases") && r.Header.Get("If-None-Match") != `"g1"` {
			t.Errorf("releases asked with %q, want the old cursor's ETag", r.Header.Get("If-None-Match"))
		}
	}
}

// GitHub refusing a repository's advisories, as it may a token made
// before they were read, leaves their cursor as it was and the releases
// are read all the same, while releases that fail fail the read and say
// so.
func TestAdvisoriesRefused(t *testing.T) {
	a := serve(t)
	res := read(t, a, "https://github.com/example/refused", `{"advisories":{"etag":"\"a0\""}}`)
	if !strings.Contains(res.Cursor, `"advisories":{"etag":"\"a0\""}`) || !strings.Contains(res.Cursor, `"releases"`) {
		t.Errorf("cursor %s, want the advisories' as it was beside the releases'", res.Cursor)
	}
	if !res.Left {
		t.Error("the read does not say it left the advisories to the next")
	}
	if !slices.ContainsFunc(a.asked, func(r *http.Request) bool { return r.URL.Path == "/repos/example/refused/releases" }) {
		t.Error("its releases were not asked")
	}
	src := store.Source{ID: 4, Kind: store.KindGitHub, Address: "https://github.com/example/broken"}
	_, err := a.reader().Read(context.Background(), sources.Request{Source: src, Key: "secret-token", Since: since})
	if !errors.Is(err, sources.ErrStatus) || !strings.Contains(err.Error(), "releases") {
		t.Errorf("error %v, want one that names the releases", err)
	}
}

// The cursor an older build kept, which held a repository's issues and
// pull requests, is read as a repository's: its releases carry on from
// where they were, and the issues and pull requests are no longer asked
// or kept.
func TestACursorOfAnOlderBuild(t *testing.T) {
	a := serve(t)
	old := `{"issues":{"etag":"\"i0\""},"pulls":{"etag":"\"p0\""},"releases":{"etag":"\"g1\""}}`
	res := read(t, a, "https://github.com/ethereum/go-ethereum", old)
	if strings.Contains(res.Cursor, `"issues"`) || strings.Contains(res.Cursor, `"pulls"`) {
		t.Errorf("cursor %s keeps lists no longer read", res.Cursor)
	}
	for _, r := range a.asked {
		if strings.HasSuffix(r.URL.Path, "/issues") || strings.HasSuffix(r.URL.Path, "/pulls") {
			t.Errorf("asked %s", r.URL.Path)
		}
		if strings.HasSuffix(r.URL.Path, "/releases") && r.Header.Get("If-None-Match") != `"g1"` {
			t.Errorf("releases asked with %q, want the old cursor's ETag", r.Header.Get("If-None-Match"))
		}
	}
	// Only the issues and pull requests: still a repository's cursor,
	// so its releases are read from the window and none taken for its
	// releases' own.
	if got := parseCursors(`{"issues":{"etag":"\"i0\""}}`); len(got) != 0 {
		t.Errorf("cursors %v, want none", got)
	}
}

// A list's goroutine that panics fails the read with ErrFault, and does
// not end the app, since the collection's recover does not reach it.
func TestAListThatPanicsFailsOnlyTheRead(t *testing.T) {
	a := serve(t)
	r := a.reader()
	r.Client.Transport = panicking{on: "/security-advisories", next: r.Client.Transport}
	src := store.Source{ID: 4, Kind: store.KindGitHub, Address: "https://github.com/ethereum/go-ethereum"}
	_, err := r.Read(context.Background(), sources.Request{Source: src, Key: "secret-token", Since: since})
	if !errors.Is(err, ErrFault) || !strings.Contains(err.Error(), "advisories") {
		t.Errorf("error %v, want ErrFault for the advisories", err)
	}
}

// panicking panics on every request for a path that ends in on.
type panicking struct {
	on   string
	next http.RoundTripper
}

func (p panicking) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasSuffix(r.URL.Path, p.on) {
		panic("a fault in the transport")
	}
	return p.next.RoundTrip(r)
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
	if res.Items[1].Kind != "issue" || res.Items[1].Author != "timbeiko" || res.Items[1].Code {
		t.Errorf("item %+v", res.Items[1])
	}
}

// A repository's merged pull requests read alone, a list Tim named
// for its news like EIPs, are news, not changes to code.
func TestMergedPullRequests(t *testing.T) {
	a := serve(t)
	res := read(t, a, "https://github.com/ethereum/EIPs/pulls", "")
	if got := titles(res.Items); got != "ethereum/EIPs: Update EIP-7928: move to Last Call" {
		t.Errorf("titles %q: want only the one merged, with its own link", got)
	}
	if res.Items[0].Kind != "merged" || res.Items[0].Code || !res.Items[0].At.Equal(time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("item %+v: want dated when it was merged", res.Items[0])
	}
}

// The token goes in its header to the API alone, and never into an
// error.
func TestTheTokenStaysInItsHeader(t *testing.T) {
	a := serve(t)
	read(t, a, "ethereum/go-ethereum", "")
	for _, r := range a.asked {
		if got := r.Header.Get("Authorization"); got != "Bearer secret-token" {
			t.Errorf("Authorization %q", got)
		}
		if strings.Contains(r.URL.String(), "secret") {
			t.Error("the token is in the address")
		}
	}
	src := store.Source{Kind: store.KindGitHub, Address: "ethereum/go-ethereum"}
	_, err := a.reader().Read(context.Background(), sources.Request{Source: src, Key: "wrong-secret", Since: since})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error %v: want one that says the status and not the token", err)
	}
}

func TestParseAddress(t *testing.T) {
	for in, want := range map[string]Repo{
		"ethereum/go-ethereum":                                   {"ethereum", "go-ethereum", Everything},
		"https://github.com/ethereum/go-ethereum":                {"ethereum", "go-ethereum", Everything},
		"https://github.com/ethereum/go-ethereum.git":            {"ethereum", "go-ethereum", Everything},
		"https://github.com/ethereum/consensus-specs/releases":   {"ethereum", "consensus-specs", Everything},
		"https://github.com/sigp/lighthouse/security/advisories": {"sigp", "lighthouse", Everything},
		"https://github.com/ethereum/pm/issues":                  {"ethereum", "pm", Issues},
		"https://github.com/ethereum/ERCs/pulls":                 {"ethereum", "ERCs", Merged},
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
	// Each recorded answer is read as the list it is.
	whats := []string{Releases, Issues, Merged, Advisories}
	for i, n := range []string{"releases.json", "issues.json", "pulls.json", "advisories.json"} {
		f.Add(fixture(f, n), uint8(i))
	}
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

// A link anywhere in a repository points at the repository, and a page of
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

// A first read of a repository's address, every list answered in full.
func BenchmarkReadRepository(b *testing.B) {
	a := serve(b)
	for b.Loop() {
		read(b, a, "https://github.com/ethereum/go-ethereum", "")
	}
}

// pagesAsked are the pages of path the API was asked for, in order.
func (a *api) pagesAsked(path string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for _, r := range a.asked {
		if r.URL.Path == path {
			out = append(out, cmp.Or(r.URL.Query().Get("page"), "1"))
		}
	}
	return out
}

// A busy repository with more new issues than one page holds loses none
// of them: the list is read page after page until a page reaches back
// to the cursor, issue 217. One page of 50 moved the cursor past the
// rest for good.
func TestABusyRepositoryIsReadBackToTheCursor(t *testing.T) {
	a := serve(t)
	cursor := sources.Cursor{After: time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)}.String()
	res := read(t, a, "https://github.com/example/busy/issues", cursor)
	if len(res.Items) != 52 {
		t.Fatalf("%d issues, want the 52 opened after the cursor, each once", len(res.Items))
	}
	if res.Items[0].Title != "example/busy: Issue 149" || res.Items[51].Title != "example/busy: Issue 200" {
		t.Errorf("first %q and last %q, want issues 149 to 200, oldest first", res.Items[0].Title, res.Items[51].Title)
	}
	if got := a.pagesAsked("/repos/example/busy/issues"); !slices.Equal(got, []string{"1", "2"}) {
		t.Errorf("asked pages %q, want 1 and 2", got)
	}
	if c := sources.ParseCursor(res.Cursor); !c.After.Equal(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("cursor after %v, want the newest issue", c.After)
	}
	// A page that reaches back to the cursor is the last one asked.
	b := serve(t)
	cursor = sources.Cursor{After: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)}.String()
	read(t, b, "https://github.com/example/busy/issues", cursor)
	if got := b.pagesAsked("/repos/example/busy/issues"); !slices.Equal(got, []string{"1"}) {
		t.Errorf("asked pages %q, want only the first, which reaches back to the cursor", got)
	}
}

// Merged pull requests are listed by when they last changed, which is
// never before they were merged, so a full page of them changed after
// the cursor asks for the next.
func TestABusyRepositorysMergedPullRequestsAreReadBackToTheCursor(t *testing.T) {
	a := serve(t)
	res := read(t, a, "https://github.com/example/busy/pulls", "")
	if len(res.Items) != 52 {
		t.Errorf("%d merged pull requests, want all 52 of the window", len(res.Items))
	}
	if got := a.pagesAsked("/repos/example/busy/pulls"); !slices.Equal(got, []string{"1", "2"}) {
		t.Errorf("asked pages %q, want 1 and 2", got)
	}
}

// A repository that opens far more issues than usual is read only as
// far as its cut-off, the newest issues, with no further page asked.
func TestABurstOnARepositoryKeepsTheNewest(t *testing.T) {
	a := serve(t)
	src := store.Source{ID: 4, Kind: store.KindGitHub, Address: "https://github.com/example/busy/issues", State: store.Active,
		Cursor: sources.Cursor{After: time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)}.String()}
	res, err := a.reader().Read(context.Background(), sources.Request{Source: src, Key: "secret-token", Since: since, Most: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 10 || res.Items[0].Title != "example/busy: Issue 191" || res.Items[9].Title != "example/busy: Issue 200" || !res.More {
		t.Fatalf("%d issues, more %v: want issues 191 to 200 and more", len(res.Items), res.More)
	}
	if got := a.pagesAsked("/repos/example/busy/issues"); !slices.Equal(got, []string{"1"}) {
		t.Errorf("asked pages %q, want only the first", got)
	}
	if c := sources.ParseCursor(res.Cursor); !c.After.Equal(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("cursor after %v, want the newest issue", c.After)
	}
}

// Issue 565: a repository renamed since it was added is read under its new
// name, though its old one still answers, and the source learns it. One
// stuck on the ETag of answers nothing was taken from is read again.
func TestARenamedRepositoryIsReadUnderItsNewName(t *testing.T) {
	stuck := sources.Cursor{Validators: sources.Validators{ETag: `"g1"`}}.String()
	for _, c := range []struct{ name, what, cursor string }{
		{"everything", "", ""},
		{"its issues", "/issues", ""},
		{"its pull requests", "/pulls", ""},
		{"everything, stuck", "", stuck},
		{"its pull requests, stuck", "/pulls", stuck},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := serve(t)
			want := read(t, a, "https://github.com/ethereum/go-ethereum"+c.what, "")
			got := read(t, a, "https://github.com/old/client"+c.what, c.cursor)
			if titles(got.Items) == "" || titles(got.Items) != titles(want.Items) {
				t.Errorf("items %q, want those of the new name %q", titles(got.Items), titles(want.Items))
			}
			if want := "https://github.com/ethereum/go-ethereum" + c.what; got.Address != want {
				t.Errorf("the source is at %q, want %q", got.Address, want)
			}
			if got.Cursor != want.Cursor {
				t.Errorf("cursor %s, want %s", got.Cursor, want.Cursor)
			}
			if want.Address != "" {
				t.Errorf("a repository that did not move is at %q", want.Address)
			}
		})
	}
}

// What a renamed repository gave under its old name does not come again:
// the read goes on from when the last item was made.
func TestARenamedRepositoryGoesOnFromWhereItWas(t *testing.T) {
	a := serve(t)
	all := read(t, a, "https://github.com/ethereum/go-ethereum/pulls", "")
	last := all.Items[len(all.Items)-1]
	cur := sources.Cursor{Validators: sources.Validators{ETag: `"g1"`}, After: last.At}
	if got := read(t, a, "https://github.com/old/client/pulls", cur.String()); len(got.Items) != 0 || got.Address == "" {
		t.Errorf("at %q came %q, want nothing from before the cursor", got.Address, titles(got.Items))
	}
}
