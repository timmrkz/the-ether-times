package stories

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A drafting tried out reads the story as of its day and leaves the brief as
// it was. With an answer it is asked for one more line under one angle, and
// for nothing else in another way, or a difference between the two draftings
// would say nothing of the answer. Neither reads what the story was sent with,
// nor a brief of a later day.
func TestATrialDiffersInItsAnswersAlone(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	day := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	const says = "The fork is Ethereum's next upgrade."
	answer := []Answer{{Question: "What is the fork?", Fact: store.Fact{Quote: says, Page: "https://b.example/2", Kind: "news of 8 December 2026"}}}
	fact := store.Fact{ID: 7, Quote: "The clients agreed on the date in a call.", Page: "https://a.example/1", Kind: "news"}
	for name, c := range map[string]struct {
		note     string
		research *store.Research
	}{
		"a story with no research": {},
		"a bridge":                 {research: &store.Research{Facts: []store.Fact{fact}, Bridges: []store.Bridge{{Words: "The call that set the date set the client too.", Page: "https://a.example/1"}}}},
		"an answered note": {note: "Who agreed?", research: &store.Research{Note: "Who agreed?", Facts: []store.Fact{fact},
			Questions: []store.Question{{ID: 3, Text: "Who agreed?", Note: true, State: store.QuestionAnswered, Answer: []int{7}}}}},
		"a note's question left open": {note: "What is the fork?", research: &store.Research{Note: "What is the fork?", Facts: []store.Fact{fact},
			Questions: []store.Question{{ID: 3, Text: "What is the fork?", Note: true, State: store.QuestionUnfound}}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := openStore(t, now)
			id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
			var last Ask
			m := &model{
				judge: func(string) string { return judgement("protocol", 4) },
				drafts: func(a Ask) string {
					last = a
					return draftsOf(4, "Fork date set", aBlurb)
				},
			}
			e := &Editor{Store: st, Model: m.ask}
			if _, err := runTaking(context.Background(), e); err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateBrief(id, func(b *store.Brief) error {
				s := &b.Stories[0]
				s.Note, s.Research, s.Mine, s.HandEdit = c.note, c.research, true, &store.Draft{Headline: "My own words", Blurb: "The blurb as the user wrote it."}
				b.Step, b.Order = store.StepSent, []string{s.ID}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			later, err := st.NewBrief(now.Add(48*time.Hour), now.Add(24*time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateBrief(later.ID, func(b *store.Brief) error {
				b.Stories = []store.Story{{ID: "after", Headline: "The day after", Mine: true, HandEdit: &store.Draft{Headline: "The day after", Blurb: "The fork was called off."}}}
				b.Step, b.Order = store.StepSent, []string{"after"}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			was, err := st.Brief(id)
			if err != nil {
				t.Fatal(err)
			}
			asked := func(answers []Answer) Ask {
				t.Helper()
				if drafts, err := e.Trial(context.Background(), id, was.Stories[0], day, answers); err != nil || len(drafts) != 4 {
					t.Fatalf("%d drafts, %v, want 4", len(drafts), err)
				}
				return last
			}
			plain, carded := asked(nil), asked(answer)
			for _, a := range []Ask{plain, carded} {
				if !strings.Contains(a.User, "Today is 9 December 2026") {
					t.Errorf("the drafting is not of the story's day:\n%s", a.User)
				}
				for _, not := range []string{"as the user wrote it", "called off", "Fork date set 1"} {
					if strings.Contains(a.User, not) {
						t.Errorf("the drafting read %q:\n%s", not, a.User)
					}
				}
			}
			if strings.Contains(plain.User, says) {
				t.Errorf("the drafting without answers has one:\n%s", plain.User)
			}
			if _, angles, _ := strings.Cut(carded.User, "from these angles"); strings.Count(angles, says) != 1 || !strings.Contains(carded.User, "(news of 8 December 2026) \""+says+"\"") {
				t.Errorf("the answer is not under one angle and among the facts:\n%s", carded.User)
			}
			if carded.Schema != plain.Schema || carded.System != plain.System || carded.tied != plain.tied {
				t.Errorf("the answer changed the format of the drafts, from %s to %s", plain.Schema, carded.Schema)
			}
			_, before, _ := strings.Cut(plain.User, "Every draft tells")
			_, after, _ := strings.Cut(carded.User, "Every draft tells")
			var kept strings.Builder
			for l := range strings.Lines(after) {
				if !strings.Contains(l, says) {
					kept.WriteString(l)
				}
			}
			if kept.String() != before {
				t.Errorf("beside the answer the angles read\n%s\nwant\n%s", kept.String(), before)
			}
			if is, err := st.Brief(id); err != nil || !reflect.DeepEqual(is, was) {
				t.Errorf("the trial changed the brief, %v", err)
			}
		})
	}
}
