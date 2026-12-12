package x

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/sources"
)

// A link to a post is read through X's oEmbed endpoint, asked only for
// the post's address made again from its account and number, the older
// endpoint when the newer gives nothing, and gives who wrote it and
// what it says. testdata/embed.json is written by hand
// to the answer X documents, since the cloud where it was made cannot
// reach X.
func TestAPostTimLinksToIsReadThroughOEmbed(t *testing.T) {
	t.Parallel()
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+" "+r.URL.Query().Get("url"))
		if r.URL.Path == "/x/oembed" {
			http.Error(w, "gone", http.StatusGone)
			return
		}
		_, _ = w.Write(fixture(t, "embed.json"))
	}))
	defer srv.Close()
	e := Embed{Client: srv.Client(), Endpoints: []string{srv.URL + "/x/oembed", srv.URL + "/twitter/oembed"}}
	l, err := e.Follow(context.Background(), "https://twitter.com/example_dev/status/1867000000000000001?s=20&t=abc", "")
	if err != nil {
		t.Fatal(err)
	}
	post := "https://x.com/example_dev/status/1867000000000000001"
	if want := []string{"/x/oembed " + post, "/twitter/oembed " + post}; !slices.Equal(asked, want) {
		t.Errorf("X was asked %q, want %q", asked, want)
	}
	if l.Title != "A post by Example Dev" || !strings.HasPrefix(l.Text, "Glamsterdam is set for 26 January. Validators can merge twice as fast & the gas limit goes up.") {
		t.Errorf("read %+v", l)
	}
}

// Only a post is read: an account's page, X's own pages and links on
// other sites are not.
func TestOnlyAPostIsReadThroughOEmbed(t *testing.T) {
	t.Parallel()
	for link, want := range map[string]bool{
		"https://x.com/example_dev/status/1867000000000000001":        true,
		"http://mobile.twitter.com/example_dev/status/18670000000001": true,
		"https://x.com/example_dev":                                   false,
		"https://x.com/i/web/status/1867000000000000001":              false,
		"https://x.com/example_dev/status/abc":                        false,
		"https://example.org/example_dev/status/1":                    false,
	} {
		if got := (Embed{}).Follows(link); got != want {
			t.Errorf("Follows(%q) = %v", link, got)
		}
	}
	if _, err := (Embed{}).Follow(context.Background(), "https://x.com/example_dev", ""); !errors.Is(err, sources.ErrNotFollowed) {
		t.Errorf("an account's page gives %v", err)
	}
}

func FuzzParseEmbed(f *testing.F) {
	f.Add(string(fixture(f, "embed.json")))
	f.Add(`{"author_name":"","html":"<p></p>"}`)
	f.Add(`{"author_name":"a\nb","html":"<script>x</script>y"}`)
	f.Fuzz(func(t *testing.T, doc string) {
		l, err := ParseEmbed([]byte(doc))
		if err != nil && (l.Title != "" || l.Text != "") {
			t.Fatalf("an error with %+v", l)
		}
		if len([]rune(l.Title)) > sources.MaxTitle || len([]rune(l.Text)) > sources.MaxText || strings.ContainsAny(l.Title+l.Text, "\n\x00") {
			t.Fatalf("read %+v", l)
		}
	})
}
