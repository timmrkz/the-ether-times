package store

import "time"

// Took is how long each step of a run took, in milliseconds, by the
// step's name, kept with how the run ended, so the next run's rule fills
// by the share of the run each step takes, as Tim chose on 12 December
// 2026. Collect and Find sources keep one each.
type Took map[string]int64

// Units is how many units of work each step of a run had, by the step's
// name: the sources read, the stories judged or drafted. It is kept
// beside Took, so the next run's rule gives each step the time one unit
// took last time, times the units it has now, as Tim chose on 17
// December 2026. A step with no count, like grouping, takes as long as
// it took.
type Units map[string]int

// Laps times the steps of one run as it tells them, one after another,
// and counts their units. The zero Laps is ready.
type Laps struct {
	took  Took
	units Units
	step  string
	since time.Time
	going bool
}

// Count says step has n units of work. The most told for a step is
// kept, so a count told again as the work goes on changes nothing.
func (l *Laps) Count(step string, n int) {
	if n <= 0 || n <= l.units[step] {
		return
	}
	if l.units == nil {
		l.units = Units{}
	}
	l.units[step] = n
}

// Units gives the units counted so far, in a map of its own, since it is
// read on another goroutine.
func (l *Laps) Units() Units {
	if len(l.units) == 0 {
		return nil
	}
	out := make(Units, len(l.units))
	for k, n := range l.units {
		out[k] = n
	}
	return out
}

// At says the run is at step at now. A step told again goes on, and the
// one before it ends.
func (l *Laps) At(step string, now time.Time) {
	if l.going && step == l.step {
		return
	}
	l.end(now)
	l.step, l.since, l.going = step, now, true
}

// End ends the step going at now, and gives how long each step took.
func (l *Laps) End(now time.Time) Took {
	l.end(now)
	l.going = false
	return l.took
}

func (l *Laps) end(now time.Time) {
	if !l.going {
		return
	}
	if l.took == nil {
		l.took = Took{}
	}
	l.took[l.step] += max(0, now.Sub(l.since).Milliseconds())
}
