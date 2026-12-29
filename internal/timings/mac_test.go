package timings

import (
	"fmt"
	"testing"
	"time"
)

// reads writes a run that says what the app takes of the Mac: before as it
// begins at min minutes after noon, and after as it ends ms later. cpu is
// the processor time the app and its page had used by its beginning, the
// same again at its end.
func (f *file) reads(name string, min int, ms, before, after, cpu int64) string {
	f.next++
	id := fmt.Sprintf("r%d", f.next)
	began := noon.Add(time.Duration(min-24*60) * time.Minute)
	line := func(ms, mb int64, end string) {
		fmt.Fprintf(f, `{"run":%q,"span":%q,"build":"b","name":%q,"began":%q,"ms":%d,"end":%q,"app_mb":%d,"window_mb":200,"app_cpu_ms":%d,"window_cpu_ms":%d}`+"\n",
			f.app, id, name, began.Format(time.RFC3339Nano), ms, end, mb, cpu, cpu)
	}
	line(0, before, "running")
	line(ms, after, "done")
	return f.app + "/" + id
}

// The first Dictate of a start takes 500 MB that never come back, and a
// Collect as much that is given back later. Only the first is named, for
// each start it happened in.
func TestWorkThatLeavesItsMemoryBehindIsNamed(t *testing.T) {
	var files []*file
	var worst string
	for i := range 3 {
		f := &file{app: fmt.Sprintf("a%d", i)}
		at := 200 * i
		f.reads("collect", at, 60_000, 800, 1300, 1000)
		key := f.reads("dictate", at+10, 5000, 790, 1290+int64(i), 2000)
		f.reads("dictate", at+20, 5000, 1295, 1300, 3000)
		f.reads("write", at+30, 5000, 1310, 1295+int64(i), 4000)
		files, worst = append(files, f), key
	}
	p := page(t, "now", files...)
	if len(p.Starts) != 3 || p.Starts[0].App != "a2" || p.Starts[0].Build != "b" || len(p.Starts[0].Taken) != 8 {
		t.Fatalf("the starts are %+v, want three with eight readings each, the newest first", p.Starts)
	}
	if kept := p.Starts[0].Kept; len(kept) != 1 || kept[0].Run != worst || kept[0].MB != 502 {
		t.Errorf("the newest start kept %+v, want its first Dictate alone", kept)
	}
}

// Nothing is said of a run with another beside it, since either may have
// taken the memory, nor of the last one of a start, after which nobody
// looked, nor of the loading of the language model as the app opens, whose memory
// is in no reading, nor of the speech model's, which the app keeps on purpose.
func TestMemoryIsLaidOnARunOnlyWhereItIsKnown(t *testing.T) {
	var files []*file
	for i := range 3 {
		f := &file{app: fmt.Sprintf("a%d", i)}
		at := 200 * i
		f.reads("load the speech model", at-12, 1000, 60, 400, 400)
		f.reads("load the language model", at-10, 5000, 400, 800, 500)
		// Four minutes of research with a Dictate in the middle of it.
		f.reads("research", at, 240_000, 800, 1400, 1000)
		f.reads("dictate", at+2, 5000, 1000, 1400, 2000)
		f.reads("write", at+20, 5000, 1400, 1900, 3000)
		files = append(files, f)
	}
	p := page(t, "now", files...)
	for _, s := range p.Starts {
		if len(s.Kept) != 0 {
			t.Errorf("the start %s kept %+v, want nothing", s.App, s.Kept)
		}
	}
}

// A build of before timed a run called memory, whose usual time is no usual memory.
func TestTheUsualMemoryIsNoUsualTime(t *testing.T) {
	f := &file{app: "a"}
	for i := range 5 {
		f.reads("memory", i*24*60, 3000, 800, 900, 1000)
	}
	if m := measure(t, page(t, "a", f), "memory"); m.Usual < 900 || m.Usual >= 3000 {
		t.Errorf("the usual memory is %v MB", m.Usual)
	}
}

// What a run left behind is named only while it is still there five minutes
// later, and only where it is worth a line.
func TestWhenARunIsNamedForItsMemory(t *testing.T) {
	for name, c := range map[string]struct {
		left  int64
		min   int
		named bool
	}{
		"it stays":                           {300, 10, true},
		"it is given back":                   {0, 10, false},
		"looked at too soon after":           {300, 4, false},
		"a little less than is worth a line": {199, 10, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := &file{app: "a"}
			f.reads("dictate", 0, 1000, 800, 800+c.left, 1000)
			f.reads("write", c.min, 1000, 800+c.left, 900+c.left, 1000)
			if kept := page(t, "now", f).Starts[0].Kept; (len(kept) == 1) != c.named {
				t.Errorf("the start kept %+v, want Dictate named %v", kept, c.named)
			}
		})
	}
}

// The processor counts while no run is going: 30 s of it in ten minutes,
// the app and its page 15 each, are 5 % of a core. A stretch too short to
// say anything is passed over.
func TestTheProcessorIsCountedWhileNothingRuns(t *testing.T) {
	f := &file{app: "a"}
	first := f.reads("write", 0, 60_000, 800, 800, 10_000)
	f.reads("polish", 11, 60_000, 800, 850, 25_000)
	f.reads("polish", 12, 1000, 800, 800, 60_000)
	p := page(t, "a", f)
	rests := p.Starts[0].Rests
	if len(rests) != 1 || rests[0].Percent != 5 || rests[0].To-rests[0].From != 600_000 {
		t.Fatalf("the rests are %+v, want one of ten minutes at 5 %%", rests)
	}
	if m := measure(t, p, "rest"); len(m.Points) != 1 || m.Points[0].Value != 5 || m.Points[0].Run != first {
		t.Errorf("the rest of the day is %+v, want 5 %% after %s", m.Points, first)
	}
	if m := measure(t, p, "memory"); len(m.Points) != 1 || m.Points[0].Value != 1050 {
		t.Errorf("the memory of the day is %+v, want 1050 MB, the app's most and its page's", m.Points)
	}
}

// The time a Mac slept is no rest, and a process started again, whose time
// begins anew, is left out: the page's alone, or the rest where it is the
// app's.
func TestARestIsCountedOnlyWhereItsTimeIsKnown(t *testing.T) {
	at := time.UnixMilli(0)
	took := func(min, app, window, awake int64) Taken {
		return Taken{At: min * 60_000, appCPU: app, windowCPU: window, awake: awake, at: at}
	}
	from := took(0, 10_000, 10_000, 1_000_000)
	for name, c := range map[string]struct {
		to   Taken
		want float64
	}{
		"awake":                     {took(10, 25_000, 25_000, 1_600_000), 5},
		"asleep for nine of ten":    {took(100, 25_000, 25_000, 1_600_000), 5},
		"asleep but for a moment":   {took(100, 25_000, 25_000, 1_020_000), 0},
		"the Mac says no such time": {took(10, 25_000, 25_000, 0), 5},
		"the page began anew":       {took(10, 40_000, 200, 1_600_000), 5},
		"the app's time went back":  {took(10, 9_000, 25_000, 1_600_000), 0},
	} {
		r, s := New("a", at), &Start{}
		r.rested(s, from, c.to)
		var got float64
		if len(s.Rests) > 0 {
			got = s.Rests[0].Percent
		}
		if got != c.want {
			t.Errorf("%s: the processor was used %v %%, want %v %%", name, got, c.want)
		}
	}
}

// Lines of a build before, or of a system that does not say, leave the page
// without a start, and so with nothing made up.
func TestLinesWithoutTheMacGiveNoStart(t *testing.T) {
	f := &file{app: "a"}
	f.ran(noon.Add(-time.Hour), step{name: "write", ms: 1000})
	p := page(t, "a", f)
	if p.Starts == nil || len(p.Starts) != 0 || len(measure(t, p, "memory").Points) != 0 {
		t.Errorf("the starts are %+v, want none", p.Starts)
	}
}
