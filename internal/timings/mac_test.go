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

// keepers are the runs that stand out for the memory they leave behind.
func keepers(p Page) (out []Outlier) {
	for _, o := range p.Out {
		if o.Kind == Keeps {
			out = append(out, o)
		}
	}
	return out
}

// The first Dictate of a start takes 500 MB that never come back, and a
// Collect as much that is given back later. Only the first is named, for
// each start it happened in.
func TestWorkThatLeavesItsMemoryBehindStandsOut(t *testing.T) {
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
	p := page(t, "a2", files...)
	got := keepers(p)
	if len(got) != 1 || got[0].Name != "dictate" || got[0].MB != 502 || got[0].Times != 3 || got[0].Of != 3 || got[0].Run != worst {
		t.Fatalf("what leaves memory behind is %+v, want the first Dictate of all three starts, 502 MB at its worst in %s", got, worst)
	}
	if len(p.Starts) != 3 || p.Starts[0].App != "a2" || p.Starts[0].Build != "b" || len(p.Starts[0].Taken) != 8 {
		t.Fatalf("the starts are %+v, want three with eight readings each, the newest first", p.Starts)
	}
	if kept := p.Starts[0].Kept; len(kept) != 1 || kept[0].Run != worst || kept[0].MB != 502 {
		t.Errorf("the newest start kept %+v, want its first Dictate alone", kept)
	}
}

// Nothing is said of a run with another beside it, since either may have
// taken the memory, nor of the last one of a start, after which nobody
// looked, nor of what happened in one start alone.
func TestMemoryIsLaidOnARunOnlyWhereItIsKnown(t *testing.T) {
	var files []*file
	for i := range 3 {
		f := &file{app: fmt.Sprintf("a%d", i)}
		at := 200 * i
		// Four minutes of research with a Dictate in the middle of it.
		f.reads("research", at, 240_000, 800, 1400, 1000)
		f.reads("dictate", at+2, 5000, 1000, 1400, 2000)
		after := int64(1400)
		if i == 0 {
			after = 2000
		}
		f.reads("polish", at+10, 5000, 1400, after, 3000)
		f.reads("write", at+20, 5000, after, after+500, 3000)
		files = append(files, f)
	}
	p := page(t, "a2", files...)
	if got := keepers(p); len(got) != 0 {
		t.Errorf("%+v stands out, want nothing", got)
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
