package bubbles

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func textOf(of string, lines ...string) Text {
	t := Text{Of: of, Day: time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)}
	for _, l := range lines {
		t.Lines = append(t.Lines, strings.Fields(l))
	}
	return t
}

// saidWith is every line spelled stands in, written out again as its text's name, its line and
// its words, those with a large letter with one.
func saidWith(s *Space, spelled string) []string {
	w, ok := s.Find(spelled)
	if !ok {
		return nil
	}
	var out []string
	for _, t := range s.Tellings(w) {
		words := []string{t.Of, string(rune('0' + t.Line))}
		for _, p := range t.Places {
			word := s.Spelled(p.Word())
			if p.Large() {
				word = strings.ToUpper(word[:1]) + word[1:]
			}
			words = append(words, word)
		}
		out = append(out, strings.Join(words, " "))
	}
	return out
}

func TestAWordLeadsToEveryLineToldWithIt(t *testing.T) {
	var s Space
	s.Pour(textOf("a", "Binance Wallet adds staking .", "The wallet is not new ."))
	s.Pour(textOf("b", "A wallet on Binance holds the wallet keys"))
	for word, want := range map[string][]string{
		// Nothing is left out: the marks, the small words and the no are there.
		"not": {"a 1 The wallet is not new ."},
		// A line that says the word twice is one line.
		"Wallet":  {"a 0 Binance Wallet adds staking .", "a 1 The wallet is not new .", "b 0 A wallet on Binance holds the wallet keys"},
		"binance": {"a 0 Binance Wallet adds staking .", "b 0 A wallet on Binance holds the wallet keys"},
		"solana":  nil,
	} {
		if got := saidWith(&s, word); !slices.Equal(got, want) {
			t.Errorf("%s leads to %q, want %q", word, got, want)
		}
	}
	w, _ := s.Find("keys")
	if got := s.Tellings(w)[0].Day; !got.Equal(time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("the line is of %s, want the day of its text", got)
	}
	// binance, wallet, adds, staking, the full stop, the, is, not, new, a, on, holds, keys
	if got, want := s.Size(), (Size{Texts: 2, Tellings: 3, Words: 13, Places: 19}); got != want {
		t.Errorf("the space holds %+v, want %+v", got, want)
	}
}

// What is forgotten is people's words, so none of it may stay, a name told nowhere else above all.
func TestAForgottenTextLeavesNoWord(t *testing.T) {
	var s Space
	s.Pour(textOf("a", "Alice wrote this"))
	s.Pour(textOf("b", "Bob wrote this"))
	s.Pour(textOf("c", "Carol left"))
	alice, _ := s.Find("alice")
	s.Forget("a", "c", "never poured")
	if got := saidWith(&s, "alice"); got != nil || s.Spelled(alice) != "" || s.Tellings(alice) != nil {
		t.Errorf("alice still leads to %q and is spelled %q", got, s.Spelled(alice))
	}
	if got, want := saidWith(&s, "wrote"), []string{"b 0 Bob wrote this"}; !slices.Equal(got, want) {
		t.Errorf("wrote leads to %q, want %q", got, want)
	}
	// Whoever still holds the number of a forgotten word is never led to another.
	s.Pour(textOf("d", "Dave came"))
	if got := s.Spelled(alice); got != "" {
		t.Errorf("alice's number is %q now, want nobody's", got)
	}
	if got, want := s.Size(), (Size{Texts: 2, Tellings: 2, Words: 5, Places: 5}); got != want {
		t.Errorf("the space holds %+v, want %+v", got, want)
	}
}

func TestATextPouredAgainTakesItsOwnPlace(t *testing.T) {
	var s Space
	s.Pour(textOf("a", "the teaser"))
	s.Pour(textOf("a", "the whole article"))
	if got, want := saidWith(&s, "the"), []string{"a 0 the whole article"}; !slices.Equal(got, want) {
		t.Errorf("the leads to %q, want %q", got, want)
	}
	if _, ok := s.Find("teaser"); ok {
		t.Error("teaser is still known, want it gone with the text it was in")
	}
}

// What a reader adds to a line it was given is its own.
func TestALineIsNotWrittenInto(t *testing.T) {
	var s Space
	s.Pour(textOf("a", "Lido pays", "Aave votes"))
	lido, _ := s.Find("lido")
	_ = append(s.Tellings(lido)[0].Places, Place(lido))
	if got, want := saidWith(&s, "votes"), []string{"a 1 Aave votes"}; !slices.Equal(got, want) {
		t.Errorf("votes leads to %q, want %q", got, want)
	}
}

// A story reads the space while a Collect pours and forgets.
func TestASpaceReadWhileItIsPouredInto(t *testing.T) {
	var s Space
	s.Pour(textOf("kept", "Lido pays"))
	var all sync.WaitGroup
	for _, of := range []string{"a", "b", "c", "d"} {
		all.Go(func() {
			for range 50 {
				s.Pour(textOf(of, "Lido pays "+of))
				s.Forget(of)
			}
		})
		all.Go(func() {
			for range 50 {
				if got := saidWith(&s, "lido"); len(got) == 0 || got[0] != "kept 0 Lido pays" {
					t.Errorf("lido leads to %q, want the line that stays first", got)
				}
				s.Size()
			}
		})
	}
	all.Wait()
	if got, want := s.Size(), (Size{Texts: 1, Tellings: 1, Words: 2, Places: 2}); got != want {
		t.Errorf("the space holds %+v, want %+v", got, want)
	}
}
