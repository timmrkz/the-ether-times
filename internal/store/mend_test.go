package store

import (
	"slices"
	"testing"
	"time"
)

// Tim's brief of 17 December 2026 never went out, and the Collect of
// the 18th added to it, so it showed as the 18th and the 17th was gone.
// Mend puts it back: what the 17th had stays on the 17th, what the 18th
// brought starts the brief of the 18th, with the stories queued on the
// 17th, and a story with items of both days is in both. The stories the
// 17th took in stay on the 17th alone, as Tim chose on 19 December 2026:
// what was in the brief on its day is what counts.
func TestMendPutsABriefBackOnItsDay(t *testing.T) {
	s, _, c := open(t)
	berlin := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, Berlin) }
	first, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != "2026-12-09" {
		t.Fatalf("the brief is %s, want 2026-12-09", first.ID)
	}
	if err := s.UpdateBrief(first.ID, func(b *Brief) error {
		// In the order the collections wrote them: two on the 9th, then
		// three by the Collect of the 10th, one of them dated the 9th.
		b.Items = []Item{{ID: "a", At: berlin(9, 10)}, {ID: "b", At: berlin(9, 11)},
			{ID: "c", At: berlin(10, 9)}, {ID: "d", At: berlin(9, 20)}, {ID: "e", At: berlin(10, 9)}}
		b.Stories = []Story{
			{ID: "in", Items: []string{"a"}, State: StateBrief, Note: "Lead with the date"},
			{ID: "both", Items: []string{"b", "c"}, Score: 4},
			{ID: "fresh", Items: []string{"d", "e"}, State: StateQueued},
			{ID: "own-1", State: StateAccept, Note: "My own"},
		}
		b.Order = []string{"in", "own-1"}
		b.Hand = map[string][]string{StateQueued: {"fresh"}}
		b.Step = StepCreating
		b.Window.To = berlin(10, 12)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	id, err := s.Mend()
	if err != nil {
		t.Fatal(err)
	}
	if id != "2026-12-10" {
		t.Fatalf("Mend gave %q, want the brief of 2026-12-10", id)
	}
	ids, err := s.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, []string{"2026-12-09", "2026-12-10"}) {
		t.Fatalf("the briefs are %v", ids)
	}

	left, err := s.Brief("2026-12-09")
	if err != nil {
		t.Fatal(err)
	}
	if got := itemIDs(left); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("the 9th keeps items %v, want a and b", got)
	}
	if got := storyIDs(left); !slices.Equal(got, []string{"in", "both", "own-1"}) {
		t.Errorf("the 9th keeps stories %v", got)
	}
	if day := left.Day().Format(time.DateOnly); day != "2026-12-09" || !left.Window.To.Equal(berlin(9, 11)) {
		t.Errorf("the 9th ends %v, on %s: want 11:00 on 2026-12-09", left.Window.To, day)
	}
	if !slices.Equal(left.Order, []string{"in", "own-1"}) || left.Step != StepCreating || len(left.Hand) != 0 {
		t.Errorf("the 9th has order %v, step %q, hand %v", left.Order, left.Step, left.Hand)
	}
	if both := left.Stories[1]; !slices.Equal(both.Items, []string{"b"}) || both.Score != 4 {
		t.Errorf("the story of both days kept %+v on the 9th", both)
	}

	next, err := s.Brief("2026-12-10")
	if err != nil {
		t.Fatal(err)
	}
	if got := itemIDs(next); !slices.Equal(got, []string{"c", "d", "e"}) {
		t.Errorf("the 10th has items %v, want c, d and e", got)
	}
	if got := storyIDs(next); !slices.Equal(got, []string{"both", "fresh"}) {
		t.Errorf("the 10th has stories %v", got)
	}
	if !next.Window.From.Equal(berlin(9, 11)) || !next.Window.To.Equal(berlin(10, 12)) || len(next.Order) != 0 || next.Step != "" {
		t.Errorf("the 10th runs %v to %v, order %v, step %q", next.Window.From, next.Window.To, next.Order, next.Step)
	}
	for _, st := range next.Stories {
		want := StateQueued
		if st.ID == "both" {
			want = ""
		}
		if st.State != want {
			t.Errorf("%s is %q on the 10th, want %q", st.ID, st.State, want)
		}
	}
	if both := next.Stories[0]; !slices.Equal(both.Items, []string{"c"}) {
		t.Errorf("the story of both days has %v on the 10th, want c", both.Items)
	}
	if !slices.Equal(next.Hand[StateQueued], []string{"fresh"}) {
		t.Errorf("Queued's order on the 10th is %v", next.Hand[StateQueued])
	}

	again, err := s.Mend()
	if err != nil || again != "" {
		t.Errorf("Mend again gave %q, %v: want nothing to mend", again, err)
	}
}

// A brief on its own day, one sent, and one whose later Collect found
// only items dated on its day are left as they are.
func TestMendLeavesABriefOnItsDay(t *testing.T) {
	berlin := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, Berlin) }
	for _, c := range []struct {
		name string
		b    Brief
	}{
		{"on its day", Brief{ID: "2026-12-09", Window: Window{To: berlin(9, 22)}, Items: []Item{{ID: "a", At: berlin(9, 10)}}}},
		{"sent", Brief{ID: "2026-12-09", Step: StepSent, Window: Window{To: berlin(10, 12)}, Items: []Item{{ID: "a", At: berlin(9, 10)}, {ID: "b", At: berlin(10, 9)}}}},
		{"nothing dated later", Brief{ID: "2026-12-09", Window: Window{To: berlin(10, 12)}, Items: []Item{{ID: "a", At: berlin(9, 10)}}}},
		{"all dated later", Brief{ID: "2026-12-09", Window: Window{To: berlin(10, 12)}, Items: []Item{{ID: "a", At: berlin(10, 9)}}}},
	} {
		if _, _, ok := splitDays(c.b); ok {
			t.Errorf("%s: split", c.name)
		}
	}
}

func itemIDs(b Brief) []string {
	var out []string
	for _, it := range b.Items {
		out = append(out, it.ID)
	}
	return out
}

func storyIDs(b Brief) []string {
	var out []string
	for _, st := range b.Stories {
		out = append(out, st.ID)
	}
	return out
}
