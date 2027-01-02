package core

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// made is a web put together by hand: each line an act and what stands at its places, "stole who:hackers what:$3M".
type made struct{ *Web }

func hand(lines ...string) *made {
	m := &made{New(nil)}
	m.add(lines...)
	return m
}

func (m *made) word(s string) Word {
	u := m.At(s)
	m.Heard[u]++
	return u
}

func (m *made) add(lines ...string) {
	for _, l := range lines {
		act, rest, _ := strings.Cut(l, " ")
		h := Happening{Act: map[Word]float32{m.word(act): 1}, At: map[Place]map[Thing]float32{}, N: 1}
		for part := range strings.FieldsSeq(rest) {
			at, what, _ := strings.Cut(part, ":")
			var words []Word
			for u := range strings.SplitSeq(what, "+") {
				words = append(words, m.word(u))
			}
			h.At[m.Place(at)] = map[Thing]float32{m.bubble(words): 1}
		}
		m.Haps = append(m.Haps, h)
	}
}

func (m *made) lens(words ...string) Lens {
	l := Lens{}
	for _, w := range words {
		l[m.word(w)] = 1
	}
	return l
}

func (m *made) what(h Hap) string {
	act, _ := surest(m.Haps[h].Act, earlier)
	return m.Words[act]
}

// say is the happenings of steps, by what they are.
func (m *made) say(steps []Step) []string {
	var out []string
	for _, s := range steps {
		out = append(out, m.what(s.Hap))
	}
	return out
}

func theft() *made {
	m := hand(
		"stole who:hackers what:$3M",
		"lost who:bybit what:$3M in:december",
		"froze who:bybit what:withdrawals",
		"launched who:aave what:v5",
		"rose who:bitcoin to:$48000",
	)
	return m
}

func TestTheLightTellsWhatItFallsOn(t *testing.T) {
	m := theft()
	told := m.say(m.Tell(m.lens("stole", "bybit", "$3M"), unlearned()))
	if len(told) < 2 || slices.Contains(told, "launched") || slices.Contains(told, "rose") {
		t.Fatalf("told %v, and it is about the theft at Bybit", told)
	}
	if told := m.Tell(Lens{}, unlearned()); told != nil {
		t.Fatalf("no light told %v", told)
	}
}

func TestEnergyIsOnlyUsedUp(t *testing.T) {
	m := theft()
	law := unlearned()
	law.of[on(ends, nowhere, nowhere).number()] = -9 // it never ends by itself
	left := 1.0
	for _, s := range m.Tell(m.lens("stole", "bybit", "withdrawals"), law) {
		if s.Left > left {
			t.Fatalf("%v energy is left after a step, and there was %v before it", s.Left, left)
		}
		left = s.Left
	}
	if left > .01 {
		t.Fatalf("%v of the energy is left, and all of it was told", left)
	}
}

// again40 is a web of news that each have a cause told with the same place filled, with much beside it, and some of them
// as texts it does not hold.
func again40() (*made, []Hidden) {
	m := hand()
	for i := range 40 {
		m.add(fmt.Sprintf("stole who:crew%d what:coins%d", i, i),
			fmt.Sprintf("lost who:firm%d what:coins%d in:day%d", i, i, i),
			fmt.Sprintf("likes who:crew%d what:tea%d", i, i),
			fmt.Sprintf("owns who:crew%d what:boat%d", i, i))
	}
	var out []Hidden
	for i := range 40 {
		// The hidden text shares the words of the web, as one poured into an empty one does.
		own := &made{m.Empty()}
		own.add(fmt.Sprintf("stole who:crew%d what:coins%d", i, i), fmt.Sprintf("lost who:firm%d what:coins%d in:day%d", i, i, i))
		out = append(out, Hidden{Lens: m.lens("stole", fmt.Sprintf("crew%d", i)), Told: own.Web})
	}
	return m, out
}

func TestTellingHiddenTextsAgainTeachesTheLight(t *testing.T) {
	m, hidden := again40()
	law := m.Train(t.Context(), hidden[:30])
	s := m.shine()
	before, after := 0.0, 0.0
	for _, h := range hidden[30:] {
		before += s.Rebuilt(s.story(h.Lens, unlearned()), h)
		after += s.Rebuilt(s.story(h.Lens, law), h)
	}
	if after <= before || after < 9 {
		t.Fatalf("of 10 texts it never saw it tells %v again, and %v before it learned", after, before)
	}
	if told := slices.Sorted(slices.Values(m.say(m.Tell(hidden[35].Lens, law)))); !slices.Equal(told, []string{"lost", "stole"}) {
		t.Fatalf("it told %v, and the crew's tea and boat are no part of it", told)
	}
}

// What a story asks for next need not be missing: in some news the same place is told once more, with something else in it.
func TestTheLightLearnsToAskForWhatIsKnown(t *testing.T) {
	m := hand()
	for i := range 40 {
		m.add(fmt.Sprintf("rose who:coin%d to:low%d", i, i),
			fmt.Sprintf("reached who:coin%d to:high%d", i, i),
			fmt.Sprintf("left who:coin%d from:place%d", i, i))
	}
	var hidden []Hidden
	for i := range 40 {
		own := &made{m.Empty()}
		own.add(fmt.Sprintf("rose who:coin%d to:low%d", i, i), fmt.Sprintf("reached who:coin%d to:high%d", i, i))
		hidden = append(hidden, Hidden{Lens: m.lens("rose", fmt.Sprintf("coin%d", i)), Told: own.Web})
	}
	law := m.Train(t.Context(), hidden[:30])
	told := m.Tell(hidden[35].Lens, law)
	if got := m.say(told); !slices.Equal(got, []string{"rose", "reached"}) {
		t.Fatalf("it told %v, and the news goes on to where the coin went next", got)
	}
	worth := func(what what, at string) float64 { return law.worth(on(what, nowhere, m.Place(at))) }
	if to, from := worth(known, "to"), worth(missed, "from"); to <= from || to <= 0 {
		t.Fatalf("asking again where the coin went is worth %v, and for a place nobody named yet %v", to, from)
	}
}

func TestAStoryIsToldTheSameEveryTime(t *testing.T) {
	m, hidden := again40()
	law := m.Train(t.Context(), hidden)
	first := m.Tell(hidden[3].Lens, law)
	for range 10 {
		if again := m.Tell(hidden[3].Lens, law); !reflect.DeepEqual(first, again) {
			t.Fatalf("told %v, then %v", first, again)
		}
	}
	if again := m.Train(t.Context(), hidden); !reflect.DeepEqual(law, again) {
		t.Fatal("the same texts taught something else")
	}
}
