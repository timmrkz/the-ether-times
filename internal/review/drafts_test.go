package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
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
// the log, and Z takes it back: picking a draft, picking another, Tim's
// own wording as typed, and showing a redraft's round.
func TestEveryActOnTheDraftsIsUndone(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("a"))
	steps := []struct {
		name, act, want string
		do              func() error
	}{
		{"pick", store.ActVariant, "Two", func() error { return r.Pick(brief, "a", 1, 1) }},
		{"another", store.ActVariant, "One", func() error { return r.Pick(brief, "a", 0, 0) }},
		{"own wording", store.ActHandEdit, "Mine", func() error {
			if err := r.Edit(brief, "a", 0, "Mi", "As"); err != nil {
				return err
			}
			if err := r.Edit(brief, "a", 0, " Mine\n", " As  I\r\n\n\n typed it.\n"); err != nil {
				return err
			}
			return r.EditDone(brief, "a")
		}},
		// Tim's own wording stays in through a redraft, see Redrafted.
		{"redraft", store.ActRedraft, "Mine", func() error { return r.Redrafted(brief, "a", 1, "shorter") }},
		{"pick from the redraft", store.ActVariant, "Three", func() error { return r.Pick(brief, "a", 2, 2) }},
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
		if ok, err := r.Undo(brief); !ok.Did() || err != nil {
			t.Fatalf("%s: undo %v %v", s.name, ok, err)
		}
		if got := chosen(t, r, brief, "a"); got != was {
			t.Errorf("%s: undone, %q goes in, want %q", s.name, got, was)
		}
		if ok, err := r.Redo(brief); !ok.Did() || err != nil {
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
	if len(st.Cards) != 3 || st.Cards[0].N != -1 || st.Cards[0].Headline != "Mine" || st.Cards[0].Blurb != "As I\n\ntyped it." || st.Cards[1].N != 2 || !st.Cards[1].Picked {
		t.Errorf("cards %+v, want Tim's own first, then the redraft's round with its first picked", st.Cards)
	}
	if st.Cards[1].Asked != "shorter" || st.Headline != "Three" {
		t.Errorf("story %+v", st.Row)
	}
}

// The drafts the app writes of a story that moved on show, and Z brings the
// ones before back. What Tim chose or was done with while they were written
// stays as he left it, and the log has no line of it.
func TestTheAppsNewDraftsLeaveWhatTimChose(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		meanwhile func(s *store.Story)
		want      string
	}{
		"nothing meanwhile": {func(*store.Story) {}, "Three"},
		"done":              {func(s *store.Story) { s.State, s.Done = store.StateAccept, true }, "One"},
		"another picked":    {func(s *store.Story) { s.Picked = 1 }, "Two"},
		"typed into":        {func(s *store.Story) { s.Mine, s.HandEdit = true, &store.Draft{Headline: "Mine", Blurb: "Mine."} }, "Mine"},
	} {
		s := drafted("a")
		c.meanwhile(&s)
		r, brief := briefOf(t, s)
		was := chosen(t, r, brief, "a")
		if err := r.CaughtUp(brief, "a", 1); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := chosen(t, r, brief, "a"); got != c.want {
			t.Errorf("%s: %q goes in, want %q", name, got, c.want)
		}
		logged := slices.ContainsFunc(acts(t, r), func(d store.Decision) bool { return d.Act == store.ActAutoRedraft })
		if logged != (was != c.want) {
			t.Errorf("%s: the new drafts are a line of the log: %v", name, logged)
		}
		if !logged {
			continue
		}
		if ok, err := r.Undo(brief); !ok.Did() || err != nil || chosen(t, r, brief, "a") != was {
			t.Errorf("%s: Z leaves %q, %v, want %q back", name, chosen(t, r, brief, "a"), err, was)
		}
	}
}

// The brief's title as Tim typed it goes out as the subject in place of
// its own, and Z takes it back.
func TestTheTitleAsTyped(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("a"))
	p, err := r.Preview(brief)
	if err != nil {
		t.Fatal(err)
	}
	// The subject is the day's brief, by Settings.
	if p.Title != "Thursday's brief · No. 1 · 10 December" {
		t.Errorf("title %q", p.Title)
	}
	if err := r.Retitle(brief, "My title"); err != nil {
		t.Fatal(err)
	}
	if err := r.EditDone(brief, ""); err != nil {
		t.Fatal(err)
	}
	p, _ = r.Preview(brief)
	if p.Title != "My title" {
		t.Errorf("preview %+v", p)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	if p, _ = r.Preview(brief); p.TitleTyped != "" {
		t.Errorf("undone %+v", p)
	}
}

// Tim's words typed into a draft take that draft's card, and no card is
// added: the card switches between his words and the model's, and only
// what it shows goes in. Z takes his words and where they stood back.
func TestYourWordsTakeTheCardTheyWereTypedInto(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("a"))
	if err := r.Pick(brief, "a", 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := r.Edit(brief, "a", 1, "Mine", "As I typed it."); err != nil {
		t.Fatal(err)
	}
	if err := r.EditDone(brief, "a"); err != nil {
		t.Fatal(err)
	}
	cards := func() []Card {
		t.Helper()
		st, err := r.Story(brief, "a")
		if err != nil {
			t.Fatal(err)
		}
		return st.Cards
	}
	c := cards()
	if len(c) != 2 || c[0].N != 0 || c[0].Edited || c[1].N != -1 || c[1].At != 1 || !c[1].Edited || !c[1].Picked || c[1].Headline != "Mine" {
		t.Fatalf("cards %+v, want the first draft, then yours in the second's place, picked", c)
	}
	// The switch to the model's words puts them in, on the same card.
	if err := r.Pick(brief, "a", 1, 1); err != nil {
		t.Fatal(err)
	}
	c = cards()
	if len(c) != 2 || c[1].N != 1 || c[1].At != 1 || !c[1].Edited || !c[1].Picked || c[1].Headline != "Two" || chosen(t, r, brief, "a") != "Two" {
		t.Errorf("switched to the original, cards %+v", c)
	}
	// Another draft picked, the card shows his words again, not picked.
	if err := r.Pick(brief, "a", 0, 0); err != nil {
		t.Fatal(err)
	}
	if c = cards(); c[1].N != -1 || c[1].Picked || !c[0].Picked {
		t.Errorf("another draft picked, cards %+v", c)
	}
	for range 3 {
		if ok, err := r.Undo(brief); !ok.Did() || err != nil {
			t.Fatalf("undo %v %v", ok, err)
		}
	}
	if c = cards(); len(c) != 2 || c[1].N != 1 || c[1].Edited || !c[1].Picked {
		t.Errorf("undone, cards %+v, want the two drafts and no words of his", c)
	}
}

// Tim's card stays where it stood through a redraft, with his words and
// the switch to the model's Original, and the new round fills the other
// places: three cards of three, never four, as he asked on 12 December
// 2026. A card of the new round typed into later keeps the count too.
// Z takes it all back to his card in the first round.
func TestYourCardStaysThroughARedraft(t *testing.T) {
	t.Parallel()
	s := picked("a", "protocol")
	s.Drafts = []store.Draft{
		{Headline: "One", Blurb: "The first draft of the first round."},
		{Headline: "Two", Blurb: "The second draft of the first round."},
		{Headline: "Three", Blurb: "The third draft of the first round."},
		// A redraft carries the draft under Tim's card into its round, at
		// its place, see stories.Redraft.
		{Headline: "Four", Blurb: "The first draft of a redraft.", Round: 1, Asked: "simpler"},
		{Headline: "Two", Blurb: "The second draft of the first round.", Round: 1, Asked: "simpler", Kept: true},
		{Headline: "Five", Blurb: "The second draft of a redraft.", Round: 1, Asked: "simpler"},
	}
	r, brief := briefOf(t, s)
	cards := func() string {
		t.Helper()
		st, err := r.Story(brief, "a")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range st.Cards {
			w := fmt.Sprintf("%d:%d:%s", c.N, c.At, c.Headline)
			if c.Edited {
				w += " edited"
			}
			if c.Picked {
				w += " picked"
			}
			out = append(out, w)
		}
		return strings.Join(out, ", ")
	}
	edit := func(at int, words string) {
		t.Helper()
		if err := r.Edit(brief, "a", at, words, "As I typed it."); err != nil {
			t.Fatal(err)
		}
		if err := r.EditDone(brief, "a"); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Pick(brief, "a", 1, 1); err != nil {
		t.Fatal(err)
	}
	edit(1, "Mine")
	if err := r.Redrafted(brief, "a", 1, "simpler"); err != nil {
		t.Fatal(err)
	}
	if got, want := cards(), "3:3:Four, -1:4:Mine edited picked, 5:5:Five"; got != want {
		t.Fatalf("after the redraft, cards %s, want %s", got, want)
	}
	if chosen(t, r, brief, "a") != "Mine" {
		t.Errorf("the redraft put the model's words in place of his")
	}
	// The switch puts the model's Original in, on the same card.
	if err := r.Pick(brief, "a", 4, 4); err != nil {
		t.Fatal(err)
	}
	if got, want := cards(), "3:3:Four, 4:4:Two edited picked, 5:5:Five"; got != want {
		t.Errorf("switched to the original, cards %s, want %s", got, want)
	}
	// Typed into another card of the new round, his words stand there
	// too and the story still has three cards: the card he typed into
	// before keeps his words, as he asked on 21 December 2026.
	if err := r.Pick(brief, "a", 5, 5); err != nil {
		t.Fatal(err)
	}
	if got, want := cards(), "3:3:Four, -1:4:Mine edited, 5:5:Five picked"; got != want {
		t.Errorf("picked another card, cards %s, want %s", got, want)
	}
	edit(5, "Again")
	if got, want := cards(), "3:3:Four, -1:4:Mine edited, -1:5:Again edited picked"; got != want {
		t.Errorf("typed into a new card, cards %s, want %s", got, want)
	}
	for range 4 {
		if ok, err := r.Undo(brief); !ok.Did() || err != nil {
			t.Fatalf("undo %v %v", ok, err)
		}
	}
	if got, want := cards(), "0:0:One, -1:1:Mine edited picked, 2:2:Three"; got != want {
		t.Errorf("the redraft undone, cards %s, want %s", got, want)
	}
	if ok, err := r.Redo(brief); !ok.Did() || err != nil {
		t.Fatalf("redo %v %v", ok, err)
	}
	if got, want := cards(), "3:3:Four, -1:4:Mine edited picked, 5:5:Five"; got != want {
		t.Errorf("the redraft redone, cards %s, want %s", got, want)
	}
}

// Every card Tim typed into keeps his words, whichever he picks or types
// into after, and a redraft carries each of them, as he asked on 21
// December 2026: "Nothing should go back unless I say so." Z takes back
// each act in turn.
func TestEveryCardKeepsHisWords(t *testing.T) {
	t.Parallel()
	s := picked("a", "protocol")
	s.Drafts = []store.Draft{
		{Headline: "One", Blurb: "The first draft."},
		{Headline: "Two", Blurb: "The second draft."},
		{Headline: "Three", Blurb: "The third draft."},
		// A redraft carries each draft under a card of his into its
		// round, at its place, see stories.Redraft.
		{Headline: "One", Blurb: "The first draft.", Round: 1, Asked: "simpler", Kept: true},
		{Headline: "Four", Blurb: "A draft of the redraft.", Round: 1, Asked: "simpler"},
		{Headline: "Three", Blurb: "The third draft.", Round: 1, Asked: "simpler", Kept: true},
	}
	r, brief := briefOf(t, s)
	cards := func() string {
		t.Helper()
		st, err := r.Story(brief, "a")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range st.Cards {
			w := fmt.Sprintf("%d:%d:%s", c.N, c.At, c.Headline)
			if c.Picked {
				w += " picked"
			}
			out = append(out, w)
		}
		return strings.Join(out, ", ")
	}
	edit := func(n int, words string) {
		t.Helper()
		if err := r.Pick(brief, "a", n, n); err != nil {
			t.Fatal(err)
		}
		if err := r.Edit(brief, "a", n, words, "As I typed it."); err != nil {
			t.Fatal(err)
		}
		if err := r.EditDone(brief, "a"); err != nil {
			t.Fatal(err)
		}
	}
	edit(0, "Mine")
	edit(2, "Also mine")
	if got, want := cards(), "-1:0:Mine, 1:1:Two, -1:2:Also mine picked"; got != want {
		t.Fatalf("typed into two cards, cards %s, want %s", got, want)
	}
	// Picking his first card again, or a draft he never typed into,
	// leaves his words on both.
	if err := r.Pick(brief, "a", -1, 0); err != nil {
		t.Fatal(err)
	}
	if got, want := cards(), "-1:0:Mine picked, 1:1:Two, -1:2:Also mine"; got != want {
		t.Errorf("picked his first card, cards %s, want %s", got, want)
	}
	if chosen(t, r, brief, "a") != "Mine" {
		t.Errorf("his first card picked put %q in", chosen(t, r, brief, "a"))
	}
	if err := r.Pick(brief, "a", 1, 1); err != nil {
		t.Fatal(err)
	}
	if got, want := cards(), "-1:0:Mine, 1:1:Two picked, -1:2:Also mine"; got != want {
		t.Errorf("picked a draft of the model's, cards %s, want %s", got, want)
	}
	if err := r.Redrafted(brief, "a", 1, "simpler"); err != nil {
		t.Fatal(err)
	}
	if got, want := cards(), "-1:3:Mine, 4:4:Four picked, -1:5:Also mine"; got != want {
		t.Errorf("after a redraft, cards %s, want %s", got, want)
	}
	// Z takes back the redraft, the picks, then the second card's words,
	// and the first card keeps its own.
	for range 4 {
		if ok, err := r.Undo(brief); !ok.Did() || err != nil {
			t.Fatalf("undo %v %v", ok, err)
		}
	}
	if got, want := cards(), "-1:0:Mine, 1:1:Two, 2:2:Three picked"; got != want {
		t.Errorf("undone to the first card typed into, cards %s, want %s", got, want)
	}
}

// Words kept only once the drafts of a redraft landed, typed as they
// did, stand on a card of their own as those kept before do, and take no
// draft's place, issue 498. The log keeps the draft they were typed over.
func TestWordsTypedAsDraftsLandStayOnTheirCard(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("a"))
	if err := errors.Join(
		r.Redrafted(brief, "a", 1, ""),
		r.Edit(brief, "a", 0, "Mine", "As I typed it."),
		r.Edit(brief, "a", 0, "Mine all", "As I typed it."),
		r.EditDone(brief, "a"),
	); err != nil {
		t.Fatal(err)
	}
	if got, want := told(t, r, brief), "-1:-2:Mine all picked, 2:2:Three, 3:3:Four"; got != want {
		t.Errorf("cards %s, want %s", got, want)
	}
	all := acts(t, r)
	if d := all[len(all)-1]; d.Act != store.ActHandEdit || !strings.Contains(string(d.Proposed), `"draft":{"headline":"One"`) {
		t.Errorf("logged %s over %s, want a hand edit over One", d.Act, d.Proposed)
	}
}

// Words typed into the email as new drafts landed under the caret stand on
// a card of their own too, issue 510, first typed before the landing or
// after it. A tag nobody typed into stays a tag of the draft they were
// typed over, which the log names, and Z brings back the drafts as they
// landed.
func TestWordsTypedInTheEmailAsDraftsLandStayOnTheirCard(t *testing.T) {
	t.Parallel()
	for _, before := range []bool{false, true} {
		s := drafted("a")
		s.Drafts[0].Blurb = "@dwr ships it. @dwr is glad."
		r, brief := briefOf(t, s)
		if err := r.Store.Update(func(d *store.Data) error {
			_, err := d.AddNamedTag("farcaster.xyz/dwr", "Dan Romero", false, r.Store.Now())
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if err := r.TakeIn(brief, "a"); err != nil {
			t.Fatal(err)
		}
		p, err := r.Preview(brief)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Fields) != 1 || p.Fields[0].Draft != 0 {
			t.Fatalf("the fields are %+v, want one on draft 0", p.Fields)
		}
		shown := thebrief.Words{Headline: "One", Blurb: "@dwr ships it. Dan Romero is glad."}
		keep := func(headline string) error {
			was := shown
			shown.Headline = headline
			return r.EditEmail(brief, "a", p.Fields[0].Draft, was, shown)
		}
		if before {
			err = keep("One m")
		}
		if err := errors.Join(err, r.Redrafted(brief, "a", 1, ""), keep("One mi"), keep("One mine"), r.EditDone(brief, "a")); err != nil {
			t.Fatal(err)
		}
		if got, want := told(t, r, brief), "-1:-2:One mine picked, 2:2:Three, 3:3:Four"; got != want {
			t.Errorf("typed before the landing %v, cards %s, want %s", before, got, want)
		}
		if d, _ := new(stored(t, r, brief, "a")).Chosen(); d.Blurb != s.Drafts[0].Blurb {
			t.Errorf("typed before the landing %v, the blurb reads %q, want %q", before, d.Blurb, s.Drafts[0].Blurb)
		}
		all := acts(t, r)
		if d := all[len(all)-1]; d.Act != store.ActHandEdit || !strings.Contains(string(d.Proposed), `"draft":{"headline":"One"`) {
			t.Errorf("typed before the landing %v, logged %s over %s, want a hand edit over One", before, d.Act, d.Proposed)
		}
		if p, err = r.Preview(brief); err != nil || len(p.Fields) != 1 || p.Fields[0].Draft != 0 || p.Fields[0].Headline != "One mine" {
			t.Errorf("read again, the fields are %+v, %v, want his words on draft 0", p.Fields, err)
		}
		if before {
			continue
		}
		if _, err := r.Undo(brief); err != nil {
			t.Fatal(err)
		}
		if got, want := told(t, r, brief), "2:2:Three picked, 3:3:Four"; got != want {
			t.Errorf("after Z, cards %s, want %s", got, want)
		}
	}
}

// Words typed over the Original of a card he had edited, first kept once a
// redraft landed that carried the card into its round, take that card and
// make none beside it, from the card and from the email alike.
func TestWordsTypedOverTheOriginalAsDraftsLandTakeItsCard(t *testing.T) {
	t.Parallel()
	for from, keep := range map[string]func(r *Review, brief string) error{
		"the card": func(r *Review, brief string) error { return r.Edit(brief, "a", 1, "Two typed", "The second.") },
		"the email": func(r *Review, brief string) error {
			return r.EditEmail(brief, "a", 1, thebrief.Words{Headline: "Two", Blurb: "The second."}, thebrief.Words{Headline: "Two typed", Blurb: "The second."})
		},
	} {
		s := picked("a", "protocol")
		s.Drafts = []store.Draft{
			{Headline: "One", Blurb: "The first."},
			{Headline: "Two", Blurb: "The second."},
			{Headline: "Three", Blurb: "A new one.", Round: 1},
			{Headline: "Two", Blurb: "The second.", Round: 1, Kept: true},
		}
		r, brief := briefOf(t, s)
		if err := errors.Join(
			r.Edit(brief, "a", 1, "Mine", "As I typed it."),
			r.EditDone(brief, "a"),
			r.Pick(brief, "a", 1, 1),
		); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(r.Redrafted(brief, "a", 1, ""), keep(r, brief), r.EditDone(brief, "a")); err != nil {
			t.Fatal(err)
		}
		if got, want := told(t, r, brief), "2:2:Three, -1:3:Two typed edited picked"; got != want {
			t.Errorf("typed into %s, cards %s, want %s", from, got, want)
		}
	}
}

// A redraft while Tim's card shows the model's Original keeps that card
// the one picked: the one he chose stays as it is.
func TestARedraftKeepsTheOriginalPicked(t *testing.T) {
	t.Parallel()
	s := picked("a", "protocol")
	s.Drafts = []store.Draft{
		{Headline: "One", Blurb: "The first draft of the first round."},
		{Headline: "Two", Blurb: "The second draft of the first round."},
		{Headline: "Three", Blurb: "The first draft of a redraft.", Round: 1},
		{Headline: "Two", Blurb: "The second draft of the first round.", Round: 1, Kept: true},
	}
	r, brief := briefOf(t, s)
	if err := r.Pick(brief, "a", 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := r.Edit(brief, "a", 1, "Mine", "As I typed it."); err != nil {
		t.Fatal(err)
	}
	if err := r.EditDone(brief, "a"); err != nil {
		t.Fatal(err)
	}
	if err := r.Pick(brief, "a", 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := r.Redrafted(brief, "a", 1, ""); err != nil {
		t.Fatal(err)
	}
	st, err := r.Story(brief, "a")
	if err != nil {
		t.Fatal(err)
	}
	if c := st.Cards; len(c) != 2 || c[0].Picked || c[1].N != 3 || !c[1].Edited || !c[1].Picked {
		t.Errorf("cards %+v, want the new draft, then the Original under his card, picked", c)
	}
}

// A click in the preview opens only a link the email has, on the web.
func TestOnlyTheEmailsOwnLinksOpen(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("a"))
	p, err := r.Preview(brief)
	if err != nil {
		t.Fatal(err)
	}
	at := strings.Index(p.HTML, `href="`)
	if at < 0 {
		t.Fatalf("the email has no link: %s", p.HTML)
	}
	link := p.HTML[at+len(`href="`):]
	link = link[:strings.IndexByte(link, '"')]
	if got, err := r.EmailLink(brief, link); err != nil || got != link {
		t.Errorf("the email's own link %q gave %q, %v", link, got, err)
	}
	for _, other := range []string{"https://elsewhere.example/", "file:///etc/passwd", "javascript:alert(1)", ""} {
		if _, err := r.EmailLink(brief, other); err == nil {
			t.Errorf("%q would open", other)
		}
	}
}

// After the send time, a brief by Settings goes out the next day and
// says that day, and sent now it says today: the box that asks first
// names the subject of each, as Tim saw another day over a Send now on
// 11 December.
func TestThePreviewNamesTheSubjectSentNow(t *testing.T) {
	t.Parallel()
	friday := time.Date(2026, 12, 11, 19, 48, 0, 0, store.Berlin)
	r, brief := briefAt(t, friday, drafted("a"))
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Window.To = friday.Add(-5 * time.Minute)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// A subject with the day in it, as Tim's was, since the lead
	// headline alone reads the same on either day.
	if err := r.Store.Update(func(d *store.Data) error {
		return d.SetSetting("subject", json.RawMessage(`"The Ether Times · {day}"`), friday)
	}); err != nil {
		t.Fatal(err)
	}
	p, err := r.Preview(brief)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Title, "12 December") || !strings.Contains(p.TitleNow, "11 December") {
		t.Errorf("subjects %q by Settings and %q now, want 12 and 11 December", p.Title, p.TitleNow)
	}
	if p.Version == p.VersionNow {
		t.Error("the email sent now has the version of the one of the next day")
	}
}

// A brief that went out shows the email as it went, whatever Settings
// says since, as the review of 11 December 2026 found it drew the email
// again from today's Settings.
func TestASentBriefShowsTheEmailAsItWent(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("a"))
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Step, b.Sent = store.StepSent, &store.Email{Subject: "As it went", HTML: "<p>As it went</p>"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := r.Store.Update(func(d *store.Data) error {
		return errors.Join(d.SetSetting("masthead", json.RawMessage(`"Another name"`), now), d.SetSetting(store.PublishGhost, json.RawMessage("true"), now))
	}); err != nil {
		t.Fatal(err)
	}
	p, err := r.Preview(brief)
	if err != nil || p.Title != "As it went" || p.HTML != "<p>As it went</p>" || len(p.Findings) != 0 || p.NoEmail {
		t.Errorf("the sent brief's preview %q, %q, %d findings, no email %v, err %v", p.Title, p.HTML, len(p.Findings), p.NoEmail, err)
	}
	// One that went out on the social networks alone says so, whatever
	// Settings switches on since.
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error { b.Sent.NoEmail = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if p, err := r.Preview(brief); err != nil || !p.NoEmail || !p.Places.Ghost {
		t.Errorf("a brief posted alone previews with no email %v, Ghost on %v, err %v", p.NoEmail, p.Places.Ghost, err)
	}
}

// The pane says which links of Tim's note could not be read for the
// drafts it shows, and an earlier round, brought back by Z, says its
// own, here none.
func TestThePaneSaysWhichLinksOfTheNoteWereNotRead(t *testing.T) {
	t.Parallel()
	s := picked("a", "protocol")
	s.Drafts = []store.Draft{
		{Headline: "One", Blurb: "The first round."},
		{Headline: "Two", Blurb: "A redraft.", Round: 1, Asked: "see https://a.example/x", Unread: "https://a.example/x: it answers 404\nhttps://b.example/y: only the first 4 links of a note are read"},
	}
	s.Round = 1
	r, brief := briefOf(t, s)
	st, err := r.Story(brief, "a")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://a.example/x: it answers 404", "https://b.example/y: only the first 4 links of a note are read"}; !slices.Equal(st.Unread, want) {
		t.Errorf("unread %q, want %q", st.Unread, want)
	}
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error { b.Stories[0].Round = 0; return nil }); err != nil {
		t.Fatal(err)
	}
	if st, _ := r.Story(brief, "a"); st.Unread == nil || len(st.Unread) != 0 {
		t.Errorf("the first round says %q", st.Unread)
	}
}

// told is the cards of story a as its pane shows them, each by what picks
// it, the draft it stands on and its headline.
func told(t *testing.T, r *Review, brief string) string {
	t.Helper()
	st, err := r.Story(brief, "a")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range st.Cards {
		w := fmt.Sprintf("%d:%d:%s", c.N, c.At, c.Headline)
		if c.Edited {
			w += " edited"
		}
		if c.Was != nil {
			w += " from " + c.Was.Headline
		}
		if c.Picked {
			w += " picked"
		}
		out = append(out, w)
	}
	return strings.Join(out, ", ")
}

// fourDrafts is story a with four drafts of one round, Tim's words on the
// second and the third, the second in the brief.
func fourDrafts(t *testing.T) (*Review, string) {
	t.Helper()
	s := picked("a", "protocol")
	s.Drafts = []store.Draft{{Headline: "One", Blurb: "The first."}, {Headline: "Two", Blurb: "The second."}, {Headline: "Three", Blurb: "The third."}, {Headline: "Four", Blurb: "The fourth."}}
	r, brief := briefOf(t, s)
	for _, w := range []struct {
		n    int
		mine string
	}{{2, "My third"}, {1, "My second"}} {
		if err := r.Pick(brief, "a", w.n, w.n); err != nil {
			t.Fatal(err)
		}
		if err := r.Edit(brief, "a", w.n, w.mine, "Words of his own."); err != nil {
			t.Fatal(err)
		}
		if err := r.EditDone(brief, "a"); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := told(t, r, brief), "0:0:One, -1:1:My second edited picked, -1:2:My third edited, 3:3:Four"; got != want {
		t.Fatalf("cards %s, want %s", got, want)
	}
	return r, brief
}

// his is Tim's words on the card of draft at as a polish began, see
// stories.Polished.
func his(t *testing.T, r *Review, brief string, at int) *store.Draft {
	t.Helper()
	b, err := r.Store.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	return b.Stories[0].On(at)
}

var polish = store.Draft{Headline: "Polished", Blurb: "His own words, as one.", From: store.Words{Headline: "Before", Blurb: "His own words. As two."}}

// A polish takes the place of the words of the card it was made from, and
// all four cards stay, as Tim asked on 21 December 2026, issue 417: two
// of his four drafts went out of view, and Write came back on the button.
// Z brings the words before back, and Redo the polish.
func TestAPolishTakesThePlaceOfItsCardAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name        string
		pick        int
		before, now string
		in          string
	}{
		{"his own words", -1, "0:0:One, -1:1:My second edited picked, -1:2:My third edited, 3:3:Four", "0:0:One, -1:1:Polished edited from Before picked, -1:2:My third edited, 3:3:Four", "My second"},
		{"a draft of the model's", 3, "0:0:One, -1:1:My second edited, -1:2:My third edited, 3:3:Four picked", "0:0:One, -1:1:My second edited, -1:2:My third edited, -1:3:Polished edited from Before picked", "Four"},
		{"the original under his words", 1, "0:0:One, 1:1:Two edited picked, -1:2:My third edited, 3:3:Four", "0:0:One, -1:1:Polished edited from Before picked, -1:2:My third edited, 3:3:Four", "Two"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r, brief := fourDrafts(t)
			at := 1
			if c.pick >= 0 {
				at = c.pick
				if err := r.Pick(brief, "a", c.pick, c.pick); err != nil {
					t.Fatal(err)
				}
			}
			if got := told(t, r, brief); got != c.before {
				t.Fatalf("before, cards %s, want %s", got, c.before)
			}
			if err := r.Polished(brief, "a", stories.Polished{At: at, His: his(t, r, brief, at), Draft: polish}); err != nil {
				t.Fatal(err)
			}
			if got := told(t, r, brief); got != c.now {
				t.Errorf("after the polish, cards %s, want %s", got, c.now)
			}
			if got := chosen(t, r, brief, "a"); got != "Polished" {
				t.Errorf("the brief has %s, want the polish", got)
			}
			// The button stays on Polish.
			if st, _ := r.Story(brief, "a"); !st.Polishes {
				t.Error("after the polish the button shows Write first")
			}
			all := acts(t, r)
			// An act of its own, with no note: the note field holds Tim's words.
			if last := all[len(all)-1]; last.Act != store.ActPolish || last.Note != "" {
				t.Errorf("the polish logged %s %q, want a polish with no note", last.Act, last.Note)
			}
			if ok, err := r.Undo(brief); !ok.Did() || err != nil {
				t.Fatalf("undo %v %v", ok, err)
			}
			if got := told(t, r, brief); got != c.before || chosen(t, r, brief, "a") != c.in {
				t.Errorf("undone, cards %s, want %s, with %s in the brief", got, c.before, c.in)
			}
			if ok, err := r.Redo(brief); !ok.Did() || err != nil {
				t.Fatalf("redo %v %v", ok, err)
			}
			if got := told(t, r, brief); got != c.now {
				t.Errorf("redone, cards %s, want %s", got, c.now)
			}
		})
	}
}

// A card picked while a polish of another runs stays picked: the polish
// lands on its own card, and what is in the brief is what Tim picked last.
func TestAPolishLeavesACardPickedMeanwhile(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		n, at    int
		in, want string
	}{
		{0, 0, "One", "0:0:One picked, -1:1:Polished edited from Before, -1:2:My third edited, 3:3:Four"},
		{-1, 2, "My third", "0:0:One, -1:1:Polished edited from Before, -1:2:My third edited picked, 3:3:Four"},
	} {
		r, brief := fourDrafts(t)
		p := stories.Polished{At: 1, His: his(t, r, brief, 1), Draft: polish}
		if err := r.Pick(brief, "a", c.n, c.at); err != nil {
			t.Fatal(err)
		}
		if err := r.Polished(brief, "a", p); err != nil {
			t.Fatal(err)
		}
		if got := told(t, r, brief); got != c.want {
			t.Errorf("cards %s, want %s", got, c.want)
		}
		if got := chosen(t, r, brief, "a"); got != c.in {
			t.Errorf("the brief has %s, want %s", got, c.in)
		}
	}
}

// Words Tim typed into the card while its polish ran stay: the polish is
// of the words before, and nothing of his goes unless he says so.
func TestAPolishNeverTakesWordsTypedMeanwhile(t *testing.T) {
	t.Parallel()
	for _, at := range []int{1, 3} {
		r, brief := fourDrafts(t)
		if at == 3 {
			if err := r.Pick(brief, "a", 3, 3); err != nil {
				t.Fatal(err)
			}
		}
		p := stories.Polished{At: at, His: his(t, r, brief, at), Draft: polish}
		if err := r.Edit(brief, "a", at, "Newer", "Typed while it ran."); err != nil {
			t.Fatal(err)
		}
		if err := r.Polished(brief, "a", p); !errors.Is(err, ErrCardChanged) {
			t.Errorf("card %d: err %v, want ErrCardChanged", at, err)
		}
		if got := chosen(t, r, brief, "a"); got != "Newer" {
			t.Errorf("card %d: the brief has %s, want the words typed meanwhile", at, got)
		}
	}
}

// New drafts that land while a polish runs, research of the app's own,
// move Tim's card onto their round, and the polish finds it there.
func TestAPolishFindsItsCardOnANewRound(t *testing.T) {
	t.Parallel()
	r, brief := fourDrafts(t)
	p := stories.Polished{At: 1, His: his(t, r, brief, 1), Draft: polish}
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		s := &b.Stories[0]
		s.Drafts = append(s.Drafts,
			store.Draft{Headline: "New", Blurb: "A new one.", Round: 1},
			store.Draft{Headline: "Two", Blurb: "The second.", Round: 1, Kept: true},
			store.Draft{Headline: "Three", Blurb: "The third.", Round: 1, Kept: true})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := r.ResearchDrafted(brief, "a", 1); err != nil {
		t.Fatal(err)
	}
	if err := r.Polished(brief, "a", p); err != nil {
		t.Fatal(err)
	}
	if got, want := told(t, r, brief), "4:4:New, -1:5:Polished edited from Before picked, -1:6:My third edited"; got != want {
		t.Errorf("cards %s, want %s", got, want)
	}
}

// Only a card that shows a polish says what it read before, so no words
// of Tim's own are marked as the polish's: not his wording from before
// two polishes, not what he types into one, and a second card's polish
// leaves the first's as it is.
func TestOnlyAPolishSaysWhatItsCardReadBefore(t *testing.T) {
	t.Parallel()
	r, brief := fourDrafts(t)
	step := func(what, want string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got := told(t, r, brief); got != want {
			t.Fatalf("%s, cards %s, want %s", what, got, want)
		}
	}
	back := func() error { _, err := r.Undo(brief); return err }
	step("polished", "0:0:One, -1:1:Polished edited from Before picked, -1:2:My third edited, 3:3:Four",
		r.Polished(brief, "a", stories.Polished{At: 1, His: his(t, r, brief, 1), Draft: polish}))
	step("another card polished", "0:0:One, -1:1:Polished edited from Before picked, -1:2:Polished edited from Before, 3:3:Four",
		r.Polished(brief, "a", stories.Polished{At: 2, His: his(t, r, brief, 2), Draft: polish}))
	step("typed into", "0:0:One, -1:1:Typed edited picked, -1:2:Polished edited from Before, 3:3:Four",
		errors.Join(r.Edit(brief, "a", 1, "Typed", "His."), r.EditDone(brief, "a")))
	step("undone once", "0:0:One, -1:1:Polished edited from Before picked, -1:2:Polished edited from Before, 3:3:Four", back())
	step("undone twice", "0:0:One, -1:1:Polished edited from Before picked, -1:2:My third edited, 3:3:Four", back())
	step("undone to his words", "0:0:One, -1:1:My second edited picked, -1:2:My third edited, 3:3:Four", back())
}

// A polish landing ends the work on its story, as drafts landing do.
func TestAPolishLandingEndsTheWork(t *testing.T) {
	t.Parallel()
	r, brief := fourDrafts(t)
	if _, err := r.Work(brief, "a"); err != nil {
		t.Fatal(err)
	}
	works := func() bool {
		b, err := r.Store.Brief(brief)
		if err != nil {
			t.Fatal(err)
		}
		return b.Stories[0].Began > b.Stories[0].Landed
	}
	if !works() {
		t.Fatal("pressed, the story is not worked on")
	}
	if err := r.Polished(brief, "a", stories.Polished{At: 1, His: his(t, r, brief, 1), Draft: polish}); err != nil {
		t.Fatal(err)
	}
	if works() {
		t.Error("the polish landed and the story is still worked on")
	}
}

// A polish of Tim's words on a card of their own marks the number it made
// up, as one on a draft's card does.
func TestAPolishOnACardOfItsOwnMarksItsNumber(t *testing.T) {
	t.Parallel()
	c := Cards(&store.Story{Mine: true, HandEdit: &store.Draft{Headline: "Polished", Blurb: "Up from 400k.", Unstated: "400k"}})
	if len(c) != 1 || !slices.Equal(c[0].Unstated, []string{"400k"}) {
		t.Errorf("cards %+v, want one marking 400k", c)
	}
}

// A number a polish made up stays marked on Tim's card as he types on,
// until he takes it out.
func TestANumberAPolishMadeUpStaysMarkedAsYouType(t *testing.T) {
	t.Parallel()
	r, brief := fourDrafts(t)
	marks := func() []string {
		t.Helper()
		st, err := r.Story(brief, "a")
		if err != nil {
			t.Fatal(err)
		}
		return st.Cards[1].Unstated
	}
	made := store.Draft{Headline: "Polished", Blurb: "Up from 400k.", Unstated: "400k"}
	if err := r.Polished(brief, "a", stories.Polished{At: 1, His: his(t, r, brief, 1), Draft: made}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		blurb string
		want  []string
	}{{"Up from 400k.", []string{"400k"}}, {"It is up from 400k.", []string{"400k"}}, {"It is up.", []string{}}} {
		if err := r.Edit(brief, "a", 1, "Polished", c.blurb); err != nil {
			t.Fatal(err)
		}
		if got := marks(); !slices.Equal(got, c.want) {
			t.Errorf("%q marks %q, want %q", c.blurb, got, c.want)
		}
	}
}

// Tim's card marks the numbers no source states of every draft of its
// round it still says: of the draft he typed into and of a sentence he
// dragged in from another, see store.Story.MarksOn. A number he took
// out is no longer marked.
func TestYourCardMarksNumbersOfSentencesDraggedIn(t *testing.T) {
	t.Parallel()
	one := 1
	s := &store.Story{
		Drafts: []store.Draft{
			{Headline: "Aztec busy", Blurb: "It hit 40,000 a day. TVL rose to $1.2 billion.", Unstated: "40,000\n$1.2 billion"},
			{Headline: "Aztec quiet", Blurb: "A record 32,820, up 9 %.", Unstated: "9 %"},
		},
		HandEdit: &store.Draft{Headline: "Mine", Blurb: "A record 32,820. TVL rose to $1.2 billion."},
		EditOf:   &one,
		Mine:     true,
	}
	c := Cards(s)
	if len(c) != 2 || c[1].N != -1 || !slices.Equal(c[1].Unstated, []string{"$1.2 billion"}) {
		t.Errorf("cards %+v, want his card marking the $1.2 billion dragged in, not the 9 %% he took out", c)
	}
}

// A model's draft brings the numbers no source states to its card, which
// marks them, and so does Tim's wording typed into it, so a number he has
// not taken out yet stays marked while he edits. A card of his words
// alone brings none.
func TestACardMarksTheModelsUnstatedNumbers(t *testing.T) {
	t.Parallel()
	one := 1
	s := &store.Story{
		Drafts: []store.Draft{
			{Headline: "Aztec hits 40,000", Blurb: "It hit 40,000 a day.", Unstated: "40,000\n$1.2 billion"},
			{Headline: "Aztec busy", Blurb: "It hit 40,000 too.", Unstated: "40,000"},
			{Headline: "Aztec quiet", Blurb: "A record 32,820."},
		},
		HandEdit: &store.Draft{Headline: "Mine", Blurb: "It hit 40,000 a day."},
		EditOf:   &one,
		Mine:     true,
	}
	c := Cards(s)
	if len(c) != 3 || !slices.Equal(c[0].Unstated, []string{"40,000", "$1.2 billion"}) || c[1].N != -1 || !slices.Equal(c[1].Unstated, []string{"40,000"}) || c[2].Unstated == nil || len(c[2].Unstated) != 0 {
		t.Errorf("cards %+v, want the first draft's two numbers, the second's on Tim's words typed into it, and an empty list on the third", c)
	}
	s.Drafts = s.Drafts[2:]
	if c = Cards(s); len(c) != 2 || c[0].N != -1 || c[0].At >= 0 || c[0].Unstated == nil || len(c[0].Unstated) != 0 {
		t.Errorf("cards %+v, want none on a card of Tim's words alone", c)
	}
}

// The preview says whom the email tags and which story's blurb tags
// them, so the menu of a tag in the preview takes it out of that draft,
// and says nobody once the brief went out.
func TestThePreviewSaysWhomTheEmailTags(t *testing.T) {
	t.Parallel()
	s := drafted("a")
	s.Drafts[0].Blurb = "@aave pauses a market."
	r, brief := briefOf(t, s, drafted("b"))
	if err := r.Store.Update(func(d *store.Data) error {
		_, err := d.AddTag("https://x.com/aave", false, now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	p, err := r.Preview(brief)
	if err != nil {
		t.Fatal(err)
	}
	if want := []PreviewTag{{Story: "a", Handle: "aave"}}; !slices.Equal(p.Tags, want) {
		t.Errorf("tags %v, want %v", p.Tags, want)
	}
	if !strings.Contains(p.HTML, `data-tag="aave"`) {
		t.Error("the email does not tag aave")
	}
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Step, b.Sent = store.StepSent, &store.Email{Subject: "As it went", HTML: p.HTML}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if p, err = r.Preview(brief); err != nil || p.Tags == nil || len(p.Tags) != 0 {
		t.Errorf("a brief that went out tags %v, %v, want none to take out", p.Tags, err)
	}
}

// Today says whom each story of the brief tags, as the email will, so
// a tag past the two a brief sends shows in red, and says nothing of a
// brief that went out.
func TestTodaySaysWhomEachStoryTags(t *testing.T) {
	t.Parallel()
	a, b, c := drafted("a"), drafted("b"), drafted("c")
	a.Drafts[0].Blurb, b.Drafts[0].Blurb, c.Drafts[0].Blurb = "@aave pauses a market.", "@lido stakes more.", "@base grows."
	r, brief := briefOf(t, a, b, c)
	td := today(t, r, brief)
	if len(td.Tagging) != 0 || td.TagsABrief != store.TagsABrief {
		t.Errorf("no tags kept, tagging %v of %d", td.Tagging, td.TagsABrief)
	}
	if err := r.Store.Update(func(d *store.Data) error {
		for _, h := range []string{"aave", "lido", "base"} {
			if _, err := d.AddTag("https://x.com/"+h, false, now); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	td = today(t, r, brief)
	if want := map[string]string{"a": "aave", "b": "lido"}; !maps.Equal(td.Tagging, want) {
		t.Errorf("tagging %v, want %v", td.Tagging, want)
	}
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Step, b.Sent = store.StepSent, &store.Email{Subject: "As it went"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if td = today(t, r, brief); len(td.Tagging) != 0 {
		t.Errorf("a brief that went out tags %v", td.Tagging)
	}
}

// A story typed into where it stands in the email is typed into its
// draft: its card holds the words as his own, the tag the email named is
// a tag there still, and Z takes it back as one act.
func TestAStoryTypedIntoInTheEmailIsItsDraft(t *testing.T) {
	t.Parallel()
	s := drafted("a")
	s.Drafts[0] = store.Draft{Headline: "One", Blurb: "@dwr ships it. @dwr is glad."}
	bare := picked("b", "protocol")
	r, brief := briefOf(t, bare, s)
	if err := r.Store.Update(func(d *store.Data) error {
		_, err := d.AddNamedTag("farcaster.xyz/dwr", "Dan Romero", false, r.Store.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"b", "a"} {
		if err := r.TakeIn(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	p, err := r.Preview(brief)
	if err != nil {
		t.Fatal(err)
	}
	// A story with no wording yet has no field, and the one that has
	// says where its headline stands among the email's.
	if len(p.Fields) != 1 || p.Fields[0].Story != "a" || p.Fields[0].Headline != "One" {
		t.Fatalf("the fields are %+v", p.Fields)
	}
	if h3 := strings.Split(p.HTML, "<h3")[1:]; !strings.Contains(h3[p.Fields[0].At], "One") {
		t.Errorf("the headline %d of the email is %q", p.Fields[0].At, h3[p.Fields[0].At])
	}

	shown := thebrief.Words{Headline: "One", Blurb: "@dwr ships it. Dan Romero is glad."}
	for _, words := range []string{"@dwr sh it. Dan Romero is glad.", "@dwr shows it. Dan Romero is glad."} {
		typed := thebrief.Words{Headline: "One more", Blurb: words}
		if err := r.EditEmail(brief, "a", 0, shown, typed); err != nil {
			t.Fatal(err)
		}
		shown = typed
	}
	if err := r.EditDone(brief, "a"); err != nil {
		t.Fatal(err)
	}
	got := stored(t, r, brief, "a")
	if d, _ := got.Chosen(); d.Headline != "One more" || d.Blurb != "@dwr shows it. @dwr is glad." || !got.Mine {
		t.Errorf("the draft reads %+v, his own %v", d, got.Mine)
	}
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	if d, _ := new(stored(t, r, brief, "a")).Chosen(); d != s.Drafts[0] {
		t.Errorf("after Z the draft reads %+v", d)
	}
	if err := r.EditEmail(brief, "b", 0, thebrief.Words{}, thebrief.Words{Headline: "Typed"}); err == nil {
		t.Error("a story with no wording was typed into")
	}
}

// The check of Tim's words marks the sentences the sources say otherwise
// on every card that has them, takes the mark off one they no longer do,
// and leaves his words, the numbers marked before and the log alone. The
// row says so, since the window reads the story open again only once its
// row changed, issue 589.
func TestTheCheckOfYourWordsMarksThemOnTheCard(t *testing.T) {
	t.Parallel()
	r, brief := fourDrafts(t)
	wrong := stories.Checked{Text: "Words of his own.", Differs: true}
	marks := func() []string {
		t.Helper()
		b, err := r.Store.Brief(brief)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{b.Stories[0].HandEdit.Unstated}
		for _, e := range b.Stories[0].Edits {
			out = append(out, e.Draft.Unstated)
		}
		return out
	}
	stamp := func() string {
		t.Helper()
		for _, row := range today(t, r, brief).InBrief {
			if row.ID == "a" {
				return row.Stamp
			}
		}
		t.Fatal("no row of the story")
		return ""
	}
	lines, unmarked := len(acts(t, r)), stamp()
	for _, c := range []struct {
		name    string
		found   []stories.Checked
		changed bool
		want    []string
	}{
		{"wrong", []stories.Checked{wrong, {Text: "Gone since.", Differs: true}}, true, []string{wrong.Text, wrong.Text}},
		{"wrong again", []stories.Checked{wrong}, false, []string{wrong.Text, wrong.Text}},
		{"right now", []stories.Checked{{Text: wrong.Text}}, true, []string{"", ""}},
	} {
		before := stamp()
		changed, err := r.WordsChecked(brief, "a", c.found)
		if err != nil || changed != c.changed {
			t.Errorf("%s: changed %v, err %v, want %v", c.name, changed, err, c.changed)
		}
		if got := marks(); !slices.Equal(got, c.want) {
			t.Errorf("%s: marked %q, want %q", c.name, got, c.want)
		}
		if got := stamp() != before; got != c.changed {
			t.Errorf("%s: the row changed %v, want %v", c.name, got, c.changed)
		}
	}
	if got := stamp(); got != unmarked {
		t.Errorf("with its mark gone the row says %q, want %q as before it", got, unmarked)
	}
	if got := len(acts(t, r)); got != lines {
		t.Errorf("%d lines in the log, want the %d before: a mark is no act", got, lines)
	}
}

// What the app says of a wording, its marks and how many of its sentences
// the fact check read, is none of the user's words, so a check that lands in
// between makes no other wording of it.
func TestAWordingIsTheSameWhateverTheCheckSaysOfIt(t *testing.T) {
	t.Parallel()
	a := store.Draft{Headline: "Fork is live", Blurb: "It works now."}
	b := a
	b.Unstated, b.Mended, b.Checked = "now", "It works.", 2
	if !same(&a, &b) {
		t.Error("a check made another wording of the same words")
	}
	if b.Blurb = "It works."; same(&a, &b) {
		t.Error("other words are the same wording")
	}
}

// The stories of earlier briefs a story goes on from are on its line of
// research, and keeping them is no act, so Z takes nothing of it back. A
// story with no research has no line to say it on.
func TestTheLineOfResearchSaysWhatAStoryGoesOnFrom(t *testing.T) {
	t.Parallel()
	researched := drafted("a")
	researched.Research = &store.Research{Runs: 1}
	r, id := briefOf(t, researched, drafted("b"))
	from := []store.Continued{{Brief: "2026-12-08", Story: "x", Headline: "It halted", Sent: true}}
	for _, story := range []string{"a", "b"} {
		if err := r.GoesOn(id, story, from); err != nil {
			t.Fatal(err)
		}
	}
	a, err := r.Story(id, "a")
	if err != nil || a.Research == nil || !slices.Equal(a.Research.Continues, from) {
		t.Errorf("the line of research is %+v, %v, want it to go on from %+v", a.Research, err, from)
	}
	if b, err := r.Story(id, "b"); err != nil || b.Research != nil {
		t.Errorf("a story never researched has the line %+v, %v", b.Research, err)
	}
	if today(t, r, id).Undo {
		t.Error("what a story goes on from is an act to undo")
	}
}
