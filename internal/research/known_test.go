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
		{"Lighter", "Much lighter, a client is faster, they say.", ""},
	} {
		if got := statesOf(c.name)(c.sentence); got != c.want {
			t.Errorf("%q of %s says %q, want %q", c.sentence, c.name, got, c.want)
		}
	}
}

// The first place that says it is taken: the user's own words, the story's
// pages, what the app kept, and last DefiLlama's list.
func TestWhatAThingIsComesFromTheFirstPlaceThatSaysIt(t *testing.T) {
	t.Parallel()
	const (
		headline = "Half the work of Kleros goes into AI"
		noted    = "Kleros is a court on Ethereum, a protocol for disputes."
		paged    = "Kleros is a protocol that settles disputes by jury."
		kept     = "Kleros is a dispute resolution service on chain."
		listed   = "DefiLlama lists Kleros under Services."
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
		"his note":         {pages: []Page{page}, brief: store.Brief{Items: []store.Item{item}, Stories: []store.Story{note}}, list: true, want: &store.Is{Name: "Kleros", Words: noted, From: "note"}},
		"its pages":        {pages: []Page{page}, brief: store.Brief{Items: []store.Item{item}}, list: true, want: &store.Is{Name: "Kleros", Words: paged, Page: page.Link, From: "page"}},
		"what was kept":    {brief: store.Brief{Items: []store.Item{item}}, list: true, want: &store.Is{Name: "Kleros", Words: kept, Page: item.URL, From: "archive"}},
		"the list":         {list: true, want: &store.Is{Name: "Kleros", Words: listed, Page: "https://defillama.com/protocol/kleros", From: "list"}},
		"nothing":          {},
		"told once":        {pages: []Page{page}, earlier: []Earlier{ran("a")}, want: &store.Is{Name: "Kleros", Words: paged, Page: page.Link, From: "page"}},
		"told twice":       {pages: []Page{page}, earlier: []Earlier{ran("a"), ran("b")}},
		"a note on others": {brief: store.Brief{Stories: []store.Story{{Headline: "Kleros opens a court", Note: "The idea is to say with Kleros which of them are the protocols most used. Is Kleros a protocol?"}}}},
	} {
		res := store.Research{}
		s := store.Story{ID: "s", Headline: headline}
		a := ArchiveFrom(slices.Values([]store.Brief{c.brief}), c.earlier)
		st := newState(&res, s, []store.Item{{ID: "i", URL: "https://x.example/1", Title: headline, Text: "From 2027 half the work of Kleros goes into AI."}}, nil, a.usage)
		st.had = c.pages
		r := Run{Archive: a}
		if c.list {
			r.Listed = func(_ context.Context, name string) (store.Is, bool) {
				return store.Is{Words: listed, Page: "https://defillama.com/protocol/kleros"}, name == "Kleros"
			}
		}
		r.whatItIs(context.Background(), st)
		if got := res.Is; (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: it is %+v, want %+v", name, got, c.want)
		}
	}
}

// ICE is an exchange, an agency and a coin, so only the story's own pages
// say which is meant.
func TestLettersAloneAreLookedUpNowhereElse(t *testing.T) {
	t.Parallel()
	res := store.Research{}
	brief := store.Brief{Items: []store.Item{{ID: "o", URL: "https://news.example/ice", Title: "ICE raids", Text: "ICE is a federal agency of the United States."}}}
	a := ArchiveFrom(slices.Values([]store.Brief{brief}), nil)
	st := newState(&res, store.Story{ID: "s", Headline: "ICE clears USDC as margin"}, []store.Item{{ID: "i", URL: "https://x.example/1", Title: "ICE clears USDC as margin"}}, nil, a.usage)
	r := Run{Archive: a, Listed: func(context.Context, string) (store.Is, bool) { return store.Is{Words: "a coin"}, true }}
	if r.whatItIs(context.Background(), st); res.Is != nil {
		t.Errorf("ICE is %+v, want nothing", res.Is)
	}
	st.had = []Page{{Link: "https://ice.example", Text: "ICE is an exchange company in Atlanta."}}
	if r.whatItIs(context.Background(), st); res.Is == nil || res.Is.Page != "https://ice.example" {
		t.Errorf("ICE is %+v, want what its page says", res.Is)
	}
}

// What is said stands in the sentence word for word, whatever a page holds.
func FuzzStatesOf(f *testing.F) {
	f.Add("Metis", "Metis, an Ethereum layer-2 network, suspended its bridge.")
	f.Add("A.B (C)", "A.B (C) is a protocol of its own making here")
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

// What a run pays to find what a thing is, where nothing says it: every page
// of the run and of the archive that names it is gone through.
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
