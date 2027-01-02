package page

import (
	"context"
	"embed"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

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

// A page is read as a person reads it: its title, its description and
// what its article says, without the menu, the header, the asides, the
// buttons, the footer and the script around it.
func TestAPageIsReadForWhatItSays(t *testing.T) {
	t.Parallel()
	l := Parse(fixture(t, "article.html"))
	if l.Title != "Glamsterdam is set for 26 January" {
		t.Errorf("title %q, want the og:title", l.Title)
	}
	for _, want := range []string{
		"Core developers set the date of Ethereum's next upgrade. Glamsterdam is set",
		"The upgrade, Glamsterdam, lets validators",
		"quantum-safe cryptography in 2027 & after.",
	} {
		if !strings.Contains(l.Text, want) {
			t.Errorf("the text has no %q:\n%s", want, l.Text)
		}
	}
	for _, not := range []string{"Markets", "Subscribe", "Share", "rights reserved", "track", "color"} {
		if strings.Contains(l.Text, not) {
			t.Errorf("the text has %q, which is no part of the article:\n%s", not, l.Text)
		}
	}
}

// A page with no article reads its main, and one with neither its body,
// a body wrapped in one form too. A short article is no page's whole
// text.
func TestAPageWithoutAnArticleReadsItsBody(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("The fork moves the gas limit up. ", 10)
	for name, doc := range map[string]string{
		"main":          "<body><nav>Menu</nav><main><p>" + long + "</p></main><p>Elsewhere</p></body>",
		"body":          "<body><nav>Menu</nav><div><p>" + long + "</p></div></body>",
		"short article": "<body><article><p>Teaser</p></article><div><p>" + long + "</p></div></body>",
		"form":          "<body><form><nav>Menu</nav><div><p>" + long + "</p></div><button>Go</button></form></body>",
	} {
		l := Parse([]byte(doc))
		if !strings.HasPrefix(l.Text, "The fork moves the gas limit up.") && !strings.HasPrefix(l.Text, "Teaser The fork") {
			t.Errorf("%s: text %q", name, l.Text)
		}
		if strings.Contains(l.Text, "Menu") {
			t.Errorf("%s: the menu is read: %q", name, l.Text)
		}
	}
}

// An article is read however much stands before it on its page, a price
// ticker or a menu made of lists, and so are its links. One with nothing
// but such a page gives the start of it.
func TestAnArticleIsReadBelowALongTicker(t *testing.T) {
	t.Parallel()
	ticker := strings.Repeat("<div>Bitcoin (BTC) <a href=\"/btc\">$49,432.00</a> 2.02% Bitcoin price</div>\n", 2000)
	article := "<p>" + strings.Repeat("The benchmark covers 17 models. ", 10) + `</p><p>See <a href="https://ethbench.example/">the dashboard</a>.</p>`
	for name, doc := range map[string]string{
		"article": "<body>" + ticker + "<article>" + article + "</article></body>",
		"main":    "<body>" + ticker + "<main>" + article + "</main></body>",
	} {
		l := Parse([]byte(doc))
		if !strings.HasPrefix(l.Text, "The benchmark covers 17 models.") || strings.Contains(l.Text, "Bitcoin") {
			t.Errorf("%s: text %.80q, want the article alone", name, l.Text)
		}
		if !slices.Equal(l.Links, []string{"https://ethbench.example/"}) {
			t.Errorf("%s: links %q, want the one of the article", name, l.Links[:min(3, len(l.Links))])
		}
	}
	if l := Parse([]byte("<body>" + ticker + "</body>")); !strings.HasPrefix(l.Text, "Bitcoin (BTC) $49,432.00") || len(l.Links) == 0 {
		t.Errorf("a page of a ticker alone: %d links, text %.80q", len(l.Links), l.Text)
	}
}

// The whole of a long page is read beside the start of it a brief keeps, so
// research finds what stands far down.
func TestAPageIsReadWholeBesideItsStart(t *testing.T) {
	t.Parallel()
	const last = "Upshift holds $633 million."
	l := Parse([]byte("<article><p>" + strings.Repeat("A line of the page. ", 400) + "</p><p>" + last + "</p></article>"))
	if n := len([]rune(l.Text)); n > MaxText || strings.Contains(l.Text, last) {
		t.Errorf("the text has %d letters, want its start of %d at most", n, MaxText)
	}
	if !strings.HasSuffix(l.Whole, last) {
		t.Errorf("the whole ends with %.60q, want its last line", l.Whole[max(0, len(l.Whole)-60):])
	}
}

// Every line of a long page is kept, in its lines with their marks, past what
// research looks through, and what research is given is no more than before.
func TestEveryLineOfAPageIsKept(t *testing.T) {
	t.Parallel()
	const last = "Upshift holds $633 million."
	doc := "<!DOCTYPE html><article><h2>Deposits</h2><p>" + strings.Repeat("<p>A line of the page that says a thing or two.</p>", 1000) + "<p>" + last + "</p></article>"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(doc)) }))
	defer srv.Close()
	r := Reader{Client: srv.Client()}
	l, err := r.Follow(context.Background(), srv.URL+"/a", "")
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(l.Uncut, "\n"); len(lines) != 1002 || lines[0] != store.HeadMark+"Deposits" || lines[1001] != last {
		t.Errorf("kept %d lines, from %q to %q", len(lines), lines[0], lines[len(lines)-1])
	}
	if n := utf8.RuneCountInString(l.Whole); n > sources.MaxWhole || n < sources.MaxWhole-100 || !strings.HasPrefix(l.Uncut, l.Whole[:20_000]) {
		t.Errorf("research looks through %d letters, want the first %d", n, sources.MaxWhole)
	}
	item, _, err := r.Article(context.Background(), srv.URL+"/a")
	if err != nil || item.Uncut != l.Uncut {
		t.Errorf("an article of a site keeps %d letters, %v, want all %d", len(item.Uncut), err, len(l.Uncut))
	}
}

// A page of a hundred thousand headings under as many empty elements is gone
// through once. Gone through once for each heading it took minutes.
func TestAPageOfHeadingsIsReadToItsEnd(t *testing.T) {
	t.Parallel()
	lines := laid(t.Context(), []byte(strings.Repeat("<div></div>", 100_000)+strings.Repeat("<section><h2>One</h2><p>Two</p></section><h3>Three</h3>", 30_000)), "")
	if len(lines) < 30_000 || lines[len(lines)-2] != "Two" && lines[len(lines)-1] != "Two" {
		t.Errorf("%d lines, the last %q", len(lines), lines[max(0, len(lines)-3):])
	}
}

// A page that says it is not free to read is told from one that is, in
// each way sites say it, so research can tell a teaser from an article.
func TestAPageSaysItIsBehindAPaywall(t *testing.T) {
	t.Parallel()
	const text = `<article><p>The bank moves its deposits onto Ethereum.</p></article>`
	for name, c := range map[string]struct {
		head string
		want bool
	}{
		"nothing said":                {``, false},
		"locked":                      {`<meta property="article:content_tier" content="locked">`, true},
		"metered, in capitals":        {`<meta name="article:content_tier" content="Metered">`, true},
		"free":                        {`<meta property="article:content_tier" content="free">`, false},
		"not free for search engines": {`<script type="application/ld+json">{"@type":"NewsArticle","isAccessibleForFree": false}</script>`, true},
		"in quotes":                   {`<script type="application/ld+json">{"isAccessibleForFree":"False","hasPart":{"cssSelector":".body"}}</script>`, true},
		"free for all":                {`<script type="application/ld+json">{"isAccessibleForFree":true}</script>`, false},
		"in a script that runs":       {`<script>var a = {"isAccessibleForFree":false}</script>`, false},
	} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<!doctype html><html><head>" + c.head + "</head><body>" + text + "</body></html>"))
		}))
		l, err := Reader{Client: srv.Client()}.Follow(t.Context(), srv.URL, "")
		srv.Close()
		if err != nil || l.Paywall != c.want || l.Text != "The bank moves its deposits onto Ethereum." {
			t.Errorf("%s: paywall %v, text %q, %v, want %v and its text", name, l.Paywall, l.Text, err, c.want)
		}
	}
}

// A page read for research says when it came out, for the day old news
// happened, see research.Run.
func TestAPageFollowedSaysWhenItCameOut(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><html><head><meta property="article:published_time" content="2026-08-05T09:00:00Z"></head><body><p>Nine senators wrote to the CFTC.</p></body></html>`))
	}))
	defer srv.Close()
	if l, err := (Reader{Client: srv.Client()}).Follow(t.Context(), srv.URL, ""); err != nil || !l.Published.Equal(time.Date(2026, 8, 5, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("it came out %v, %v, want 5 August", l.Published, err)
	}
}

// What the reader asks of a server and what it makes of the answer: an
// HTML page read, plain text kept, a page drawn by JavaScript, a picture
// and a page sent on to http not read, each saying why.
func TestTheReaderSaysWhatItCouldNotRead(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/article":
			_, _ = w.Write(fixture(t, "article.html"))
		case "/notes.txt":
			_, _ = w.Write([]byte("Plain notes\non the fork."))
		case "/app":
			_, _ = w.Write(fixture(t, "shell.html"))
		case "/moved":
			http.Redirect(w, r, "http://example.org/article", http.StatusFound)
		case "/filing.pdf":
			_, _ = w.Write(fixture(t, "filing.pdf"))
		case "/chart":
			_, _ = w.Write([]byte("\x89PNG\x0D\x0A\x1A\x0A"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	r := Reader{Client: srv.Client(), PDF: aside("1").Read}
	ctx := context.Background()
	if l, err := r.Follow(ctx, srv.URL+"/article", ""); err != nil || l.Title != "Glamsterdam is set for 26 January" {
		t.Errorf("article: %+v, %v", l, err)
	}
	if l, err := r.Follow(ctx, srv.URL+"/notes.txt", ""); err != nil || l.Text != "Plain notes on the fork." {
		t.Errorf("plain text: %+v, %v", l, err)
	}
	if _, err := r.Follow(ctx, srv.URL+"/app", ""); !errors.Is(err, ErrNoText) {
		t.Errorf("a page drawn by JavaScript gives %v, want ErrNoText", err)
	}
	if l, err := r.Follow(ctx, srv.URL+"/filing.pdf", ""); err != nil || !strings.HasPrefix(l.Text, "December 6, 2026 Re: Amendments Regarding USDC as Margin") {
		t.Errorf("a PDF: %+v, %v", l, err)
	}
	if _, err := (Reader{Client: srv.Client()}).Follow(ctx, srv.URL+"/filing.pdf", ""); err == nil || !strings.Contains(err.Error(), "application/pdf, which the app does not read") {
		t.Errorf("a PDF with nothing to read it gives %v", err)
	}
	if _, err := r.Follow(ctx, srv.URL+"/chart", ""); err == nil || !strings.Contains(err.Error(), "image/png, which the app does not read") {
		t.Errorf("a picture gives %v", err)
	}
	if _, err := r.Follow(ctx, srv.URL+"/moved", ""); err == nil || !strings.Contains(err.Error(), "it sends the app on to http, which is not https") {
		t.Errorf("a page sent on to http gives %v", err)
	}
	if _, err := r.Follow(ctx, srv.URL+"/gone", ""); !errors.Is(err, sources.ErrMissing) {
		t.Errorf("a missing page gives %v, want ErrMissing", err)
	}
	if _, err := r.Follow(ctx, "http://example.org/", ""); !errors.Is(err, sources.ErrNotFollowed) {
		t.Errorf("a link on http gives %v, want ErrNotFollowed", err)
	}
}

// A site that does not let the app read its page is told from one that has
// no such page, is down, or takes no more requests for now, in the words of
// any other answer.
func TestASiteThatRefusesIsToldFromOneThatFails(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/limit" {
			w.Header().Set("X-Ratelimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		code, _ := strconv.Atoi(r.URL.Path[1:])
		w.WriteHeader(code)
	}))
	defer srv.Close()
	for path, want := range map[string]bool{"/401": true, "/403": true, "/451": true, "/202": true, "/404": false, "/500": false, "/limit": false, "/429": false} {
		_, err := Reader{Client: srv.Client()}.Follow(context.Background(), srv.URL+path, "")
		if !errors.Is(err, sources.ErrStatus) || errors.Is(err, sources.ErrRefused) != want {
			t.Errorf("%s: %v is a refusal: %v, want %v", path, err, errors.Is(err, sources.ErrRefused), want)
		}
		if path == "/403" && !strings.HasSuffix(err.Error(), "the source answered with an error, 403 Forbidden") {
			t.Errorf("a refusal reads %q, want the words of any other answer", err)
		}
	}
}

// A link to this Mac is never asked for through the app's client.
func TestAPageOnThisMacIsNotAskedFor(t *testing.T) {
	t.Parallel()
	var asked atomic.Bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Store(true) }))
	defer srv.Close()
	client := sources.PublicClient(sources.Timeout)
	client.Transport.(*http.Transport).TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig
	_, err := Reader{Client: client}.Follow(context.Background(), srv.URL+"/", "")
	if !errors.Is(err, sources.ErrNotPublic) || asked.Load() {
		t.Errorf("a page on this Mac gives %v, asked %v", err, asked.Load())
	}
}

// A page says when it was published in its meta tags or in its
// structured data, article:published_time trusted most and a bare date
// least, and a page that says none, or says something that is no date,
// was published at no known time. A day with no time of day is said to
// be one.
func TestAPageSaysWhenItWasPublished(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]Date{
		`<meta property="article:published_time" content="2026-12-11T09:30:00+01:00">`:                                      {At: time.Date(2026, 12, 11, 8, 30, 0, 0, time.UTC)},
		`<meta name="date" content="2026-12-13"><meta property="article:published_time" content="2026-12-11T09:30:00Z">`:    {At: time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)},
		`<meta name="date" content="2026-12-13"><script type="application/ld+json">{"datePublished":"2026-11-27"}</script>`: {At: time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC), Day: true},
		`<script type="application/ld+json">{"@graph":[{"datePublished" : "2026-12-01T10:00:00Z"}]}</script>`:               {At: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)},
		`<meta name="date" content="2026-12-13">`:                                                                           {At: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), Day: true},
		`<meta name="date" content="yesterday"><time datetime="2026-12-15">Hoodi</time>`:                                    {},
		`<script>var x = {"datePublished":"2026-01-01"}</script>`:                                                           {},
		`<p>Nothing</p>`: {},
	} {
		if got := Published([]byte(doc)); !got.At.Equal(want.At) || got.Day != want.Day {
			t.Errorf("%s gave %+v, want %+v", doc, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(string(fixture(f, "article.html")))
	f.Add(string(fixture(f, "shell.html")))
	f.Add(`<meta property="og:title" content="a&#10;b"><title>x</title><article><svg><text>no</text></svg>`)
	f.Add(`</article></main></nav><nav><nav>`)
	f.Fuzz(func(t *testing.T, doc string) {
		l := Parse([]byte(doc))
		if len([]rune(l.Title)) > sources.MaxTitle || len([]rune(l.Text)) > MaxText {
			t.Fatalf("too long: %d %d", len([]rune(l.Title)), len([]rune(l.Text)))
		}
		if strings.ContainsAny(l.Title+l.Text, "\n\r\x00") {
			t.Fatalf("not one line: %q %q", l.Title, l.Text)
		}
		if at := Published([]byte(doc)); !at.IsZero() && at.At.Location() != time.UTC {
			t.Fatalf("published %v, not in UTC", at)
		}
	})
}

// A page keeps the links of the part its text is read from, each made
// whole, so research can follow them: not the menu's, not an anchor of
// the page itself, not a mail address.
func TestAPageKeepsTheLinksOfItsText(t *testing.T) {
	t.Parallel()
	doc := `<html><body><nav><a href="/menu">Menu</a></nav><article><p>` + strings.Repeat("The fork moves the gas limit for every client team. ", 6) +
		`<a href="/posts/devnet-3">the devnet</a> <a href="https://github.com/ethereum/pm/issues/1#c">the call</a> <a href="#top">top</a> <a href="mailto:a@b.example">mail</a></p></article>` +
		`<a href="https://elsewhere.example/">outside the article</a></body></html>`
	l, raw, _ := parse([]byte(doc))
	if !slices.Equal(Parse([]byte(doc)).Links, []string{"/posts/devnet-3", "https://github.com/ethereum/pm/issues/1#c", "#top", "mailto:a@b.example"}) {
		t.Errorf("Parse kept links %q", Parse([]byte(doc)).Links)
	}
	if l.Text == "" {
		t.Fatal("no text")
	}
	cites := absolute("https://blog.example/fork", raw)
	var got []string
	for _, c := range cites {
		got = append(got, c.Link)
	}
	want := []string{"https://blog.example/posts/devnet-3", "https://github.com/ethereum/pm/issues/1"}
	if !slices.Equal(got, want) {
		t.Errorf("links %q, want %q", got, want)
	}
}

// The accounts on X and Farcaster a page's text links to are kept as its
// profiles, for Tags to suggest, a share button and the menu's not.
func TestAPageKeepsTheAccountsItLinksTo(t *testing.T) {
	t.Parallel()
	doc := `<html><body><nav><a href="https://x.com/newsdesk">Follow us</a></nav><article><p>` + strings.Repeat("The fork moves the gas limit for every client team. ", 6) +
		`Said <a href="https://twitter.com/LidoFinance">Lido</a>, and <a href="https://warpcast.com/dwr.eth">dwr</a> <a href="https://x.com/intent/tweet?text=fork">Share</a> <a href="/about">about</a></p></article></body></html>`
	want := []string{"https://x.com/LidoFinance", "https://farcaster.xyz/dwr.eth"}
	if got := Parse([]byte(doc)).Profiles; !slices.Equal(got, want) {
		t.Errorf("profiles %q, want %q", got, want)
	}
}

// A page in another language gives no accounts: the notice of SBI VC Trade
// in Japanese had Tags suggest an account that posts in Japanese, report of
// 26 December 2026. It keeps its text and its links, which research reads.
func TestAPageInAnotherLanguageGivesNoAccounts(t *testing.T) {
	t.Parallel()
	doc := `<html><body><article><p>` + strings.Repeat("国内初の信託型円建てステーブルコインの取扱いを開始します。", 10) +
		`<a href="https://x.com/sbivc_official">公式X</a></p></article></body></html>`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(doc)) }))
	defer srv.Close()
	read, _, err := (Reader{Client: srv.Client()}).Cites(context.Background(), srv.URL+"/a")
	if err != nil {
		t.Fatal(err)
	}
	for how, l := range map[string]store.Linked{"parsed": Parse([]byte(doc)), "read": read} {
		if len(l.Profiles) != 0 || !slices.Equal(l.Links, []string{"https://x.com/sbivc_official"}) || l.Text == "" {
			t.Errorf("%s: profiles %q, links %q, text %q, want no profile and the rest kept", how, l.Profiles, l.Links, l.Text)
		}
	}
}

// A page drawn by JavaScript has its words in its title alone.
func TestATitleInAnotherLanguageGivesNoAccounts(t *testing.T) {
	t.Parallel()
	doc := `<html><head><title>国内初の信託型円建てステーブルコイン</title></head><body>Loading <a href="https://x.com/sbivc_official">X</a></body></html>`
	if l := Parse([]byte(doc)); len(l.Profiles) != 0 || len(l.Links) != 1 {
		t.Errorf("profiles %q, links %q, want no profile and the link kept", l.Profiles, l.Links)
	}
}

// Each link keeps what the page says where it stands, the words before
// it and its own in brackets, as a person reads it, so the model can
// tell a link an article cites from an advertisement or a menu.
func TestALinkKeepsWhatThePageSaysAroundIt(t *testing.T) {
	t.Parallel()
	doc := `<html><body><article><p>` + strings.Repeat("Stablecoins moved a lot this week. ", 8) +
		`The regulator said at the <a href="https://senate.example/hearings/oversight">hearing on <b>Tuesday</b></a> that the coin is fully backed.</p>` +
		`<p>Sponsored: <a href="https://ads.example/x">Buy now</a></p></article></body></html>`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(doc)) }))
	defer srv.Close()
	l, cites, err := (Reader{Client: srv.Client()}).Cites(context.Background(), srv.URL+"/a")
	if err != nil {
		t.Fatal(err)
	}
	if len(cites) != 2 {
		t.Fatalf("cites %+v, want two", cites)
	}
	if want := "this week. The regulator said at the [hearing on Tuesday]"; !strings.HasSuffix(cites[0].Said, want) {
		t.Errorf("said %q, want it to end %q", cites[0].Said, want)
	}
	if len([]rune(cites[0].Said)) > citeBefore+citeWords+3 {
		t.Errorf("said %d runes, want at most a sentence", len([]rune(cites[0].Said)))
	}
	// Whoever follows the page has the words beside each link too.
	if len(l.Links) != 2 || !slices.Equal(l.Said, []string{cites[0].Said, cites[1].Said}) {
		t.Errorf("the links %q are said as %q, want what the cites say", l.Links, l.Said)
	}
	if want := "Sponsored: [Buy now]"; !strings.HasSuffix(cites[1].Said, want) {
		t.Errorf("said %q, want it to end %q", cites[1].Said, want)
	}
}

// A page made to take long is laid out to its end all the same: a list asks what
// stands over it, and no more of that is read than a name has. And one that takes
// too long anyhow gives what it had.
func TestAPageOfListsInListsIsLaidOut(t *testing.T) {
	t.Parallel()
	const deep = 480
	doc := "<!DOCTYPE html><body>" + strings.Repeat("<div>", deep) + strings.Repeat("words of the page ", 200_000) + strings.Repeat("</div><ul><li>An entry</li></ul>", deep)
	lines := laid(t.Context(), []byte(doc), "")
	if last := lines[len(lines)-1]; len(lines) < deep || last != "An entry" {
		t.Errorf("%d lines, the last %q", len(lines), last)
	}
	over, end := context.WithCancel(t.Context())
	end()
	if lines := laid(over, []byte(doc), "What it is about"); len(lines) != 1 {
		t.Errorf("with its time over it still gave %d lines", len(lines))
	}
}
