package stories

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A draft tags nobody by itself, though it names a tag Tim keeps, as
// he chose on 21 December 2026, and the model never reads a tag: Tim's
// own words reach it with the name.
func TestADraftTagsNobodyAndTheModelReadsNames(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	if err := st.Update(func(d *store.Data) error {
		a, err := d.AddTag("https://x.com/austingriffith", false, now)
		if err != nil {
			return err
		}
		_, _, err = d.EditTag(a.ID, "Austin Griffith", "austingriffith", "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	var asked string
	m := &model{
		judge: func(string) string { return judgement("protocol", 4) },
		drafts: func(a Ask) string {
			asked = a.User
			var ds []map[string]string
			for i := range 4 {
				ds = append(ds, map[string]string{"headline": fmt.Sprintf("A wallet %d", i+1), "blurb": "Austin Griffith " + told(aBlurb, fmt.Sprint(i))})
			}
			b, _ := json.Marshal(map[string]any{"drafts": ds})
			return string(b)
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := runTaking(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	s := b.Stories[0]
	if len(s.Drafts) != 4 {
		t.Fatalf("%d drafts", len(s.Drafts))
	}
	for _, d := range s.Drafts {
		if !strings.HasPrefix(d.Blurb, "Austin Griffith ") || strings.Contains(d.Blurb+d.Headline, "@") {
			t.Errorf("draft %q: %q, want it to name and tag nobody", d.Headline, d.Blurb)
		}
	}
	mine := store.Draft{Headline: "My words", Blurb: "@austingriffith wrote this, as I typed it."}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		zero := 0
		b.Stories[0].HandEdit, b.Stories[0].EditOf, b.Stories[0].Mine = &mine, &zero, true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := e.Redraft(context.Background(), id, s.ID, "shorter"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(asked, "@austingriffith") || !strings.Contains(asked, "Austin Griffith wrote this") {
		t.Errorf("the model read a tag:\n%s", asked)
	}
}

// The first drafts read Tim's words with names too: the brief's words
// a first round reads as his style hold what he typed into a story,
// tag and all, review finding 8 of PR 361.
func TestTheFirstDraftsReadNamesInTimsWords(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	if err := st.Update(func(d *store.Data) error {
		a, err := d.AddTag("https://x.com/austingriffith", false, now)
		if err != nil {
			return err
		}
		_, _, err = d.EditTag(a.ID, "Austin Griffith", "austingriffith", "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	var asked []string
	m := &model{
		judge: func(string) string { return judgement("protocol", 4) },
		drafts: func(a Ask) string {
			asked = append(asked, a.User)
			b, _ := json.Marshal(map[string]any{"drafts": []map[string]string{{"headline": "A wallet", "blurb": told(aBlurb, "0")}}})
			return string(b)
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := runTaking(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	mine := store.Draft{Headline: "My words", Blurb: "@austingriffith wrote this, as I typed it."}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].Drafts, b.Stories[0].HandEdit = nil, &mine
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	asked = nil
	if _, err := runTaking(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(asked, "\n")
	if !strings.Contains(all, "Austin Griffith wrote this") || strings.Contains(all, "@austingriffith") {
		t.Errorf("the first drafts read %q", all)
	}
}
