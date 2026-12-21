package store

import (
	"slices"
	"testing"
	"time"
)

// copiedBrief is a brief of 9 December whose email was copied with the
// stories in order in it, as the acts after the copy left it.
func copiedBrief(order []string, sts ...Story) Brief {
	b := Brief{
		ID:      "2026-12-09",
		Window:  Window{To: time.Date(2026, 12, 9, 11, 0, 0, 0, Berlin)},
		Step:    StepEmailCopied,
		Sent:    &Email{Subject: "Wednesday's brief", Order: order},
		Stories: sts,
	}
	for _, s := range sts {
		if s.State == StateAccept || s.State == StateBrief {
			b.Order = append(b.Order, s.ID)
		}
	}
	return b
}

func states(b Brief) map[string]string {
	out := map[string]string{}
	for _, s := range b.Stories {
		out[s.ID] = s.State
	}
	return out
}

// What went out from Substack is the email as it was copied, whatever
// was done on Today before Mark sent, issue 289.
func TestABriefWentOutAsItsEmailWasCopied(t *testing.T) {
	t.Parallel()
	b := copiedBrief([]string{"rejected", "kept", "queued", "own-1", "merged"},
		Story{ID: "late", State: StateBrief},
		Story{ID: "kept", State: StateAccept, Done: true},
		Story{ID: "rejected", State: StateReject},
		Story{ID: "queued", State: StateQueued},
		Story{ID: "own-1", State: StateRemoved},
		Story{ID: "keeper", State: StateBrief, Merged: []string{"merged"}},
		Story{ID: "passed over"},
	)
	b.Hand = map[string][]string{StateQueued: {"queued"}}
	b.WentAsCopied()
	if want := []string{"rejected", "kept", "queued", "own-1", "keeper"}; !slices.Equal(b.Order, want) {
		t.Errorf("the brief sent %v, want %v", b.Order, want)
	}
	want := map[string]string{"late": StateQueued, "kept": StateAccept, "rejected": StateBrief, "queued": StateBrief, "own-1": StateBrief, "keeper": StateBrief, "passed over": ""}
	for id, state := range states(b) {
		if state != want[id] {
			t.Errorf("the story %s is %q, want %q", id, state, want[id])
		}
	}
	if len(b.Hand[StateQueued]) != 0 {
		t.Errorf("Queued still orders %v by hand", b.Hand[StateQueued])
	}
}

// A brief copied before the email kept its stories stays as it is.
func TestABriefCopiedByAnOlderBuildKeepsItsOrder(t *testing.T) {
	t.Parallel()
	b := copiedBrief(nil, Story{ID: "a", State: StateBrief}, Story{ID: "b", State: StateReject})
	b.WentAsCopied()
	if !slices.Equal(b.Order, []string{"a"}) || b.Stories[0].State != StateBrief || b.Stories[1].State != StateReject {
		t.Errorf("the brief holds %v, %v", b.Order, states(b))
	}
}

// The day of a brief copied and not marked sent goes by: a story of the
// email queued after the copy may be out, so the next brief does not
// start with it, and does not offer its items again.
func TestTheNextBriefLeavesAStoryOfTheCopiedEmail(t *testing.T) {
	t.Parallel()
	last := copiedBrief([]string{"told"},
		Story{ID: "told", State: StateQueued, Items: []string{"1"}},
		Story{ID: "waiting", State: StateQueued, Items: []string{"2"}},
	)
	last.Items = []Item{{ID: "1"}, {ID: "2"}}
	var next Brief
	carryQueued(&last, &next)
	if len(next.Stories) != 1 || next.Stories[0].ID != "waiting" || len(next.Items) != 1 || next.Items[0].ID != "2" {
		t.Errorf("the next brief starts with %v and the items %v", states(next), next.Items)
	}
	if used := last.Used(); !used["1"] || used["2"] {
		t.Errorf("the brief is done with %v, want only the item of the story copied", used)
	}
}
