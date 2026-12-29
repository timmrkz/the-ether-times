package timings

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/engine/trace"
)

// Every moment of a run is counted once: asks beside each other share it, and
// a wait counts only where no ask goes on.
func TestARunsTimeIsSplitWithNothingCountedTwice(t *testing.T) {
	for name, c := range map[string]struct {
		steps []step
		want  []Spent
	}{
		"two asks at once share the time": {
			[]step{ask("the notes of a page", 0, 0, 100, 300), ask("the plan of the next pages", 200, 0, 100, 300)},
			[]Spent{{"planning the next pages", 300}, {"everything else", 700}}},
		"an ask waits beside one that goes on": {
			[]step{ask("the plan of the next pages", 0, 0, 100, 500), ask("the sorting of the facts", 0, 600, 100, 100)},
			[]Spent{{"planning the next pages", 600}, {"sorting the facts", 200}, {"everything else", 200}}},
		"nothing goes on while it waits": {
			[]step{ask("the plan of the next pages", 0, 400, 100, 100)},
			[]Spent{{"waiting for the language model", 400}, {"planning the next pages", 200}, {"everything else", 400}}},
		"an ask nobody named is of its step": {
			[]step{{name: "note a page", ms: 700, in: []step{ask("something new", 100, 0, 100, 400)}}},
			[]Spent{{"reading pages", 700}, {"everything else", 300}}},
		"an ask about something else than its step": {
			[]step{{name: "note a page", ms: 1000, in: []step{ask("why the story happened", 400, 0, 100, 500)}}},
			[]Spent{{"looking for the reason", 600}, {"reading pages", 400}}},
		"the time in line is no time of it": {
			[]step{{name: "follow the trails", ms: 900, in: []step{{name: "wait in line", at: 200, ms: 400}}}},
			[]Spent{{"following news to its start", 500}, {"everything else", 100}}},
		"loading the model inside of an ask": {
			[]step{{name: "ask", ms: 1000, more: `"ask":"the plan of the next pages"`, in: []step{{name: "wait for the language model to load", ms: 700}}}},
			[]Spent{{"loading the language model", 700}, {"planning the next pages", 300}}},
	} {
		t.Run(name, func(t *testing.T) {
			f := &file{app: "a"}
			f.ran(noon, step{name: "research", ms: 1000, in: c.steps})
			if got := page(t, "a", f).Runs[0].Parts; !slices.Equal(got, c.want) {
				t.Errorf("the time went into %+v, want %+v", got, c.want)
			}
		})
	}
}

// Two asks of which each has half: in the overlap of two that both go on each
// has its share.
func TestAsksAtOnceShareTheirTime(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "research", ms: 1000, in: []step{ask("the sorting of the facts", 0, 0, 100, 500), ask("the plan of the next pages", 200, 0, 100, 700)}})
	want := []Spent{{"planning the next pages", 600}, {"sorting the facts", 400}}
	if got := page(t, "a", f).Runs[0].Parts; !slices.Equal(got, want) {
		t.Errorf("the time went into %+v, want %+v", got, want)
	}
}

// Of a Collect that took far longer the page says which part did, and that it
// had more stories to judge where that is why.
func TestASlowRunSaysWhatItTookLongerFor(t *testing.T) {
	usual := func(f *file) {
		for h := range 5 {
			f.ran(noon.Add(time.Duration(h)*time.Hour), collect(quick(), 40, 1000))
		}
	}
	for name, c := range map[string]struct {
		slow step
		want []Cause
	}{
		"more stories":                      {collect(quick(), 130, 1000), []Cause{{Part: "judging the stories", MS: 130_000, Usual: 40_000, Of: 130, UsualOf: 40}}},
		"each story took longer":            {collect(quick(), 40, 3000), []Cause{{Part: "judging the stories", MS: 120_000, Usual: 40_000}}},
		"more stories that took longer too": {collect(quick(), 60, 3000), []Cause{{Part: "judging the stories", MS: 180_000, Usual: 40_000}}},
		"a slow source and more stories":    {collect(quick(41_000), 80, 1000), []Cause{{Part: "judging the stories", MS: 80_000, Usual: 40_000, Of: 80, UsualOf: 40}, {Part: "reading the sources", MS: 41_000, Usual: 1000}}},
		"a little slower":                   {collect(quick(), 48, 1000), []Cause{}},
	} {
		t.Run(name, func(t *testing.T) {
			f := &file{app: "a"}
			usual(f)
			key := f.ran(noon.Add(6*time.Hour), c.slow)
			p := page(t, "a", f)
			if got := p.Runs[0]; got.Key != key || !slices.Equal(got.Why, c.want) {
				t.Errorf("it took longer for %+v, want %+v", got.Why, c.want)
			}
			if k := p.Kinds[0]; k.Usual != 41_000 || !slices.Equal(k.Parts, []Spent{{"judging the stories", 40_000}, {"reading the sources", 1000}}) {
				t.Errorf("usual is %+v", k)
			}
		})
	}
}

// Before there are enough runs nothing is usual and nothing slow, and one
// that failed or was stopped says nothing of how long they take.
func TestOnlyWhatWasDoneSaysWhatIsUsual(t *testing.T) {
	f := &file{app: "a"}
	for h, end := range []trace.Outcome{trace.Done, trace.Stopped, trace.Failed, trace.Done, trace.Done} {
		ms := int64(10_000)
		if end != trace.Done {
			ms = 900_000
		}
		f.ran(noon.Add(time.Duration(h)*time.Hour), step{name: "write", ms: ms, end: end})
	}
	if p := page(t, "a", f); p.Kinds[0].Usual != 0 {
		t.Errorf("three that were done say %+v", p.Kinds[0])
	}
	f.ran(noon.Add(6*time.Hour), step{name: "write", ms: 10_000})
	p := page(t, "a", f)
	if p.Kinds[0].Usual != 10_000 {
		t.Errorf("four that were done say %+v", p.Kinds[0])
	}
	for _, r := range p.Runs {
		if r.Far || len(r.Why) != 0 {
			t.Errorf("the run %+v is slow", r)
		}
	}
}

// Of Dictate the user waits for the words alone, from Stop on. How long they
// spoke is no time of the app.
func TestADictateTakesWhatComesAfterStop(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "dictate", ms: 90_300, in: []step{{name: "open the microphone", ms: 200}, {name: "write down the rest", at: 90_000, ms: 300}}})
	if r := page(t, "a", f).Runs[0]; r.Took != 300 || r.MS != 90_300 || len(r.Parts) != 0 {
		t.Errorf("the Dictate is %+v", r)
	}
}

// One source that answers late keeps the whole Collect waiting, and it is
// named with how long the Collect waited for it, not how long it took.
func TestASourceThatHoldsUpACollectIsNamed(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, collect([]int64{1000, 3000, 5000, 7000, 9000, 11_000, 13_000, 15_000, 17_000}, 5, 100))
	f.ran(noon.Add(time.Hour), collect(quick(31_000), 5, 100))
	p := page(t, "a", f)
	if held, steady := p.Runs[0], p.Runs[1]; held.Held != 11 || held.HeldMS != 30_000 || steady.Held != 0 {
		t.Errorf("the Collects were held up by %d for %d ms and by %d, want 11 for 30,000 and none", held.Held, held.HeldMS, steady.Held)
	}
}

// A run says what an ask of it waited behind for long, and how many answers
// did not fit and were asked for again.
func TestARunSaysWhatItWaitedForAndAskedAgain(t *testing.T) {
	f := &file{app: "a"}
	find := f.ran(noon, step{name: "find sources", ms: 900_000, end: trace.Running})
	behind := strings.TrimPrefix(find, "a/")
	f.ran(noon.Add(time.Minute), step{name: "write", ms: 300_000, in: []step{
		{name: "ask", ms: 290_000, more: `"ask":"the drafts of a story"`, in: []step{{name: "wait for a slot", ms: 270_000, more: fmt.Sprintf(`"behind":"%s %s"`, behind, behind)}}},
		{name: "ask", at: 290_000, ms: 6000, more: `"ask":"the drafts of a story","fits":false`}}})
	p := page(t, "a", f)
	if r := p.Runs[0]; r.Behind != "find sources" || r.Again != 1 || r.AgainMS != 6000 {
		t.Errorf("the Write is %+v", r)
	}
	if len(p.Behind) != 1 || p.Behind[0].Name != "find sources" || p.Behind[0].All != 270_000 {
		t.Errorf("the asks waited behind %+v", p.Behind)
	}
}

// What the model's time went into is what it read and wrote, with no wait.
func TestTheModelsTimeLeavesTheWaitOut(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "write", ms: 10, in: []step{ask("one", 0, 100, 200, 400), ask("one", 0, 0, 100, 100), ask("two", 0, 0, 1, 1)}})
	if got, want := page(t, "a", f).Asks, []Sum{{"one", 2, 800}, {"two", 1, 2}}; !slices.Equal(got, want) {
		t.Errorf("the model's time went into %+v, want %+v", got, want)
	}
}

// What failed with none of its kind done since is wrong still, whatever else went
// through, and one done after it says it is over.
func TestWhatFailedIsStuckUntilOneGoesThrough(t *testing.T) {
	f := &file{app: "a"}
	for h, s := range []step{{name: "write", end: trace.Failed}, {name: "write"}, {name: "collect", end: trace.Failed}, {name: "write", end: trace.Failed}, {name: "write", end: trace.Stopped}, {name: "write", end: trace.Failed}} {
		s.ms = 1000
		f.ran(noon.Add(time.Duration(h)*time.Hour), s)
	}
	var got []bool
	for _, r := range slices.Backward(page(t, "a", f).Runs) {
		got = append(got, r.Stuck)
	}
	if want := []bool{false, false, true, true, false, true}; !slices.Equal(got, want) {
		t.Errorf("stuck are %v, want %v", got, want)
	}
}

// A card with a day a point says what the day took longer for, by the run in the
// middle of it, and nothing of a day that was as usual. Research of a story
// researched before is left out.
func TestASlowDaySaysWhatItTookLongerFor(t *testing.T) {
	f := &file{app: "a"}
	day := func(d int, reading ...int64) {
		for h, ms := range reading {
			f.ran(noon.AddDate(0, 0, d).Add(time.Duration(h)*time.Hour), step{name: "research", ms: ms + 10_000, more: fmt.Sprintf(`"story":"s%d"`, 10*d+h%5), in: []step{
				{name: "read a page", ms: ms}, {name: "check the facts", at: ms, ms: 10_000}}})
		}
	}
	for d := range 5 {
		day(d, 20_000, 20_000)
	}
	// Five first ones, and seven of the same stories again, which say nothing of the day.
	day(5, 60_000, 60_000, 60_000, 60_000, 60_000, 5000, 5000, 5000, 5000, 5000, 5000, 5000)
	var points []Point
	for _, m := range page(t, "a", f).Measures {
		if m.Key == "research" {
			points = m.Points
		}
	}
	for i, p := range points {
		want := []Cause(nil)
		if i == len(points)-1 {
			want = []Cause{{Part: "reading pages", MS: 60_000, Usual: 20_000}}
		}
		if !slices.Equal(p.Why, want) {
			t.Errorf("day %d took longer for %+v, want %+v", i, p.Why, want)
		}
	}
	if len(points) < 2 {
		t.Errorf("the days are %+v", points)
	}
}
