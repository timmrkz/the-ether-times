package collect

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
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
	if got := Links(strings.Repeat("https://x.com/a ", MaxLinks+5)); len(got) != MaxLinks+5 {
		t.Errorf("a paste of %d links gives %d, want them all", MaxLinks+5, len(got))
	}
}

// The links of a paste are probed side by side: a probe waiting on a
// slow site holds back none of the others, and each source comes back in
// the order its link was pasted. Here every probe waits until the last
// has started, which only happens when they run at once.
func TestTheLinksOfAPasteAreProbedSideBySide(t *testing.T) {
	links := []string{"https://a.example/blog", "https://b.example/feed", "https://c.example/news", "https://d.example/no"}
	started := make(chan string, len(links))
	all := make(chan struct{})
	k := Kinds{store.KindFeed: {Name: "Feed", Probe: func(_ context.Context, _ *http.Client, link string) (string, error) {
		started <- link
		<-all
		if strings.Contains(link, "/no") {
			return "", errors.New("no feed")
		}
		return link + "/rss", nil
	}}}
	go func() {
		for range links {
			<-started
		}
		close(all)
	}()
	found, errs := k.FindAll(context.Background(), http.DefaultClient, links)
	for i, link := range links[:3] {
		if errs[i] != nil || found[i].Kind != store.KindFeed || found[i].Address != link+"/rss" {
			t.Errorf("%s gave %+v, %v", link, found[i], errs[i])
		}
	}
	if errs[3] == nil || !strings.Contains(errs[3].Error(), "no feed") {
		t.Errorf("the link with no feed gave %v", errs[3])
	}
}
