package timings

import (
	"testing"
	"time"

	"ethertimes/engine/trace"
)

// What the memory of words took stands beside what the language model took, from the runs of the app and of the
// Laboratory. Only news that came in as the app worked changed it.
func TestTheMemoryOfWordsStandsBesideTheLanguageModel(t *testing.T) {
	f := &file{app: "a"}
	collected := f.ran(noon.Add(-5*time.Hour), step{name: collecting, ms: 9000, in: pours(6000, 2000, 1_600_000, 1_600_000, 48_000)})
	f.ran(noon.Add(-4*time.Hour), step{name: researching, ms: 90_000, more: `"story":"s"`, in: append(pours(1000, 100, 50_000, 1_650_000, 48_500),
		step{name: drafting, at: 2000, ms: 36_000, more: `"wanted":4`, in: []step{ask("the drafts of a story", 2000, 0, 6000, 30_000)}})})
	tried := f.ran(noon.Add(-3*time.Hour), tries(4))

	p := page(t, "b", f)
	want := MemoryModel{
		Texts: 1_490_000 / 240, Words: 46_900, Bytes: 1_490_000 * 17, Telling: 89_000_000, Changed: 2,
		Poured: 1_600_000 + 50_000 + 2*1_490_000, Pouring: 2000 + 100 + 2*1850,
		Bubbles: 391_200, Gathering: 940, Told: 477, Wording: 1270,
		// An ask reads 300 tokens, see ask.
		Read: 300 + 4*300, Reading: 6000 + 4*260, Draft: 9000,
	}
	if p.Memory != want {
		t.Errorf("the memory is\n%+v, want\n%+v", p.Memory, want)
	}
	for key, want := range map[string][]Point{
		"knows": {{Run: collected, Value: 48_000, Of: 1_600_000 / 240}, {Value: 48_500, Of: 1_650_000 / 240}, {Run: tried, Value: 46_900, Of: 1_490_000 / 240}},
		"pour":  {{Run: collected, Value: 2000, Of: 1_600_000 / 240}, {Value: 100, Of: 50_000 / 240}, {Run: tried, Value: 1850, Of: 1_490_000 / 240}},
		"learn": {{Run: tried, Value: 7700, Of: 171}},
		"light": {{Run: tried, Value: 477, Of: 4}},
	} {
		got := measure(t, p, key).Points
		if len(got) != len(want) {
			t.Errorf("%s has %d points, want %d", key, len(got), len(want))
			continue
		}
		for i, w := range want {
			if g := got[i]; g.Value != w.Value || g.Of != w.Of || w.Run != "" && g.Run != w.Run {
				t.Errorf("point %d of %s is %+v, want %+v", i+1, key, g, w)
			}
		}
	}
}

// The Laboratory tells of two evenings in a run, the later with more news and more sent stories. Each card
// says the count its own number is of, and the row beside the language model the very time of the card, as on the
// user's Mac on 1 January 2027.
func TestTheCountOfACardIsOfItsNumber(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon.Add(-5*time.Hour), step{name: trying, ms: 2000, in: []step{{name: shining, ms: 488}}})
	f.ran(noon.Add(-3*time.Hour), step{name: trying, ms: 64_114, in: append(append(
		pours(0, 1058, 1_597_708, 1_597_708, 50_653), step{name: learning, at: 1100, ms: 9528, more: `"stories":123,"pages":82`}, step{name: shining, at: 11_000, ms: 578}),
		append(pours(30_000, 1238, 1_705_011, 1_705_011, 52_428), step{name: learning, at: 31_300, ms: 11_750, more: `"stories":131,"pages":78`}, step{name: shining, at: 44_000, ms: 788})...)})
	p := page(t, "b", f)
	for key, want := range map[string]Point{"knows": {Value: 52_428, Of: 1_705_011 / 240}, "pour": {Value: 1238, Of: 1_705_011 / 240}, "learn": {Value: 9528, Of: 123}, "light": {Value: 578, Of: 2}} {
		points := measure(t, p, key).Points
		if got := points[len(points)-1]; got.Value != want.Value || got.Of != want.Of {
			t.Errorf("%s says %v of %d, want %v of %d", key, got.Value, got.Of, want.Value, want.Of)
		}
	}
	if p.Memory.Told != 578 {
		t.Errorf("the row says %d ms a story, and the card 578", p.Memory.Told)
	}
}

// The first pouring of a start takes in everything and the next a few texts, so none of them is slow.
func TestAPouringIsNotHeldAgainstAnother(t *testing.T) {
	f := &file{app: "a"}
	for i, ms := range []int64{90, 100, 110, 100, 90, 2000} {
		f.ran(noon.Add(time.Duration(i-9)*time.Hour), step{name: collecting, ms: 9000, in: pours(6000, ms, 1000, 1_600_000, 48_000)})
	}
	m := measure(t, page(t, "b", f), "pour")
	if last := m.Points[len(m.Points)-1]; last.Value != 2000 || last.Far || m.Usual != 0 {
		t.Errorf("the last is %+v, usually %v", last, m.Usual)
	}
}

// The builds before the steps were told apart timed the pouring inside the learning, and said of a
// pouring only how many texts went in. Neither is a time to hold beside the ones of now.
func TestTheStepsOfAnOlderBuildAreNotMixedIn(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon.Add(-5*time.Hour), step{name: collecting, ms: 9000, in: []step{{name: pouring, ms: 1900, more: `"texts":6000`}, {name: pouring, at: 2000, ms: 90, more: `"texts":0`}}})
	f.ran(noon.Add(-3*time.Hour), step{name: trying, ms: 12_000, in: []step{{name: learning, ms: 10_000}, {name: shining, at: 10_000, ms: 500, end: trace.Failed}}})
	p := page(t, "b", f)
	if want := (MemoryModel{Changed: 1}); p.Memory != want {
		t.Errorf("the memory is %+v, want %+v", p.Memory, want)
	}
	for _, key := range []string{"knows", "pour", "learn", "light"} {
		if m := measure(t, p, key); len(m.Points) != 0 {
			t.Errorf("%s has the points %+v", key, m.Points)
		}
	}
}
