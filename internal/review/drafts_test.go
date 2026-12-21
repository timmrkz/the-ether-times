package review

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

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
		{"pick", store.ActVariant, "Two", func() error { return r.Pick(brief, "a", 1, 1) }},
		{"next", store.ActVariant, "One", func() error { return r.Next(brief, "a") }},
		{"own wording", store.ActHandEdit, "Mine", func() error {
			if err := r.Edit(brief, "a", "Mi", "As"); err != nil {
				return err
			}
			if err := r.Edit(brief, "a", " Mine\n", " As  I\r\n\n\n typed it.\n"); err != nil {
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
	if err := r.Edit(brief, "a", "Mine", "As I typed it."); err != nil {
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
	edit := func(words string) {
		t.Helper()
		if err := r.Edit(brief, "a", words, "As I typed it."); err != nil {
			t.Fatal(err)
		}
		if err := r.EditDone(brief, "a"); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Pick(brief, "a", 1, 1); err != nil {
		t.Fatal(err)
	}
	edit("Mine")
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
	edit("Again")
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
		if err := r.Edit(brief, "a", words, "As I typed it."); err != nil {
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
	if err := r.Edit(brief, "a", "Mine", "As I typed it."); err != nil {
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
		return d.SetSetting("masthead", json.RawMessage(`"Another name"`), now)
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
	if p, err := r.Preview(brief); err != nil || !p.NoEmail || !p.Places.Kit {
		t.Errorf("a brief posted alone previews with no email %v, Kit on %v, err %v", p.NoEmail, p.Places.Kit, err)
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

// A polish of Tim's own wording goes into the brief in place of his
// wording, since he asked for it, and his card moves onto the round,
// still his and switching to the Original: two cards, the polish
// picked. Z takes it back to his card picked among the drafts he took
// sentences from, and Redo brings the polish back.
func TestAPolishGoesInBesideYourCard(t *testing.T) {
	t.Parallel()
	s := picked("a", "protocol")
	s.Drafts = []store.Draft{
		{Headline: "One", Blurb: "The first draft of the first round."},
		{Headline: "Two", Blurb: "The second draft of the first round."},
		// A polish writes one draft and carries the one under Tim's card
		// after it, see stories.Polish.
		{Headline: "Polished", Blurb: "The first draft and the second, as one.", Round: 1, Asked: "polish"},
		{Headline: "Two", Blurb: "The second draft of the first round.", Round: 1, Asked: "polish", Kept: true},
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
	if err := r.Pick(brief, "a", 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := r.Edit(brief, "a", "Mine", "The second draft, and a sentence of the first."); err != nil {
		t.Fatal(err)
	}
	if err := r.EditDone(brief, "a"); err != nil {
		t.Fatal(err)
	}
	if err := r.Polished(brief, "a", 1); err != nil {
		t.Fatal(err)
	}
	if got, want := cards(), "2:2:Polished picked, -1:3:Mine edited"; got != want {
		t.Fatalf("after the polish, cards %s, want %s", got, want)
	}
	if chosen(t, r, brief, "a") != "Polished" {
		t.Errorf("the polish did not go into the brief")
	}
	all := acts(t, r)
	// An act of its own, with no note: the note field holds Tim's words.
	if last := all[len(all)-1]; last.Act != store.ActPolish || last.Note != "" {
		t.Errorf("the polish logged %s %q, want a polish with no note", last.Act, last.Note)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	if got, want := cards(), "0:0:One, -1:1:Mine edited picked"; got != want {
		t.Errorf("the polish undone, cards %s, want %s", got, want)
	}
	if chosen(t, r, brief, "a") != "Mine" {
		t.Errorf("undone, the brief does not have his wording")
	}
	if ok, err := r.Redo(brief); !ok.Did() || err != nil {
		t.Fatalf("redo %v %v", ok, err)
	}
	if got, want := cards(), "2:2:Polished picked, -1:3:Mine edited"; got != want {
		t.Errorf("the polish redone, cards %s, want %s", got, want)
	}
}

// A polish lands picked even when Tim picked a draft of the model's
// while it ran: he asked for the polish, and Z takes it back to that
// pick.
func TestAPolishLandsPickedOverAPickMadeMeanwhile(t *testing.T) {
	t.Parallel()
	s := picked("a", "protocol")
	one := 1
	s.Drafts = []store.Draft{
		{Headline: "One", Blurb: "The first draft."},
		{Headline: "Two", Blurb: "The second draft."},
		{Headline: "Polished", Blurb: "The first and the second, as one.", Round: 1, Asked: "polish"},
		{Headline: "Two", Blurb: "The second draft.", Round: 1, Asked: "polish", Kept: true},
	}
	s.HandEdit, s.EditOf = &store.Draft{Headline: "Mine", Blurb: "The second draft. The first draft."}, &one
	r, brief := briefOf(t, s)
	// Picked while the polish ran.
	if err := r.Pick(brief, "a", 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.Polished(brief, "a", 1); err != nil {
		t.Fatal(err)
	}
	if chosen(t, r, brief, "a") != "Polished" {
		t.Errorf("the polish is not in the brief, %s is", chosen(t, r, brief, "a"))
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	if chosen(t, r, brief, "a") != "One" {
		t.Errorf("undone, the brief has %s, want the draft picked meanwhile", chosen(t, r, brief, "a"))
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
