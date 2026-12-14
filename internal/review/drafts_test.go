package review

import (
	"encoding/json"
	"fmt"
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
		{"redraft", store.ActRedraft, "Mine", func() error { return r.Redrafted(brief, "a", 1, "shorter", GroupBrief) }},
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
	if ok, err := r.Undo(brief); !ok || err != nil {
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
	if err := r.Pick(brief, "a", 1); err != nil {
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
	if err := r.Pick(brief, "a", 1); err != nil {
		t.Fatal(err)
	}
	c = cards()
	if len(c) != 2 || c[1].N != 1 || c[1].At != 1 || !c[1].Edited || !c[1].Picked || c[1].Headline != "Two" || chosen(t, r, brief, "a") != "Two" {
		t.Errorf("switched to the original, cards %+v", c)
	}
	// Another draft picked, the card shows his words again, not picked.
	if err := r.Pick(brief, "a", 0); err != nil {
		t.Fatal(err)
	}
	if c = cards(); c[1].N != -1 || c[1].Picked || !c[0].Picked {
		t.Errorf("another draft picked, cards %+v", c)
	}
	for range 3 {
		if ok, err := r.Undo(brief); !ok || err != nil {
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
	if err := r.Pick(brief, "a", 1); err != nil {
		t.Fatal(err)
	}
	edit("Mine")
	if err := r.Redrafted(brief, "a", 1, "simpler", GroupBrief); err != nil {
		t.Fatal(err)
	}
	if got, want := cards(), "3:3:Four, -1:4:Mine edited picked, 5:5:Five"; got != want {
		t.Fatalf("after the redraft, cards %s, want %s", got, want)
	}
	if chosen(t, r, brief, "a") != "Mine" {
		t.Errorf("the redraft put the model's words in place of his")
	}
	// The switch puts the model's Original in, on the same card.
	if err := r.Pick(brief, "a", 4); err != nil {
		t.Fatal(err)
	}
	if got, want := cards(), "3:3:Four, 4:4:Two edited picked, 5:5:Five"; got != want {
		t.Errorf("switched to the original, cards %s, want %s", got, want)
	}
	// Typed into a card of the new round, his words move there and the
	// story still has three cards.
	if err := r.Pick(brief, "a", 5); err != nil {
		t.Fatal(err)
	}
	edit("Again")
	if got, want := cards(), "3:3:Four, 4:4:Two, -1:5:Again edited picked"; got != want {
		t.Errorf("typed into a new card, cards %s, want %s", got, want)
	}
	for range 4 {
		if ok, err := r.Undo(brief); !ok || err != nil {
			t.Fatalf("undo %v %v", ok, err)
		}
	}
	if got, want := cards(), "0:0:One, -1:1:Mine edited picked, 2:2:Three"; got != want {
		t.Errorf("the redraft undone, cards %s, want %s", got, want)
	}
	if ok, err := r.Redo(brief); !ok || err != nil {
		t.Fatalf("redo %v %v", ok, err)
	}
	if got, want := cards(), "3:3:Four, -1:4:Mine edited picked, 5:5:Five"; got != want {
		t.Errorf("the redraft redone, cards %s, want %s", got, want)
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
	if err := r.Pick(brief, "a", 1); err != nil {
		t.Fatal(err)
	}
	if err := r.Edit(brief, "a", "Mine", "As I typed it."); err != nil {
		t.Fatal(err)
	}
	if err := r.EditDone(brief, "a"); err != nil {
		t.Fatal(err)
	}
	if err := r.Pick(brief, "a", 1); err != nil {
		t.Fatal(err)
	}
	if err := r.Redrafted(brief, "a", 1, "", GroupBrief); err != nil {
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
	if err != nil || p.Title != "As it went" || p.HTML != "<p>As it went</p>" || len(p.Findings) != 0 {
		t.Errorf("the sent brief's preview %q, %q, %d findings, err %v", p.Title, p.HTML, len(p.Findings), err)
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

// Draft on a story in Undecided or Rejected takes it into the brief with
// its drafts, not done, as Tim asked on 14 December 2026, and one Z
// takes back the drafts and the move together. A story in the brief
// stays where it stands.
func TestADraftTakesTheStoryIntoTheBrief(t *testing.T) {
	t.Parallel()
	roundOne := func(s store.Story) store.Story {
		s.Drafts = []store.Draft{
			{Headline: "One", Blurb: "The first draft."},
			{Headline: "Two", Blurb: "The second draft."},
			{Headline: "Three", Blurb: "A draft Tim asked for.", Round: 1},
			{Headline: "Four", Blurb: "Another draft Tim asked for.", Round: 1},
		}
		return s
	}
	for _, c := range []struct {
		name  string
		story store.Story
		was   string
	}{
		{"undecided by the votes", store.Story{ID: "s", Default: store.DefaultOpen, Votes: 4}, GroupUndecided},
		{"put in Undecided by hand", store.Story{ID: "s", Default: store.DefaultPicked, Votes: 8, State: store.StateUndecided}, GroupUndecided},
		{"rejected by hand", store.Story{ID: "s", Default: store.DefaultPicked, Votes: 8, State: store.StateReject}, GroupLeftOut},
		{"left out by the votes", store.Story{ID: "s", Default: store.DefaultLeftOut}, GroupLeftOut},
		{"in the brief", picked("s", "protocol"), GroupBrief},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r, brief := briefOf(t, picked("a", "protocol"), roundOne(c.story))
			where := func() (string, Row) {
				t.Helper()
				td := today(t, r, brief)
				for g, rows := range map[string][]Row{GroupBrief: td.InBrief, GroupUndecided: td.Undecided, GroupLeftOut: td.LeftOut} {
					for _, row := range rows {
						if row.ID == "s" {
							return g, row
						}
					}
				}
				t.Fatalf("the story is in no list of %+v", td)
				return "", Row{}
			}
			if g, _ := where(); g != c.was {
				t.Fatalf("before the draft the story is in %s, want %s", g, c.was)
			}
			if err := r.Redrafted(brief, "s", 1, "simpler", c.was); err != nil {
				t.Fatal(err)
			}
			g, row := where()
			if g != GroupBrief || row.Accepted {
				t.Errorf("drafted, the story is in %s, done %v, want in the brief and not done", g, row.Accepted)
			}
			if chosen(t, r, brief, "s") != "Three" {
				t.Errorf("drafted, %q goes in, want the new round's first draft", chosen(t, r, brief, "s"))
			}
			all := acts(t, r)
			if len(all) != 1 || all[0].Act != store.ActRedraft || all[0].Note != "simpler" {
				t.Fatalf("logged %+v, want one redraft line", all)
			}
			var before, after mark
			if err := json.Unmarshal(all[0].Before, &before); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(all[0].After, &after); err != nil {
				t.Fatal(err)
			}
			moved := c.was != GroupBrief
			if moved && (before.State == nil || *before.State != c.story.State || after.State == nil || *after.State != store.StateBrief) {
				t.Errorf("the line does not say the story went from %q into the brief: %s, %s", c.story.State, all[0].Before, all[0].After)
			}
			if !moved && (before.State != nil || after.State != nil) {
				t.Errorf("the line of a story in the brief says a state: %s, %s", all[0].Before, all[0].After)
			}
			if ok, err := r.Undo(brief); !ok || err != nil {
				t.Fatalf("undo %v %v", ok, err)
			}
			if g, _ := where(); g != c.was || chosen(t, r, brief, "s") != "One" {
				t.Errorf("undone, the story is in %s with %q, want %s with the draft before", g, chosen(t, r, brief, "s"), c.was)
			}
			if ok, err := r.Redo(brief); !ok || err != nil {
				t.Fatalf("redo %v %v", ok, err)
			}
			if g, _ := where(); g != GroupBrief || chosen(t, r, brief, "s") != "Three" {
				t.Errorf("redone, the story is in %s with %q, want the brief and the new round", g, chosen(t, r, brief, "s"))
			}
		})
	}
}

// An act on a story while the model drafts it stands: a story rejected,
// or dragged to Undecided, after Draft was pressed is not taken into the
// brief when its drafts come, wherever it was when Draft was pressed.
func TestADraftLeavesAnActMeanwhile(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, from, want string
		meanwhile        func(r *Review, brief string) error
	}{
		{"rejected from Undecided", GroupUndecided, GroupLeftOut, func(r *Review, brief string) error { return r.Reject(brief, "s") }},
		{"rejected from the brief", GroupBrief, GroupLeftOut, func(r *Review, brief string) error { return r.Reject(brief, "s") }},
		{"put in Undecided from Rejected", GroupLeftOut, GroupUndecided, func(r *Review, brief string) error { return r.Undecide(brief, "s") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := store.Story{ID: "s", Default: store.DefaultOpen, Votes: 4}
			s.Drafts = []store.Draft{{Headline: "One", Blurb: "The first draft."}, {Headline: "Two", Blurb: "A draft Tim asked for.", Round: 1}}
			r, brief := briefOf(t, picked("a", "protocol"), s)
			if err := c.meanwhile(r, brief); err != nil {
				t.Fatal(err)
			}
			if err := r.Redrafted(brief, "s", 1, "", c.from); err != nil {
				t.Fatal(err)
			}
			if g, err := r.GroupOf(brief, "s"); err != nil || g != c.want {
				t.Errorf("the drafts came, the story is in %s %v, want %s, where the act put it", g, err, c.want)
			}
			if chosen(t, r, brief, "s") != "Two" {
				t.Errorf("%q goes in, want the new round's draft", chosen(t, r, brief, "s"))
			}
		})
	}
}
