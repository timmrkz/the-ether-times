package research

import (
	"context"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A reader is told what a thing is only by a sentence that says it: one
// that names it and says something else would explain it wrongly.
func TestASentenceSaysWhatAThingIs(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, sentence, want string }{
		{"Eclipse", "Eclipse is an Ethereum layer 2 that runs the Solana virtual machine.", "Eclipse is an Ethereum layer 2 that runs the Solana virtual machine."},
		{"Ondo", "Ondo Finance (ONDO) is a platform for tokenized funds.", "Ondo Finance (ONDO) is a platform for tokenized funds."},
		{"Metis", "Metis, an Ethereum layer-2 network, suspended its bridge on December 15.", "Metis, an Ethereum layer-2 network"},
		{"Paribu", "Its wallets are shut: Paribu, the Turkish crypto exchange, saw a breach.", "Paribu, the Turkish crypto exchange"},
		{"Lighter", "The rival of Lighter, a wallet maker from Paris, gives up.", ""},
		{"Metis", "Metis is an ongoing concern for its holders.", ""},
		{"Metis", "METIS is a layer-2 token of another company.", ""},
		{"Kleros", "Why Kleros is a protocol worth watching", ""},
		{"Kleros", "Kleros is a protocol for disputes, or is it?", ""},
		{"Kleros", "Kleros is a DAO.", ""},
		{"JPYSC", "JPYSC is the first yen stablecoin to reach that stage.", ""},
		{"Lighter", "Lighter is an application-specific zk rollup on a mission to revolutionize trading.", "Lighter is an application-specific zk rollup"},
		{"SynFutures", "SynFutures is a leading decentralized protocol for futures.", ""},
		{"Kleros", "Kleros is the target of a lawsuit by the agency.", ""},
		{"Eclipse", "Eclipse is the third rollup to shut down this year.", ""},
		{"Metis", "Metis is a month away from its next upgrade.", ""},
		{"Aave V3", "Aave V3 is the 1st of 8 protocols on the board for the last 30 days.", ""},
		{"Ink", "Ink is the second-largest USDe chain by its value.", ""},
		{"BN254", "BN254, the Foundation said on Monday, stays.", ""},
		{"BN254", "BN254, a curve the client said it needs, stays.", ""},
		{"Launchnodes", "Launchnodes, a node operator in the protocol's Curated Module, left.", "Launchnodes, a node operator in the protocol's Curated Module"},
		{"\x80", "\x80 is a protocol that settles disputes.", ""},
		{"Lighter", "Much lighter, a client is faster, they say.", ""},
	} {
		if got := statesOf(c.name)(c.sentence); got != c.want {
			t.Errorf("%q of %s says %q, want %q", c.sentence, c.name, got, c.want)
		}
	}
}

// The first place that says it is taken: the user's own words, the story's
// pages, and last DefiLlama's list. Another story's page may be of another
// thing by the name.
func TestWhatAThingIsComesFromTheFirstPlaceThatSaysIt(t *testing.T) {
	t.Parallel()
	const (
		headline = "Half the work of Kleros goes into AI"
		noted    = "Kleros is an Ethereum protocol for disputes."
		paged    = "Kleros is a protocol that settles disputes by jury."
		kept     = "Kleros is a dispute resolution service on chain."
		listed   = "DefiLlama lists the project Kleros in its category Services."
	)
	page := Page{Link: "https://kleros.example/about", Title: "About", Text: "We build. " + paged + " Join us."}
	item := store.Item{ID: "old", URL: "https://news.example/kleros", Title: "Kleros grows", Text: kept}
	note := store.Story{ID: "n", Headline: "Kleros opens a court", Note: "Good one. " + noted}
	ran := func(id string) Earlier {
		return Earlier{Brief: "2026-12-01", Story: id, Headline: "Kleros news " + id, Blurb: "Told."}
	}
	for name, c := range map[string]struct {
		pages   []Page
		brief   store.Brief
		earlier []Earlier
		list    bool
		want    *store.Is
	}{
		"his note":             {pages: []Page{page}, brief: store.Brief{Items: []store.Item{item}, Stories: []store.Story{note}}, list: true, want: &store.Is{Name: "Kleros", Words: noted, From: "note"}},
		"its pages":            {pages: []Page{page}, brief: store.Brief{Items: []store.Item{item}}, list: true, want: &store.Is{Name: "Kleros", Words: paged, Page: page.Link, From: "page"}},
		"another story's page": {brief: store.Brief{Items: []store.Item{item}}},
		"the app's own words":  {pages: []Page{{Link: earlierScheme + "2026-12-01/a", Text: paged}}},
		"the list":             {pages: []Page{{Link: "https://docs.kleros.example/plan", Text: "Half of it."}}, list: true, want: &store.Is{Name: "Kleros", Words: listed, Page: "https://defillama.com/protocol/kleros", From: "list"}},
		"nothing":              {},
		"told once":            {pages: []Page{page}, earlier: []Earlier{ran("a")}, want: &store.Is{Name: "Kleros", Words: paged, Page: page.Link, From: "page"}},
		"told twice":           {pages: []Page{page}, earlier: []Earlier{ran("a"), ran("b")}},
		"a note on others":     {brief: store.Brief{Stories: []store.Story{{Headline: "Kleros opens a court", Note: "The idea is to say with Kleros which of them are the protocols most used. Is Kleros a protocol?"}}}},
	} {
		res := store.Research{}
		s := store.Story{ID: "s", Headline: headline}
		a := ArchiveFrom(slices.Values([]store.Brief{c.brief}), c.earlier)
		st := newState(&res, s, []store.Item{{ID: "i", URL: "https://x.example/1", Title: headline, Text: "From 2027 half the work of Kleros goes into AI."}}, nil, a.usage)
		st.had = c.pages
		r := Run{Archive: a}
		if c.list {
			r.Listed = func(_ context.Context, name string) (Listed, bool) {
				return Listed{Words: listed, Page: "https://defillama.com/protocol/kleros", Site: "https://kleros.example"}, name == "Kleros"
			}
		}
		r.whatItIs(context.Background(), st)
		if got := res.Is; (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: it is %+v, want %+v", name, got, c.want)
		}
	}
}

// What is said stands in the sentence word for word, whatever a page holds.
func FuzzStatesOf(f *testing.F) {
	f.Add("Metis", "Metis, an Ethereum layer-2 network, suspended its bridge.")
	f.Add("A.B (C)", "A.B (C) is a protocol of its own making here")
	f.Add("\x80", "\x80 is a protocol of its own making here")
	f.Add("", " is a protocol of its own making here")
	f.Fuzz(func(t *testing.T, name, sentence string) {
		if got := statesOf(name)(sentence); !strings.Contains(sentence, got) || got != "" && !strings.Contains(got, name) {
			t.Fatalf("%q of %q says %q", sentence, name, got)
		}
	})
}

// DefiLlama's list of hacks has the day of a hack no page research read
// dates, so a post that tells it again as new is asked about, issue of 24
// December 2026.
func TestAListedHackDatesOldNews(t *testing.T) {
	t.Parallel()
	s, items, _ := truebit()
	read := pages{"https://blocksec.example/truebit": {Title: "The Truebit incident", Text: "Tokens were free."}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[]}` }}
	asked := ""
	run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Now: day.UTC, Hacks: func(context.Context) []stories.ListedHack {
		return []stories.ListedHack{{Name: "Truebit", On: day.AddDate(0, -11, 0), Lost: 26_400_000, Page: "https://defillama.com/hacks"}}
	}, Model: func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.User, "The days its pages name:\n") {
			asked = a.User
			return `[[0.02,0.98]]`, nil
		}
		return m.ask(ctx, a)
	}}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil || c.OldHacks != 1 || res.Happened == nil || res.Happened.Page != "https://defillama.com/hacks" || !strings.Contains(asked, "$26.4 million") {
		t.Errorf("it found %d old hacks and keeps %+v, %v, asked\n%s", c.OldHacks, res.Happened, err, asked)
	}
}

// The list of hacks is asked for only where it can say more: not for
// DefiLlama's own item of a hack, which has its day, nor for news that only
// comes back to one.
func TestOnlyNewsOfALossAsksForTheHacks(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(*store.Item)
		asks   bool
	}{
		"a post of a loss": {func(*store.Item) {}, true},
		"the list's own":   {func(it *store.Item) { it.Kind = "event" }, false},
		"news of after it": {func(it *store.Item) {
			it.Title, it.Text = "Truebit opens its bridge again", "Truebit opens its bridge again, after a hacker drained $26 million."
		}, false},
	} {
		s, items, _ := truebit()
		for i := range items {
			c.change(&items[i])
		}
		asked := false
		m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[]}` }}
		run := Run{Read: pages{}.read, Questions: []string{"What exactly happened?"}, Now: day.UTC, Model: m.ask, Hacks: func(context.Context) []stories.ListedHack {
			asked = true
			return nil
		}}
		if _, _, err := run.Research(context.Background(), s, items); err != nil || asked != c.asks {
			t.Errorf("%s: it asks for the hacks %t, %v, want %t", name, asked, err, c.asks)
		}
	}
}

// What a run pays to find what a thing is, where nothing says it: every page
// of the run that names it is gone through, and what readers were told.
func BenchmarkWhatItIs(b *testing.B) {
	a := ArchiveFrom(slices.Values(sixtyDays()), thirtyBriefs())
	res := store.Research{}
	st := newState(&res, store.Story{ID: "s", Headline: "Half the work of Kleros goes into AI"}, []store.Item{{ID: "i", URL: "https://x.example/1", Title: "Half the work of Kleros goes into AI"}}, nil, a.usage)
	for range 16 {
		st.had = append(st.had, Page{Link: "https://kleros.example", Text: strings.Repeat("Kleros says that jurors settle more disputes this year than last. ", 600)})
	}
	for b.Loop() {
		Run{Archive: a}.whatItIs(context.Background(), st)
	}
}

// Only a story that leads to the project is told what a list says of its
// name: Electra is an upgrade of Ethereum and an exchange too.
func TestAStoryLeadsToTheProjectItIsAbout(t *testing.T) {
	t.Parallel()
	electra := Listed{Page: "https://defillama.com/protocol/electra", Site: "https://electra.trade/", Handle: "ElectraTrade"}
	onGitHub := Listed{Page: "https://defillama.com/protocol/x", Site: "https://github.com/electra/dex"}
	for _, c := range []struct {
		name   string
		listed Listed
		item   store.Item
		read   Page
		want   bool
	}{
		{"nothing", electra, store.Item{URL: "https://news.example/a", Text: "Electra raises the limit."}, Page{}, false},
		{"its page on the list", electra, store.Item{URL: "https://defillama.com/protocol/electra?tvl=true"}, Page{}, true},
		{"another's page on the list", electra, store.Item{URL: "https://defillama.com/protocol/electra-2"}, Page{}, false},
		{"its site", electra, store.Item{URL: "https://news.example/a", Links: []string{"https://docs.electra.trade/about"}}, Page{}, true},
		{"its site from a page read", electra, store.Item{URL: "https://news.example/a"}, Page{Link: "https://b.example", Links: []string{"https://electra.trade"}}, true},
		{"its account linked", electra, store.Item{URL: "https://news.example/a", Links: []string{"https://x.com/electratrade/status/1"}}, Page{}, true},
		{"its account named", electra, store.Item{URL: "https://news.example/a", Text: "Now live, says @ElectraTrade."}, Page{}, true},
		{"an account like it", electra, store.Item{URL: "https://news.example/a", Text: "Now live, says @ElectraTrader."}, Page{}, false},
		{"its repository", onGitHub, store.Item{URL: "https://github.com/electra/dex/releases"}, Page{}, true},
		{"another repository", onGitHub, store.Item{URL: "https://github.com/ethereum/specs"}, Page{}, false},
		{"the list's own number", electra, store.Item{Kind: "finding", URL: "https://defillama.com/fees/chain/ethereum"}, Page{}, true},
		{"another's number", electra, store.Item{Kind: "finding", URL: "https://growthepie.com/x"}, Page{}, false},
		{"no site at all", Listed{}, store.Item{URL: "https://news.example/a"}, Page{}, false},
	} {
		c.item.ID, c.item.Title = "i", "Electra ships"
		res := store.Research{}
		st := newState(&res, store.Story{ID: "s", Items: []string{"i"}, Headline: "Electra ships"}, []store.Item{c.item}, nil, nil)
		st.had = []Page{c.read}
		if got := st.leadsTo(c.listed); got != c.want {
			t.Errorf("%s: it leads there %t, want %t", c.name, got, c.want)
		}
	}
}

// A note says what a thing is only for the thing it was written on, and only
// where it says that: an opinion on one story is none of another's.
func TestANoteSaysOnlyWhatItsOwnThingIs(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, headline, note string
		found                bool
	}{
		{"Goliath AMM", "Goliath AMM opens", "Goliath is a prop AMM on Ethereum.", true},
		{"Move", "Move network halts", "Move network is a separate L1.", true},
		{"Titan Builder", "Titan Locker opens", "Titan is a token locker, a service for vesting.", false},
		{"The Ultimate State", "The Release of a client", "The release is a client for everybody.", false},
		{"Kleros", "Kleros opens a court", "Kleros is the one I am not sure about.", false},
		{"Kleros", "Kleros opens a court", "Kleros is a protocol nobody should read about in this story.", false},
		{"Kleros", "Metis halts", "Kleros is a protocol for disputes.", false},
	} {
		a := &Archive{notes: NotesOf(store.Brief{Stories: []store.Story{{Headline: c.headline, Note: c.note}}})}
		if got := a.noted(c.name); (got != "") != c.found {
			t.Errorf("%s by the note %q is %q, want one %t", c.name, c.note, got, c.found)
		}
	}
}

// What a thing is goes once the headline names another, and once the readers
// were told twice, so a run again never keeps an old one.
func TestARunForgetsWhatAnotherThingIs(t *testing.T) {
	t.Parallel()
	told := []Earlier{{Brief: "2026-12-01", Story: "a", Headline: "Kleros opens"}, {Brief: "2026-12-02", Story: "b", Headline: "Kleros grows"}}
	for _, c := range []struct {
		name, headline string
		earlier        []Earlier
		kept           bool
	}{
		{"the same", "Half the work of Kleros goes into AI", nil, true},
		{"another thing", "Half the work of Metis goes into AI", nil, false},
		{"told twice", "Half the work of Kleros goes into AI", told, false},
	} {
		res := store.Research{Is: &store.Is{Name: "Kleros", Words: "Kleros is a protocol."}}
		a := ArchiveFrom(slices.Values([]store.Brief{}), c.earlier)
		st := newState(&res, store.Story{ID: "s", Headline: c.headline}, []store.Item{{ID: "i", URL: "https://x.example/1", Title: c.headline, Text: c.headline}}, nil, a.usage)
		Run{Archive: a}.whatItIs(context.Background(), st)
		if (res.Is != nil) != c.kept {
			t.Errorf("%s: a run again keeps %+v, want it kept %t", c.name, res.Is, c.kept)
		}
	}
}
