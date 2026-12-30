package graph

import (
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/grammar"
)

// small is which small fact of f has the word act.
func small(t *testing.T, f Fact, act string) int {
	t.Helper()
	at := slices.IndexFunc(f.Small, func(s grammar.Fact) bool { return strings.Contains(s.Act.Word, act) })
	if at < 0 {
		t.Fatalf("no act %q in %q: %+v", act, f.Words, f.Small)
	}
	return at
}

// known says whether b's sentence told what the small fact of a's with the word act tells.
func known(t *testing.T, a, b Fact, act string) bool {
	t.Helper()
	at := small(t, a, act)
	for j := range b.Small {
		if Told(a, at, b, j, nil, nil).Known() {
			return true
		}
	}
	return false
}

// TestAFactIsKnownWhenAllOfItWasTold: a new fact taken for known is news lost, so one
// place that is other or can't be told leaves it new. Each case that is not known differs
// from one that is by one thing.
func TestAFactIsKnownWhenAllOfItWasTold(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, now, act, before string
		known                  bool
	}{
		{"told twice", "Kraken acquired Bitstamp for $200 million.", "acquired", "Kraken acquired Bitstamp for $200 million.", true},
		{"less of it now", "Kraken acquired Bitstamp.", "acquired", "Kraken acquired Bitstamp for $200 million.", true},
		{"turned round", "Bitstamp was acquired by Kraken.", "acquired", "Kraken acquired Bitstamp for $200 million.", true},
		{"more of it now", "Kraken acquired Bitstamp for $200 million.", "acquired", "Kraken acquired Bitstamp.", false},
		{"another amount", "Kraken acquired Bitstamp for $300 million.", "acquired", "Kraken acquired Bitstamp for $200 million.", false},
		{"somebody else", "Coinbase acquired Bitstamp for $200 million.", "acquired", "Kraken acquired Bitstamp for $200 million.", false},
		{"to somebody else", "Kraken acquired Deribit for $200 million.", "acquired", "Kraken acquired Bitstamp for $200 million.", false},
		{"the other way round", "Bitstamp acquired Kraken for $200 million.", "acquired", "Kraken acquired Bitstamp for $200 million.", false},
		{"the other way round, in a part of it", "Coinbase cash took a bug.", "took", "A small amount of Coinbase cash was taken through a bug.", false},
		{"not", "Kraken has not acquired Bitstamp.", "acquired", "Kraken acquired Bitstamp.", false},
		{"happened, was planned", "Kraken acquired Bitstamp.", "acquired", "Kraken will acquire Bitstamp.", false},
		{"another act", "Kraken sued Bitstamp.", "sued", "Kraken acquired Bitstamp.", false},
		{"another day", "Kraken paused withdrawals on December 20.", "paused", "Kraken paused withdrawals on December 9.", false},
		{"the same day", "Kraken paused withdrawals on December 9.", "paused", "Kraken paused withdrawals on December 9.", true},
		{"one place alone", "Kraken paused.", "paused", "Kraken paused withdrawals on December 9.", false},
		{"the month alone now", "Kraken paused withdrawals in December.", "paused", "Kraken paused withdrawals on December 9.", true},
		{"the day too now", "Kraken paused withdrawals on December 9.", "paused", "Kraken paused withdrawals in December.", false},
		{"an amount and nobody's name", "Attackers drained $86.4 million.", "drained", "Attackers drained $86.4 million.", false},
		{"an amount, of the same", "Attackers drained $86.4 million as Euler paused.", "drained", "Euler paused, and attackers drained $86.4 million.", true},
		{"nobody is named", "Users moved assets.", "moved", "Users moved assets.", false},
		{"who is not said", "It acquired Bitstamp for $200 million.", "acquired", "Kraken acquired Bitstamp for $200 million.", false},
		{"said, and not what", "Coinbase told users that customer funds are safe.", "told", "Coinbase told users that withdrawals are paused.", false},
		{"what a thing is", "Paribu is a Turkish exchange.", "is", "Paribu is a Turkish exchange.", false},
	} {
		if got := known(t, fact("a", c.now, 22), fact("b", c.before, 21), c.act); got != c.known {
			t.Errorf("%s: %q after %q known %v, not %v", c.name, c.now, c.before, got, c.known)
		}
	}
}

// TestADayIsReadFromItsPage: "yesterday" on two pages of other days is two days.
func TestADayIsReadFromItsPage(t *testing.T) {
	t.Parallel()
	words := "Kraken paused withdrawals yesterday."
	if known(t, fact("a", words, 22), fact("b", words, 20), "paused") {
		t.Error("the 21st taken for the 19th")
	}
	if !known(t, fact("a", words, 22), fact("b", words, 22), "paused") {
		t.Error("one day not taken for itself")
	}
	if !known(t, fact("a", words, 22), fact("b", "Kraken paused withdrawals on December 21.", 21), "paused") {
		t.Error("yesterday on the 22nd not taken for the 21st")
	}
}
