package stories

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// An item says it is about crypto in so many words with one strong word
// or two different weak ones. A word of everyday English, and a weak
// word alone, say nothing.
func TestCryptoWords(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text string
		want bool
	}{
		{"Arbitrum cuts fees for every app", true},
		{"LEGO grant proposal: eth-hw-signer for validators", true},
		{"Update EIP-8483: accept proofs of possession at any leaf", true},
		{"Sent to 0x6982508145454ce325ddbe47a25d4ec3d2311933 last night", true},
		{"Aave backend team been cooking", true},
		{"Kraken and its exchange add a new token", true},
		{"Slack account takeover: postMessage stole the token", false},
		{"Rogo raises $400 million as banker ARR passes $100 million on its base", false},
		{"A smart home with a safe near the door", false},
		{"Payments move to Base chain this week", true},
		{"Their treasury sits in a Safe{Wallet} with three keys", true},
		{"OP Mainnet lowers its fees", true},
		{"Back to base camp after the climb", false},
		{"Bank of Uganda opening mid puts USD/UGX on a slow drift", false},
		{"Both keys will be post-quantum by spring", false},
		{"Once the post-quantum contracts are audited, upgrading is one tap", true},
		{"Settled on chain in a block", true},
		{"Buy $ETH before the weekend", false},
		{"$ETH holders vote on the halving", true},
		{"Joint statement on the custody of digital assets", true},
		{"Agencies propose reporting rules for virtual currency transactions", true},
		{"CFTC approves the first spot digital commodity exchange", true},
		{"Bank keeps its settlement on a distributed ledger", true},
		{"Assets of the fund rose in a digital economy", false},
	} {
		if got := CryptoWords(store.Item{Title: c.text}); got != c.want {
			t.Errorf("%q: crypto words %v, want %v", c.text, got, c.want)
		}
	}
	linked := store.Item{Title: "This is the one to read", Linked: []store.Linked{{Title: "Glamsterdam keeps its date"}}}
	if !CryptoWords(linked) {
		t.Error("an item whose link leads to Ethereum news has no crypto words, want the link's words read too")
	}
}

// topicEmbedder puts the crypto examples on one axis, the other
// examples on a second, and each item a little apart on a third of its
// own, so no two items mean the same news, and nearer the first axis
// when it has "settle" in it and is asked what it is about. It counts
// the texts it was asked about by task.
type topicEmbedder struct {
	mu    sync.Mutex
	asked map[string]int
	axes  map[string]int
}

func (m *topicEmbedder) embed(_ context.Context, texts []string) ([][]float32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asked == nil {
		m.asked, m.axes = map[string]int{}, map[string]int{}
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		task, text, _ := strings.Cut(t, "Query:")
		m.asked[task]++
		p := make([]float32, 64)
		switch {
		case slices.Contains(cryptoExamples, text):
			p[0] = 1
		case slices.Contains(otherExamples, text):
			p[1] = 1
		default:
			if _, ok := m.axes[text]; !ok {
				m.axes[text] = 2 + len(m.axes)
			}
			k := 1
			if strings.Contains(task, "about") && strings.Contains(text, "settle") {
				k = 0
			}
			p[k], p[m.axes[text]] = 0.6, 0.8
		}
		out[i] = p
	}
	return out, nil
}

// spam is a text of more than asideWords words that names nothing of
// crypto.
func spam(n int) string {
	return fmt.Sprintf("Apache Airflow %d fixes a flaw that lets a logged in user read the settings of another team's jobs", n)
}

// An item that is not about crypto by its words, its meaning or its
// source is a story of its own, set aside: never grouped, never judged
// until Tim takes it up. Its meaning keeps an item that names nothing,
// its source vouches for a post in Ethereum's own words, a source with
// too few items in the brief vouches for them all, and a post too short
// to read is left to the judge. An item about Ethereum with the link of
// an item set aside stays out of its story.
func TestItemsNotAboutCryptoAreSetAside(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	at := func(i int) time.Time { return now.Add(time.Duration(i) * time.Minute) }
	post := func(id string, source int64, title string, i int) store.Item {
		return store.Item{ID: id, Source: source, URL: "https://x.example/" + id, Title: title, At: at(i), Kind: "article"}
	}
	id := withItems(t, st, now,
		// A wire of web flaws: four of them set aside, one too short.
		post("w1", 1, spam(1), 1), post("w2", 1, spam(2), 2), post("w3", 1, spam(3), 3), post("w4", 1, spam(4), 4),
		post("short", 1, "Airflow fixes a flaw", 5),
		// A researcher of Ethereum: three posts with its words, and one
		// in words of its own that reads like the wire's.
		post("e1", 2, "Ethereum devnet four is live with every client team running two nodes of it since this morning", 6),
		post("e2", 2, "Rollup teams test blobs on the new Ethereum devnet and say the fees came down by half", 7),
		post("e3", 2, "Ethereum core developers move the upgrade to January after a long call with every team", 8),
		post("jargon", 2, "We chose the name Izar for the I star upgrade on today's call, a word that means veil in old Arabic", 9),
		// The wire's item about crypto in meaning alone.
		post("c2", 1, "Banks will settle payments at night from this week, the central bank of the island says", 11),
		// A source with two items besides each: it has not shown what
		// it is.
		post("few1", 3, spam(11), 13), post("few2", 3, spam(12), 14), post("few3", 3, spam(13), 15),
		// Ethereum news from another source, with the link of a flaw.
		store.Item{ID: "e4", Source: 4, URL: "https://x.example/w4", Title: "Ethereum client teams ship the fix", At: at(16), Kind: "article"})
	m := &topicEmbedder{}
	j := &model{judge: func(string) string { return judgement("protocol", 2) }}
	e := &Editor{Store: st, Model: j.ask, Embed: m.embed}
	res, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	aside := map[string]bool{}
	for _, s := range b.Stories {
		if s.Aside {
			if len(s.Items) != 1 || s.Judged != "" || s.Score != 0 {
				t.Errorf("story %s set aside holds %v, judged %q score %d, want one item and no judgement", s.ID, s.Items, s.Judged, s.Score)
			}
			aside[s.Items[0]] = true
		}
	}
	want := map[string]bool{"w1": true, "w2": true, "w3": true, "w4": true}
	if len(aside) != len(want) || !aside["w1"] || !aside["w2"] || !aside["w3"] || !aside["w4"] {
		t.Errorf("set aside %v, want the four flaws of the wire alone", aside)
	}
	for _, s := range b.Stories {
		if slices.Contains(s.Items, "e4") && s.Aside {
			t.Errorf("e4 is in story %s set aside, with %v: an item about Ethereum with a flaw's link was set aside with it", s.ID, s.Items)
		}
	}
	if res.Aside != 4 || j.asked["judge"] != len(b.Stories)-4 {
		t.Errorf("result says %d set aside, judge asked %d times for %d stories, want 4 set aside and the rest judged", res.Aside, j.asked["judge"], len(b.Stories))
	}

	// Tim takes one up and rejects another: the first is judged then and
	// is a story like any other, the second stays set aside, unjudged.
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		for i := range b.Stories {
			switch {
			case slices.Equal(b.Stories[i].Items, []string{"w1"}):
				b.Stories[i].State = store.StateQueued
			case slices.Equal(b.Stories[i].Items, []string{"w2"}):
				b.Stories[i].State = store.StateReject
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before := j.asked["judge"]
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if j.asked["judge"] != before+1 {
		t.Errorf("judge asked %d more times, want once for the story Tim took up", j.asked["judge"]-before)
	}
	b, _ = st.Brief(id)
	for _, s := range b.Stories {
		if slices.Equal(s.Items, []string{"w1"}) && (s.Aside || s.Score == 0) {
			t.Errorf("the story Tim took up: set aside %v, score %d, want judged and no longer set aside", s.Aside, s.Score)
		}
		if slices.Equal(s.Items, []string{"w2"}) && (!s.Aside || s.Score != 0) {
			t.Errorf("the story Tim rejected: set aside %v, score %d, want it set aside and unjudged", s.Aside, s.Score)
		}
	}

	// A new flaw from the same wire is set aside too, and asks the model
	// only about itself: the examples are kept.
	examples := m.asked["Instruct: Decide whether this news is about cryptocurrency, blockchains or Ethereum\n"]
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Items = append(b.Items, post("w5", 1, spam(5), 12))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	res, err = e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = st.Brief(id)
	set := 0
	for _, s := range b.Stories {
		if s.Aside {
			set++
			if len(s.Items) != 1 {
				t.Errorf("story %s set aside holds %v, want its one item: what is set aside groups with nothing", s.ID, s.Items)
			}
		}
	}
	if res.Aside != 1 || set != 4 {
		t.Errorf("the new flaw: %d set aside, %d stories set aside in all, want 1 and 4, w1 taken up", res.Aside, set)
	}
	if got := m.asked["Instruct: Decide whether this news is about cryptocurrency, blockchains or Ethereum\n"] - examples; got != 1 {
		t.Errorf("asked about the topic of %d texts more, want the new item's alone", got)
	}
}

// What a regulator says on its own site is news of crypto where it names it,
// at once and by its title alone, and set aside where it does not, however
// few items its source gave and with no embedding model to ask. The titles
// and texts are those the SEC's and the CFTC's feeds gave in December 2026.
func TestARegulatorsItemsAreSetAsideByTheirWords(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	said := func(id, title, text string) store.Item {
		return store.Item{ID: id, Source: 1, URL: "https://www.sec.gov/newsroom/" + id, Title: title, Text: text, At: now, Kind: "article"}
	}
	id := withItems(t, st, now,
		said("lending", "Statement on Onchain Lending Pools", "Division of Corporation Finance"),
		said("brokers", "SEC Proposes Amendments to Broker-Dealer Financial Responsibility Requirements for Crypto Assets", "The Securities and Exchange Commission today proposed amendments to existing rules."),
		said("whiskey", "SEC Charges Co-Founders, Former CFO, and Tennessee-Based Whiskey Company Uncle Nearest for Fraudulently Inflating Millions of Dollars of Revenue", "The Securities and Exchange Commission today charged co-founders Fawn and Keith Weaver."),
		said("budget", "Statement on the 2027 PCAOB Budget", "Commissioner Mark T. Uyeda"),
		// The same words from anybody else are left to the judge.
		store.Item{ID: "wire", Source: 2, URL: "https://wire.example/budget", Title: "The SEC's audit board gets its budget", At: now, Kind: "article"})
	j := &model{judge: func(string) string { return judgement("protocol", 2) }}
	res, err := (&Editor{Store: st, Model: j.ask}).Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	aside := map[string]bool{}
	for _, s := range b.Stories {
		for _, it := range s.Items {
			aside[it] = s.Aside
		}
	}
	want := map[string]bool{"lending": false, "brokers": false, "whiskey": true, "budget": true, "wire": false}
	if !maps.Equal(aside, want) {
		t.Errorf("set aside %v, want %v", aside, want)
	}
	if res.Aside != 2 || j.asked["judge"] != 3 {
		t.Errorf("%d set aside and %d judged, want 2 and 3", res.Aside, j.asked["judge"])
	}
}

// A regulator does not always say what the matter has to do with crypto: the
// SEC's charge over a blockchain fund's kickbacks of 21 December 2026 named
// neither, and two wires that did linked to it the day after. An item about
// crypto that links to it brings it back, into its own story, and one it
// linked to first is never set aside. One Tim rejected stays where he left it.
func TestNewsOfCryptoBringsARegulatorsItemBack(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	page := func(id string) string { return "https://www.sec.gov/newsroom/press-releases/" + id }
	said := func(id, title string) store.Item {
		return store.Item{ID: id, Source: 1, URL: page(id), Title: title, At: now, Kind: "article"}
	}
	told := func(id, title, of string) store.Item {
		return store.Item{ID: id, Source: 2, URL: "https://wire.example/" + id, Title: title, Links: []string{of}, At: now.Add(time.Hour), Kind: "article"}
	}
	id := withItems(t, st, now,
		said("2026-137", "SEC Charges Broad Street Capital Markets, Its CEO, and Head Trader in $68 Million Fraud Scheme"),
		said("2026-138", "SEC Charges a Whiskey Company With Inflating Its Revenue"),
		said("2026-136", "SEC Rescinds Regulation NMS Rules 611 and 610(e)"),
		told("rule", "Tokenized stocks gain as the SEC drops its price rule", page("2026-136")),
		said("2026-139", "SEC Charges an Adviser With Late Reports"))
	j := &model{judge: func(string) string { return judgement("protocol", 3) }}
	e := &Editor{Store: st, Model: j.ask}
	storyOf := func(item string) store.Story {
		t.Helper()
		b, err := st.Brief(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range b.Stories {
			if slices.Contains(s.Items, item) {
				return s
			}
		}
		t.Fatalf("%s is in no story", item)
		return store.Story{}
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	for item, want := range map[string]bool{"2026-136": false, "2026-137": true, "2026-138": true, "2026-139": true} {
		if s := storyOf(item); s.Aside != want {
			t.Errorf("%s set aside %v, want %v", item, s.Aside, want)
		}
	}
	rejected := storyOf("2026-139").ID
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == rejected {
				b.Stories[i].State = store.StateReject
			}
		}
		b.Items = append(b.Items,
			told("etf", "Blockchain ETF fraud: the SEC says kickbacks were paid in crypto", page("2026-137")),
			told("late", "A crypto adviser filed late, the SEC says", page("2026-139")),
			// A wire that says nothing of crypto vouches for nothing.
			told("barrels", "Whiskey maker inflated its revenue", page("2026-138")))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if s := storyOf("2026-137"); s.Aside || !slices.Contains(s.Items, "etf") || s.Score != 3 {
		t.Errorf("the charge is in %+v, want it in one story with the wire's item, judged", s)
	}
	if s := storyOf("2026-138"); !s.Aside {
		t.Error("the whiskey company came back, though nothing about crypto links to it")
	}
	if s := storyOf("2026-139"); !s.Aside || s.State != store.StateReject {
		t.Errorf("the story Tim rejected is %+v, want it as he left it", s)
	}
}

// Without the embedding model, words alone would set aside Ethereum's
// own words, so nothing is set aside.
func TestNothingIsSetAsideWithoutTheEmbeddingModel(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	var items []store.Item
	for i := range 4 {
		items = append(items, store.Item{ID: fmt.Sprint(i), Source: 1, URL: fmt.Sprintf("https://x.example/%d", i), Title: spam(i), At: now.Add(time.Duration(i) * time.Minute), Kind: "article"})
	}
	id := withItems(t, st, now, items...)
	res, err := (&Editor{Store: st}).Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	if res.Aside != 0 || slices.ContainsFunc(b.Stories, func(s store.Story) bool { return s.Aside }) {
		t.Errorf("%d set aside with no embedding model, want none", res.Aside)
	}
}

// A day of 500 items, the most a collection brings, half naming crypto
// and half not, from 40 sources, each with points of the embedding
// model's 1,024 numbers: what group adds to grouping before Plan.
func BenchmarkSetAside(b *testing.B) {
	unit := func(axis int) []float32 {
		p := make([]float32, 1024)
		p[axis] = 1
		return p
	}
	m := meanings{event: map[string][]float32{}, topic: map[string][]float32{},
		centres: &poles{yes: unit(0), no: unit(1)}}
	var items []store.Item
	for i := range 500 {
		text := fmt.Sprintf("Client team %d ships release %d of the Ethereum node with faster sync, lower memory and a fix for peers", i%30, i)
		if i%2 == 1 {
			text = fmt.Sprintf("Bank %d moves its rate by %d points as the currency drifts lower against the dollar for a week", i%30, i)
		}
		it := item(fmt.Sprint(i), fmt.Sprintf("https://site%d.example/post/%d", i%40, i), "", text)
		it.Source = int64(i % 40)
		m.event[it.ID], m.topic[it.ID] = unit(1+i%2), unit(1+i%2)
		items = append(items, it)
	}
	br := &store.Brief{Items: items}
	for b.Loop() {
		setAside(br, m)
	}
}
