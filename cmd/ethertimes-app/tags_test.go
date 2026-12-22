package main

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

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
	if _, err := s.EditTag(id, "Aave Labs", "aave", "aavefc"); err != nil {
		t.Fatal(err)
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

// A suggestion is added as typed over it with its pencil,
// one line in the log, or not at all: a handle or a name a
// tag may not have adds nothing. The window added it with the words it
// was suggested with and dropped what was typed, issue 475.
func TestASuggestionIsAddedAsTypedOrNotAtAll(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
	if _, err := s.AddTags("https://x.com/lido"); err != nil {
		t.Fatal(err)
	}
	const link = "https://x.com/austingriffith"
	for name, typed := range map[string][3]string{
		"no handle X allows": {"Austin", "not a handle", ""},
		"another tag's":      {"Austin", "lido", ""},
		"no name":            {" ", "austingriffith", ""},
	} {
		if _, err := s.AddTagAs(link, typed[0], typed[1], typed[2]); err == nil {
			t.Errorf("%s was added", name)
		}
	}
	got, err := s.AddTagAs(link, "Austin Griffith", "austingriffith", "austin")
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.Tags()
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, tag := range page.Tags {
		kept = append(kept, fmt.Sprintf("%s %s %s", tag.Name, tag.X, tag.Farcaster))
	}
	if want := []string{"lido lido ", "Austin Griffith austingriffith austin"}; !slices.Equal(kept, want) || got.ID != page.Tags[1].ID {
		t.Errorf("the tags are %q, want %q, and %+v came back", kept, want, got)
	}
	all, err := s.store.data.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || !strings.Contains(string(all[1].After), "Austin Griffith") {
		t.Errorf("the log holds %+v, want one line for each tag added", all)
	}
}
