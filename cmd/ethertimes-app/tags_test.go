package main

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/brief"
	"ethertimes/internal/collect"
	istore "ethertimes/internal/store"
)

// Tags lists the tags Tim keeps, and suggests the accounts the app met
// in the stories of the brief, each once, none a tag has, a rejected one
// neither: the authors of their posts and casts, by their own names, the
// accounts the posts mention, those a page linked or read links to, and
// an X source the story names. A suggestion checked is a tag, and taken
// back is suggested again.
func TestTagsSuggestTheAccountsMetInTheBriefsStories(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
	now := s.store.data.Now()
	b, err := s.store.data.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
		b.Items = []istore.Item{
			{ID: "p1", Kind: "post", Author: "@austingriffith", Name: "Austin Griffith", URL: "https://x.com/austingriffith/status/1", Text: "Shipped with @VitalikButerin's help"},
			{ID: "p2", Kind: "post", Author: "@AustinGriffith", URL: "https://x.com/AustinGriffith/status/2"},
			{ID: "c1", Kind: "cast", Author: "@dwr", URL: "https://farcaster.xyz/dwr/0x1"},
			{ID: "p3", Kind: "post", Author: "@spammer", URL: "https://x.com/spammer/status/3"},
			{ID: "a1", Kind: "article", URL: "https://blog.example.org/a", Title: "Stakes, in Danny Ryan's words", Linked: []istore.Linked{{URL: "https://blog.example.org/b", Profiles: []string{"https://x.com/etherealize_io"}}}},
			{ID: "p4", Kind: "post", Author: "@outside", URL: "https://x.com/outside/status/4"},
			{ID: "p5", Kind: "post", Author: "@waiting", URL: "https://x.com/waiting/status/5"},
		}
		b.Stories = []istore.Story{
			{ID: "s1", Headline: "Lido and Example pick a wallet", Items: []string{"p1", "p2", "a1"}, Research: &istore.Research{Trail: []istore.Read{{Link: "https://docs.example.org", Facts: 1, Profiles: []string{"https://farcaster.xyz/scaffold"}}}}},
			{ID: "s2", Headline: "Casts", Items: []string{"c1", "p3"}},
			{ID: "s3", Headline: "Not in the brief", Items: []string{"p4"}},
			{ID: "s4", Headline: "Queued", Items: []string{"p5"}, State: istore.StateQueued},
		}
		b.Order = []string{"s1", "s2"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTag("https://x.com/spammer", "", true); err != nil {
		t.Fatal(err)
	}
	// Another account of a handle the brief met on the other network,
	// which hides nothing, issue 389.
	if _, err := s.AddTag("https://farcaster.xyz/waiting", "", true); err != nil {
		t.Fatal(err)
	}
	// An X source whose name the lookup gave, and one never added.
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources,
			&istore.Source{ID: 1, Kind: istore.KindX, Address: "https://x.com/LidoFinance", State: istore.Active, Cursor: `{"user":"1","name":"Lido"}`},
			&istore.Source{ID: 2, Kind: istore.KindX, Address: "https://x.com/blogexample", State: istore.Suggested, Cursor: `{"user":"2","name":"Example"}`},
			&istore.Source{ID: 3, Kind: istore.KindX, Address: "https://x.com/dannyryan", State: istore.Active, Cursor: `{"user":"3","name":"Danny Ryan 🦇"}`})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	page, err := s.Tags()
	if err != nil {
		t.Fatal(err)
	}
	var met []string
	for _, r := range page.Suggested {
		met = append(met, r.Met+" "+r.Name+" "+r.Link)
	}
	want := []string{
		"Posted Austin Griffith https://x.com/austingriffith",
		"Mentioned VitalikButerin https://x.com/VitalikButerin",
		"Linked etherealize_io https://x.com/etherealize_io",
		"Linked scaffold https://farcaster.xyz/scaffold",
		"Named Lido https://x.com/LidoFinance",
		"Named Danny Ryan 🦇 https://x.com/dannyryan",
		"Posted dwr https://farcaster.xyz/dwr",
		"Posted waiting https://x.com/waiting",
	}
	if len(page.Tags) != 0 || !slices.Equal(met, want) {
		t.Fatalf("tags %+v, suggested\n%s\nwant\n%s", page.Tags, strings.Join(met, "\n"), strings.Join(want, "\n"))
	}
	austin, dan := page.Suggested[0], page.Suggested[6]
	if austin.X != "austingriffith" || austin.From != "Lido and Example pick a wallet" {
		t.Errorf("the first suggestion is %+v", austin)
	}
	if dan.Farcaster != "dwr" || dan.X != "" || dan.Link != "https://farcaster.xyz/dwr" {
		t.Errorf("the cast's author is %+v", dan)
	}
	// Checked, as the row's check sends it: the tag keeps the account's
	// own name the row shows, review finding 1.
	added, err := s.AddTag(austin.Link, austin.Name, false)
	if err != nil {
		t.Fatal(err)
	}
	page, _ = s.Tags()
	if len(page.Tags) != 1 || page.Tags[0].Name != "Austin Griffith" || !page.Tags[0].Free || page.Tags[0].Tagged != nil || len(page.Suggested) != 7 {
		t.Errorf("after the check: tags %+v, suggested %+v", page.Tags, page.Suggested)
	}
	if err := s.ForgetTag(added.ID); err != nil {
		t.Fatal(err)
	}
	if page, _ = s.Tags(); len(page.Tags) != 0 || len(page.Suggested) != 8 {
		t.Errorf("taken back: tags %+v, suggested %+v", page.Tags, page.Suggested)
	}
	// Every act on a tag is a line of the decision log, review finding
	// 7 of PR 361: the rejected one, the check with its name, the take
	// back.
	all, err := s.store.data.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	var acts []string
	for _, d := range all {
		if d.Act == istore.ActTag {
			acts = append(acts, fmt.Sprintf("%t>%t", d.Before != nil, d.After != nil))
		}
	}
	if got, want := strings.Join(acts, " "), "false>true false>true false>true true>false"; got != want {
		t.Errorf("the log's tag lines, before>after, are %q, want %q", got, want)
	}
}

// A profile link pasted in a draft's @ list gives the tag of its account,
// kept by then or not, in any writing, under one number: with the tag
// taken out of the draft again, a second paste was an error and the
// account could not go back in, report of 1 January 2027. One Tim removed
// comes back, and a link that names nobody is still refused.
func TestALinkPastedInADraftGivesTheTagKeptAlready(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
	first, err := s.TagAccount("https://x.com/RelayProtocol")
	if err != nil || first.ID == 0 || first.Handle != "RelayProtocol" {
		t.Fatalf("pasted first: %+v, %v", first, err)
	}
	if err := s.RemoveTag(first.ID, true); err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{"https://x.com/RelayProtocol", "https://x.com/RelayProtocol", "twitter.com/relayprotocol?s=21"} {
		if got, err := s.TagAccount(link); err != nil || got != first {
			t.Errorf("%s pasted again: %+v, %v, want %+v", link, got, err, first)
		}
	}
	page, err := s.Tags()
	if err != nil || len(page.Tags) != 1 {
		t.Errorf("tags %+v, %v, want the one", page.Tags, err)
	}
	if _, err := s.TagAccount("https://example.org/a"); !errors.Is(err, istore.ErrNotProfile) {
		t.Errorf("a link that names nobody: %v", err)
	}
}

// A tag a brief sent four days ago says when, and when it may be tagged
// again, which Today says at the tag: Tim saw DefiLlama red and not why,
// 27 December 2026. One tagged ten days ago is free and says no such day.
func TestATagSaysWhenItMayBeTaggedAgain(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
	now := s.store.data.Now()
	b, err := s.store.data.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{"https://x.com/DefiLlama", "https://x.com/aave"} {
		if _, err := s.AddTag(link, "", false); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		days int
		free bool
	}{{4, false}, {10, true}} {
		sent := now.AddDate(0, 0, -c.days)
		if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
			b.Step, b.SendAt, b.Sent = istore.StepSent, sent, &istore.Email{Tags: []string{"defillama"}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		page, err := s.Tags()
		if err != nil || len(page.Tags) != 2 {
			t.Fatalf("tags %+v, %v", page.Tags, err)
		}
		llama, aave := page.Tags[0], page.Tags[1]
		if llama.Free != c.free || llama.Tagged == nil || !llama.Tagged.Equal(sent) {
			t.Errorf("tagged %d days ago: %+v", c.days, llama)
		}
		if c.free && llama.Again != nil || !c.free && (llama.Again == nil || !llama.Again.Equal(brief.TagsAgain(s.store.data, sent))) {
			t.Errorf("tagged %d days ago, free again at %v", c.days, llama.Again)
		}
		if !aave.Free || aave.Tagged != nil || aave.Again != nil {
			t.Errorf("never tagged: %+v", aave)
		}
	}
}

// A list of profile links pasted adds each, as a list on Sources does.
// Undo then leaves what there was before: a tag the paste made goes, and
// one Tim had removed is removed again, with the name and the account he
// gave it, which forgetting it would have lost, as the review of pull
// request 463 found.
func TestAPasteOfProfilesAddsEachAndUndoLeavesWhatThereWas(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
	aave, err := s.AddTags("x.com/aave")
	if err != nil || aave.Added != 1 || len(aave.IDs) != 1 {
		t.Fatalf("one link gave %+v, %v", aave, err)
	}
	id := aave.IDs[0]
	for field, words := range map[string]string{"name": "Aave Labs", "farcaster": "aavefc"} {
		if _, err := s.EditTag(id, field, words); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RemoveTag(id, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTags("https://x.com/lido"); err != nil {
		t.Fatal(err)
	}

	got, err := s.AddTags("https://x.com/Aave;https://twitter.com/geth?s=21https://x.com/lido, https://x.com/home https://example.org/a")
	if err != nil {
		t.Fatal(err)
	}
	if got.Added != 2 || got.There != 1 || len(got.IDs) != 1 || !slices.Equal(got.Back, []int64{id}) {
		t.Errorf("the paste gave %+v", got)
	}
	if got.Left != "https://x.com/home https://example.org/a" || !strings.Contains(got.Why, "https://x.com/home: ") || !strings.Contains(got.Why, "https://example.org/a: ") {
		t.Errorf("left %q, why %q", got.Left, got.Why)
	}

	if err := s.ForgetTag(got.IDs[0]); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveTag(got.Back[0], true); err != nil {
		t.Fatal(err)
	}
	var kept []string
	s.store.data.Read(func(d *istore.Data) {
		for _, tag := range d.Tags {
			kept = append(kept, fmt.Sprintf("%s %s %s %t", tag.Name, tag.X, tag.Farcaster, tag.Never))
		}
	})
	if want := []string{"Aave Labs aave aavefc true", "lido lido  false"}; !slices.Equal(kept, want) {
		t.Errorf("after Undo the tags are %q, want %q", kept, want)
	}
}

// What names no account is refused with why, and a paste adds at most
// collect.MaxLinks.
func TestAPasteOfProfilesSaysWhyNothingWasAdded(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
	if _, err := s.AddTags("austin griffith"); !errors.Is(err, istore.ErrNotProfile) {
		t.Errorf("words gave %v", err)
	}
	var links []string
	for i := range collect.MaxLinks + 1 {
		links = append(links, fmt.Sprintf("https://x.com/account%d", i))
	}
	got, err := s.AddTags(strings.Join(links, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Added != collect.MaxLinks || got.Left != links[collect.MaxLinks] || got.Why != collect.TooMany(1) {
		t.Errorf("added %d, left %q, why %q", got.Added, got.Left, got.Why)
	}
	if _, err := s.AddTags(links[0]); !errors.Is(err, istore.ErrTagExists) {
		t.Errorf("an account tagged already gave %v", err)
	}
}

// What Tim types over a suggestion stays on it, and only its check adds
// it, as typed: Return added it too, and once under the name it was
// suggested with, issue 475 and his report of 24 December 2026. What a tag
// may not have is refused and changes nothing, two fields typed one after
// the other both stay, and Undo of the check gives the suggestion back as
// he typed it.
func TestWhatIsTypedOverASuggestionStaysAndOnlyItsCheckAddsIt(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
	b, err := s.store.data.OpenBrief(s.store.data.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
		b.Items = []istore.Item{{ID: "p1", Kind: "post", Author: "@AustinGriffith", Name: "austin", URL: "https://x.com/AustinGriffith/status/1"}}
		b.Stories = []istore.Story{{ID: "s1", Headline: "A wallet", Items: []string{"p1"}}}
		b.Order = []string{"s1"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTags("https://x.com/lido"); err != nil {
		t.Fatal(err)
	}
	shows := func(tags, suggested string) {
		t.Helper()
		page, err := s.Tags()
		if err != nil {
			t.Fatal(err)
		}
		said := func(rows []TagRow) string {
			var out []string
			for _, r := range rows {
				out = append(out, strings.Join([]string{r.Name, r.X, r.Farcaster}, "/"))
			}
			return strings.Join(out, " ")
		}
		if got, want := said(page.Tags)+" | "+said(page.Suggested), tags+" | "+suggested; got != want {
			t.Errorf("Tags shows %q, want %q", got, want)
		}
	}
	shows("lido/lido/", "austin/AustinGriffith/")
	link := "https://x.com/AustinGriffith"
	for name, typed := range map[string][2]string{
		"no handle X allows": {"x", "not a handle"},
		"another tag's":      {"x", "lido"},
		"no name":            {"name", " "},
		"no field":           {"never", "true"},
	} {
		if err := s.EditSuggested(link, "austin", typed[0], typed[1]); err == nil {
			t.Errorf("%s was kept", name)
		}
	}
	shows("lido/lido/", "austin/AustinGriffith/")
	for _, typed := range [][2]string{{"name", " Austin  Griffith "}, {"farcaster", "@Austin"}} {
		if err := s.EditSuggested(link, "austin", typed[0], typed[1]); err != nil {
			t.Fatal(err)
		}
	}
	shows("lido/lido/", "Austin Griffith/AustinGriffith/austin")
	added, err := s.AddTag(link, "Austin Griffith", false)
	if err != nil {
		t.Fatal(err)
	}
	shows("lido/lido/ Austin Griffith/AustinGriffith/austin", "")
	if err := s.ForgetTag(added.ID); err != nil {
		t.Fatal(err)
	}
	shows("lido/lido/", "Austin Griffith/AustinGriffith/austin")

	// The handle it came up with was wrong: once the right one is a tag,
	// the suggestion is answered, though its own account has no tag.
	if err := s.EditSuggested(link, "austin", "x", "griffith"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTag(link, "austin", false); err != nil {
		t.Fatal(err)
	}
	shows("lido/lido/ Austin Griffith/griffith/austin", "")
}
