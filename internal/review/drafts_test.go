package review

import (
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// drafted is a story of the brief with two rounds of two drafts, the
// first shown.
func drafted(id string) store.Story {
	s := picked(id, "protocol")
	s.Drafts = []store.Draft{
		{Headline: "One", Blurb: "The first draft of the first round."},
		{Headline: "Two", Blurb: "The second draft of the first round."},
		{Headline: "Three", Blurb: "The first draft of a redraft.", Round: 1, Asked: "shorter"},
		{Headline: "Four", Blurb: "The second draft of a redraft.", Round: 1, Asked: "shorter"},
	}
	return s
}

func chosen(t *testing.T, r *Review, brief, id string) string {
	t.Helper()
	b, err := r.Store.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	s, err := story(&b, id)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.Chosen()
	return d.Headline
}

// Each act on the drafts puts its wording into the brief, is a line of
// the log, and Z takes it back: picking a draft, V for the next, Tim's
// own wording as typed, and showing a redraft's round.
func TestEveryActOnTheDraftsIsUndone(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("a"))
	steps := []struct {
		name, act, want string
		do              func() error
	}{
		{"pick", store.ActVariant, "Two", func() error { return r.Pick(brief, "a", 1) }},
		{"next", store.ActVariant, "One", func() error { return r.Next(brief, "a") }},
		{"own wording", store.ActHandEdit, "Mine", func() error {
			if err := r.Edit(brief, "a", "Mi", "As"); err != nil {
				return err
			}
			if err := r.Edit(brief, "a", " Mine ", "As I\ntyped it."); err != nil {
				return err
			}
			return r.EditDone(brief, "a")
		}},
		// Tim's own wording stays in through a redraft, see Redrafted.
		{"redraft", store.ActRedraft, "Mine", func() error { return r.Redrafted(brief, "a", 1, "shorter") }},
		{"pick from the redraft", store.ActVariant, "Three", func() error { return r.Pick(brief, "a", 2) }},
	}
	for _, s := range steps {
		was := chosen(t, r, brief, "a")
		if err := s.do(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if got := chosen(t, r, brief, "a"); got != s.want {
			t.Errorf("%s: %q goes in, want %q", s.name, got, s.want)
		}
		all := acts(t, r)
		if last := all[len(all)-1]; last.Act != s.act || last.Story != "a" {
			t.Errorf("%s: logged %+v", s.name, last)
		}
		if ok, err := r.Undo(brief); !ok || err != nil {
			t.Fatalf("%s: undo %v %v", s.name, ok, err)
		}
		if got := chosen(t, r, brief, "a"); got != was {
			t.Errorf("%s: undone, %q goes in, want %q", s.name, got, was)
		}
		if ok, err := r.Redo(brief); !ok || err != nil {
			t.Fatalf("%s: redo %v %v", s.name, ok, err)
		}
		if got := chosen(t, r, brief, "a"); got != s.want {
			t.Errorf("%s: redone, %q goes in, want %q", s.name, got, s.want)
		}
	}
	all := acts(t, r)
	var redraft store.Decision
	for _, d := range all {
		if d.Act == store.ActRedraft {
			redraft = d
		}
	}
	// The hand edit's line keeps the model's draft it took the place of.
	for _, d := range all {
		if d.Act == store.ActHandEdit && d.Story == "a" && !strings.Contains(string(d.Proposed), `"draft":{"headline":"One"`) {
			t.Errorf("the hand edit does not say what it replaced: %s", d.Proposed)
		}
	}
	if redraft.Note != "shorter" {
		t.Errorf("the redraft's line does not say what Tim asked: %+v", redraft)
	}
	st, _ := r.Story(brief, "a")
	if len(st.Cards) != 3 || st.Cards[0].N != -1 || st.Cards[0].Headline != "Mine" || st.Cards[0].Blurb != "As I typed it." || st.Cards[1].N != 2 || !st.Cards[1].Picked {
		t.Errorf("cards %+v, want Tim's own first, then the redraft's round with its first picked", st.Cards)
	}
	if st.Asked != "shorter" || st.Headline != "Three" {
		t.Errorf("story %+v", st.Row)
	}
}

// The brief's title and opening line as Tim typed them go out in place of
// its own, and Z takes them back.
func TestTheTitleAsTyped(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("a"))
	p, err := r.Preview(brief)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p.Title, "The Ether Times #1 · ") || !strings.HasSuffix(p.Title, ": One") {
		t.Errorf("title %q", p.Title)
	}
	if err := r.Retitle(brief, "My title", "My opening."); err != nil {
		t.Fatal(err)
	}
	if err := r.EditDone(brief, ""); err != nil {
		t.Fatal(err)
	}
	p, _ = r.Preview(brief)
	if p.Title != "My title" || p.Opening != "My opening." || !strings.Contains(p.HTML, "My opening.") {
		t.Errorf("preview %+v", p)
	}
	if ok, err := r.Undo(brief); !ok || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	if p, _ = r.Preview(brief); p.TitleTyped != "" || p.OpeningTyped != "" {
		t.Errorf("undone %+v", p)
	}
}

// The note on the brief as a whole is kept and logged like a story's.
func TestANoteOnTheBrief(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("a"))
	if err := r.Note(brief, "", "A slow day."); err != nil {
		t.Fatal(err)
	}
	if err := r.NoteDone(brief, ""); err != nil {
		t.Fatal(err)
	}
	b, _ := r.Store.Brief(brief)
	all := acts(t, r)
	if b.Note != "A slow day." || all[len(all)-1].Act != store.ActNote || all[len(all)-1].Story != "" {
		t.Errorf("note %q, logged %+v", b.Note, all[len(all)-1])
	}
}
