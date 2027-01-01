package timings

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ethertimes/engine/trace"
)

var update = flag.Bool("update", false, "write what the preview shows of Performance again")

// previewBuilds are the builds of the week's Collects, nearly each its own,
// as on the user's Mac.
var previewBuilds = [14]string{"0.4.0-main.5a18f48", "0.4.0-pr408.618a461", "0.4.0-pr408.110ae50", "0.4.0-main.3dd8fe1", "0.4.0-main.3dd8fe1", "0.4.0-pr411.12d1965", "0.4.0-main.80d54f9",
	"0.4.0-pr424.e657169", "0.4.0-pr427.0536749", "0.4.0-pr431.3dc83ab", "0.4.0-main.a339c74", "0.4.0-pr435.947f500", "0.4.0-pr440.d853301", "0.4.0-pr440.4bc29d2"}

// aWeek is the timings of a made up week with something of every kind to
// see in it: fourteen Collects, one held up by a source and one that judged
// slowly, researches in line, a Write behind Find, one failed and
// one cut off. Reading got faster in it with one build, and Write takes longer
// on the last four, too few to say it moved. The numbers are near those of
// the user's Mac.
func aWeek() *file {
	f := &file{app: "a"}
	vary := func(n, by int64, i int) int64 { return n + int64(i*7919%23)*by/23 }
	for d := 7; d > 0; d-- {
		for half := range 2 {
			i := 14 - 2*d + half
			at := noon.AddDate(0, 0, -d).Add(time.Duration(1+half*7) * time.Hour)
			// The app is opened twice a day, before each Collect.
			opened := at.Add(-time.Duration(60-50*half) * time.Minute)
			f.app, f.mac = fmt.Sprintf("a%d", i+1), aMac(opened, at.Add(33*time.Minute+10*time.Second), d)
			f.build = previewBuilds[i]
			// The window stood empty once, the day before the last.
			screen := vary(90, 60, i)
			if i == 11 {
				screen = 1420
			}
			f.ran(opened, opens(screen))
			f.ran(opened.Add(3*time.Second), step{name: loading, ms: vary(7800, 2600, i)})
			read := make([]int64, 48)
			for s := range read {
				read[s] = vary(300+int64(s)*180, 900, s+i)
			}
			// The site of source 7 is slow every time, and that of 12 did not
			// answer once.
			read[6] = vary(9200, 1500, i)
			// Until the ninth Collect the sites were read fewer at a time.
			if i < 8 {
				read[6] += 6400
			}
			if i == 11 {
				read[11] = 33_900
			}
			each := vary(900, 300, i)
			if i == 6 {
				each = 5400
			}
			c := collect(read, 26, each)
			group := step{name: "group", at: c.in[1].at, ms: vary(3000, 1500, i)}
			work := &c.in[1]
			work.in[0].at += group.ms
			move(work.in[0].in, group.ms)
			work.ms += group.ms
			c.ms += group.ms
			work.in = append([]step{group}, work.in...)
			// The first of each start pours everything in again.
			news := pours(c.ms, vary(390, 60, i)*(1+int64(i)/4), 480_000+80_000*int64(i), 480_000+80_000*int64(i), 22_000+1900*i)
			c.in, c.ms = append(c.in, news...), c.ms+news[0].ms
			f.ran(at, c)

			find := step{name: "find sources", ms: vary(60_000, 90_000, i), more: `"after":true`, in: []step{{name: "follow the trails", ms: 8000}, {name: "ask the sites", at: 8000, ms: 30_000, more: `"sites":12`}, {name: "read what was found", at: 38_000, ms: 20_000}}}
			found := f.ran(at.Add(10*time.Minute), find)
			before := found
			for n := range 4 {
				line := int64(n/2) * 160_000
				r := research(line, vary(110_000, 60_000, i+n), 4*i+n)
				if i == 9 && n == 3 {
					r.end = trace.Failed
				}
				waitsBehind(r.in, before)
				before = f.ran(at.Add(20*time.Minute), r)
			}
			wait := int64(0)
			if i == 8 {
				wait = 271_600
			}
			drafts := ask("the drafts of a story", 1500, wait, 3000, vary(24_000, 9000, i)+int64(i/10)*15_000)
			drafts.in[0].more = behind(found)
			f.ran(at.Add(30*time.Minute), step{name: "write", ms: drafts.ms + 14_000, more: `"story":"s2"`, in: []step{{name: "write the drafts", at: 1500, ms: drafts.ms, in: []step{drafts}},
				{name: "check the facts", at: 1500 + drafts.ms, ms: 12_000, in: []step{ask("the fact check", 1500+drafts.ms, 0, 2000, 10_000)}}}})
			for n := range 2 {
				at := at.Add(time.Duration(33+3*n) * time.Minute)
				rest := vary(230, 90, i+n)
				f.ran(at, step{name: "dictate", ms: 14_000 + rest, in: []step{{name: "open the microphone", ms: 210}, {name: "load the speech model", at: 210, ms: 1}, {name: "write down the rest", at: 14_000, ms: rest}}})
			}
			f.ran(at.Add(40*time.Minute), step{name: "polish", ms: vary(7000, 4000, i), more: `"story":"s3"`, in: []step{ask("the polish of a card", 200, 0, 1200, 5000)}})
		}
		f.ran(noon.AddDate(0, 0, -d).Add(9*time.Hour), step{name: "find sources", ms: vary(310_000, 60_000, d), more: `"after":false`, in: []step{{name: "follow the trails", ms: 40_000}, {name: "ask the sites", at: 40_000, ms: 180_000, more: `"sites":48`}, {name: "read what was found", at: 220_000, ms: 80_000}}})
	}
	f.ran(noon.Add(-14*time.Hour), tries(12))
	return f
}

// pours is ms of pouring in words at, after which the memory knows so many of all there are, and weighing it.
func pours(at, ms, words, all int64, knows int) []step {
	return []step{
		{name: pouring, at: at, ms: ms, more: fmt.Sprintf(`"texts":%d,"texts_out":0,"words":%d,"knows":%d,"of_texts":%d`, words/240, words, knows, all/240)},
		{name: weighing, at: at + ms, ms: 50, more: fmt.Sprintf(`"as":"kept","bytes":%d`, all*17)},
	}
}

// tries is a run of the Laboratory that told stories of two evenings from the memory as it stood then.
func tries(stories int) step {
	r := step{name: trying, more: fmt.Sprintf(`"left":%d`, stories)}
	for i := range stories {
		one := step{name: "try a case", at: r.ms, more: fmt.Sprintf(`"test":"light","case":%d`, i+1)}
		at := r.ms
		if i%(stories/2) == 0 {
			one.in = append(pours(at, 1850, 1_490_000, 1_490_000, 46_900),
				step{name: gathering, at: at + 1900, ms: 940, more: `"bubbles":391200`},
				step{name: learning, at: at + 2840, ms: 7700, more: `"stories":171,"pages":120`},
				step{name: weighing, at: at + 10_540, ms: 200, more: `"as":"told from","bytes":89000000`})
			at += 10_740
		}
		lit := 440 + int64(i*37%230)
		one.in = append(one.in, step{name: shining, at: at, ms: lit}, ask(wordingLit, at+lit, 0, 260, 1010))
		one.ms = at + lit + 1270 - r.ms
		r.in, r.ms = append(r.in, one), r.ms+one.ms
	}
	return r
}

// opens is a start of the app whose window waited screen for the screen.
func opens(screen int64) step {
	return step{name: "open the app", ms: 480 + screen, more: `"updated":true`, in: []step{
		{name: "start the program", ms: 80},
		{name: "set up the app", at: 80, ms: 120},
		{name: "load the page", at: 200, ms: 200},
		{name: "draw the window", at: 400, ms: 80 + screen, in: []step{
			{name: "wait for Today", at: 400, ms: 50},
			{name: "wait for a frame", at: 450, ms: 20},
			{name: "wait for the app", at: 470, ms: 10},
			{name: "wait for the screen", at: 480, ms: screen},
		}},
	}}
}

// behind is what an ask says of the run it waited behind.
func behind(run string) string {
	return fmt.Sprintf(`"behind":%q`, run[strings.Index(run, "/")+1:])
}

// aMac is what the app took of the Mac over one start: more while a Collect
// or a research runs, 520 MB that stay from the first Dictate on, and on
// one day a processor that never comes to rest.
func aMac(opened, dictated time.Time, d int) func(time.Time, string, bool) string {
	return func(at time.Time, name string, run bool) string {
		open := at.Sub(opened)
		mb := 760 + int64(d*13) + open.Milliseconds()/60_000%7*6
		switch {
		case !run && name == "work on the stories":
			mb += 410
		case !run && name == "read the sources":
			mb += 180
		case !run:
			mb += 90
		}
		if at.After(dictated) {
			mb += 520
		}
		share := 0.006 + 0.002*float64(d%4)
		if d == 2 {
			share = 0.21
		}
		cpu := int64(float64(open.Milliseconds()) * share)
		return fmt.Sprintf(`"app_mb":%d,"window_mb":%d,"app_cpu_ms":%d,"window_cpu_ms":%d`, mb, 240+open.Milliseconds()/3_600_000*9, 900+cpu, 400+cpu/3)
	}
}

// waitsBehind has every ask in steps wait behind run.
func waitsBehind(steps []step, run string) {
	for i := range steps {
		if steps[i].name == waitForSlot {
			steps[i].more = behind(run)
		}
		waitsBehind(steps[i].in, run)
	}
}

// move moves the steps by ms.
func move(steps []step, ms int64) {
	for i := range steps {
		steps[i].at += ms
		move(steps[i].in, ms)
	}
}

// research is a research that waited line in line and then took ms: two
// turns, whose pages are read together and noted two at a time, and the
// drafts.
func research(line, ms int64, n int) step {
	r := step{name: "research", ms: line + ms, more: fmt.Sprintf(`"story":"s%d","by":"taken in"`, n)}
	if line > 0 {
		r.in = append(r.in, step{name: "wait in line", ms: line, more: `"place":1`})
	}
	at := line
	for turn := range 2 {
		length := ms * int64(38-14*turn) / 100
		t := step{name: "a turn", at: at, ms: length, more: fmt.Sprintf(`"turn":%d`, turn+1)}
		for p := range int64(4 - 2*turn) {
			t.in = append(t.in, step{name: "read a page", at: at + 200*p, ms: 700 + 600*p})
		}
		for p := range int64(3 - turn) {
			from := at + 3200 + 6000*(p/2)
			wait := 2600 * (p % 2)
			t.in = append(t.in, step{name: "note a page", at: from, ms: 5600 + wait, in: []step{ask("the notes of a page", from, wait, 1600, 4000)}})
		}
		plan := at + 17_000
		t.in = append(t.in, ask("the plan of the next pages", plan, 1800, 2200, at+length-plan-4000))
		r.in = append(r.in, t)
		at += length
	}
	left := line + ms - at
	draft := step{name: "draft", at: at, ms: left, more: `"story":"s"`, in: []step{
		{name: "write the drafts", at: at, ms: left * 6 / 10, more: `"wanted":3`, in: []step{ask("the drafts of a story", at, 0, 3000, left*6/10-3000)}},
		{name: "check the facts", at: at + left*6/10, ms: left * 4 / 10, in: []step{ask("the fact check", at+left*6/10, 0, 2000, left*4/10-2000)}},
	}}
	r.in = append(r.in, draft)
	return r
}

// The preview shows Performance from what Go works out of a week, never
// from numbers written by hand, so it draws what the app would. After a
// change to the page, write them again with
//
//	go test ./internal/timings -run Preview -update
//
// On the real disk: the file is the preview's own source.
func TestThePreviewShowsWhatGoWorksOut(t *testing.T) {
	path := filepath.Join("..", "..", "frontend", "preview", "performance.json")
	var b bytes.Buffer
	if err := json.NewEncoder(&b).Encode(page(t, "b", aWeek())); err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	was, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(was, b.Bytes()) {
		t.Error("the preview shows other numbers than Go works out, write them again: go test ./internal/timings -run Preview -update")
	}
}
