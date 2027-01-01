package graph

import (
	"slices"
	"strings"
	"testing"
)

// woven is the web of sentences, each on a page of its own.
func woven(sentences ...string) *Web {
	var facts []Fact
	for i, s := range sentences {
		facts = append(facts, Take(Fact{ID: s, Words: s, Page: string(rune('a' + i)), Day: day(24)}))
	}
	return New(facts).Web()
}

// thingAt is the one thing of w whose words are these, in small letters.
func thingAt(t *testing.T, w *Web, words string) int {
	t.Helper()
	at := slices.IndexFunc(w.Things, func(n Node) bool { return strings.EqualFold(n.Words, words) })
	if at < 0 {
		t.Fatalf("no %q among %+v", words, w.Things)
	}
	return at
}

// bridged says that a bridge of w ends at both things.
func bridged(w *Web, a, b int) bool {
	return slices.ContainsFunc(w.Bridges, func(br Bridge) bool {
		at := func(thing int) bool {
			return slices.ContainsFunc(br.Ends, func(e End) bool { return e.Thing == thing })
		}
		return at(a) && at(b)
	})
}

// A story is followed from what one page tells of a thing to what the next one does, so
// both have to end at the same thing however they write it.
func TestPagesMeetAtTheThingTheyBothTellOf(t *testing.T) {
	t.Parallel()
	w := woven(
		"Attackers drained $2.8 million from Butter Network.",
		"ButterNetwork paused the router.",
		"Blockaid puts the loss at $2.8M.",
		"Curve paused the pool and every other router.",
		"Users left the routers.",
	)
	butter := thingAt(t, w, "Butter Network")
	if got := w.Pages(butter); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Butter Network is told of on %v", got)
	}
	if got := w.Pages(thingAt(t, w, "$ 2.8 million")); !slices.Equal(got, []string{"a", "c"}) {
		t.Errorf("$2.8 million is told of on %v", got)
	}
	if !bridged(w, thingAt(t, w, "Attackers"), butter) || !bridged(w, butter, thingAt(t, w, "router")) {
		t.Errorf("no bridge from the attackers over Butter Network to the router: %+v", w.Bridges)
	}
	if got := w.Pages(thingAt(t, w, "router")); !slices.Equal(got, []string{"b", "d", "e"}) {
		t.Errorf("the router is told of on %v, one and several alike", got)
	}
	if bridged(w, butter, thingAt(t, w, "pool")) {
		t.Error("what Curve paused is joined to Butter Network")
	}
}

// Or what is told of an exploit never leads to whom it hit.
func TestANameInsideAThingIsAThingToo(t *testing.T) {
	t.Parallel()
	w := woven("The Butter Network exploit drained 179 wallets.")
	butter, exploit, wallets := thingAt(t, w, "Butter Network"), thingAt(t, w, "exploit"), thingAt(t, w, "wallets")
	if !bridged(w, butter, exploit) || !bridged(w, butter, wallets) {
		t.Errorf("Butter Network is not joined to both: %+v", w.Bridges)
	}
	if !w.Things[butter].Name || w.Things[exploit].Name {
		t.Error("Butter Network is a name and the exploit is none")
	}
}

// "It" would join everything to everything.
func TestWhatJoinsNoTwoThingsIsNoBridge(t *testing.T) {
	t.Parallel()
	w := woven("It paused.", "It paused them.", "Aave paused.")
	if len(w.Bridges) != 0 || len(w.Things) != 0 {
		t.Errorf("bridges %+v between %+v", w.Bridges, w.Things)
	}
	if len(w.Facts) != 3 {
		t.Errorf("%d facts kept, want 3", len(w.Facts))
	}
}

func TestAShortNameIsTheLongOneItMostlyStandsFor(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		sentences   []string
		short, long string
		one         bool
	}{
		"one long name": {[]string{
			"Attackers drained Butter Network.", "Butter Network paused the router.", "Butter warned the users.",
		}, "Butter", "Butter Network", true},
		"a long name told once": {[]string{"Kathleen Allman sued the board.", "Allman won the case."}, "Allman", "Kathleen Allman", false},
		"two people of one name": {[]string{
			"Kathleen Allman sued the board.", "Kathleen Allman won the case.", "Nathan Allman founded the company.", "Nathan Allman left the company.", "Allman runs the company.",
		}, "Allman", "Kathleen Allman", false},
		"a name told of more by itself": {[]string{
			"The Ethereum Foundation sold ether.", "The Ethereum Foundation paid the team.", "Ethereum raised the limit.", "Ethereum cut the fees.", "Ethereum runs the fork.",
		}, "Ethereum", "Ethereum Foundation", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := woven(c.sentences...)
			had := slices.ContainsFunc(w.Things, func(n Node) bool { return n.Words == c.short })
			if had == c.one {
				t.Errorf("%s is a thing of its own: %v", c.short, had)
			}
			long := w.Pages(thingAt(t, w, c.long))
			last := string(rune('a' + len(c.sentences) - 1))
			if slices.Contains(long, last) != c.one {
				t.Errorf("%s is told of on %v", c.long, long)
			}
			// The sentence says what it said, whatever it is joined to.
			if f := w.Facts[len(w.Facts)-1]; f.Words != c.sentences[len(c.sentences)-1] {
				t.Errorf("the sentence became %q", f.Words)
			}
		})
	}
}
