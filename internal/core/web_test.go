package core

import "testing"

// poured is a web of made-up news.
func poured(t *testing.T, more ...Text) *Web {
	t.Helper()
	w := New(Learn(t.Context(), append(zoo(), more...)))
	w.Pour(more...)
	return w
}

func TestTwoTellingsAreOneHappeningAndSurer(t *testing.T) {
	w := poured(t, Text{"The Herons sold the lighthouse on Monday."})
	who, heron := &w.Haps[0], w.bubble([]Word{w.At("Herons")})
	who.At[Who][heron] = .5
	w.grow(0, &Happening{Act: who.Act, At: map[Place]map[Thing]float32{Who: {heron: .5}}})
	if got := who.At[Who][heron]; got != .75 || who.N != 2 {
		t.Errorf("told %v times and sure %v, want twice and .75", who.N, got)
	}
}

func TestSayReadsTheWebAlone(t *testing.T) {
	w := poured(t, Text{"The Herons sold the lighthouse on Monday."})
	w.reader = nil
	if got, want := w.Say(0, []Place{What, Who, w.Place("on")}), "The Herons sold the lighthouse on Monday."; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
	if got, want := w.Say(0, []Place{Who, What}), "The Herons sold the lighthouse."; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
}

func TestWhatOneDidIsNotSaidOfAnother(t *testing.T) {
	w := poured(t, Text{"The Herons sold the lighthouse.", "The Otters sold the quarry."})
	if len(w.Haps) != 2 {
		t.Fatalf("%d happenings, want 2", len(w.Haps))
	}
	if got, want := w.Say(1, []Place{Who, What}), "The Otters sold the quarry."; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
}

func TestWhatIsToldNextHangsTogether(t *testing.T) {
	w := poured(t, Text{"The Herons sold the lighthouse.", "The Otters sold the quarry."}, Text{"The Badgers sold the orchard."})
	if want := (Tie{From: 0, To: 1, By: next, Sure: onward}); len(w.Ties) != 1 || w.Ties[0] != want {
		t.Errorf("tied %v, want only %v, for the third is of another text", w.Ties, want)
	}
}

func TestWhatSomebodyPlansIsSaidWithIt(t *testing.T) {
	w := poured(t)
	sold, plan, heron, mill := w.At("sell"), w.At("plan"), w.bubble([]Word{w.At("Herons")}), w.bubble([]Word{w.At("mill")})
	for _, act := range []Word{plan, sold} {
		o := Happening{Act: map[Word]float32{act: 1}, At: map[Place]map[Thing]float32{Who: {heron: 1}}}
		if act == sold {
			o.At[What] = map[Thing]float32{mill: 1}
		}
		w.join([]told{{Happening: o, tied: -1, order: []Place{Who, itself, What}}})
	}
	w.tie(Tie{From: 0, To: 1, By: w.At("to"), Sure: 1})
	if got, want := w.Say(0, []Place{Who}), "Herons plan to sell mill."; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
}
