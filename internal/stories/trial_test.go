package stories

import (
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// onTrial is a story whose research raised three questions: one a page about
// something else answers, one whose page the model says answers nothing, and one
// it found again in the same sentence as the first.
func onTrial(t *testing.T) (*store.Store, string, store.Story) {
	t.Helper()
	st := openStore(t, day)
	id := withItems(t, st, day, store.Item{ID: "a", Kind: "post", URL: "https://post.example", Text: "The storage network comes home. It took a year.", At: day})
	question := func(id int, text string) store.Question {
		return store.Question{ID: id, Text: text, Own: true, State: store.QuestionAnswered, Answer: []int{id}}
	}
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: "The storage network comes home. It took a year.", State: store.StateBrief, Note: "Why now?",
		Research: &store.Research{
			Facts: []store.Fact{{ID: 1, Quote: "The fork is in June.", Page: "https://fork.example"}, {ID: 2, Quote: "It has goats.", Page: "https://goats.example"}, {ID: 3, Quote: "June.", Page: "https://fork.example"}},
			Questions: []store.Question{
				question(1, "When is the fork?"), question(2, "What does a file cost?"), question(3, "In which month is it?"),
				{ID: 4, Text: "Who left?", Own: true, State: store.QuestionOpen},
			},
		},
		Drafts: []store.Draft{{Headline: "Old", Blurb: "Old words."}},
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error { b.Stories = []store.Story{s}; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPages(id, "s", []store.ResearchPage{
		{Link: "https://fork.example", Title: "The fork's plan", Text: "The clients agreed on Friday. The fork is set for 3 June 2027.", Day: day},
		{Link: "https://goats.example", Title: "A farm", Text: "The farm has nine goats."},
	}); err != nil {
		t.Fatal(err)
	}
	return st, id, s
}

// pointing answers which line says the news and which sentence answers a
// question, by what stands on its lines.
func pointing(a Ask) string {
	if a.Name == "the answer on a page" {
		if strings.Contains(a.User, "2. The fork is set for") {
			return `{"answer":2}`
		}
		return `{"answer":0}`
	}
	return `{"news":1}`
}

// A story on trial has the answers the model points at again, each once with its
// page, none it turns down, and the brief keeps nothing of it.
func TestAStoryOnTrialIsTiedByItsAnswers(t *testing.T) {
	t.Parallel()
	st, id, s := onTrial(t)
	e := &Editor{Store: st, Model: (&model{news: pointing}).ask, Embed: oneEvent}
	got, err := e.OnTrial(t.Context(), id, s)
	if err != nil {
		t.Fatal(err)
	}
	want := []store.Link{{Question: "When is the fork?", Says: "The fork is set for 3 June 2027.", Before: "The clients agreed on Friday.", Page: "https://fork.example", Title: "The fork's plan", Day: day}}
	if !slices.Equal(got.Research.Links, want) || got.News != "The storage network comes home." || got.Note != "" || len(got.Drafts) > 0 {
		t.Errorf("the story on trial is %+v with the links %+v", got, got.Research.Links)
	}
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if kept := b.Stories[0]; kept.News != "" || len(kept.Research.Links) > 0 || kept.Note != "Why now?" || len(kept.Drafts) != 1 {
		t.Errorf("the brief kept %+v of the trial", kept)
	}
}

// Together every draft sees every answer. Apart each is written from one alone,
// with its page and question, so there are as many drafts as answers. A story
// without any is drafted as Write drafts it.
func TestADraftApartSeesOneAnswer(t *testing.T) {
	t.Parallel()
	st, id, s := onTrial(t)
	found := *s.Research
	s.Research, s.Note, s.Drafts = &found, "", nil
	links := []store.Link{
		{Question: "When is the fork?", Says: "It is set for June.", Page: "https://fork.example/plan", Title: "The plan", Day: day},
		{Question: "Who runs it?", Says: "Nine teams do.", Page: "https://teams.example", Title: "The teams"},
	}
	for name, c := range map[string]struct {
		links []store.Link
		apart bool
		sees  []string
	}{
		"none":     {nil, false, []string{""}},
		"together": {links, false, []string{"June Nine"}},
		"apart":    {links, true, []string{"June", "Nine"}},
	} {
		found.Links = c.links
		var sees []string
		m := &model{news: pointing, drafts: func(a Ask) string {
			var saw []string
			for _, word := range []string{"June", "Nine"} {
				if strings.Contains(a.User, word) {
					saw = append(saw, word)
				}
			}
			sees = append(sees, strings.Join(saw, " "))
			if (len(saw) > 0) != strings.Contains(a.User, linkHead) || (len(saw) > 0) != strings.Contains(a.User, linkRule) {
				t.Errorf("%s: a draft that saw %q was asked for with\n%s", name, saw, a.User)
			}
			if len(saw) > 0 && saw[0] == "June" && !strings.Contains(a.User, "- When is the fork?\n  fork.example, published "+day.Format("2 January 2006")+", \"The plan\": \"It is set for June.\"") {
				t.Errorf("%s: the answer does not say where it is from:\n%s", name, a.User)
			}
			if c.apart {
				return draftsOf(1, "The storage network comes home "+sees[len(sees)-1], "The storage network comes home. "+aBlurb)
			}
			return draftsOf(4, "The storage network comes home", "The storage network comes home. "+aBlurb)
		}}
		e := &Editor{Store: st, Model: m.ask, Embed: oneEvent}
		drafts, err := e.Trial(t.Context(), id, s, day, c.apart)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(slices.Compact(sees), c.sees) || c.apart && len(drafts) != len(links) || len(drafts) == 0 {
			t.Errorf("%s: the drafts saw %q, want %q, and are %+v", name, sees, c.sees, drafts)
		}
	}
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Stories[0].Drafts) != 1 {
		t.Errorf("the trial kept its drafts: %+v", b.Stories[0].Drafts)
	}
}
