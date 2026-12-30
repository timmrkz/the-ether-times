package grammar

import (
	"strings"
	"testing"
)

// placeOf is the place of a sentence that has words in it.
func placeOf(t *testing.T, sentence, words string) Place {
	t.Helper()
	for _, f := range Facts(sentence) {
		for _, p := range f.Places {
			all, much := "", p.Much(sentence)
			if len(p.Words) > 0 {
				all = sentence[p.Words[0].From:p.Words[len(p.Words)-1].To]
			}
			if strings.Contains(much, words) || strings.Contains(all, words) {
				return p
			}
		}
	}
	t.Fatalf("no place of %q holds %q", sentence, words)
	return Place{}
}

func TestTwoPlacesAreOneTwoOrCantBeTold(t *testing.T) {
	const one, two, open = "one", "two", "can't tell"
	for _, c := range []struct {
		name         string
		a, inA, b, y string
		want         string
		wider        int
	}{
		{"a name and itself", "Kraken runs Ink.", "Kraken", "Ink was launched by Kraken.", "Kraken", one, 0},
		{"two names", "Kraken runs Ink.", "Kraken", "Coinbase runs Base.", "Coinbase", two, 0},
		{"a name told shorter", "Hylo raised $5 million.", "Hylo", "Hylo Protocol raised $5 million.", "Hylo", one, 1},
		{"two of one family", "World Liberty Financial raised $5 million.", "World Liberty", "World Liberty Payments raised $5 million.", "World Liberty", two, 0},
		{"a thing in other letters", "It offers direct staking.", "staking", "It offers Direct Staking.", "Staking", one, 0},
		{"an amount told rounder", "BitMine holds 6 million ETH.", "6 million", "BitMine holds 6,109,405 ETH.", "6,109,405", one, 1},
		{"an amount and one near it", "It raised $900 million.", "900", "It raised $899.35 million.", "899.35", one, 1},
		{"two amounts", "It raised $20 million.", "20", "It raised $30 million.", "30", two, 0},
		{"a share and money", "Fees fell by 7%.", "7", "Fees fell by $7.", "7", open, 0},
		{"dollars and ether", "It lost $12 million.", "12", "It lost 4,000 ETH.", "4,000", open, 0},
		{"a day and its month", "It launched in December.", "December", "It launched on 13 December.", "December", one, 1},
		{"two days", "It launched on 12 December.", "12 December", "It launched on 13 December.", "13 December", two, 0},
		{"a day and a weekday", "It launched on Monday.", "Monday", "It launched on 13 December.", "13 December", open, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a, b := placeOf(t, c.a, c.inA), placeOf(t, c.b, c.y)
			got, back := SamePlace(a, b, nil), SamePlace(b, a, nil)
			say := open
			if got.Same > maybe {
				say = one
			} else if got.Other >= maybe && got.Other > got.Same && (got.Other > maybe || got.Same > 0) {
				say = two
			}
			if say != c.want || got.Wider != c.wider {
				t.Errorf("%q beside %q is %s, %+v, want %s, wider %d", c.inA, c.y, say, got, c.want, c.wider)
			}
			if back.Same != got.Same || back.Other != got.Other || back.Wider != -got.Wider {
				t.Errorf("turned round it says %+v, not %+v", back, got)
			}
		})
	}
}

func TestAWordFewTextsHaveTellsMoreOfWhatTwoThingsShare(t *testing.T) {
	t.Parallel()
	a, b := placeOf(t, "The Glamsterdam upgrade shipped.", "Glamsterdam"), placeOf(t, "Glamsterdam shipped.", "Glamsterdam")
	plain := SamePlace(a, b, nil)
	rare := SamePlace(a, b, func(w string) float64 {
		if w == "glamsterdam" {
			return 9
		}
		return 1
	})
	if rare.Same <= plain.Same {
		t.Errorf("with the name rare it is one at %.2f, without at %.2f", rare.Same, plain.Same)
	}
}

func TestHowMuchAndWhichDayAreNewsAndALongerNameIsNot(t *testing.T) {
	t.Parallel()
	// Many things are called a protocol, and few Hylo.
	rare := Rare(func(word string) float64 {
		if word == "protocol" {
			return 0.2
		}
		return 1
	})
	for _, c := range []struct {
		a, inA, b, y string
		told, back   bool
	}{
		{"It moved 1,026,962 USDC.", "USDC", "Circle froze USDC.", "USDC", false, true},
		{"BitMine holds 6,109,405 ETH.", "6,109,405", "BitMine holds 6 million ETH.", "6 million", false, true},
		{"It launched on 13 December.", "December", "It launched in December.", "December", false, true},
		{"Hylo Protocol raised $5 million.", "Hylo", "Hylo raised $5 million.", "Hylo", true, true},
		{"Tron Inc. shares fell.", "shares", "The shares fell.", "shares", false, true},
		{"Thieves emptied the Harmony bridge.", "bridge", "Thieves emptied the bridge.", "bridge", false, true},
		{"Quantum exposure rose.", "exposure", "The exposure rose.", "exposure", false, true},
		{"It raised $20 million.", "20", "It raised $30 million.", "30", false, false},
	} {
		a, b := placeOf(t, c.a, c.inA), placeOf(t, c.b, c.y)
		if got := SamePlace(a, b, rare); got.Told >= maybe != c.told {
			t.Errorf("%q told by %q is %+v, want told %v", c.a, c.b, got, c.told)
		}
		if got := SamePlace(b, a, rare); got.Told >= maybe != c.back {
			t.Errorf("%q told by %q is %+v, want told %v", c.b, c.a, got, c.back)
		}
	}
}

func TestAPlaceThatOnlyPointsIsNobody(t *testing.T) {
	t.Parallel()
	if got := SamePlace(placeOf(t, "It runs Ink.", "It"), placeOf(t, "Kraken runs Ink.", "Kraken"), nil); got != (Alike{}) {
		t.Errorf("it beside Kraken says %+v, want nothing", got)
	}
}
