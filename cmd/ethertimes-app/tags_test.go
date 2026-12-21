package main

import (
	"fmt"
	"strings"
	"testing"

	istore "ethertimes/internal/store"
)

// Tags lists the tags Tim keeps, and suggests the authors of the posts
// and casts of the stories in the brief, each once, none a tag has, a
// rejected one neither. A suggestion checked is a tag, and taken back
// is suggested again.
func TestTagsSuggestTheAuthorsOfTheBriefsPosts(t *testing.T) {
	s := &EtherTimes{store: memoryStore()}
	now := s.store.data.Now()
	b, err := s.store.data.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
		b.Items = []istore.Item{
			{ID: "p1", Kind: "post", Author: "@austingriffith", URL: "https://x.com/austingriffith/status/1"},
			{ID: "p2", Kind: "post", Author: "@AustinGriffith", URL: "https://x.com/AustinGriffith/status/2"},
			{ID: "c1", Kind: "cast", Author: "@dwr", URL: "https://farcaster.xyz/dwr/0x1"},
			{ID: "p3", Kind: "post", Author: "@spammer", URL: "https://x.com/spammer/status/3"},
			{ID: "a1", Kind: "article", URL: "https://blog.example.org/a"},
			{ID: "p4", Kind: "post", Author: "@outside", URL: "https://x.com/outside/status/4"},
		}
		b.Stories = []istore.Story{
			{ID: "s1", Headline: "A wallet", Items: []string{"p1", "p2", "a1"}},
			{ID: "s2", Headline: "Casts", Items: []string{"c1", "p3"}},
			{ID: "s3", Headline: "Not in the brief", Items: []string{"p4"}},
		}
		b.Order = []string{"s1", "s2"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTag("https://x.com/spammer", true); err != nil {
		t.Fatal(err)
	}
	page, err := s.Tags()
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Tags) != 0 || len(page.Suggested) != 2 {
		t.Fatalf("tags %+v, suggested %+v", page.Tags, page.Suggested)
	}
	austin, dan := page.Suggested[0], page.Suggested[1]
	if austin.X != "austingriffith" || austin.Name != "austingriffith" || austin.From != "A wallet" || austin.Link != "https://x.com/austingriffith" {
		t.Errorf("the first suggestion is %+v", austin)
	}
	if dan.Farcaster != "dwr" || dan.X != "" || dan.Link != "https://farcaster.xyz/dwr" {
		t.Errorf("the cast's author is %+v", dan)
	}
	added, err := s.AddTag(austin.Link, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EditTag(added.ID, "Austin Griffith", "austingriffith", ""); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Tags()
	if len(page.Tags) != 1 || page.Tags[0].Name != "Austin Griffith" || !page.Tags[0].Free || page.Tags[0].Tagged != nil || len(page.Suggested) != 1 {
		t.Errorf("after the check: tags %+v, suggested %+v", page.Tags, page.Suggested)
	}
	if err := s.ForgetTag(added.ID); err != nil {
		t.Fatal(err)
	}
	if page, _ = s.Tags(); len(page.Tags) != 0 || len(page.Suggested) != 2 {
		t.Errorf("taken back: tags %+v, suggested %+v", page.Tags, page.Suggested)
	}
	// Every act on a tag is a line of the decision log, review finding
	// 7 of PR 361: the rejected one, the check, the name, the take back.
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
	if got, want := strings.Join(acts, " "), "false>true false>true true>true true>false"; got != want {
		t.Errorf("the log's tag lines, before>after, are %q, want %q", got, want)
	}
}
