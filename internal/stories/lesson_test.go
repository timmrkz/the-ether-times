package stories

import (
	"errors"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// sentStory is a brief with a story that went out in the user's own words, and
// another beside it in the same brief.
func sentStory(t *testing.T) (*store.Store, string, store.Story) {
	t.Helper()
	st := openStore(t, day)
	id := withItems(t, st, day, store.Item{ID: "a", Kind: "post", URL: "https://post.example", Text: "The storage network comes home to Ethereum. It holds 40 PB of files.", At: day})
	of := 1
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: "The storage network comes home to Ethereum.", State: store.StateBrief, Note: "Ask Zelda.",
		Research: &store.Research{Facts: []store.Fact{{ID: 1, Quote: "The storage network left in 2021.", Page: "https://news.example"}}},
		Drafts:   []store.Draft{{Headline: "Old", Blurb: "Old words.", Angle: "why"}, {Headline: "Old too", Blurb: "Old words.", Angle: "before"}},
		Mine:     true, EditOf: &of,
		HandEdit: &store.Draft{Headline: "A \"network\" comes home", Blurb: "It holds 40 PB of files. So said Zelda. It once held 90 PB. It left on 3 May 2021. That is a lot."},
	}
	other := store.Story{ID: "o", Items: []string{"a"}, State: store.StateBrief, Mine: true, HandEdit: &store.Draft{Headline: "Another story", Blurb: "The user's other words."}}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories, b.Order = []store.Story{s, other}, []string{"s", "o"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPages(id, "s", []store.ResearchPage{
		{Link: "https://news.example", Title: "The storage network is back", Text: strings.Repeat("The storage network moves its files back. ", 5), Day: day},
	}); err != nil {
		t.Fatal(err)
	}
	return st, id, s
}

// A lesson asks what Write would ask, and answers what the user sent. It holds
// neither their note nor any wording of theirs, which would give the answer away,
// and a sentence its sources do not hold is there and not learned from.
func TestALessonIsWhatTheUserSent(t *testing.T) {
	t.Parallel()
	st, id, s := sentStory(t)
	// The check finds no source for a reason, which no number, name or day gives away.
	m := &model{backed: func(a Ask) string { return ruled(a, map[string]ruling{"That is a lot": {unsaid: 0.9}}) }}
	e := &Editor{Store: st, Model: m.ask, Embed: oneEvent}
	anew, err := e.Anew(t.Context(), id, s)
	if err != nil {
		t.Fatal(err)
	}
	if anew.News != "The storage network comes home to Ethereum." || len(anew.Research.NewsPages) != 1 || anew.Note != "" || anew.Drafts != nil || anew.HandEdit != nil {
		t.Errorf("made anew the story is %+v", anew)
	}
	l, err := e.LessonOf(t.Context(), id, s, anew, day, 20000)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"moves its files back", "how it differs from what there was before", "It holds 40 PB"} {
		if !strings.Contains(l.User, want) {
			t.Errorf("the lesson does not ask with %q:\n%s", want, l.User)
		}
	}
	for _, gives := range []string{"Zelda", "Old words", "comes home\"", "other words"} {
		if strings.Contains(l.System+l.User, gives) {
			t.Errorf("the lesson gives %q away:\n%s", gives, l.User)
		}
	}
	var all, learned strings.Builder
	for _, p := range l.Answer {
		all.WriteString(p.Text)
		if p.Learn {
			learned.WriteString(p.Text + "|")
		}
	}
	if want := `{"aim":"","drafts":[{"angle":"before","headline":"A \"network\" comes home","blurb":"It holds 40 PB of files. So said Zelda. It once held 90 PB. It left on 3 May 2021. That is a lot."}]}`; all.String() != want {
		t.Errorf("the lesson answers\n%s, want\n%s", all.String(), want)
	}
	if want := `A \"network\" comes home|It holds 40 PB of files.|`; learned.String() != want {
		t.Errorf("it is learned from %q, want %q", learned.String(), want)
	}
	if drafts, _, err := parseRound(all.String(), 40); err != nil || len(drafts) == 0 {
		t.Errorf("the app cannot read the answer of a lesson: %v", err)
	}
	short, err := e.LessonOf(t.Context(), id, s, anew, day, len(l.System)+len(l.User)-150)
	if err != nil || strings.Contains(short.User, strings.TrimSpace(strings.Repeat("The storage network moves its files back. ", 5))) || !strings.Contains(short.User, "It holds 40 PB") {
		t.Errorf("with less room it gave %v and asks\n%s", err, short.User)
	}
	for name, change := range map[string]func(s *store.Story){
		"no blurb":            func(s *store.Story) { s.HandEdit.Blurb = "" },
		"nothing backed":      func(s *store.Story) { s.HandEdit.Headline, s.HandEdit.Blurb = "It held 90 PB", "It held 90 PB." },
		"a story of the user": func(s *store.Story) { s.ID = store.OwnPrefix + "s" },
	} {
		edit := *s.HandEdit
		none := s
		none.HandEdit = &edit
		change(&none)
		if _, err := e.LessonOf(t.Context(), id, none, anew, day, 20000); !errors.Is(err, ErrNoLesson) {
			t.Errorf("%s: the lesson gave %v", name, err)
		}
	}
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if kept := b.Stories[0]; kept.News != "" || kept.Note != "Ask Zelda." || len(kept.Drafts) != 2 {
		t.Errorf("the brief keeps %+v of the lesson", kept)
	}
}

// A story written anew is asked for as Write asks, with the user's other blurbs
// and never with its own, and the brief keeps none of the drafts.
func TestAStoryWrittenAnewNeverSeesItsOwnWords(t *testing.T) {
	t.Parallel()
	st, id, s := sentStory(t)
	asks := 0
	m := &model{drafts: func(a Ask) string {
		asks++
		if !strings.Contains(a.User, "The user's other words.") || strings.Contains(a.User, "That is a lot") || strings.Contains(a.User, "Zelda") {
			t.Errorf("it was asked for with\n%s", a.User)
		}
		return draftsOf(4, "The storage network comes home", "It holds 95 PB. "+aBlurb)
	}}
	e := &Editor{Store: st, Model: m.ask, Embed: oneEvent}
	anew, err := e.Anew(t.Context(), id, s)
	if err != nil {
		t.Fatal(err)
	}
	drafts, err := e.WriteAnew(t.Context(), id, anew, day)
	if err != nil {
		t.Fatal(err)
	}
	if asks == 0 || len(drafts) == 0 || !strings.Contains(drafts[0].Unstated, "95") || m.asked["backed"] != 0 {
		t.Errorf("%d asks and %d checks gave %+v", asks, m.asked["backed"], drafts)
	}
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Stories[0].Drafts) != 2 {
		t.Errorf("the brief keeps the drafts %+v", b.Stories[0].Drafts)
	}
}
