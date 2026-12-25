package timings

import (
	"strings"
	"testing"
	"time"
)

// weeks are the timings of five weeks as the busiest day so far wrote
// them: four Collects of 210 sources and 200 stories, and twenty
// researches, about 1 MB a day.
func weeks() string {
	f := &file{app: "a"}
	read := make([]int64, 210)
	for i := range read {
		read[i] = int64(200 + i*40)
	}
	for d := 35; d > 0; d-- {
		day := noon.AddDate(0, 0, -d)
		for h := range 4 {
			f.ran(day.Add(time.Duration(h)*time.Hour), collect(read, 200, 1000))
		}
		for m := range 20 {
			research := step{name: "research", ms: 160_000, more: `"story":"s"`}
			for i := range 15 {
				research.in = append(research.in, ask("the notes of a page", int64(i)*10_000, 1000, 2000, 6000))
			}
			f.ran(day.Add(time.Duration(m)*20*time.Minute), research)
		}
	}
	return f.String()
}

func BenchmarkFiveWeeks(b *testing.B) {
	all := weeks()
	b.SetBytes(int64(len(all)))
	b.ReportAllocs()
	for b.Loop() {
		r := New("a", noon.AddDate(0, 0, -7))
		if err := r.Read(strings.NewReader(all)); err != nil {
			b.Fatal(err)
		}
		r.Page()
	}
}

func BenchmarkOneRun(b *testing.B) {
	all := weeks()
	b.SetBytes(int64(len(all)))
	for b.Loop() {
		if _, err := Steps(strings.NewReader(all), "a/1", noon); err != nil {
			b.Fatal(err)
		}
	}
}
