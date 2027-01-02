package sources

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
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
		case "/removed":
			w.WriteHeader(http.StatusGone)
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
	t.Run("a page gone for good is missing, like one never there", func(t *testing.T) {
		_, err := Fetch(ctx, client, Call{Address: srv.URL + "/removed", Header: auth})
		if !errors.Is(err, ErrMissing) || !strings.Contains(err.Error(), "410") {
			t.Errorf("error %v, want ErrMissing with its status", err)
		}
	})
	t.Run("an answer over the limit is refused, not cut short", func(t *testing.T) {
		if a, err := Fetch(ctx, client, Call{Address: srv.URL + "/big"}); err == nil {
			t.Errorf("read %d bytes", len(a.Body))
		}
	})
	t.Run("a call that allows more reads an answer over the limit, and no more than it allows", func(t *testing.T) {
		if a, err := Fetch(ctx, client, Call{Address: srv.URL + "/declared", Most: MaxAnswer + 1}); err != nil || len(a.Body) != MaxAnswer+1 {
			t.Errorf("read %d bytes, %v, want all %d", len(a.Body), err, MaxAnswer+1)
		}
		if a, err := Fetch(ctx, client, Call{Address: srv.URL + "/big", Most: MaxAnswer}); err == nil {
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
		{"fees fell to 𝟲𝟴 𝗴𝘄𝗲𝗶", "fees fell to 68 gwei"}, // as people write bold on X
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

// A post keeps the lines its writer gave it, and nothing else of its space.
func TestLines(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Security update\n\nWe paused  the bridge.\r\nLoss:\t$3M\n", "Security update\nWe paused the bridge.\nLoss: $3M"},
		{"Shipped:\n- a &amp; b\n \n- <c>", "Shipped:\n- a & b\n- <c>"},
		{"\n\n one line ", "one line"},
		{"bad \xff\x00\n\x00\nbytes", "bad\nbytes"},
	} {
		if got := Lines(c.in, 100); got != c.want {
			t.Errorf("Lines(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for most, want := range map[int]string{0: "", 4: "one…", 5: "one…", 6: "one\nt…", 7: "one\ntwo"} {
		if got := Lines("one\n\ntwo", most); got != want {
			t.Errorf("cut to %d it is %q, want %q", most, got, want)
		}
	}
}

// An article keeps the lines a page shows it in. Where the HTML alone goes to a
// new line its sentence goes on, and so it does past a picture in it.
func TestLinesHTML(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"<h2>Security update</h2><p>We paused\nthe <b>bridge</b>.</p>\n<p>Loss: $3M</p>", "Security update\nWe paused the bridge.\nLoss: $3M"},
		{"Shipped:<ul><li>Proofs</li><li><p>Blobs</p></li></ul>More on Monday.", "Shipped:\nProofs\nBlobs\nMore on Monday."},
		{"a line<br>a break<br/><br>and one", "a line\na break\nand one"},
		{"<table><tr><th>Chain</th><th>Fees</th></tr><tr><td>Base</td><td>$4M</td></tr></table>", "Chain Fees\nBase $4M"},
		{`We ship <img src="rocket.png"> today`, "We ship today"},
		{"<p>before<script>\nx\n</script>after</p>", "before after"},
	} {
		if got := LinesHTML(c.in, 100); got != c.want {
			t.Errorf("LinesHTML(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// inLines holds what Lines and LinesHTML promise beside the text on one line: the
// same words, as long, and no line empty or with space at an end.
func inLines(t *testing.T, got, plain string) {
	t.Helper()
	if strings.ReplaceAll(got, "\n", " ") != plain {
		t.Fatalf("in lines %q, on one line %q", got, plain)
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
	f.Add("𝟲𝟴 ℎ", 9)
	f.Add("one\n\ntwo&#10;three", 6)
	f.Fuzz(func(t *testing.T, s string, most int) {
		oneLine(t, Plain(s, most), most)
		inLines(t, Lines(s, most), Plain(s, most))
	})
}

func FuzzPlainHTML(f *testing.F) {
	f.Add("<p>The <b>Fusaka</b> upgrade &amp; more</p><script>x</script>", 50)
	f.Add("\xff\x00<style", 3)
	f.Add(`ETH < 3000 <a title="x>y">link</a><!-- a > b -->`, 20)
	f.Add("<p>text", -1)
	f.Add("<h2>a</h2>\n<p>b<img>c<br><br>d", 6)
	f.Fuzz(func(t *testing.T, s string, most int) {
		oneLine(t, PlainHTML(s, most), most)
		inLines(t, LinesHTML(s, most), PlainHTML(s, most))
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

// The same words, a heading, an entry and a paragraph on a line each, and a
// paragraph its writer broke over two lines on one.
func TestLinesMarkdown(t *testing.T) {
	got := LinesMarkdown("# Fork\nThe fork ships\nin *March*.\n\nNext:\n- One\n- Two\n\n```\ncode\n```\nThe end.", 500)
	if want := "Fork\nThe fork ships in *March*.\nNext:\nOne\nTwo\nThe end."; got != want {
		t.Errorf("LinesMarkdown =\n%q\nwant\n%q", got, want)
	}
}

// The start of a text taken from the whole of it is what reading no further
// gives, so what grouping, the judge and the drafts read is what it was.
func TestTheStartOfATextIsTheSameAsBefore(t *testing.T) {
	doc := "<h1>A title</h1> <p>One  <b>two</b>\nthree &amp; fö𝗼ur</p><ul><li>a</li><li>b</li></ul>"
	for most := range 40 {
		if got, want := Cut(LinesHTML(doc, MaxUncut), most), LinesHTML(doc, most); got != want {
			t.Errorf("at %d letters Cut gives %q, want %q", most, got, want)
		}
		if got, want := Cut(Lines("  One\n\ntwo  three\n", MaxUncut), most), Lines("  One\n\ntwo  three\n", most); got != want {
			t.Errorf("at %d letters Cut gives %q, want %q", most, got, want)
		}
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
// dropped, a mirror named by its one domain, see the spec's Items. What
// is no page is refused.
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

// A source that is busy or down for a moment is asked again by the
// collection, and one that answers the same every time is not: a 404 is
// as missing a second later.
func TestPassing(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hung-up":
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
		case "/plain":
			http.Redirect(w, r, "http://example.org/feed", http.StatusFound)
		case "/limit":
			w.Header().Set("X-Ratelimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
		case "/busy-5":
			w.Header().Set("Retry-After", "5")
			w.WriteHeader(http.StatusTooManyRequests)
		case "/busy-hour":
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(http.StatusTooManyRequests)
		case "/busy-date":
			w.Header().Set("Retry-After", "Wed, 21 Oct 2026 07:28:00 GMT")
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			code, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
			w.WriteHeader(code)
		}
	}))
	defer srv.Close()
	client := Client()
	client.Transport = srv.Client().Transport
	closed := httptest.NewTLSServer(http.NotFoundHandler())
	closed.Close()
	for _, c := range []struct {
		address string
		passing bool
	}{
		{srv.URL + "/busy-5", true},
		{srv.URL + "/429", false},
		{srv.URL + "/busy-hour", false},
		{srv.URL + "/busy-date", false},
		{srv.URL + "/500", true},
		{srv.URL + "/502", true},
		{srv.URL + "/503", true},
		{srv.URL + "/504", true},
		{srv.URL + "/hung-up", true},
		{closed.URL + "/feed", true},
		{srv.URL + "/404", false},
		{srv.URL + "/410", false},
		{srv.URL + "/401", false},
		{srv.URL + "/403", false},
		{srv.URL + "/limit", false},
		{srv.URL + "/400", false},
		{srv.URL + "/501", false},
		{srv.URL + "/plain", false},
		{"http://example.org/feed", false},
	} {
		_, err := Fetch(context.Background(), client, Call{Address: c.address})
		if err == nil {
			t.Fatalf("%s gave no error", c.address)
		}
		if got := Passing(err); got != c.passing {
			t.Errorf("%s: %v passing %v, want %v", c.address, err, got, c.passing)
		}
	}
	// A refusal is the page reader's to tell, see ErrRefused: an API's no is
	// about a key.
	if _, err := Fetch(context.Background(), client, Call{Address: srv.URL + "/401"}); errors.Is(err, ErrRefused) || Status(err) != http.StatusUnauthorized || Status(nil) != 0 {
		t.Errorf("a 401 of an API gives %v of status %d", err, Status(err))
	}
	// The status is kept under the same words, so Sources says what it said.
	_, err := Fetch(context.Background(), client, Call{Address: srv.URL + "/503"})
	if !errors.Is(err, ErrStatus) || !strings.HasSuffix(err.Error(), ", 503 Service Unavailable") {
		t.Errorf("error %v", err)
	}
	// Only what Fetch says of the connection passes, never what the app
	// made of an answer: an empty feed ends in EOF too.
	for _, err := range []error{
		errors.New("the reader stopped on a fault of its own"),
		nil,
		fmt.Errorf("this is not an RSS or Atom feed: %w", io.EOF),
		&net.OpError{Op: "dial", Err: errors.New("connection refused")},
	} {
		if Passing(err) {
			t.Errorf("%v is passing", err)
		}
	}
	// A name that does not exist says the same a moment later, one the
	// resolver could not look up for now may not.
	gone := &url.Error{Op: "Get", URL: "https://gone.example/feed", Err: &net.OpError{Op: "dial", Err: &net.DNSError{Name: "gone.example", IsNotFound: true}}}
	busy := &url.Error{Op: "Get", URL: "https://busy.example/feed", Err: &net.OpError{Op: "dial", Err: &net.DNSError{Name: "busy.example", IsTemporary: true}}}
	if Passing(broke(gone)) || !Passing(broke(busy)) {
		t.Errorf("a name not found passing %v, one not looked up for now %v", Passing(broke(gone)), Passing(broke(busy)))
	}
	// A source that took longer than Timeout costs Timeout again.
	if Passing(broke(&url.Error{Op: "Get", URL: "https://slow.example/feed", Err: timedOut{}})) {
		t.Error("a request that timed out is passing")
	}
}

// timedOut is a request that took longer than the client allows.
type timedOut struct{}

func (timedOut) Error() string   { return "Client.Timeout exceeded while awaiting headers" }
func (timedOut) Timeout() bool   { return true }
func (timedOut) Temporary() bool { return true }

// slow is a connection that runs out of time: before it was made, after it, or
// halfway through an answer.
type slow struct{ connects, answers bool }

func (s slow) RoundTrip(r *http.Request) (*http.Response, error) {
	if s.connects {
		httptrace.ContextClientTrace(r.Context()).GotConn(httptrace.GotConnInfo{})
	}
	if !s.answers {
		return nil, timedOut{}
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, ContentLength: -1, Body: io.NopCloser(io.MultiReader(strings.NewReader("half"), s))}, nil
}

func (slow) Read([]byte) (int, error) { return 0, timedOut{} }

// A source that ran out of time says how far it came, in words, since they
// stand beside it on Sources. It is still known as a timeout, and not asked
// again in the same collection.
func TestASourceThatRanOutOfTimeSaysHowFarItCame(t *testing.T) {
	for want, s := range map[string]slow{
		"forum.example could not be reached in time: it took no connection": {},
		"forum.example took the connection and did not answer in time":      {connects: true},
		"forum.example began its answer and did not finish it in time":      {connects: true, answers: true},
	} {
		_, err := Fetch(context.Background(), &http.Client{Transport: s}, Call{Address: "https://forum.example/latest.json"})
		var netErr net.Error
		if err == nil || err.Error() != want {
			t.Errorf("it says %q, want %q", err, want)
		}
		if !errors.As(err, &netErr) || !netErr.Timeout() || Passing(err) {
			t.Errorf("%v is no timeout, or passing %v", err, Passing(err))
		}
	}
}

// A page's title is read from its head as plain text, cut short, and a
// page with none, or a title only in its body, gives none.
func TestTitleOf(t *testing.T) {
	for page, want := range map[string]string{
		`<html><head><title>Just a moment...</title></head></html>`:      "Just a moment...",
		`<html><head><title>A &amp; B <b>x</b></title></head></html>`:    "A & B <b>x</b>",
		`<html><head></head><body><title>Not mine</title></body></html>`: "",
		`<html><head><title>` + strings.Repeat("long ", 50) + `</title>`: strings.Repeat("long ", 15) + "long…",
	} {
		if got := TitleOf([]byte(page), 80); got != want {
			t.Errorf("%s gave %q, want %q", page, got, want)
		}
	}
}
