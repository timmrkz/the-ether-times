package collect

import (
	"slices"
	"strings"
	"testing"
)

// A list of links pasted at once is its links, however they are parted,
// and one run together by a text field that took the line breaks out is
// parted at each https://. Words, a search or a single link are one
// source, as they were.
func TestAPastedListIsItsLinks(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"https://x.com/lookonchain\nhttps://x.com/OnchainLens", []string{"https://x.com/lookonchain", "https://x.com/OnchainLens"}},
		{"https://x.com/lookonchainhttps://x.com/OnchainLensHTTPS://x.com/zachxbt", []string{"https://x.com/lookonchain", "https://x.com/OnchainLens", "HTTPS://x.com/zachxbt"}},
		{" x.com/a, x.com/b;\r\n\tgithub.com/ethereum/pm ", []string{"x.com/a", "x.com/b", "github.com/ethereum/pm"}},
		{"https://blog.example.org/feed.xml http://example.org/rss", []string{"https://blog.example.org/feed.xml", "http://example.org/rss"}},
		{"https://x.com/lookonchain", nil},
		{"https://web.archive.org/web/2020/https://x.com/a", nil},
		{"https://x.com/share?u=https://x.com/a https://x.com/b", []string{"https://x.com/share?u=https://x.com/a", "https://x.com/b"}},
		{"search: restaking risk", nil},
		{"https://x.com/a and https://x.com/b", nil},
		{"lookonchain OnchainLens", nil},
		{"", nil},
	} {
		if got := Links(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("Links(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := Links(strings.Repeat("https://x.com/a ", MaxLinks+5)); len(got) != MaxLinks {
		t.Errorf("a paste of %d links gives %d, want %d", MaxLinks+5, len(got), MaxLinks)
	}
}
