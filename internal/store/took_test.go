package store

import (
	"testing"
	"time"
)

// Each step is timed from when it is first told to when the next is, a
// step told again goes on, and the last ends with the run.
func TestLapsTimeEachStepOfARun(t *testing.T) {
	at := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	var l Laps
	l.At("exa", at)
	l.At("exa", at.Add(2*time.Second))
	l.At("github", at.Add(3*time.Second))
	l.At("read", at.Add(10*time.Second))
	took := l.End(at.Add(11 * time.Second))
	if took["exa"] != 3000 || took["github"] != 7000 || took["read"] != 1000 || len(took) != 3 {
		t.Errorf("took %v, want exa 3000, github 7000 and read 1000 ms", took)
	}
	var none Laps
	if got := none.End(at); len(got) != 0 {
		t.Errorf("a run told no step took %v", got)
	}
}

// A step keeps the most units told for it, so the count told again as
// its work goes on changes nothing, and a step told none has none.
func TestLapsCountTheUnitsOfEachStep(t *testing.T) {
	var l Laps
	if got := l.Units(); got != nil {
		t.Errorf("a run told no count has units %v", got)
	}
	l.Count("read", 12)
	l.Count("judge", 40)
	l.Count("judge", 39)
	l.Count("group", 0)
	units := l.Units()
	if units["read"] != 12 || units["judge"] != 40 || len(units) != 2 {
		t.Errorf("units %v, want read 12 and judge 40", units)
	}
	units["read"] = 1
	if l.Units()["read"] != 12 {
		t.Error("the units given out changed the ones counted")
	}
}
