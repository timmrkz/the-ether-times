package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// followed is GitHub's API as Follow asks it, with what it was asked.
type followed struct {
	*httptest.Server
	asked []string
	raw   []bool
}

func serveFollowed(t *testing.T) *followed {
	t.Helper()
	f := &followed{}
	files := map[string]string{
		"/repos/example/zk-wallet":                           "follow/repo.json",
		"/repos/example/zk-wallet/readme":                    "follow/readme.md",
		"/repos/example/client/issues/1234":                  "follow/pull.json",
		"/repos/example/client/releases/tags/v2.4.0":         "follow/release.json",
		"/repos/example/client/releases/latest":              "follow/release.json",
		"/repos/example/client/commits/a1b2c3d4e5f6":         "follow/commit.json",
		"/repos/ethereum/EIPs/contents/EIPS/eip-7702.md":     "follow/eip-7702.md",
		"/repos/ethereum/ERCs/contents/ERCS/erc-4337.md":     "follow/erc-4337.md",
		"/repos/example/specs/contents/specs/fork/beacon.md": "follow/readme.md",
		"/repos/example/no-readme":                           "follow/repo.json",
	}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.asked = append(f.asked, r.URL.RequestURI())
		f.raw = append(f.raw, r.Header.Get("Accept") == "application/vnd.github.raw+json")
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/repos/example/limited" {
			w.Header().Set("X-Ratelimit-Remaining", "0")
			http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
			return
		}
		name, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(fixture(t, name))
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *followed) follow(t *testing.T, link string) (store.Linked, error) {
	t.Helper()
	c := sources.Client()
	c.Transport = f.Client().Transport
	return Reader{Client: c, API: f.URL}.Follow(context.Background(), link, "secret-token")
}

// The user's report on 11 December 2026: a post that was only a link to
// a repository was judged without its README.
func TestARepositoryLinkGivesItsDescriptionAndREADME(t *testing.T) {
	f := serveFollowed(t)
	got, err := f.follow(t, "https://github.com/example/zk-wallet")
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://github.com/example/zk-wallet" || got.Title != "example/zk-wallet: A smart wallet that signs with passkeys through EIP-7702" {
		t.Errorf("linked %+v", got)
	}
	want := "zk-wallet zk-wallet turns any account into a smart wallet for one transaction at a time, with EIP-7702. It signs with a passkey, so there is no seed phrase to lose. Audits Audited by Example Security in November 2026."
	if got.Text != want {
		t.Errorf("text\n%q\nwant the README's words without its badges, code and logo\n%q", got.Text, want)
	}
	if len(f.asked) != 2 || f.raw[0] || !f.raw[1] {
		t.Errorf("asked %v, raw %v: want the repository, then its README as it is written", f.asked, f.raw)
	}
}

// An item keeps 600 letters of what it links to, and research looks through
// the whole of it: the notes of a release name what it needs far below its
// highlights.
func TestTheWholeOfAReleaseIsRead(t *testing.T) {
	notes := strings.Repeat("Many small fixes. ", 100) + "Full history needs 2.2 TB."
	body, err := json.Marshal(map[string]string{"tag_name": "v2.0.0", "body": notes})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	got, err := Reader{Client: srv.Client(), API: srv.URL}.Follow(context.Background(), "https://github.com/example/client/releases/latest", "")
	if err != nil || len([]rune(got.Text)) > sources.MaxLinked || got.Whole != notes {
		t.Errorf("got %d letters and the whole %.40q, %v, want at most %d and every word", len([]rune(got.Text)), got.Whole, err, sources.MaxLinked)
	}
	// The next release takes over the address of the latest.
	if got.URL != "https://github.com/example/client/releases/tag/v2.0.0" {
		t.Errorf("it is kept as %s, want the address of this release", got.URL)
	}
}

func TestARepositoryWithoutAREADMEIsItsDescription(t *testing.T) {
	f := serveFollowed(t)
	got, err := f.follow(t, "https://github.com/example/no-readme/tree/main/docs")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "example/zk-wallet: A smart wallet that signs with passkeys through EIP-7702" || got.Text != "" {
		t.Errorf("linked %+v", got)
	}
}

func TestWhatIsUnderARepository(t *testing.T) {
	f := serveFollowed(t)
	cases := []struct {
		link, title, text string
	}{
		{"https://github.com/example/client/pull/1234/files", "example/client #1234: Raise the gas limit to 60M",
			"This sets the default gas limit to 60M, as agreed on ACDE #220. tests"},
		{"https://github.com/example/client/releases/tag/v2.4.0", "example/client release v2.4.0: Fusaka ready",
			"Highlights Fusaka mainnet date set Faster sync"},
		{"https://github.com/example/client/releases/latest", "example/client release v2.4.0: Fusaka ready",
			"Highlights Fusaka mainnet date set Faster sync"},
		{"https://github.com/example/client/releases", "example/client release v2.4.0: Fusaka ready",
			"Highlights Fusaka mainnet date set Faster sync"},
		{"https://github.com/example/client/commit/a1b2c3d4e5f6", "example/client commit: Drop the blob fee floor",
			"The floor no longer holds once the target is raised."},
		{"https://eips.ethereum.org/EIPS/eip-7702", "EIP-7702: Set Code for EOAs",
			"Add a new tx type that permanently sets the code for an EOA Abstract Add a new EIP-2718 transaction type that allows Externally Owned Accounts (EOAs) to set the code in their account."},
		{"https://github.com/example/specs/blob/dev/specs/fork/beacon.md#top", "example/specs: specs/fork/beacon.md", ""},
	}
	for _, c := range cases {
		got, err := f.follow(t, c.link)
		if err != nil {
			t.Errorf("%s: %v", c.link, err)
			continue
		}
		if got.Title != c.title || (c.text != "" && got.Text != c.text) {
			t.Errorf("%s gave\n%q: %q\nwant\n%q: %q", c.link, got.Title, got.Text, c.title, c.text)
		}
	}
	if q := f.asked[len(f.asked)-1]; q != "/repos/example/specs/contents/specs/fork/beacon.md?ref=dev" {
		t.Errorf("a file was asked as %s, want at its branch", q)
	}
}

func TestOnlyLinksGitHubKnowsAreFollowed(t *testing.T) {
	r := Reader{}
	for _, link := range []string{
		"https://github.com/example/zk-wallet",
		"https://www.github.com/example/zk-wallet.git",
		"https://github.com/example/client/issues/7",
		"https://github.com/example/client/actions/runs/1",
		"https://ercs.ethereum.org/ERCS/erc-4337",
	} {
		if !r.Follows(link) {
			t.Errorf("%s is not followed", link)
		}
	}
	for _, link := range []string{
		"https://github.com/example",
		"https://github.com/orgs/example/projects",
		"https://github.com/sponsors/example",
		"https://github.com/../etc",
		"https://example.org/example/zk-wallet",
		"https://eips.ethereum.org/all",
		"javascript:alert(1)",
		"https://user@github.com/example/zk-wallet",
	} {
		if r.Follows(link) {
			t.Errorf("%s is followed", link)
		}
	}
	if _, err := r.Follow(context.Background(), "https://example.org/page", ""); !errors.Is(err, sources.ErrNotFollowed) {
		t.Errorf("a link on another site gave %v, want ErrNotFollowed", err)
	}
}

// What a link says only ever becomes a part of the API's address that
// a pattern let through, so a link cannot send a request anywhere else.
func TestALinkCannotLeaveTheAPI(t *testing.T) {
	f := serveFollowed(t)
	for _, link := range []string{
		"https://github.com/example/client/releases/tag/..%2F..%2Fusers",
		"https://github.com/example/client/blob/main/..%2Fsecret.md",
		"https://github.com/example/client/issues/1%3Fx=1",
	} {
		_, _ = f.follow(t, link)
	}
	for _, q := range f.asked {
		if !strings.HasPrefix(q, "/repos/example/client") || strings.Contains(q, "..") {
			t.Errorf("asked %s", q)
		}
	}
}

func TestAMissingPageIsAnError(t *testing.T) {
	f := serveFollowed(t)
	if _, err := f.follow(t, "https://github.com/example/gone"); !errors.Is(err, sources.ErrMissing) {
		t.Errorf("a repository GitHub does not have gave %v", err)
	}
	if _, err := f.follow(t, "https://github.com/example/limited"); !errors.Is(err, sources.ErrLimited) {
		t.Errorf("GitHub's limit spent gave %v, want ErrLimited, which stops the collection's following", err)
	}
}

// An ERC linked by its old address on eips.ethereum.org is read where it
// lives now, in ethereum/ERCs.
func TestAnERCLinkedAsAnEIPIsReadFromTheERCs(t *testing.T) {
	f := serveFollowed(t)
	got, err := f.follow(t, "https://eips.ethereum.org/EIPS/eip-4337")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "ERC-4337: Account Abstraction Using Alt Mempool" {
		t.Errorf("linked %+v", got)
	}
	want := []string{"/repos/ethereum/EIPs/contents/EIPS/eip-4337.md", "/repos/ethereum/ERCs/contents/ERCS/erc-4337.md"}
	if len(f.asked) != 2 || f.asked[0] != want[0] || f.asked[1] != want[1] {
		t.Errorf("asked %v, want %v", f.asked, want)
	}
}

// Whatever link a stranger wrote, what the API is asked for is a page of
// one repository whose two names GitHub allows, with no part that leads
// up, and no question but the branch of a file.
func FuzzTarget(f *testing.F) {
	for _, link := range []string{
		"https://github.com/example/zk-wallet", "https://github.com/a/b/pull/1", "https://github.com/a/b/releases/tag/v1.0",
		"https://github.com/a/b/commit/abcdef1", "https://github.com/a/b/blob/main/docs/x.md", "https://eips.ethereum.org/EIPS/eip-7702",
		"https://github.com/a/b/blob/..%2F..%2Fx/y.md", "https://github.com/a/b/releases/tag/%2e%2e",
	} {
		f.Add(link)
	}
	const api = "https://api.github.com"
	f.Fuzz(func(t *testing.T, link string) {
		tg, ok := parseTarget(link)
		if !ok {
			return
		}
		targets := []target{tg}
		if erc, ok := tg.erc(); ok {
			targets = append(targets, erc)
		}
		for _, tg := range targets {
			for _, address := range []string{tg.page(api), tg.repo(api) + "/readme"} {
				u, err := url.Parse(address)
				if err != nil || u.Scheme != "https" || u.Host != "api.github.com" || u.User != nil || u.Fragment != "" {
					t.Fatalf("%s asks %s", link, address)
				}
				parts := strings.Split(u.EscapedPath(), "/")
				if len(parts) < 4 || parts[1] != "repos" || !part(parts[2]) || !part(parts[3]) {
					t.Fatalf("%s asks %s, outside one repository", link, address)
				}
				for _, p := range strings.Split(u.Path, "/") {
					if p == ".." || p == "." {
						t.Fatalf("%s asks %s, which leads up", link, address)
					}
				}
				if q := u.Query(); len(q) > 1 || (len(q) == 1 && q.Get("ref") == "") {
					t.Fatalf("%s asks %s with a question", link, address)
				}
			}
		}
	})
}

func FuzzParseFollowed(f *testing.F) {
	for _, name := range []string{"repo.json", "pull.json", "release.json", "commit.json"} {
		f.Add(string(fixture(f, "follow/"+name)))
	}
	f.Add(`{"full_name":"a/b/c"}`)
	f.Add(`{"number":-1,"title":"x"}`)
	f.Add(strings.Repeat("long ", sources.MaxWhole/4))
	f.Fuzz(func(t *testing.T, doc string) {
		for _, what := range []string{followRepo, followIssue, followRelease, followCommit} {
			title, said, err := ParseFollowed(what, []byte(doc))
			text := sources.PlainMarkdown(said, sources.MaxWhole)
			if err != nil && (title != "" || text != "") {
				t.Fatalf("an error with %q %q", title, text)
			}
			if len([]rune(title)) > sources.MaxTitle || len([]rune(text)) > sources.MaxWhole || strings.ContainsAny(title+text, "\n\x00") {
				t.Fatalf("not held: %q %q", title, text)
			}
		}
		title, said := ParseEIP([]byte(doc))
		text := sources.PlainMarkdown(said, sources.MaxWhole)
		if len([]rune(title)) > sources.MaxTitle || len([]rune(text)) > sources.MaxWhole {
			t.Fatalf("an EIP not held: %q %q", title, text)
		}
	})
}
