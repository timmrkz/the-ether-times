package graph

import (
	"slices"
	"testing"
)

func asksOf(known func(string) bool, lines ...string) []string {
	var facts []Fact
	for _, l := range lines {
		facts = append(facts, Fact{Words: l})
	}
	var out []string
	for _, g := range Gaps(TakeAll(facts), day(22), known) {
		out = append(out, g.Asks)
	}
	return out
}

func everybody(string) bool { return true }
func nobody(string) bool    { return false }

// What another fact of the story says is no gap, and a question asks whom it is about, or
// no page could be found for it.
func TestAGapIsWhatNoFactOfTheStoryFills(t *testing.T) {
	t.Parallel()
	const paused, named = "Uniswap was hacked on Monday.", "Lazarus hacked Uniswap."
	if got := asksOf(everybody, paused); !slices.Equal(got, []string{"Who hacked Uniswap?"}) {
		t.Errorf("alone it asks %q", got)
	}
	if got := asksOf(everybody, paused, named); len(got) != 0 {
		t.Errorf("with who did it told it asks %q", got)
	}
	if got := asksOf(everybody, "The vault was hacked on Monday."); len(got) != 0 {
		t.Errorf("about nobody it asks %q", got)
	}
	if got := asksOf(everybody, paused, "Uniswap was hacked on Monday, it said."); !slices.Equal(got, []string{"Who hacked Uniswap?"}) {
		t.Errorf("told twice it asks %q", got)
	}
}

// A name the story keeps using and never explains is asked for, once, and by its whole
// name.
func TestANameNobodyExplainsIsAskedFor(t *testing.T) {
	t.Parallel()
	lines := []string{"The funds of Gondi moved to Ethereum.", "Voters of Gondi backed the plan."}
	what := []string{"What is Gondi?"}
	if got := asksOf(nobody, lines...); !slices.Contains(got, what[0]) {
		t.Errorf("it asks %q", got)
	}
	if got := asksOf(everybody, lines...); slices.Contains(got, what[0]) {
		t.Errorf("of a name a reader knows it asks %q", got)
	}
	if got := asksOf(nobody, append(lines, "Gondi is a court for disputes.")...); slices.Contains(got, what[0]) {
		t.Errorf("with the name explained it asks %q", got)
	}
	if got := asksOf(nobody, lines[0]); slices.Contains(got, what[0]) {
		t.Errorf("of a name said once it asks %q", got)
	}
}
