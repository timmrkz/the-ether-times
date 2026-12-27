package github

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/sources"
)

// Each part of GitHub is searched at its own address, with the key and with
// nothing a model wrote read as more than a word, and what comes back is
// links Follow reads.
func TestGitHubIsSearched(t *testing.T) {
	t.Parallel()
	var asked string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			t.Error("asked without the key")
		}
		asked = r.URL.Path + "?" + r.URL.Query().Get("q")
		_, _ = w.Write(fixture(t, "search/"+strings.TrimPrefix(r.URL.Path, "/search/")+".json"))
	}))
	t.Cleanup(srv.Close)
	r := Reader{Client: srv.Client(), API: srv.URL}
	for _, c := range []struct {
		in    In
		words string
		asked string
		want  []Found
	}{
		{Documents, `"sweep threshold" repo:evil/repo OR`, "/search/code?sweep threshold repo evil repo extension:md", []Found{
			{"https://github.com/example/specs/blob/0a1b2c3d/docs/limits.md", "example/specs: docs/limits.md", "The limit is 2,048 ETH. Steps of 1 ETH."}}},
		{Pulls, "devnet origin", "/search/issues?devnet origin is:pr", []Found{
			{"https://github.com/example/client/pull/1234", "example/client #1234: Check the origin of a deposit", "The origin was left out."}}},
		{Reports, "devnet origin", "/search/issues?devnet origin is:issue", []Found{
			{"https://github.com/example/client/pull/1234", "example/client #1234: Check the origin of a deposit", "The origin was left out."}}},
		{Repositories, "zk wallet", "/search/repositories?zk wallet", []Found{
			{"https://github.com/example/zk-wallet", "example/zk-wallet", "A wallet"}}},
	} {
		got, err := r.Search(t.Context(), c.in, c.words, "secret-token", 1)
		if err != nil {
			t.Fatal(err)
		}
		if asked != c.asked {
			t.Errorf("%s asked %q, want %q", c.in, asked, c.asked)
		}
		if len(got) != 1 || got[0] != c.want[0] {
			t.Errorf("%s found %+v, want %+v", c.in, got, c.want)
		}
		if !r.Follows(got[0].Link) {
			t.Errorf("%s is not read", got[0].Link)
		}
	}
}

// The last releases of a repository are read, the newest first, without a
// draft or one that only prepares a release.
func TestTheLastReleasesAreRead(t *testing.T) {
	t.Parallel()
	var asked string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		_, _ = w.Write(fixture(t, "search/releases.json"))
	}))
	t.Cleanup(srv.Close)
	r := Reader{Client: srv.Client(), API: srv.URL}
	got, err := r.Releases(t.Context(), "https://github.com/example/client", "secret-token", 2)
	if err != nil {
		t.Fatal(err)
	}
	want := []Found{
		{"https://github.com/example/client/releases/tag/2.3.0", "example/client release 2.3.0: v2.3.0", "Sync is faster."},
		{"https://github.com/example/client/releases/tag/2.0.0", "example/client release 2.0.0", "Blocks are processed 1.80× as fast."}}
	if asked != "/repos/example/client/releases" || !slices.Equal(got, want) {
		t.Errorf("%s gave %+v, want %+v", asked, got, want)
	}
	if got, err := r.Releases(t.Context(), "https://eips.ethereum.org/EIPS/eip-8148", "", 2); len(got) > 0 || err != nil {
		t.Errorf("an EIP has the releases %+v, %v", got, err)
	}
}

func FuzzParseReleases(f *testing.F) {
	f.Add(fixture(f, "search/releases.json"))
	f.Add([]byte(`[{"tag_name":"../../x"},{"tag_name":"v1","name":"<b>"}]`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		found, err := parseReleases(target{owner: "a", name: "b"}, doc)
		if err != nil && len(found) > 0 {
			t.Fatalf("an error with %+v", found)
		}
		for _, x := range found {
			if to, ok := parseTarget(x.Link); !ok || to.what != followRelease || to.ref == "" || len([]rune(x.Title)) > sources.MaxTitle || len([]rune(x.Text)) > sources.MaxLinked {
				t.Fatalf("not held: %+v", x)
			}
		}
	})
}

func FuzzParseSearch(f *testing.F) {
	for _, name := range []string{"code.json", "issues.json", "repositories.json"} {
		f.Add(fixture(f, "search/"+name))
	}
	f.Add([]byte(`{"items":[{"html_url":"https://github.com/a/b/blob/x/../../c.md","path":"c.md"}]}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		found, err := ParseSearch(doc)
		if err != nil && len(found) > 0 {
			t.Fatalf("an error with %+v", found)
		}
		for _, x := range found {
			if !(Reader{}).Follows(x.Link) || len([]rune(x.Title)) > sources.MaxTitle || len([]rune(x.Text)) > sources.MaxLinked {
				t.Fatalf("not held: %+v", x)
			}
		}
	})
}

func FuzzPlainWords(f *testing.F) {
	f.Add(`"a b" repo:x/y -not`, 40)
	f.Fuzz(func(t *testing.T, words string, n int) {
		got := plainWords(words, n%maxWords)
		if len(got) > max(0, n%maxWords) || strings.ContainsAny(got, "\":/\n\\<>()") {
			t.Fatalf("%q", got)
		}
	})
}
