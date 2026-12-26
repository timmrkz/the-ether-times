package timings

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/engine/trace"
)

// noon is the day the tests look back from, on a Mac in Berlin.
var noon = time.Date(2026, 12, 25, 12, 0, 0, 0, time.FixedZone("", 3600))

// file is a timings.log being written: one start of the app, each step a
// line, as cmd/ethertimes-app/timings.go writes them.
type file struct {
	strings.Builder
	app  string
	next int
	// build is the build the runs are of, b where it is not said.
	build string
	// mac is what a run and the steps right under it say of the Mac at a
	// moment, nothing where there is none.
	mac func(at time.Time, name string, run bool) string
}

// step is a step of a run, at and ms from its beginning, with the steps in
// it and what else its line says.
type step struct {
	name   string
	at, ms int64
	more   string
	end    trace.Outcome
	in     []step
}

// ran writes a run that began at began, and gives back its key.
func (f *file) ran(began time.Time, s step) string {
	f.next++
	id := strconv.FormatInt(int64(f.next), 36)
	first := id
	build := fmt.Sprintf(`,"build":%q`, cmp.Or(f.build, "b"))
	line := func(id, link string, s step, end trace.Outcome) {
		at := began.Add(time.Duration(s.at) * time.Millisecond)
		if s.more != "" {
			s.more = "," + s.more
		}
		if whole := strings.Contains(link, "build"); f.mac != nil && (whole || strings.Contains(link, `"in":"`+first+`"`)) {
			s.more += "," + f.mac(at.Add(time.Duration(s.ms)*time.Millisecond), s.name, whole)
		}
		fmt.Fprintf(f, `{"time":%q,"run":%q,"span":%q%s,"name":%q,"began":%q,"ms":%d,"end":%q%s}`+"\n",
			at.Add(time.Duration(s.ms)*time.Millisecond).Format(time.RFC3339Nano), f.app, id, link, s.name, at.Format(time.RFC3339Nano), s.ms, end, s.more)
	}
	line(id, build, step{name: s.name, more: s.more}, trace.Running)
	var under func(in string, steps []step)
	under = func(in string, steps []step) {
		for _, c := range steps {
			f.next++
			own := strconv.FormatInt(int64(f.next), 36)
			under(own, c.in)
			line(own, fmt.Sprintf(`,"in":%q,"of":%q`, in, id), c, max(c.end, trace.Done))
		}
	}
	under(id, s.in)
	if s.end != trace.Running {
		line(id, build, s, max(s.end, trace.Done))
	}
	return f.app + "/" + id
}

// page is the page of the last seven days before noon, looked at by app.
func page(t *testing.T, app string, files ...*file) Page {
	t.Helper()
	r := New(app, noon.AddDate(0, 0, -7))
	for _, f := range files {
		if err := r.Read(strings.NewReader(f.String())); err != nil {
			t.Fatal(err)
		}
	}
	return r.Page()
}

func measure(t *testing.T, p Page, key string) Measure {
	t.Helper()
	i := slices.IndexFunc(p.Measures, func(m Measure) bool { return m.Key == key })
	if i < 0 {
		t.Fatalf("nothing measures %s", key)
	}
	return p.Measures[i]
}

// ask is an ask of the language model: ms to wait for a slot, to read the
// prompt and to write the answer.
func ask(what string, at, wait, read, write int64) step {
	a := step{name: "ask", at: at, ms: wait + read + write, more: fmt.Sprintf(`"ask":%q,"fits":true`, what), in: []step{
		{name: "wait for a slot", at: at, ms: wait, more: `"behind":""`},
		{name: "read the prompt", at: at + wait, ms: read, more: `"tokens":300,"kept":700`},
		{name: "write the answer", at: at + wait + read, ms: write, more: `"tokens":100`},
	}}
	// An ask given a slot at once says nothing of a wait, see engine/line.go.
	if wait == 0 {
		a.in = a.in[1:]
	}
	return a
}

// collect is a Collect that read a source for each of read, all at once,
// and judged judged stories one after the other, each in each ms.
func collect(read []int64, judged int, each int64) step {
	longest := slices.Max(read)
	reading := step{name: "read the sources", ms: longest, more: fmt.Sprintf(`"sources":%d,"found":7`, len(read))}
	for i, ms := range read {
		reading.in = append(reading.in, step{name: "read a source", ms: ms, more: fmt.Sprintf(`"source":%d,"kind":"rss","try":1`, i+1)})
	}
	judge := step{name: "judge", at: longest, ms: each * int64(judged)}
	for i := range judged {
		at := longest + each*int64(i)
		judge.in = append(judge.in, step{name: "judge a story", at: at, ms: each, in: []step{ask("the judgement of a story", at, 0, each/2, each/2)}})
	}
	return step{name: "collect", ms: longest + judge.ms, in: []step{reading, {name: "work on the stories", at: longest, ms: judge.ms, in: []step{judge}}}}
}

// quick are the times of ten sources that are all read quickly.
func quick(more ...int64) []int64 {
	return append([]int64{900, 1000, 800, 700, 1000, 900, 800, 1000, 900, 1000}, more...)
}

func TestARunSaysWhatItsTimeWentInto(t *testing.T) {
	f := &file{app: "a"}
	key := f.ran(noon, collect(quick(), 10, 400))
	p := page(t, "a", f)
	want := Run{Key: key, Name: "collect", Began: noon.UnixMilli(), MS: 5000, End: trace.Done, Build: "b", Sources: 10, Found: 7, Judged: 10, Model: 4000}
	got := p.Runs[0]
	got.at = time.Time{}
	if len(p.Runs) != 1 || got != want {
		t.Errorf("the runs are %+v, want %+v", p.Runs, want)
	}
}

// Two asks at once are one stretch of work, and a wait counts only where
// nothing of the run is worked on.
func TestWorkAtOnceIsCountedOnce(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "write", ms: 1000, in: []step{ask("one", 0, 0, 200, 400), ask("two", 0, 500, 100, 200)}})
	if r := page(t, "a", f).Runs[0]; r.Model != 800 || r.Waited != 0 {
		t.Errorf("the model worked %d ms and %d were waited, want 800 and 0", r.Model, r.Waited)
	}
}

func TestStepsAreSummedByName(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "write", ms: 10, in: []step{ask("one", 0, 100, 200, 400), ask("one", 0, 0, 100, 100), ask("two", 0, 0, 1, 1),
		{name: "ask", ms: 5, end: trace.Failed, more: `"ask":"two"`}, {name: "ask", ms: 6, more: `"ask":"two","fits":false`}}})
	p := page(t, "a", f)
	i := slices.IndexFunc(p.Steps, func(s Sum) bool { return s.Name == "ask" })
	asks := p.Steps[i]
	if asks.Times != 5 || asks.All != 913 || asks.Most != 700 || asks.Usual != 6 || asks.Failed != 2 {
		t.Errorf("the asks are %+v", asks)
	}
	if len(asks.Parts) != 2 || asks.Parts[0].Name != "one" || asks.Parts[0].Times != 2 {
		t.Errorf("their parts are %+v", asks.Parts)
	}
	// What the model's time went into leaves the wait out.
	if len(p.Asks) != 2 || p.Asks[0].Name != "one" || p.Asks[0].All != 800 || p.Asks[1].All != 2 || p.Asks[1].Failed != 2 {
		t.Errorf("the model's time went into %+v", p.Asks)
	}
}

// Only the days looked at are listed, and what is usual is taken from all
// there is.
func TestOlderRunsSayOnlyWhatIsUsual(t *testing.T) {
	f := &file{app: "a"}
	for d := 20; d > 7; d-- {
		f.ran(noon.AddDate(0, 0, -d), step{name: "find sources", ms: 100_000})
	}
	f.ran(noon, step{name: "find sources", ms: 400_000})
	p := page(t, "a", f)
	find := measure(t, p, "find")
	if len(p.Runs) != 1 || len(find.Points) != 1 || find.Usual != 100_000 || !find.Points[0].Far {
		t.Errorf("%d runs, and finding sources is %+v", len(p.Runs), find)
	}
	if len(p.Out) != 1 || p.Out[0].Kind != Far || p.Out[0].Name != "find" || p.Out[0].Usual != 100_000 {
		t.Errorf("what stands out is %+v", p.Out)
	}
}

func TestNothingIsUsualBeforeThereAreEnough(t *testing.T) {
	f := &file{app: "a"}
	for h, ms := range []int64{1000, 1000, 90_000} {
		f.ran(noon.Add(time.Duration(h)*time.Hour), step{name: "find sources", ms: ms})
	}
	p := page(t, "a", f)
	if m := measure(t, p, "find"); m.Usual != 0 || m.Points[2].Far {
		t.Errorf("three runs say %+v", m)
	}
}

// A day's point is its run in the middle and opens its slowest. A day is
// the Mac's: a research at half past midnight in Berlin is of the new day.
func TestTheDaysAreTheMacs(t *testing.T) {
	f := &file{app: "a"}
	research := func(at time.Time, line, ms int64) string {
		return f.ran(at, step{name: "research", ms: line + ms, more: `"story":"s"`, in: []step{{name: "wait in line", ms: line}}})
	}
	night := time.Date(2026, 12, 25, 0, 30, 0, 0, noon.Location())
	research(night.Add(-time.Hour), 0, 1000)
	research(night, 5000, 2000)
	slow := research(noon, 9000, 8000)
	research(noon.Add(time.Hour), 0, 3000)
	p := page(t, "a", f)
	m := measure(t, p, "research")
	if len(m.Points) != 2 || m.Points[0].Value != 1000 || m.Points[1].Value != 3000 || m.Points[1].Run != slow || m.Points[1].Of != 3 {
		t.Errorf("research a day is %+v", m.Points)
	}
}

func TestTheLanguageModelIsMeasuredByTheDay(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "write", ms: 3000, in: []step{ask("one", 0, 0, 500, 1000), ask("two", 0, 500, 500, 500)}})
	p := page(t, "a", f)
	// 200 tokens in the 1000 ms at least one of the two wrote.
	for key, want := range map[string]float64{"speed": 200, "slot": 100 * 500. / 3000, "kept": 70} {
		if m := measure(t, p, key); len(m.Points) != 1 || m.Points[0].Value != want {
			t.Errorf("%s is %+v, want %v", key, m.Points, want)
		}
	}
}

// One source that answers late keeps the whole Collect waiting, and it is
// named by how long the Collect waited for it, not by how long it took.
func TestASourceThatHoldsUpACollectIsNamed(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon.Add(-time.Hour), collect(quick(21_000), 5, 100))
	worst := f.ran(noon, collect(quick(31_000), 5, 100))
	p := page(t, "a", f)
	if len(p.Out) != 1 {
		t.Fatalf("what stands out is %+v", p.Out)
	}
	got := p.Out[0]
	got.lost = 0
	want := Outlier{Kind: Held, Source: 11, MS: 30_000, Of: 31_000, Times: 2, Run: worst, At: noon.UnixMilli()}
	if got != want {
		t.Errorf("what stands out is %+v, want %+v", got, want)
	}
}

func TestSourcesThatEndTogetherHoldNothingUp(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, collect([]int64{1000, 3000, 5000, 7000, 9000, 11_000, 13_000, 15_000, 17_000}, 5, 100))
	if p := page(t, "a", f); len(p.Out) != 0 {
		t.Errorf("what stands out is %+v", p.Out)
	}
}

func TestTheSlowestSourceOfMostCollectsIsNamed(t *testing.T) {
	f := &file{app: "a"}
	for h := range 4 {
		f.ran(noon.Add(time.Duration(h)*time.Hour), collect([]int64{9000, 9000, 9000, 9000, 9000, 9000, 9000, 9500 + int64(h)}, 5, 100))
	}
	p := page(t, "a", f)
	if len(p.Out) != 1 || p.Out[0].Kind != Slowest || p.Out[0].Source != 8 || p.Out[0].Times != 4 || p.Out[0].Of != 4 || p.Out[0].MS != 9503 {
		t.Errorf("what stands out is %+v", p.Out)
	}
}

// It cost only what it took after the next one, since they are read beside
// each other, and one that holds up Collects is named for that alone.
func TestTheSlowestSourceIsRankedByWhatItCost(t *testing.T) {
	f := &file{app: "a"}
	for h := range 4 {
		reading := []int64{60_000, 60_000, 60_000, 60_000, 60_000, 60_000, 60_000, 61_000}
		if h == 3 {
			reading = quick(21_000)
		}
		f.ran(noon.Add(time.Duration(h)*time.Hour), collect(reading, 5, 100))
	}
	p := page(t, "a", f)
	if len(p.Out) != 2 || p.Out[0].Kind != Held || p.Out[1].Kind != Slowest || p.Out[1].MS != 61_000 {
		t.Errorf("what stands out is %+v", p.Out)
	}

	f = &file{app: "a"}
	for h := range 4 {
		f.ran(noon.Add(time.Duration(h)*time.Hour), collect(quick(21_000), 5, 100))
	}
	if p := page(t, "a", f); len(p.Out) != 1 || p.Out[0].Kind != Held || p.Out[0].Times != 4 {
		t.Errorf("a source that holds up every Collect is %+v", p.Out)
	}
}

// The card of Research is by the day, and a slow one is named by itself,
// without what it waited in line, also on a day whose others were quick.
func TestASlowResearchStandsOutByItself(t *testing.T) {
	f := &file{app: "a"}
	for h := range 5 {
		f.ran(noon.Add(time.Duration(h)*time.Hour), step{name: "research", ms: 100_000 + int64(h)*1000})
	}
	f.ran(noon.Add(6*time.Hour), step{name: "research", ms: 190_000, in: []step{{name: "wait in line", ms: 90_000}}})
	slow := f.ran(noon.Add(7*time.Hour), step{name: "research", ms: 900_000})
	p := page(t, "a", f)
	if len(p.Out) != 1 || p.Out[0].Kind != Far || p.Out[0].Name != "research" || p.Out[0].Run != slow || p.Out[0].Usual != 101_000 {
		t.Errorf("what stands out is %+v", p.Out)
	}
}

// A Write that is slow since its ask waited is named for the wait alone.
func TestARunSlowByAWaitIsNamedOnce(t *testing.T) {
	f := &file{app: "a"}
	for h := range 5 {
		f.ran(noon.Add(time.Duration(h)*time.Hour), step{name: "write", ms: 30_000})
	}
	f.ran(noon.Add(6*time.Hour), step{name: "write", ms: 300_000, in: []step{ask("one", 0, 270_000, 1000, 29_000)}})
	if p := page(t, "a", f); len(p.Out) != 1 || p.Out[0].Kind != Slot {
		t.Errorf("what stands out is %+v", p.Out)
	}
}

// Every run of the days is looked at, not only those the card has room for.
func TestWhatIsFarIsFoundOverAllTheDays(t *testing.T) {
	f := &file{app: "a"}
	slow := f.ran(noon.AddDate(0, 0, -6), collect(quick(), 10, 9000))
	for h := range shownPoints {
		f.ran(noon.Add(time.Duration(h)*time.Hour), collect(quick(), 10, 1000))
	}
	p := page(t, "a", f)
	if m := measure(t, p, "judge"); len(m.Points) != shownPoints || m.Points[0].Run == slow {
		t.Errorf("the card shows %d points, from %s", len(m.Points), m.Points[0].Run)
	}
	if len(p.Out) != 1 || p.Out[0].Name != "judge" || p.Out[0].Run != slow {
		t.Errorf("what stands out is %+v", p.Out)
	}
}

// The batch after a Collect does a part of what a press does.
func TestAPressOfFindSourcesIsNoSlowBatch(t *testing.T) {
	f := &file{app: "a"}
	for h := range 6 {
		f.ran(noon.Add(time.Duration(h)*time.Hour), step{name: "find sources", ms: 90_000, more: `"after":true`})
	}
	f.ran(noon.Add(7*time.Hour), step{name: "find sources", ms: 330_000, more: `"after":false`})
	p := page(t, "a", f)
	if len(p.Out) != 0 {
		t.Errorf("what stands out is %+v", p.Out)
	}
	if batch, press := measure(t, p, "batch"), measure(t, p, "find"); len(batch.Points) != 6 || len(press.Points) != 1 {
		t.Errorf("%d batches and %d presses", len(batch.Points), len(press.Points))
	}
}

// A run is one point of a measure, whatever happened twice in it.
func TestTwoLoadsOfOneRunAreOnePoint(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "research", ms: 90_000, in: []step{{name: "load the language model", ms: 8000}, {name: "load the language model", at: 40_000, ms: 9000}}})
	if m := measure(t, page(t, "a", f), "load"); len(m.Points) != 1 || m.Points[0].Value != 9000 {
		t.Errorf("the loads are %+v", m.Points)
	}
}

// The model's time is said by the run too, so the fact check of a Research
// and that of a Write are told apart.
func TestTheModelsTimeIsSaidByTheRun(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "write", ms: 3000, in: []step{ask("the fact check", 0, 500, 500, 1000)}})
	f.ran(noon, step{name: "research", ms: 9000, in: []step{ask("the fact check", 0, 0, 1000, 4000), ask("the fact check", 0, 0, 1000, 1000)}})
	f.ran(noon, step{name: "find sources", ms: 9000})
	p := page(t, "a", f)
	if len(p.Work) != 2 || p.Work[0].Name != "research" || p.Work[0].All != 7000 || p.Work[1].Name != "write" || p.Work[1].All != 1500 {
		t.Errorf("the model worked for %+v", p.Work)
	}
}

// Stories behind others in line are a queue and nothing that stands out, as
// the user said on 26 December 2026: what counts is how quickly each is
// worked on, so that is what every number of a research says.
func TestAQueueIsNoProblem(t *testing.T) {
	f := &file{app: "a"}
	for i := range int64(4) {
		line := i * 340_000
		f.ran(noon, step{name: "research", ms: line + 90_000, in: []step{{name: "wait in line", ms: line}, {name: "a turn", at: line, ms: 90_000}}})
	}
	p := page(t, "a", f)
	if len(p.Out) != 0 {
		t.Errorf("what stands out is %+v", p.Out)
	}
	for i, r := range p.Runs {
		if r.MS != 90_000 || r.Waited != 0 {
			t.Errorf("run %d took %d ms, %d of them waiting, want its 90,000 of work", i, r.MS, r.Waited)
		}
	}
	for _, s := range p.Steps {
		if s.Name == "wait in line" || s.Name == "research" && s.Most != 90_000 {
			t.Errorf("Steps says %+v", s)
		}
	}
}

// The batch of Find sources after a Collect runs behind the research on
// purpose, so its time is its work alone and its place in the line nothing
// that stands out, as the user said on 26 December 2026.
func TestTheBatchBehindTheResearchDidNotWait(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "find sources", ms: 1_336_000, more: `"after":true`, in: []step{{name: "follow the trails", ms: 1_256_000, in: []step{{name: "wait in line", ms: 1_200_000}, {name: "wait in line", at: 1_210_000, ms: 46_000}}}}})
	p := page(t, "a", f)
	if len(p.Out) != 0 {
		t.Errorf("what stands out is %+v", p.Out)
	}
	if got := measure(t, p, "batch").Points[0].Value; got != 90_000 {
		t.Errorf("the batch took %v ms, want its 90,000 of work", got)
	}
	if r := p.Runs[0]; r.MS != 90_000 || r.Waited != 0 || r.Behind != 1_246_000 {
		t.Errorf("the run says %d ms, %d of them waiting, %d behind the research", r.MS, r.Waited, r.Behind)
	}
	for _, s := range p.Steps {
		if s.Name == "wait in line" || s.Name == "find sources" && s.Most != 90_000 {
			t.Errorf("Steps says %+v", s)
		}
	}
}

// The language model loaded as the app opens is a run by itself, and its
// time is the model's, not everything else.
func TestLoadingTheModelIsTheModelsTime(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "load the language model", ms: 3000, end: trace.Stopped})
	p := page(t, "a", f)
	if r := p.Runs[0]; r.Model != 3000 || r.End != trace.Stopped || len(p.Out) != 0 {
		t.Errorf("the load is %+v, and what stands out %+v", r, p.Out)
	}
}

func TestLongWaitsAreNamedWithWhatTheyWaitedFor(t *testing.T) {
	f := &file{app: "a"}
	find := f.ran(noon, step{name: "find sources", ms: 900_000, end: trace.Running})
	behind := strings.TrimPrefix(find, "a/")
	f.ran(noon, step{name: "write", ms: 300_000, in: []step{{name: "ask", ms: 290_000, more: `"ask":"one"`, in: []step{
		{name: "wait for a slot", ms: 270_000, more: fmt.Sprintf(`"behind":"%s %s"`, behind, behind)}}}}})
	p := page(t, "a", f)
	if len(p.Out) != 1 || p.Out[0].Kind != Slot || p.Out[0].Name != "find sources" {
		t.Errorf("what stands out is %+v", p.Out)
	}
	if len(p.Behind) != 1 || p.Behind[0].Name != "find sources" || p.Behind[0].All != 270_000 {
		t.Errorf("the asks waited behind %+v", p.Behind)
	}
}

// A run without an end is going on when this start of the app began it,
// and was cut off when an earlier one did.
func TestARunWithNoEndIsGoingOrCutOff(t *testing.T) {
	was, is := &file{app: "a"}, &file{app: "b"}
	half := step{name: "collect", ms: 9, end: trace.Running, in: []step{{name: "read the sources", ms: 4000}}}
	was.ran(noon.Add(-time.Hour), half)
	is.ran(noon, half)
	p := page(t, "b", was, is)
	if len(p.Runs) != 2 || p.Runs[0].End != trace.Running || p.Runs[1].End != Cut || p.Runs[1].MS != 4000 {
		t.Errorf("the runs are %+v", p.Runs)
	}
	if len(p.Out) != 1 || p.Out[0].Kind != Ended || p.Out[0].Name != "collect" {
		t.Errorf("what stands out is %+v", p.Out)
	}
}

// What failed stands first, however little time it took.
func TestWhatFailedStandsFirst(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, collect(quick(31_000), 5, 100))
	f.ran(noon, step{name: "research", ms: 10, end: trace.Failed})
	p := page(t, "a", f)
	if len(p.Out) != 2 || p.Out[0].Kind != Failed || p.Out[0].Name != "research" {
		t.Errorf("what stands out is %+v", p.Out)
	}
}

// A line a crash cut short, one that is no JSON and one of a run whose
// beginning is in a file that is gone take nothing else with them.
func TestLinesThatSayNothingArePassedOver(t *testing.T) {
	f := &file{app: "a"}
	f.WriteString("not a line\n{}\n[1]\n" + `{"run":"a","span":"9","in":"8","of":"8","name":"group","began":"2026-12-25T12:00:00Z","ms":4,"end":"done"}` + "\n")
	f.ran(noon, step{name: "polish", ms: 1000})
	f.WriteString(`{"run":"a","span":"z","name":"wri`)
	p := page(t, "a", f)
	if len(p.Runs) != 1 || p.Runs[0].Name != "polish" {
		t.Errorf("the runs are %+v", p.Runs)
	}
}

// The lines are read a buffer at a time, and one that is longer whole.
func TestALineLongerThanTheBufferIsRead(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon.Add(-2*time.Hour), step{name: "write", ms: 1000, more: fmt.Sprintf(`"story":%q`, strings.Repeat("s", 200<<10))})
	f.ran(noon.Add(-time.Hour), step{name: "polish", ms: 2000})
	p := page(t, "a", f)
	if len(p.Runs) != 2 || len(p.Runs[1].Story) != 200<<10 || p.Runs[0].Name != "polish" {
		t.Errorf("%d runs were read, want the long one whole and the one after it", len(p.Runs))
	}
}

func TestTheStepsOfOneRun(t *testing.T) {
	f, other := &file{app: "a"}, &file{app: "b"}
	other.ran(noon, step{name: "write", ms: 1, in: []step{{name: "read a page", ms: 1}}})
	key := f.ran(noon, step{name: "write", ms: 900, in: []step{{name: "read a page", at: 100, ms: 300}, ask("one", 400, 0, 100, 200)}})
	f.ran(noon, step{name: "polish", ms: 1000, in: []step{ask("two", 0, 0, 1, 1)}})
	var got []string
	var did []Does
	for _, r := range []*file{other, f} {
		steps, err := Steps(strings.NewReader(r.String()), key, noon)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range steps {
			got = append(got, fmt.Sprintf("%s %s %d+%d", s.Name, s.Ask, s.At, s.MS))
			did = append(did, s.Does)
		}
	}
	if want := []Does{"", Models, Models, "", ""}; !slices.Equal(did, want) {
		t.Errorf("the steps did %q, want %q", did, want)
	}
	want := []string{"read a page  100+300", "read the prompt  400+100", "write the answer  500+200", "ask one 400+300", "write  0+900"}
	if !slices.Equal(got, want) {
		t.Errorf("the steps are %q, want %q", got, want)
	}
}

// The window that stood empty at a start of the app, as Tim saw it twice
// after an update, is on a card of its own, and stands out against the
// other starts by what it waited for. A tenth of a second more is seen by
// nobody and is no news, and what the app holds of memory from its start
// on is not laid on opening it.
func TestAWindowThatStoodEmptyStandsOut(t *testing.T) {
	t.Parallel()
	f := &file{app: "a"}
	mb := 200
	f.mac = func(time.Time, string, bool) string { mb += 150; return fmt.Sprintf(`"app_mb":%d`, mb) }
	slow := ""
	for i, screen := range []int64{90, 100, 95, 1420, 190, 92} {
		f.app, mb = fmt.Sprintf("a%d", i), 200
		at := noon.Add(time.Duration(i-9) * time.Hour)
		key := f.ran(at, opens(screen))
		f.ran(at.Add(10*time.Minute), step{name: "write", ms: 20_000})
		if screen == 1420 {
			slow = key
		}
	}
	p := page(t, "b", f)
	m := measure(t, p, "window")
	if len(m.Points) != 6 || m.Points[3].Value != 1480 || m.Points[3].Run != slow || !m.Points[3].Far || m.Points[4].Far {
		t.Errorf("the card has %+v, want six starts, the fourth of 1480 ms alone far", m.Points)
	}
	if len(p.Out) != 1 || p.Out[0].Kind != Far || p.Out[0].Name != "window" || p.Out[0].Run != slow {
		t.Errorf("%+v stands out, want the start with the empty window alone", p.Out)
	}
}
