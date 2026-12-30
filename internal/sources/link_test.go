package sources

import (
	"strings"
	"testing"
)

// A site is its host, but on a host where each author has a path of their
// own, it is the author's path, so one author's feed is not the host's.
func TestASiteOnAHostOfManyAuthorsIsTheAuthors(t *testing.T) {
	for link, want := range map[string]string{
		"https://www.Blog.example/posts/a":      "blog.example",
		"https://mirror.xyz/Alice/abc":          "mirror.xyz/alice",
		"https://mirror.xyz/bob.eth/feed/atom":  "mirror.xyz/bob.eth",
		"https://medium.com/@carol/a-post-1a2b": "medium.com/@carol",
		"https://medium.com/feed/@carol":        "medium.com/@carol",
		"https://paragraph.com/@dave/post":      "paragraph.com/@dave",
		"https://hackmd.io/@eve/notes":          "hackmd.io/@eve",
		"https://mirror.xyz/":                   "mirror.xyz",
		"ftp://mirror.xyz/alice":                "",
		"not a link":                            "",
	} {
		if got := SiteOf(link); got != want {
			t.Errorf("SiteOf(%q) = %q, want %q", link, got, want)
		}
	}
}

// Untrusted text: whatever link a story carries, its site is nothing, or
// a host in lower case with at most one path after it.
func FuzzSiteOf(f *testing.F) {
	for _, seed := range []string{"https://mirror.xyz/Alice/abc", "https://medium.com/feed/@carol", "https://medium.com/feed", "https://x.com", "http://[::1]:80/a", "https://mirror.xyz//", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, link string) {
		site := SiteOf(link)
		if site == "" {
			return
		}
		host, path, _ := strings.Cut(site, "/")
		if host == "" || strings.Contains(path, "/") || host != strings.ToLower(host) || (path != "" && !manyHere[host]) {
			t.Fatalf("SiteOf(%q) = %q", link, site)
		}
	})
}
