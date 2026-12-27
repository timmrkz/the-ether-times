package main

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/discover"
	istore "ethertimes/internal/store"
)

// sourcesApp is the app with its table of kinds, in memory.
func sourcesApp() *EtherTimes {
	return &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
}

// What is typed in Sources is added as a source of its kind, read from
// now on, shows as a new row, and the same source typed again is refused
// at the field.
func TestASourceTypedInSourcesIsAdded(t *testing.T) {
	s := sourcesApp()
	for _, typed := range []string{"https://x.com/VitalikButerin", "https://gov.uniswap.org/latest.rss", "https://farcaster.xyz/~/channel/ethereum"} {
		r, err := s.addSource(typed, istore.Active)
		if err != nil {
			t.Fatalf("%q: %v", typed, err)
		}
		if r.ID == 0 || r.Health != istore.HealthNew || r.Says != "New" || r.Checked != nil {
			t.Fatalf("%q was added as %+v", typed, r)
		}
	}
	if _, err := s.addSource("twitter.com/vitalikbuterin", istore.Active); !errors.Is(err, collect.ErrThere) {
		t.Fatalf("the same account again said %v", err)
	}
	page, err := s.Sources()
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{}
	for _, r := range page.Sources {
		kinds = append(kinds, r.Kind)
	}
	if len(page.Sources) != 3 || kinds[0] != "X" || kinds[1] != "Forum" || kinds[2] != "Farcaster" {
		t.Fatalf("Sources shows %+v", page.Sources)
	}
	if page.Sources[0].Cost != 0 || page.Sources[1].Cost != -1 {
		t.Fatalf("an X account costs %d and a forum %d, want 0 and -1", page.Sources[0].Cost, page.Sources[1].Cost)
	}
	decisions, err := s.store.data.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 3 || decisions[0].Act != istore.ActSource || decisions[0].Before != nil || decisions[0].After == nil {
		t.Fatalf("the log says %+v", decisions)
	}
}

// A source removed is out of the list, and put back it is where it was,
// as it was, with an undo in the log that names its removal.
func TestASourceRemovedIsPutBackWhereItWas(t *testing.T) {
	s := sourcesApp()
	var ids []int64
	for _, typed := range []string{"https://x.com/a", "https://x.com/b", "https://x.com/c"} {
		r, err := s.addSource(typed, istore.Active)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources[1].Cursor = `{"user":"2"}`
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveSource(ids[1]); err != nil {
		t.Fatal(err)
	}
	page, _ := s.Sources()
	if len(page.Sources) != 2 {
		t.Fatalf("after Remove Sources shows %+v", page.Sources)
	}
	if err := s.PutBackSource(ids[1]); err != nil {
		t.Fatal(err)
	}
	s.store.data.Read(func(d *istore.Data) {
		if len(d.Sources) != 3 || d.Sources[1].ID != ids[1] || d.Sources[1].Cursor != `{"user":"2"}` {
			t.Fatalf("put back, the sources are %+v", d.Sources)
		}
	})
	if err := s.PutBackSource(ids[1]); err == nil {
		t.Fatal("a source was put back twice")
	}
	decisions, _ := s.store.data.Decisions().All()
	last := decisions[len(decisions)-1]
	if last.Act != istore.ActUndo || last.Undoes != decisions[len(decisions)-2].Seq || decisions[len(decisions)-2].After != nil {
		t.Fatalf("the log ends %+v", decisions[len(decisions)-2:])
	}
}

// The month is on course for what was spent at the rate of its days gone.
func TestSourcesSaysWhatTheMonthIsOnCourseFor(t *testing.T) {
	s := sourcesApp()
	page, err := s.Sources()
	if err != nil {
		t.Fatal(err)
	}
	if page.Spent != 0 || page.Budget == 0 || page.OnCourse != 0 || page.Sources == nil {
		t.Fatalf("with nothing spent Sources says %+v", page)
	}
}

// A suggested source is listed under Suggested with why. Add puts it on
// probation, logged with why the app suggested it, and Undo takes it
// back to suggested with a line of its own. Pause and Resume stop and
// start a source, and a retired one is brought back on probation.
func TestASuggestedSourceIsAddedAndTakenBack(t *testing.T) {
	s := sourcesApp()
	err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources,
			&istore.Source{ID: d.NewID(), Kind: istore.KindFeed, Address: "https://started.example/feed.xml", State: istore.Suggested, Why: "Where a story of the brief of 9 December started", By: "Exa"},
			&istore.Source{ID: d.NewID(), Kind: istore.KindFeed, Address: "https://blog.example.org/feed.xml", State: istore.Retired, Why: "In no brief in its 30 days on probation"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	page, _ := s.Sources()
	if page.Suggested != 1 || page.Read != 0 || page.Sources[0].Life != "Where a story of the brief of 9 December started" ||
		page.Sources[1].Life != "Retired. In no brief in its 30 days on probation" {
		t.Fatalf("Sources shows %+v", page)
	}
	if err := s.AcceptSource(1); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Sources()
	if page.Suggested != 0 || page.Read != 1 || page.Sources[0].State != string(istore.Probation) || page.Sources[0].Life != "On probation, 20 briefs left" {
		t.Fatalf("after Add %+v", page)
	}
	if err := s.AcceptSource(1); err == nil {
		t.Error("a source added twice")
	}
	if got := life(istore.Source{State: istore.Probation, By: discover.ByField, Why: "Home of Lido, which holds $14.3 billion on Ethereum"}, nil); got != "On probation, 20 briefs left. Added by the app: Home of Lido, which holds $14.3 billion on Ethereum" {
		t.Errorf("a home the app added says %q, want why it was added", got)
	}
	log, _ := s.store.data.Decisions().All()
	if len(log) != 1 || log[0].Act != istore.ActSource || string(log[0].Proposed) != `{"why":"Where a story of the brief of 9 December started","by":"Exa"}` {
		t.Fatalf("the log says %+v", log)
	}
	if err := s.UndoSource(1); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Sources()
	if page.Suggested != 1 || page.Sources[0].State != string(istore.Suggested) {
		t.Fatalf("after Undo %+v", page.Sources[0])
	}
	if err := s.UndoSource(1); err == nil {
		t.Error("an act was undone twice")
	}
	log, _ = s.store.data.Decisions().All()
	if len(log) != 2 || log[1].Act != istore.ActUndo || log[1].Undoes != log[0].Seq || log[1].Source != 1 {
		t.Fatalf("the log says %+v", log)
	}

	if err := s.BringBackSource(2); err != nil {
		t.Fatal(err)
	}
	if err := s.PauseSource(2); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Sources()
	if page.Sources[1].State != string(istore.Paused) || page.Sources[1].Life != "Paused" || page.Read != 0 {
		t.Fatalf("paused %+v", page.Sources[1])
	}
	if err := s.ResumeSource(2); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Sources()
	if page.Sources[1].State != string(istore.Probation) {
		t.Fatalf("resumed as %s, want back on probation", page.Sources[1].State)
	}
	// Wire makes it a wire, says so on the row, and Undo
	// puts it back on probation as it was.
	if err := s.WireSource(2); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Sources()
	if page.Sources[1].State != string(istore.Wire) || page.Sources[1].Moved == nil || page.Read != 1 {
		t.Fatalf("made a wire %+v, read %d", page.Sources[1], page.Read)
	}
	if err := s.UndoSource(2); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Sources()
	if page.Sources[1].State != string(istore.Probation) {
		t.Fatalf("undone to %s, want back on probation", page.Sources[1].State)
	}
	// An undo while the source is no longer as the act left it changes
	// nothing.
	_ = s.store.data.Update(func(d *istore.Data) error { d.Sources[1].State = istore.Active; return nil })
	if err := s.UndoSource(2); err == nil {
		t.Error("an act was undone on a source that changed since")
	}
}

// A suggestion's newest post opens through openWeb, so only over https,
// and a source with none says so rather than opening anything.
func TestASuggestionsNewestPostOpensOnlyOverHTTPS(t *testing.T) {
	s := sourcesApp()
	err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources,
			&istore.Source{ID: d.NewID(), Kind: istore.KindFeed, Address: "https://a.example/feed.xml", State: istore.Suggested},
			&istore.Source{ID: d.NewID(), Kind: istore.KindFeed, Address: "https://b.example/feed.xml", State: istore.Suggested,
				Newest: &istore.Newest{Title: "A post", URL: "javascript:alert(1)"}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.OpenNewest(1); err == nil || !strings.Contains(err.Error(), "no newest post") {
		t.Errorf("a source with no newest post: %v", err)
	}
	if err := s.OpenNewest(2); err == nil || strings.Contains(err.Error(), "no app") {
		t.Errorf("a link that is not https got as far as the app: %v", err)
	}
}

// An X account is judged for its cost only once it was read for a
// probation of briefs. Keep, the trash can on one suggested for removal, takes it
// off Suggested, logs the act as an answer to the suggestion, and Undo
// puts the suggestion back.
func TestKeepTakesACostlyAccountOffSuggestedUntilUndone(t *testing.T) {
	s := sourcesApp()
	now := s.store.data.Now()
	month := now.In(istore.Berlin).Format("2006-01")
	err := s.store.data.Update(func(d *istore.Data) error {
		for _, micros := range []int64{3_000_000, 500_000} {
			d.Sources = append(d.Sources, &istore.Source{ID: d.NewID(), Kind: istore.KindX, Address: "acc", State: istore.Active,
				Added: now.Add(-40 * 24 * time.Hour), Spent: istore.Spend{Month: month, Micros: micros}})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if costly := func() bool { page, _ := s.Sources(); return page.Suggested == 1 }; costly() {
		t.Fatal("an account is judged for its cost before a probation of briefs went out")
	}
	// A probation of briefs went out since the accounts were added.
	for n := 1; n <= istore.ProbationBriefs; n++ {
		to := now.Add(-time.Duration(n) * 24 * time.Hour)
		b, err := s.store.data.NewBrief(to, to.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error { b.Step = istore.StepSent; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	costly := func() bool { page, _ := s.Sources(); return page.Suggested == 1 && page.Sources[0].Costly }
	if !costly() {
		t.Fatal("the costlier account is not suggested for removal")
	}
	if err := s.KeepSource(1); err != nil {
		t.Fatal(err)
	}
	if costly() {
		t.Error("a kept account is still suggested for removal")
	}
	// The log tells the act answered the app's suggestion, not one by hand.
	if log, _ := s.store.data.Decisions().All(); len(log) != 1 || log[0].Act != istore.ActSource || !strings.Contains(string(log[0].Proposed), `"by":"Cost"`) {
		t.Fatalf("the log says %+v", log)
	}
	if err := s.UndoSource(1); err != nil {
		t.Fatal(err)
	}
	if !costly() {
		t.Error("Undo did not bring the suggestion back")
	}
}

// A name typed over a source's is the one its row shows, its link still
// opens and finds it, and typing the link again, or nothing, names it by
// its link once more. Naming a source is no act on its life, so Undo of
// the act before still finds it.
func TestANameTypedOverASourceStandsUntilItIsEmptied(t *testing.T) {
	s := sourcesApp()
	src, err := s.addSource("https://x.com/lookonchain", istore.Active)
	if err != nil {
		t.Fatal(err)
	}
	row := func() SourceRow {
		t.Helper()
		page, err := s.Sources()
		if err != nil {
			t.Fatal(err)
		}
		return page.Sources[0]
	}
	if err := s.PauseSource(src.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.NameSource(src.ID, "  Look on  chain "); err != nil {
		t.Fatal(err)
	}
	if r := row(); r.Name != "Look on chain" || r.Page != src.Page || r.Address != src.Address {
		t.Errorf("the row is %+v", r)
	}
	if err := s.NameSource(src.ID, strings.Repeat("é", istore.MaxSourceName+1)); err == nil || row().Name != "Look on chain" {
		t.Errorf("a name too long gave %v and %q", err, row().Name)
	}
	if err := s.UndoSource(src.ID); err != nil || row().State != string(istore.Active) || row().Name != "Look on chain" {
		t.Errorf("Undo of Pause gave %v and %+v", err, row())
	}
	for _, typed := range []string{"", src.Name} {
		if err := s.NameSource(src.ID, "Look"); err != nil {
			t.Fatal(err)
		}
		if err := s.NameSource(src.ID, typed); err != nil || row().Name != src.Name {
			t.Errorf("%q typed gave %v and %q, want %q", typed, err, row().Name, src.Name)
		}
		s.store.data.Read(func(d *istore.Data) {
			if d.Sources[0].Name != "" {
				t.Errorf("%q typed kept the name %q", typed, d.Sources[0].Name)
			}
		})
	}
	if err := s.RemoveSource(src.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.NameSource(src.ID, "Gone"); err == nil {
		t.Error("a removed source was named")
	}
}

// A dashboard's row says how many places its map holds and how many were
// visited, names each place whose last visit could not read it with why,
// and the parts of the site no reader reads. Every other row has no map.
func TestADashboardsRowSaysWhatItsWalkCannotRead(t *testing.T) {
	s := sourcesApp()
	if _, err := s.addSource("https://gov.uniswap.org/latest.rss", istore.Active); err != nil {
		t.Fatal(err)
	}
	var id int64
	err := s.store.data.Update(func(d *istore.Data) error {
		id = d.NewID()
		d.Sources = append(d.Sources, &istore.Source{ID: id, Kind: istore.KindData, Address: "https://defillama.com", State: istore.Active})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.Sources()
	if err != nil {
		t.Fatal(err)
	}
	if page.Sources[0].Places != nil || page.Sources[1].Places == nil || page.Sources[1].Places.Count != 0 {
		t.Fatalf("before a walk the rows have %+v and %+v", page.Sources[0].Places, page.Sources[1].Places)
	}
	m := istore.Map{Mapped: 0, Unread: []string{"Yields"}, Unmapped: "api.llama.fi: 502 Bad Gateway", Places: []istore.Place{
		{Kind: "protocol-fees", Subject: "aave-v3", Name: "Aave V3", Visited: true, Failed: "it answered 404"},
		{Kind: "tvl", Name: "DeFi TVL on Ethereum", Visited: true},
		{Kind: "dexs-list", Name: "DEX volume on Ethereum by DEX"},
	}}
	if err := s.store.data.WriteMap(id, m); err != nil {
		t.Fatal(err)
	}
	page, err = s.Sources()
	if err != nil {
		t.Fatal(err)
	}
	p := page.Sources[1].Places
	want := []PlaceFailed{{Name: "The site's index of its places", Why: "api.llama.fi: 502 Bad Gateway"}, {Name: "Weekly fees paid to Aave V3", Why: "it answered 404"}}
	if p.Count != 3 || p.Seen != 2 || !slices.Equal(p.Failed, want) || len(p.Unread) != 1 || p.Unread[0] != "Yields" {
		t.Errorf("the dashboard's places are %+v", p)
	}
}

// A link to an account typed in Sources' search names the account's
// source however it was pasted, so the search finds the row Tim follows,
// and words or a link no kind knows name none.
func TestALinkTypedInTheSearchNamesItsSource(t *testing.T) {
	s := sourcesApp()
	for typed, want := range map[string]string{
		"https://x.com/etheconomiczone":              "https://x.com/etheconomiczone",
		"https://twitter.com/EthEconomicZone?s=21":   "https://x.com/EthEconomicZone",
		"x.com/etheconomiczone/":                     "https://x.com/etheconomiczone",
		"https://www.x.com/etheconomiczone/status/1": "https://x.com/etheconomiczone",
		"https://warpcast.com/~/channel/ethereum":    "https://farcaster.xyz/~/channel/ethereum",
		"etheconomiczone":                            "",
		"@etheconomiczone":                           "",
		"https://blog.ethereum.org/":                 "",
	} {
		if got := s.SourceAddress(typed); got != want {
			t.Errorf("%q names %q, want %q", typed, got, want)
		}
	}
}

// A list of links pasted at once adds a source for each, as Tim asked on
// 21 December 2026 for a list of X accounts. One there already counts as
// there, and one that cannot be added stays in the field with why, so
// the rest are not held back by it. Text that is no list is one source.
func TestAPastedListAddsASourceForEachLink(t *testing.T) {
	s := sourcesApp()
	if _, err := s.addSource("https://x.com/zachxbt", istore.Active); err != nil {
		t.Fatal(err)
	}
	got, err := s.AddSources("https://x.com/lookonchain\nhttps://x.com/homehttps://x.com/OnchainLens x.com/zachxbt, https://github.com/ethereum", false)
	if err != nil {
		t.Fatal(err)
	}
	want := AddedSources{Added: 2, There: 1, Left: "https://x.com/home https://github.com/ethereum",
		Why: `https://x.com/home: "https://x.com/home" is not an X account. https://github.com/ethereum: the app reads no source on GitHub. Research opens its pages where a story links to one.`}
	if got.Added != want.Added || got.There != want.There || got.Left != want.Left || got.Why != want.Why || len(got.IDs) != 2 {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	page, err := s.Sources()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range page.Sources {
		names = append(names, r.Address)
	}
	if !slices.Equal(names, []string{"https://x.com/zachxbt", "https://x.com/lookonchain", "https://x.com/OnchainLens"}) {
		t.Errorf("Sources shows %q", names)
	}
	if one, err := s.AddSources("https://x.com/spotonchain", false); err != nil || one.Added != 1 || len(one.IDs) != 1 || one.Left != "" {
		t.Errorf("one link gave %+v, %v", one, err)
	}
	// Undo removes the sources a paste added, by their IDs, and none
	// that was there before it.
	for _, id := range got.IDs {
		if err := s.RemoveSource(id); err != nil {
			t.Fatal(err)
		}
	}
	page, _ = s.Sources()
	names = names[:0]
	for _, r := range page.Sources {
		names = append(names, r.Address)
	}
	if !slices.Equal(names, []string{"https://x.com/zachxbt", "https://x.com/spotonchain"}) {
		t.Errorf("after Undo Sources shows %q", names)
	}
	if _, err := s.AddSources("https://x.com/home", false); err == nil || !strings.Contains(err.Error(), "is not an X account") {
		t.Errorf("one link that cannot be added gave %v, want why", err)
	}
}

// What is added on the Wires tab is a wire from the start, one link and
// a list alike, so it lands on the tab it was added on, as Tim asked on
// 21 December 2026.
func TestALinkAddedOnWiresIsAWire(t *testing.T) {
	s := sourcesApp()
	for _, typed := range []string{"https://x.com/one", "https://x.com/two https://x.com/three"} {
		if _, err := s.AddSources(typed, true); err != nil {
			t.Fatalf("%q: %v", typed, err)
		}
	}
	page, err := s.Sources()
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Sources) != 3 {
		t.Fatalf("Sources shows %+v", page.Sources)
	}
	for _, r := range page.Sources {
		if r.State != string(istore.Wire) || r.Moved == nil || !strings.HasPrefix(r.Life, "A wire since ") {
			t.Errorf("%s was added as %+v, want a wire from now", r.Address, r)
		}
	}
	// One that is a source already stays in the field with where it is,
	// though the rest of its list was added.
	if _, err := s.AddSources("https://x.com/read", false); err != nil {
		t.Fatal(err)
	}
	got, err := s.AddSources("https://x.com/four https://x.com/read", true)
	if err != nil || got.Added != 1 || got.Left != "https://x.com/read" || !strings.Contains(got.Why, "x.com/read is on Sources already") {
		t.Errorf("a list with a source in it gave %+v, %v", got, err)
	}
}

// A paste of more links than one paste adds keeps the rest in the field,
// saying so, rather than drop them unsaid.
func TestAPasteOfTooManyLinksKeepsTheRest(t *testing.T) {
	s := sourcesApp()
	var links []string
	for i := range collect.MaxLinks + 2 {
		links = append(links, fmt.Sprintf("https://x.com/account%d", i))
	}
	got, err := s.AddSources(strings.Join(links, "\n"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Added != collect.MaxLinks || got.Left != links[collect.MaxLinks]+" "+links[collect.MaxLinks+1] ||
		got.Why != fmt.Sprintf("One paste adds at most %d links, so the last 2 are left to add.", collect.MaxLinks) {
		t.Errorf("got %+v", got)
	}
}
