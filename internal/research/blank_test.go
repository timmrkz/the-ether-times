package research

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// federal is the start of what the Federal Register gives an app in place
// of its page, from the user's report of 24 December 2026.
const federal = "Request Access Due to aggressive automated scraping of FederalRegister.gov and eCFR.gov, programmatic access to these sites is limited to access to our extensive developer APIs. " +
	"If you are human user receiving this message, please complete the CAPTCHA (bot test) below and click \"Request Access\"."

// A page with nothing to read is told from a short one that holds a fact.
// Those with no reason are from the pages research kept of the user's
// reports, as are the first of each reason.
func TestAPageWithNothingToReadIsToldFromAShortOne(t *testing.T) {
	t.Parallel()
	story := strings.Repeat("The bank said on Monday that its token now settles on Ethereum. ", 20)
	for _, c := range []struct {
		name string
		page Page
		want string
	}{
		{"no text", Page{Link: "https://docs.codex.example/"}, noWords},
		{"a post that points on", Page{Link: "https://x.com/zksync/status/1", Text: "Read more 👇https://t.co/E1e0PqeXt6 — ZKsync (@zksync) December 23, 2026"}, noWords},
		{"a post of names", Page{Link: "https://x.com/yq_acc/status/2", Text: "cc @sujayakar314 @DarioAmodei @deedydas — YQ (@yq_acc) December 21, 2026"}, noWords},
		{"a copyright line", Page{Link: "https://initiatives.thedao.example/seal", Text: "© 2026 TheDAO LLC. All rights reserved."}, noWords},
		{"a robot check", Page{Link: "https://federalregister.gov/documents/1", Text: federal}, botCheck},
		{"a login", Page{Link: "https://terminal.example/report", Text: "Stablecoins in 2026. Sign in to read the report, or create an account."}, loginAsk},
		{"a login with a curly apostrophe", Page{Link: "https://shop.example/a", Text: "One more step before you go on: tick the box that says I’m not a robot."}, botCheck},
		{"a teaser before a paywall", Page{Link: "https://wire.example/bank", Text: story[:600], Paywall: true}, paywall},

		{"a check that takes a moment", Page{Link: "https://shop.example/b", Text: "shop.example Verifying you are human. This may take a few seconds. shop.example needs to review the security of your connection before proceeding."}, botCheck},
		{"a list of names", Page{Link: "https://x.com/yq_acc/status/5", Text: "Thank you @sujayakar314 @DarioAmodei @deedydas @base"}, noWords},
		{"a copyright line with no year", Page{Link: "https://initiatives.thedao.example/a", Text: "Copyright TheDAO LLC and its contributors. All rights reserved."}, noWords},

		{"a post that names both sides", Page{Link: "https://x.com/base/status/6", Text: "@coinbase acquires @deribit for $2.9B"}, ""},
		{"a post on proof of personhood", Page{Link: "https://x.com/world/status/7", Text: "World ID 4.0 is live on Ethereum. Any app can now verify you are human without learning who you are."}, ""},
		{"an article on proof of personhood", Page{Link: "https://world.example/blog/4", Text: "World ID 4.0 is live on Ethereum. Any app can now verify you are human without learning who you are."}, ""},
		{"a post that asks to subscribe", Page{Link: "https://x.com/wire/status/8", Text: "BlackRock moves its fund to Ethereum, the filing says. Subscribe to read the rest."}, ""},
		{"a teaser that leads on", Page{Link: "https://wire.example/fund", Text: "Morgan Stanley files for a tokenized money market fund on Ethereum with $500M of seed money, the filing says. To read the full story: https://wire.example/f"}, ""},
		{"news of copyright", Page{Link: "https://news.example/story", Text: "Copyright claims on NFTs now settle onchain with Story Protocol"}, ""},
		{"a sentence in Chinese", Page{Link: "https://news.example/zh", Text: "以太坊基金会宣布下一次升级将于一月二十六日在主网上线"}, ""},
		{"a post with one number", Page{Link: "https://x.com/ether_fi/status/3", Text: "@ether_fi card spend grew more than 6x to $1.15B in 2026"}, ""},
		{"a post of six words", Page{Link: "https://x.com/base/status/4", Text: "Base is now a Stage 2 rollup https://t.co/abc"}, ""},
		{"an article that says it is metered and is whole", Page{Link: "https://wire.example/bank", Text: story, Paywall: true}, ""},
		{"a newsletter that asks to subscribe", Page{Link: "https://letter.example/p", Text: story + "Already a subscriber? Sign in to read the archive."}, ""},
		{"a story about robot checks", Page{Link: "https://news.example/captcha", Text: "The wallet drops its CAPTCHA and asks new users for a proof of personhood instead."}, ""},
		{"an article that quotes a robot check", Page{Link: "https://news.example/phishing", Text: story + "The fake page says: Verify you are human."}, ""},
		{"a table with locked columns", Page{Link: "https://app.rwa.example/stocks", Text: "Count Total Value 30D% Share 1 bStocks 126 $1.2B Login to Unlock Login to Unlock 2 Ondo 437 $964.9M Login to Unlock"}, ""},
	} {
		if got := nothingOn(c.page); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// A paywall, a login and a page that is gone never reach the model, count
// as pages that could not be read and close no question, and the next
// links take their places in the same turn. The story's own item stands in
// for its page where that is a wall.
func TestAWallCostsNoTurnAndTheNextLinkTakesItsPlace(t *testing.T) {
	t.Parallel()
	s, items := story()
	read := pages{
		items[0].URL:                               {Text: federal, Links: []string{"https://federal.example/about"}},
		"https://wire.example/devnet-3-starts":     {Title: "Devnet 3", Text: "Devnet 3 starts on Monday, three people told the wire.", Paywall: true},
		"https://terminal.example/devnet-3-starts": {Title: "Devnet 3", Text: "Sign in to read this report on devnet 3."},
		"https://client1.example/devnet":           {Title: "Devnet 3", Text: "The first client joins devnet 3 on Monday."},
		"https://client2.example/devnet":           {Title: "Devnet 3", Text: "The second client joins devnet 3 on Monday."},
		"https://client3.example/devnet":           {Title: "Devnet 3", Text: "The third client joins devnet 3 on Monday."},
		"https://client4.example/devnet":           {Title: "Devnet 3", Text: "The fourth client joins devnet 3 on Monday."},
	}
	items[0].Links = []string{"https://wire.example/devnet-3-starts", "https://terminal.example/devnet-3-starts", "https://gone.example/devnet-3-starts",
		"https://client1.example/devnet", "https://client2.example/devnet", "https://client3.example/devnet", "https://client4.example/devnet"}
	var noted []string
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		noted = append(noted, user)
		return `{"facts":[],"links":[{"n":1,"for":[1]}]}`
	}}
	var turns []Turn
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?", "Why this way?"}, Told: func(t Turn) { turns = append(turns, t) }}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(turns) == 0 || turns[0].Pages != perTurn || turns[0].Failed != 3 || turns[0].Blank != 2 {
		t.Fatalf("the turns were %+v, want %d pages noted in the first beside two with nothing to read and one gone", turns, perTurn)
	}
	all := strings.Join(noted, "\n")
	for _, never := range []string{"CAPTCHA", "three people told", "Sign in to read", "federal.example"} {
		if strings.Contains(all, never) {
			t.Errorf("the model was shown %q", never)
		}
	}
	if !strings.Contains(all, "with every change of the fork") {
		t.Error("the item as the app kept it did not stand in for its page")
	}
	for link, want := range map[string]string{"https://wire.example/devnet-3-starts": paywall, "https://terminal.example/devnet-3-starts": loginAsk, "https://gone.example/devnet-3-starts": "not found"} {
		i := slices.IndexFunc(res.Trail, func(r store.Read) bool { return r.Link == link })
		if i < 0 || res.Trail[i].Failed != want || res.Trail[i].Dead || res.Trail[i].Turn != 1 || res.Trail[i].Refused {
			t.Errorf("the trail says %+v of %s, want it not read in the first turn, since %s", res.Trail, link, want)
		}
	}
	// A check for robots is the site's no, a paywall or a login one page's.
	if i := slices.IndexFunc(res.Trail, func(r store.Read) bool { return r.Link == items[0].URL }); i < 0 || !res.Trail[i].Refused {
		t.Errorf("the trail %+v does not say the item's site refused the app", res.Trail)
	}
	asked := 0
	for _, q := range res.Questions {
		asked += q.Pages
	}
	if asked != c.Pages || c.Blank != 2 {
		t.Errorf("%d pages count for the questions of %d noted, %d with nothing to read", asked, c.Pages, c.Blank)
	}
}

// A page of other news keeps its place in the turn: a page more in its
// stead would be a turn of the model more.
func TestAPageOfOtherNewsKeepsItsPlace(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	st := newState(&store.Research{}, s, items, []string{"What exactly happened?"}, nil)
	read := pages{"https://news.example/coinbase": {Title: "Coinbase bets on AI", Text: "Coinbase lets AI agents trade for their owners."},
		"https://news.example/court": {Text: "A juror of Kleros earns PNK for a ruling."}}
	st.lead(store.Lead{Link: "https://news.example/court", From: "https://news.example/a", Step: 1})
	m := &model{plan: noPlan, note: func(string) string { return `{"facts":[],"links":[]}` }}
	picked := []pick{{lead: store.Lead{Link: "https://news.example/coinbase", From: "https://news.example/a", Step: 1}}}
	got, err := (Run{Model: m.ask, Read: read.read}).turn(t.Context(), st, new(Counts), picked, 1, false)
	if err != nil || got.Other != 1 || got.Pages != 0 || m.asks["note"] != 0 {
		t.Errorf("%+v with %d pages noted, %v, want the one page left out and none in its place", got, m.asks["note"], err)
	}
}

// A site that let nobody in twice waits behind the others for the rest of
// the run, like one that gave nothing twice, unless a page of it was read. A page that is gone, or a post
// with no words, says nothing of the rest of its site.
func TestASiteThatLetsNobodyInWaitsAtTheBack(t *testing.T) {
	t.Parallel()
	refuses := fmt.Errorf("the site answered 403 Forbidden: %w", sources.ErrStatus)
	for _, c := range []struct {
		name, site string
		read       func(link string) (Page, error)
		waits      bool
	}{
		{"it refuses", "https://wire.example/", func(string) (Page, error) { return Page{}, refuses }, true},
		{"it refuses but for a page read", "https://wire.example/", func(link string) (Page, error) {
			if strings.HasSuffix(link, "2") {
				return Page{Title: "Devnet 3", Text: "Devnet 3 starts on Monday with every client."}, nil
			}
			return Page{}, refuses
		}, false},
		{"its files are pictures", "https://wire.example/", func(string) (Page, error) { return Page{}, errors.New("it is a picture") }, false},
		{"its pages hold no words", "https://wire.example/", func(string) (Page, error) { return Page{}, nil }, false},
		{"it asks for a login", "https://wire.example/", func(string) (Page, error) { return Page{Text: "Sign in to continue to the report."}, nil }, true},
		{"its pages are gone", "https://wire.example/", func(string) (Page, error) { return Page{}, fmt.Errorf("gone: %w", sources.ErrMissing) }, false},
		{"posts X does not give", "https://x.com/a/status/", func(string) (Page, error) { return Page{}, refuses }, false},
		{"posts with no words", "https://x.com/a/status/", func(string) (Page, error) { return Page{Text: "https://t.co/abc"}, nil }, false},
	} {
		s, items := story()
		st := newState(&store.Research{}, s, items, []string{"What exactly happened?"}, nil)
		var picks []pick
		for i := range 3 {
			link := fmt.Sprintf("%s%d", c.site, i)
			st.near[link] = true
			picks = append(picks, pick{lead: store.Lead{Link: link}})
		}
		run := Run{Read: func(_ context.Context, link string) (Page, error) { return c.read(link) }, Model: (&model{plan: noPlan, note: func(string) string { return `{"facts":[],"links":[]}` }}).ask}
		if _, err := run.turn(t.Context(), st, new(Counts), picks, 1, false); err != nil {
			t.Fatal(err)
		}
		if got := st.back(host(c.site)); got != c.waits {
			t.Errorf("%s: its other pages wait %v, want %v", c.name, got, c.waits)
		}
	}
}

// A post that says nothing but where to read on is no source and costs no
// turn of the model, and its links are read next.
func TestAPostWithNoWordsLeadsOn(t *testing.T) {
	t.Parallel()
	s, items := story()
	const post, on = "https://x.com/devnet/status/1", "https://client.example/devnet"
	items[0].Links = []string{post}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[]}` }}
	read := pages{post: {Text: "Read more 👇https://t.co/a", Links: []string{on}}, on: {Title: "Devnet 3", Text: "Devnet 3 runs with every client on it."}}
	res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	for link, want := range map[string]string{post: noWords, on: ""} {
		i := slices.IndexFunc(res.Trail, func(r store.Read) bool { return r.Link == link })
		if i < 0 || res.Trail[i].Failed != want {
			t.Errorf("the trail says %+v, want %s on it with the reason %q", res.Trail, link, want)
		}
	}
}

// The pages a turn picks are read at once: the first is answered only once
// the last is asked for, which would never be one after another.
func TestThePagesOfATurnAreReadAtOnce(t *testing.T) {
	t.Parallel()
	s, items := story()
	const last = "https://client2.example/devnet"
	items[0].Links = []string{"https://client1.example/devnet", last}
	asked := make(chan struct{})
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[]}` }}
	run := Run{Model: m.ask, Questions: []string{"What exactly happened?", "Compared to what?"}, Read: func(_ context.Context, link string) (Page, error) {
		if link == last {
			close(asked)
		} else {
			<-asked
		}
		return Page{Title: "Devnet 3", Text: "Devnet 3 runs with the client at " + link}, nil
	}}
	if _, c, err := run.Research(context.Background(), s, items); err != nil || c.Pages != 3 {
		t.Errorf("%d pages, %v, want the three", c.Pages, err)
	}
}

// A page whose reading goes wrong ends the research that asked for it,
// where its job recovers, and never the app.
func TestAFaultInAPageComesOutWhereItIsRead(t *testing.T) {
	t.Parallel()
	s, items := story()
	defer func() {
		if got := recover(); got != "a broken page" {
			t.Errorf("the run gave %v, want the fault of the page", got)
		}
	}()
	_, _, _ = Run{Read: func(context.Context, string) (Page, error) { panic("a broken page") }}.Research(context.Background(), s, items)
	t.Error("the run went on")
}
