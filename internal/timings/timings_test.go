package timings

import (
	"cmp"
	"fmt"
	"reflect"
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
	want := Run{Key: key, Name: "collect", Kind: "collect", Began: noon.UnixMilli(), MS: 5000, Took: 5000, End: trace.Done, Build: "b", Sources: 10, Found: 7, Judged: 10,
		Why: []Cause{}, Parts: []Spent{{"judging the stories", 4000}, {"reading the sources", 1000}}}
	got := p.Runs[0]
	got.at = time.Time{}
	if len(p.Runs) != 1 || !reflect.DeepEqual(got, want) {
		t.Errorf("the runs are %+v, want %+v", p.Runs, want)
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
	if r := p.Runs[0]; !r.Far || len(p.Kinds) != 1 || p.Kinds[0].Key != "find sources" || p.Kinds[0].Usual != 100_000 {
		t.Errorf("the run is %+v of %+v", r, p.Kinds)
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
	stories := 0
	research := func(at time.Time, line, ms int64) string {
		stories++
		return f.ran(at, step{name: "research", ms: line + ms, more: fmt.Sprintf(`"story":"s%d"`, stories), in: []step{{name: "wait in line", ms: line}}})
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

// A story researched again has less left to read. On 29 December 2026 the user
// researched five stories of that day again, and Builds said the build of that hour
// had made Research 72 % faster. So the first research of a story alone says what is
// usual, how a day was and whether a build changed it, and Overview and Runs say the
// same usual time.
func TestAStoryResearchedAgainSaysNothingOfTheUsual(t *testing.T) {
	f := &file{app: "a"}
	research := func(h int, story, build string, ms int64, end trace.Outcome) {
		f.build = build
		f.ran(noon.Add(time.Duration(h)*time.Hour), step{name: "research", ms: ms, end: end, more: fmt.Sprintf(`"story":%q`, story)})
	}
	// Stopped before its end, a story is still to be researched.
	research(-49, "s0", "b1", 5000, trace.Stopped)
	for i := range 8 {
		research(i-48, fmt.Sprintf("s%d", i), "b1", 200_000+int64(i%3), trace.Done)
	}
	for i := range 8 {
		research(i-20, fmt.Sprintf("s%d", i), "b2", 60_000, trace.Done)
	}
	p := page(t, "a", f)
	if n := len(slices.DeleteFunc(slices.Clone(p.Runs), func(r Run) bool { return !r.Before })); n != 8 {
		t.Errorf("%d runs are of a story researched before, want the 8 of the second build", n)
	}
	m := measure(t, p, "research")
	if len(m.Points) != 1 || m.Points[0].Of != 8 || m.Usual != 200_001 || p.Kinds[0].Usual != 200_001 {
		t.Errorf("Overview says %+v, usually %v, and Runs %v", m.Points, m.Usual, p.Kinds[0].Usual)
	}
	if len(p.Builds.Changes) != 0 {
		t.Errorf("the builds changed %+v", p.Builds.Changes)
	}
}

// Many short ones of stories researched before make no first one far, and a day is
// far only from the usual time its card says.
func TestWhatIsFarIsFarFromTheUsualThatIsSaid(t *testing.T) {
	f := &file{app: "a"}
	research := func(at time.Time, story int, ms int64) {
		f.ran(at, step{name: "research", ms: ms, more: fmt.Sprintf(`"story":"s%d"`, story)})
	}
	for i := range 7 {
		research(noon.Add(time.Duration(i)*time.Hour), i, 200_000+int64(i)*2000)
	}
	for i := range 24 {
		research(noon.Add(time.Duration(8*60+i*5)*time.Minute), i%7, 70_000+int64(i%5)*500)
	}
	for _, r := range page(t, "a", f).Runs {
		if r.Far {
			t.Errorf("a run of %d ms is far from the usual of the first ones", r.MS)
		}
	}
	f = &file{app: "a"}
	for i := range 6 {
		research(noon.AddDate(0, 0, i-6), i, 100_000+int64(i%2)*1000)
	}
	for i := range 9 {
		research(noon.Add(time.Duration(i)*time.Minute), 10+i, 200_000)
	}
	m := measure(t, page(t, "a", f), "research")
	if last := m.Points[len(m.Points)-1]; m.Usual != 200_000 || last.Value != 200_000 || last.Far {
		t.Errorf("a day of %v is far %v from the usual %v", last.Value, last.Far, m.Usual)
	}
}

// Research the end of the app cut off is no second one because the story was
// researched to the end after it, and neither is one that was stopped.
func TestOnlyResearchDoneToItsEndIsOfAStoryResearchedBefore(t *testing.T) {
	was, is := &file{app: "a"}, &file{app: "b"}
	for h, end := range []trace.Outcome{trace.Running, trace.Done, trace.Stopped, trace.Done} {
		f := is
		if h == 0 {
			f = was
		}
		f.ran(noon.Add(time.Duration(h)*time.Hour), step{name: "research", ms: 9, end: end, more: `"story":"s"`})
	}
	var before []bool
	for _, r := range page(t, "b", was, is).Runs {
		before = append(before, r.Before)
	}
	if !slices.Equal(before, []bool{true, false, false, false}) {
		t.Errorf("the newest first, researched before is %v", before)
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

// The batch after a Collect does a part of what a press does.
func TestAPressOfFindSourcesIsNoSlowBatch(t *testing.T) {
	f := &file{app: "a"}
	for h := range 6 {
		f.ran(noon.Add(time.Duration(h)*time.Hour), step{name: "find sources", ms: 90_000, more: `"after":true`})
	}
	f.ran(noon.Add(7*time.Hour), step{name: "find sources", ms: 330_000, more: `"after":false`})
	p := page(t, "a", f)
	if batch, press := measure(t, p, "batch"), measure(t, p, "find"); len(batch.Points) != 6 || len(press.Points) != 1 {
		t.Errorf("%d batches and %d presses", len(batch.Points), len(press.Points))
	}
	if r := p.Runs[0]; r.Far || r.Kind != "find sources" || p.Runs[1].Kind != "batch" || len(p.Kinds) != 2 {
		t.Errorf("the press is %+v, the batch before it %+v, of %+v", r, p.Runs[1], p.Kinds)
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

// Stories behind others in line are a queue and no problem of their own, as
// the user said on 26 December 2026: what counts is how quickly each is
// worked on, so that is what every number of a research says.
func TestAQueueIsNoProblem(t *testing.T) {
	f := &file{app: "a"}
	for i := range int64(4) {
		line := i * 340_000
		f.ran(noon, step{name: "research", ms: line + 90_000, in: []step{{name: "wait in line", ms: line}, {name: "a turn", at: line, ms: 90_000}}})
	}
	p := page(t, "a", f)
	for i, r := range p.Runs {
		if r.MS != 90_000 || r.Far || len(r.Why) != 0 {
			t.Errorf("run %d took %d ms, far %v by %+v, want its 90,000 of work", i, r.MS, r.Far, r.Why)
		}
	}
}

// The batch of Find after a Collect runs behind the research on
// purpose, so its time is its work alone, as the user said on 26 December 2026.
func TestTheBatchBehindTheResearchDidNotWait(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon, step{name: "find sources", ms: 1_336_000, more: `"after":true`, in: []step{{name: "follow the trails", ms: 1_256_000, in: []step{{name: "wait in line", ms: 1_200_000}, {name: "wait in line", at: 1_210_000, ms: 46_000}}}}})
	p := page(t, "a", f)
	if got := measure(t, p, "batch").Points[0].Value; got != 90_000 {
		t.Errorf("the batch took %v ms, want its 90,000 of work", got)
	}
	if r := p.Runs[0]; r.MS != 90_000 || !slices.Equal(r.Parts, []Spent{{"following news to its start", 10_000}, {"everything else", 80_000}}) {
		t.Errorf("the run says %d ms, which went into %+v", r.MS, r.Parts)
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
	if len(m.Points) != 6 || m.Points[3].Value != 1900 || m.Points[3].Run != slow || !m.Points[3].Far || m.Points[4].Far {
		t.Errorf("the card has %+v, want six starts, the fourth of 1900 ms alone far", m.Points)
	}
	for _, r := range p.Runs {
		if r.Kind == "open the app" && r.Far != (r.Key == slow) {
			t.Errorf("the start %s is far %v", r.Key, r.Far)
		}
	}
}
