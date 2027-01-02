package page

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A page of numbers says which name and which column each belongs to: of
// ETHBEAT's table research read RISE's numbers beside Base's name, and
// DefiLlama's fees of a chain without a word that they are fees, issue 600.
// Both pages are recorded and cut down to their first rows.
func TestANumberKeepsItsNameAndItsColumn(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"activity.html": `# Activity
* Daily average 2.13 K
#
|| # | — | Name | Type | Past day UOPS 7D | Max UOPS | 30d count 30D | UOPS/TPS ratio
| 1 | — | Lighter | ZK Rollup | 1.34 K +0.07% | 5.29 K on 14 Nov 2025 | 4.71 B −9.66% | 1.00
| 2 | — | RISE | Other | 255.26 −14.7% | 603.98 on 21 Aug 2026 | 812.81 M −4.42% | 1.00
| 3 | — | Base Chain | Optimistic Rollup | 189.70 +21.4% | 470.74 on 2 Nov 2026 | 376.25 M +18.8% | 1.05`,
		"protocol.html": `# Uniswap ($UNI)
* Total Value Locked $2.66b
## Total Value Locked
### TVL by Chain
* Ethereum $1.691b
* Base $390.97m
* Robinhood Chain $154.41m
# Key Metrics
* Fees (30d) #7 of 1,875 protocols and chains $50.43m
## Fees (30d)
### Fees (30d) by chain
* Ethereum $17.27m
* Base $14.13m
#
|| Name | DEX Volume (24h) | DEX Volume (7d) | Change (7d) | DEX Volume (30d)
| Uniswap 50 chains | $558.31m | $3.721b | -15.40% | $25.135b
| Aero 8 chains | $119.6m | $792.74m | +24.89% | $3.197b`,
	} {
		if got := fitting(laid(t.Context(), fixture(t, name), ""), MaxText); got != want {
			t.Errorf("%s is laid out as\n%s\nwant\n%s", name, got, want)
		}
	}
}

// Where the page does not say whose a number is, the reader does not either.
func TestALineSaysOnlyWhatThePageJoins(t *testing.T) {
	t.Parallel()
	row := func(cells ...string) string { return "<tr><td>" + strings.Join(cells, "</td><td>") + "</td></tr>" }
	heads := "<tr><th>Chain</th><th>Fees</th><th>Users</th></tr>"
	for _, c := range []struct{ name, doc, want string }{
		{"paragraphs and a list", "<h2>Losses</h2><p>It was a bad week.</p><ul><li>Fake support: $779K</li><li>Home</li></ul>",
			"# Losses\nIt was a bad week.\n- Fake support: $779K\nHome"},
		{"a heading in bold", "<div><p><strong>Losses</strong></p><ul><li>Phishing: $1M</li></ul></div><p>A <b>bold</b> claim.</p>",
			"# Losses\n- Phishing: $1M\nA bold claim."},
		{"names beside numbers", "<div><div><p>Cleared monthly</p><p>Users</p></div><div><p>$1B+</p><p>30</p></div></div>",
			"Cleared monthly\nUsers\n$1B+\n30"},
		{"a sentence with a number in bold", "<p>The attacker took <b>40 ETH</b></p>", "The attacker took 40 ETH"},
		{"a number before its name", "<div><b>$1B</b><i>Cleared monthly</i></div><div><b>2</b><i>Risks</i></div>", "* $1B Cleared monthly\n2 Risks"},
		{"a list of tables' rows", "<ul><li><b>Aero</b> <i>$1m</i> <i>$2m</i> <i>up</i> <i>$3m</i></li></ul>", "|- Aero $1m $2m up $3m"},
		{"a row short of a cell", "<table>" + heads + row("Base", "$1m", "5k") + row("Ink", "$2m") + row("Scroll", "$3m", "1k") + "</table>",
			"|| Chain | Fees | Users\n| Base | $1m | 5k\n|- Ink | $2m\n| Scroll | $3m | 1k"},
		{"no heads", "<table>" + row("Base", "$1m", "5k") + "</table>", "|- Base | $1m | 5k"},
		{"names and numbers alone", "<table>" + row("Supply", "122m") + "</table>", "* Supply 122m"},
		{"a cell over two rows", "<table>" + heads + `<tr><td rowspan="2">Base</td><td>$1m</td><td>5k</td></tr>` + row("$2m", "6k") + "</table>",
			"|| Chain | Fees | Users\n| Base | $1m | 5k\n| Base | $2m | 6k"},
		{"two rows of heads", `<table><tr><th rowspan="2">Chain</th><th colspan="2">Fees</th></tr><tr><th>7d</th><th>30d</th></tr>` + row("Base", "$1m", "$4m") + "</table>",
			"|| Chain | Fees 7d | Fees 30d\n| Base | $1m | $4m"},
		{"a cell only a customer sees", "<table>" + heads + row("Base", "Login to Unlock", "a | b") + "</table>", "|| Chain | Fees | Users\n| Base | — | a / b"},
		{"a page laid out in a table", "<table><tr><td><h2>Losses</h2><table>" + heads + row("Base", "$1m", "5k") + "</table></td></tr></table>",
			"# Losses\n|| Chain | Fees | Users\n| Base | $1m | 5k"},
		{"marks of the page's own", "<p>| Base | $1m</p><p># - Fees</p><p>- up</p>", "Base | $1m\nFees\nup"},
		{"a list's entries in lines of their own", "<ol><li><span>4.</span><div>Ronin Network</div><div>$624,000,000 | 03/23/2022</div></li><li><span>5.</span><div>Poly Network</div><div>$611,000,000 | 08/10/2021</div></li></ol>",
			"- Ronin Network, $624,000,000, 03/23/2022\n- Poly Network, $611,000,000, 08/10/2021"},
		{"an entry of two sums", "<ul><li><div>Aave</div><div>Compound</div><div>$5m</div><div>$3m</div></li></ul>", "Aave\nCompound\n$5m\n$3m"},
		{"a menu", "<ul><li>Protocols<ul><li>Aave</li><li>Aave V3</li></ul></li></ul>", "Protocols\nAave\n- Aave V3"},
		{"new heads within a table", "<table>" + heads + row("Base", "$1m", "5k") + "<tr><th>Pool</th><th>APY</th><th>TVL</th></tr>" + row("USDC", "5%", "$2b") + "</table>",
			"|| Chain | Fees | Users\n| Base | $1m | 5k\n|| Pool | APY | TVL\n| USDC | 5% | $2b"},
		{"new heads in bold", "<table>" + heads + row("Base", "$1m", "5k") + row("<b>Pool</b>", "<b>APY</b>", "<b>TVL</b>") + row("USDC", "5%", "$2b") + "</table>",
			"|| Chain | Fees | Users\n| Base | $1m | 5k\n|| Pool | APY | TVL\n| USDC | 5% | $2b"},
		{"a total written as heads", "<table>" + heads + "<tr><th>Total</th><th>$3m</th><th>7k</th></tr>" + row("Base", "$1m", "5k") + "</table>",
			"|| Chain | Fees | Users\n| Total | $3m | 7k\n| Base | $1m | 5k"},
		{"heads that say nothing", "<table>" + heads + row("Base", "$1m", "5k") + "</table><table><tr><th>↑</th><th>↓</th><th>↑</th></tr>" + row("USDC", "5%", "$2b") + "</table>",
			"|| Chain | Fees | Users\n| Base | $1m | 5k\n|- USDC | 5% | $2b"},
		{"years as heads", "<table><tr><th>Item</th><th>2025</th><th>2026</th></tr>" + row("Staff", "$2m", "$9m") + "</table>",
			"|| Item | 2025 | 2026\n| Staff | $2m | $9m"},
		{"groups of rows", "<h2>Budget</h2><table><tr><th>Item</th><th>Cost</th></tr><tr><td colspan=2>2025</td></tr>" + row("Staff", "$2m") + "<tr><td colspan=2>2026 (planned)</td></tr>" + row("Staff", "$9m") + row("Total", "$11m") + "</table>",
			"# Budget\n## 2025\n|| Item | Cost\n| Staff | $2m\n## 2026 (planned)\n|| Item | Cost\n| Staff | $9m\n|- Total | $11m"},
		{"a row with nothing but its name is no group", "<table>" + heads + row("Ink", "", "") + row("Base", "$1m", "5k") + "</table>",
			"|| Chain | Fees | Users\n| Ink | — | —\n| Base | $1m | 5k"},
		{"a heading under another", "<h1>Report</h1><h2>2025</h2><h3>Revenue</h3><ul><li>Fees: $5m</li></ul><h2>2026</h2><h3>Revenue</h3><ul><li>Fees: $9m</li></ul>",
			"# Report\n## 2025\n### Revenue\n- Fees: $5m\n## 2026\n### Revenue\n- Fees: $9m"},
		{"a section's heading beside a link", "<div><section><a><i>2</i><h2>Volume</h2></a><a>Explore</a><div><b>Total</b> <i>$97m</i></div></section></div><div><b>Users</b> <i>5k</i></div>",
			"2\n# Volume\nExplore\n* Total $97m\n#\n* Users 5k"},
		{"tickers beside sums", "<div><b>ETH</b> <b>USDC</b> <i>$44m</i> <i>$36m</i></div>", "ETH USDC $44m $36m"},
		{"a number of a ticker", "<div><b>Staked</b> <i>82.4</i> <i>ETH</i></div>", "* Staked 82.4 ETH"},
		{"what stands over a list", "<div><p><b>Fees (24h)</b> <i>$2.47m</i></p><p><span>Rank among chains</span> <span>#4 of 176</span></p><ol><li><i>#1</i> <a>Solana</a> <i>$5m</i></li><li><i>#4</i> Base</li></ol></div>",
			"* Fees (24h) $2.47m\n* Rank among chains #4 of 176\n# Rank among chains\n* #1 Solana $5m\n- #4 Base"},
		{"what is hidden", `<p hidden>No</p><nav>No</nav><p>Yes</p>`, "Yes"},
	} {
		if got := fitting(laid(t.Context(), []byte(c.doc), ""), MaxText); got != c.want {
			t.Errorf("%s: laid out as\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
}

// A row that no longer fits is left out: "$338.92" of "$338.92m" is another
// number.
func TestARowIsNeverCut(t *testing.T) {
	t.Parallel()
	doc := "<table><tr><th>Name</th><th>Volume</th></tr>" + strings.Repeat("<tr><td>FermiSwap</td><td>$338.92m</td></tr>", 400) + "</table>"
	got := fitting(laid(t.Context(), []byte(doc), "Volume by name."), MaxText)
	if n := utf8.RuneCountInString(got); n > MaxText || n < MaxText-30 {
		t.Errorf("%d letters, want up to %d", n, MaxText)
	}
	if !strings.HasPrefix(got, "Volume by name.\n|| Name | Volume\n") || !strings.HasSuffix(got, "\n| FermiSwap | $338.92m") {
		t.Errorf("starts or ends within a row:\n%s", got)
	}
}

// A long list is read as far as a page may go: lines laid out anew count once.
func TestALongListIsReadToTheMost(t *testing.T) {
	t.Parallel()
	doc := "<ol>" + strings.Repeat("<li><div>Ronin Network</div><div>$624,000,000</div><div>03/23/2022</div></li>", 3000) + "</ol>"
	lines := laid(t.Context(), []byte(doc), "")
	for _, most := range []int{MaxText, sources.MaxWhole} {
		if n := utf8.RuneCountInString(fitting(lines, most)); n > most || n < most-50 {
			t.Errorf("%d letters, want up to %d", n, most)
		}
	}
}

// Research, which follows a page, gets its lines with their marks, and an article
// the app keeps gets them with none. The text everybody reads stays one line.
func TestFollowingAPageGivesItsLines(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(fixture(t, "protocol.html"))
	}))
	defer srv.Close()
	r := Reader{Client: srv.Client()}
	l, err := r.Follow(t.Context(), srv.URL, "")
	if err != nil || !strings.Contains(l.Laid, "\n* Ethereum $1.691b\n") || l.Whole != l.Laid || strings.Contains(l.Text, "\n") {
		t.Errorf("followed: %v, lines %q, text %q", err, l.Laid, l.Text)
	}
	if l, _, err = r.Article(t.Context(), srv.URL); err != nil || !strings.Contains(l.Laid, "\nEthereum $1.691b\n") || strings.ReplaceAll(l.Laid, "\n", " ") != l.Text {
		t.Errorf("an article: %v, lines %q, want those of %q with no marks", err, l.Laid, l.Text)
	}
}

func FuzzLaid(f *testing.F) {
	for _, name := range []string{"article.html", "activity.html", "protocol.html"} {
		f.Add(string(fixture(f, name)))
	}
	f.Add(`<table><tr><th colspan=99999999>a<th rowspan=-1>b<tr><td rowspan=9999>1<td>2<tr><td>| 3</table><li><b># 5%</b>x`)
	f.Add(`<section><h3>a</h3><h2>b</h2><table><tr><td colspan=3>2025<tr><th>x<th>y<tr><th>Total<th>$5<tr><td><b>p</b><td><b>q</b></table><p>Rank <b>#1 of 2</b></p><ol><li>1.<div>a</div>$5`)
	f.Fuzz(func(t *testing.T, doc string) {
		got := fitting(laid(t.Context(), []byte(doc), ""), MaxText)
		if n := utf8.RuneCountInString(got); n > MaxText {
			t.Fatalf("too long: %d", n)
		}
		columns := 0
		for l := range strings.Lines(got) {
			l = strings.TrimSuffix(l, "\n")
			if heads, ok := strings.CutPrefix(l, store.ColumnsMark); ok {
				columns = strings.Count(heads, store.CellMark)
			} else if cells, ok := strings.CutPrefix(l, store.RowMark); ok && strings.Count(cells, store.CellMark) != columns {
				t.Fatalf("the row %q has not the %d columns over it", l, columns+1)
			}
			if strings.ContainsAny(l, "\r\x00") {
				t.Fatalf("a control character in %q", l)
			}
		}
	})
}
