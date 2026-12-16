package sources

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFetch(t *testing.T) {
	big := strings.Repeat("x", MaxAnswer+1)
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "" {
			t.Error("the key reached another host")
		}
		_, _ = w.Write([]byte("elsewhere"))
	}))
	defer other.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/doc":
			if r.Header.Get("If-Modified-Since") == "Mon, 08 Dec 2026 14:00:00 GMT" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			if r.Header.Get("Authorization") != "Bearer secret" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Last-Modified", "Mon, 08 Dec 2026 14:00:00 GMT")
			_, _ = w.Write([]byte("hello"))
		case "/search":
			b, _ := io.ReadAll(r.Body)
			if r.Method != http.MethodPost || string(b) != `{"query":"blobs"}` || r.Header.Get("If-None-Match") != "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte("found"))
		case "/big":
			_, _ = w.Write([]byte(big))
		case "/declared":
			w.Header().Set("Content-Length", strconv.Itoa(len(big)))
			_, _ = w.Write([]byte(big))
		case "/long-etag":
			w.Header().Set("ETag", `"`+strings.Repeat("e", maxValidator)+`"`)
			w.Header().Set("Last-Modified", "Mon, 08 Dec 2026 14:00:00 GMT")
		case "/gone":
			w.WriteHeader(http.StatusNotFound)
		case "/plain":
			http.Redirect(w, r, "http://example.org/feed", http.StatusFound)
		case "/away":
			http.Redirect(w, r, other.URL+"/", http.StatusFound)
		}
	}))
	defer srv.Close()
	// The client the app gets, trusting the test server's certificate.
	client := Client()
	client.Transport = srv.Client().Transport
	ctx := context.Background()
	auth := http.Header{"Authorization": {"Bearer secret"}}

	t.Run("a document, with what to send next time", func(t *testing.T) {
		a, err := Fetch(ctx, client, Call{Address: srv.URL + "/doc", Header: auth})
		if err != nil || string(a.Body) != "hello" || a.Unchanged || a.Validators.Modified != "Mon, 08 Dec 2026 14:00:00 GMT" {
			t.Fatalf("got %+v, %v", a, err)
		}
		again, err := Fetch(ctx, client, Call{Address: srv.URL + "/doc", Header: auth, Validators: a.Validators})
		if err != nil || !again.Unchanged || again.Body != nil || again.Validators != a.Validators {
			t.Errorf("asked again: %+v, %v, want unchanged with the same validators", again, err)
		}
	})
	t.Run("a search is a POST with a body and no validators", func(t *testing.T) {
		a, err := Fetch(ctx, client, Call{
			Method: http.MethodPost, Address: srv.URL + "/search", Body: []byte(`{"query":"blobs"}`),
			Validators: Validators{ETag: `"x"`},
		})
		if err != nil || string(a.Body) != "found" {
			t.Errorf("got %+v, %v", a, err)
		}
	})
	t.Run("an error says the status and never the token", func(t *testing.T) {
		_, err := Fetch(ctx, client, Call{Address: srv.URL + "/gone", Header: auth})
		if err == nil || !strings.Contains(err.Error(), "404") || strings.Contains(err.Error(), "secret") {
			t.Errorf("error %v", err)
		}
	})
	t.Run("an answer over the limit is refused, not cut short", func(t *testing.T) {
		if a, err := Fetch(ctx, client, Call{Address: srv.URL + "/big"}); err == nil {
			t.Errorf("read %d bytes", len(a.Body))
		}
	})
	t.Run("an answer that says it is over the limit is refused unread", func(t *testing.T) {
		_, err := Fetch(ctx, client, Call{Address: srv.URL + "/declared"})
		if err == nil || !strings.Contains(err.Error(), strconv.Itoa(len(big))+" bytes") {
			t.Errorf("error %v, want the size it declared", err)
		}
	})
	t.Run("a validator too long to keep is dropped", func(t *testing.T) {
		a, err := Fetch(ctx, client, Call{Address: srv.URL + "/long-etag"})
		if err != nil || a.Validators.ETag != "" || a.Validators.Modified == "" {
			t.Errorf("got %+v, %v, want the date kept and the ETag dropped", a.Validators, err)
		}
	})
	t.Run("a redirect off https is not followed", func(t *testing.T) {
		_, err := Fetch(ctx, client, Call{Address: srv.URL + "/plain"})
		if err == nil || !strings.Contains(err.Error(), "not https") {
			t.Errorf("error %v", err)
		}
	})
	t.Run("a key is never sent on to another host", func(t *testing.T) {
		_, err := Fetch(ctx, client, Call{Address: srv.URL + "/away", Header: http.Header{"x-api-key": {"secret"}}})
		if err == nil || !strings.Contains(err.Error(), "given its key") || strings.Contains(err.Error(), "secret") {
			t.Errorf("error %v", err)
		}
	})
	t.Run("a call with no key follows a redirect to another host", func(t *testing.T) {
		a, err := Fetch(ctx, client, Call{Address: srv.URL + "/away"})
		if err != nil || string(a.Body) != "elsewhere" {
			t.Errorf("got %+v, %v", a, err)
		}
	})
}

func TestValidatorsAsACursor(t *testing.T) {
	v := Validators{ETag: `W/"abc"`, Modified: "Mon, 08 Dec 2026 14:00:00 GMT"}
	if got := ParseValidators(v.Cursor()); got != v {
		t.Errorf("read back %+v, want %+v", got, v)
	}
	long := Validators{ETag: strings.Repeat("e", maxValidator+1), Modified: v.Modified}
	if got := ParseValidators(long.Cursor()); got != (Validators{Modified: v.Modified}) {
		t.Errorf("read back %+v, want %+v", got, v)
	}
	for _, cursor := range []string{"", "not json", "1234567890"} {
		if got := ParseValidators(cursor); got != (Validators{}) {
			t.Errorf("cursor %q gave %+v, want none, so everything is asked for", cursor, got)
		}
	}
	if (Validators{}).Cursor() != "" {
		t.Error("no validators should be no cursor")
	}
}

func TestPlain(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"gas <1 gwei today, nice", "gas <1 gwei today, nice"},
		{"ETH < 3000 and BTC > 90000", "ETH < 3000 and BTC > 90000"},
		{"a &amp; b &lt;c&gt;", "a & b <c>"},
		{"<p>a post about html</p>", "<p>a post about html</p>"},
		{"  lines\n\n\tand   space ", "lines and space"},
		{"bad \xff byte", "bad byte"},
		{"a\x00b", "ab"},
	} {
		if got := Plain(c.in, 100); got != c.want {
			t.Errorf("Plain(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := Plain(strings.Repeat("é", 50), 10); utf8.RuneCountInString(got) != 10 || !strings.HasSuffix(got, "…") {
		t.Errorf("cut to %q, want 10 runes ending in an ellipsis", got)
	}
	for _, most := range []int{0, -1} {
		if got := Plain("text", most); got != "" {
			t.Errorf("Plain with most %d = %q, want nothing", most, got)
		}
	}
}

func TestPlainHTML(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"<p>One</p><p>Two</p>", "One Two"},
		{"line<br>break", "line break"},
		{"The <b>Fu</b>saka <a href=\"/x\">upgrade</a>", "The Fusaka upgrade"},
		{"a &amp; b &lt;c&gt;", "a & b <c>"},
		{"before<script type=\"x\">alert(1)</script>after", "before after"},
		{"<style>p{}</style>text", "text"},
		{"<scripted>kept</scripted>", "kept"},
		{"gas <1 gwei today, nice", "gas <1 gwei today, nice"},
		{"ETH < 3000 and BTC > 90000", "ETH < 3000 and BTC > 90000"},
		{`<a title="x>y">link</a>`, "link"},
		{"<!-- a > b -->text", "text"},
		{"  lines\n\n\tand   space ", "lines and space"},
		{"cut <b", "cut"},
		{"bad \xff byte", "bad byte"},
	} {
		if got := PlainHTML(c.in, 100); got != c.want {
			t.Errorf("PlainHTML(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := PlainHTML("<p>"+strings.Repeat("word ", 100)+"</p>", 10); got != "word word…" {
		t.Errorf("cut to %q", got)
	}
	if got := PlainHTML("<p>text</p>", 0); got != "" {
		t.Errorf("PlainHTML with most 0 = %q, want nothing", got)
	}
}

// oneLine is what Plain and PlainHTML promise of any text: valid UTF-8,
// one line, no space at either end, and no more than most runes.
func oneLine(t *testing.T, got string, most int) {
	t.Helper()
	if !utf8.ValidString(got) || strings.ContainsAny(got, "\n\r\t") || utf8.RuneCountInString(got) > max(most, 0) {
		t.Fatalf("gave %q, more than %d runes or not one line", got, most)
	}
	if strings.HasPrefix(got, " ") || strings.HasSuffix(got, " ") {
		t.Fatalf("gave %q, with space at an end", got)
	}
}

func FuzzPlain(f *testing.F) {
	f.Add("gas <1 gwei &amp; more", 50)
	f.Add("\xff\x00 a", 0)
	f.Fuzz(func(t *testing.T, s string, most int) {
		oneLine(t, Plain(s, most), most)
	})
}

func FuzzPlainHTML(f *testing.F) {
	f.Add("<p>The <b>Fusaka</b> upgrade &amp; more</p><script>x</script>", 50)
	f.Add("\xff\x00<style", 3)
	f.Add(`ETH < 3000 <a title="x>y">link</a><!-- a > b -->`, 20)
	f.Add("<p>text", -1)
	f.Fuzz(func(t *testing.T, s string, most int) {
		oneLine(t, PlainHTML(s, most), most)
	})
}

func TestPlainMarkdown(t *testing.T) {
	readme := "<p align=\"center\"><img src=\"logo.svg\"></p>\n\n" +
		"# zk-wallet\n\n" +
		"[![CI](https://img.shields.io/ci.svg)](https://github.com/x/y/actions) ![stars](https://img.shields.io/s.svg)\n\n" +
		"A **wallet** that proves _who_ you are with [EIP-7702](https://eips.ethereum.org/EIPS/eip-7702), not a `seed`.\n\n" +
		"```sh\nnpm install zk-wallet\n```\n\n" +
		"## Why\n\n- [x] Passkeys\n- Session keys &amp; limits\n1. Read [the spec][spec]\n\n" +
		"| a | b |\n|---|---|\n\n---\n\n[spec]: https://example.org/spec\n"
	want := "zk-wallet A wallet that proves _who_ you are with EIP-7702, not a seed. Why Passkeys Session keys & limits Read [the spec][spec] a b"
	if got := PlainMarkdown(readme, 500); got != want {
		t.Errorf("PlainMarkdown =\n%q\nwant\n%q", got, want)
	}
	if got := PlainMarkdown("~~~\nnot closed\n", 50); got != "" {
		t.Errorf("a code block never closed = %q, want nothing", got)
	}
	if got := PlainMarkdown(strings.Repeat("word ", 100), 10); got != "word word…" {
		t.Errorf("a long text = %q, want it cut", got)
	}
}

func FuzzPlainMarkdown(f *testing.F) {
	f.Add("# Title\n[![b](i)](l) **bold** [x](y)\n```\ncode\n```", 50)
	f.Add("<p>a</p>\n> - [ ] 1) <b", 5)
	f.Add("\xff[\x00](", -1)
	f.Fuzz(func(t *testing.T, s string, most int) {
		oneLine(t, PlainMarkdown(s, most), most)
	})
}

// BenchmarkPlainHTML reads a document of many scripts, the input that
// once took time growing with the square of its length.
func BenchmarkPlainHTML(b *testing.B) {
	doc := strings.Repeat("<script></script>", 40_000)
	for b.Loop() {
		PlainHTML(doc, MaxText)
	}
}

// Two items that share a page say the same link: tracking parameters
// dropped, a mirror named by its one domain, what only scrolls dropped,
// see the spec's Items. What is no page is refused.
func TestPage(t *testing.T) {
	base, _ := url.Parse("https://blog.example.org/feed/")
	cases := []struct{ in, want string }{
		{"/post/1?utm_source=rss&utm_medium=feed", "https://blog.example.org/post/1"},
		{"https://example.org/a?id=7&fbclid=abc#part", "https://example.org/a?id=7#part"},
		{"https://example.org/a?b=2&a=1", "https://example.org/a?b=2&a=1"},
		{"https://twitter.com/alice/status/1?s=20&t=xyz", "https://x.com/alice/status/1"},
		{"https://Mobile.Twitter.com/alice", "https://x.com/alice"},
		{"https://warpcast.com/alice/0xab12", "https://farcaster.xyz/alice/0xab12"},
		{"https://example.org/search?s=ethereum", "https://example.org/search?s=ethereum"},
		// A text fragment only scrolls to words someone picked, on any page.
		{"https://example.org/a#:~:text=fees%20fall", "https://example.org/a"},
		{"https://example.org/a#part:~:text=x", "https://example.org/a#part"},
		// A Discourse topic: the post scrolled to, who shared it and the
		// first post's own number fall away. A reply over the first stays.
		{"https://ethereum-magicians.org/t/eip-7928-block-level-access-lists/24081/37?u=reader#post_37", "https://ethereum-magicians.org/t/eip-7928-block-level-access-lists/24081/37"},
		{"https://ethresear.ch/t/some-topic/123/1?u=bob", "https://ethresear.ch/t/some-topic/123"},
		{"https://forum.example.org/t/some-topic/5?u=a&page=2", "https://forum.example.org/t/some-topic/5?page=2"},
		{"https://forum.example.org/t/1/1", "https://forum.example.org/t/1/1"},
		{"https://example.org/a?u=7#post_2", "https://example.org/a?u=7#post_2"},
		{"https://example.org/docs/page/1", "https://example.org/docs/page/1"},
		{"https://ethresear.ch/t/12345?u=bob#post_3", "https://ethresear.ch/t/12345"},
		{"javascript:alert(1)", ""},
		{"https://user@example.org/", ""},
		{"https://example.org/" + strings.Repeat("a", MaxLink), ""},
	}
	for _, c := range cases {
		got, ok := Page(base, c.in)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("Page(%q) = %q, %v, want %q", c.in, got, ok, c.want)
		}
	}
}

// A forum topic is known by its link the one way, whoever reads it:
// cleaning a link and grouping items.
func TestTopic(t *testing.T) {
	cases := []struct{ path, id, post string }{
		{"/t/some-topic/123", "123", ""},
		{"/t/some-topic/123/7", "123", "7"},
		{"/t/some-topic/123/7/", "123", "7"},
		{"/t/12345", "12345", ""},
		{"/t/12345/", "12345", ""},
		{"/t/some-topic", "", ""},
		{"/t//5", "", ""},
		{"/t/a/1/2/3", "", ""},
		{"/t/some-topic/123/latest", "", ""},
		{"/x/t/5", "", ""},
		{"/docs/page/1", "", ""},
	}
	for _, c := range cases {
		id, post, ok := Topic(c.path)
		if id != c.id || post != c.post || ok != (c.id != "") {
			t.Errorf("Topic(%q) = %q, %q, %v, want %q, %q", c.path, id, post, ok, c.id, c.post)
		}
	}
}

// BenchmarkPage cleans the links of the usual kinds of source, the way a
// collection does for every item.
func BenchmarkPage(b *testing.B) {
	base, _ := url.Parse("https://blog.example.org/feed/")
	links := []string{
		"/post/1?utm_source=rss&utm_medium=feed",
		"https://ethresear.ch/t/some-topic/123/1?u=bob",
		"https://x.com/alice/status/1?s=20&t=xyz",
		"https://example.org/a?id=7&fbclid=abc#part",
		"https://github.com/ethereum/go-ethereum/releases/tag/v1.15.0",
	}
	for b.Loop() {
		for _, l := range links {
			Page(base, l)
		}
	}
}

// A link from outside is cleaned once and for all: what Page gives is a
// web page, and Page leaves it as it is, so an item collected again, or a
// link typed by hand, says the same link.
func FuzzPage(f *testing.F) {
	f.Add("https://ethereum-magicians.org/t/eip-7928/24081/1?u=reader#post_1")
	f.Add("https://example.org/a?b=2&a=1&utm_source=x#part:~:text=y")
	f.Add("/t/topic/5/37?u=a")
	f.Fuzz(func(t *testing.T, link string) {
		base, _ := url.Parse("https://forum.example.org/latest")
		got, ok := Page(base, link)
		if !ok {
			return
		}
		u, err := url.Parse(got)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || len(got) > MaxLink {
			t.Fatalf("Page(%q) = %q, no page", link, got)
		}
		if again, ok := Page(nil, got); !ok || again != got {
			t.Fatalf("Page(%q) = %q, and again %q, %v", link, got, again, ok)
		}
	})
}
