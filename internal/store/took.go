package store

import "time"

// Took is how long each step of a run took, in milliseconds, by the
// step's name, kept with how the run ended, so the next run's rule fills
// by the share of the run each step takes, as Tim chose on 12 December
// 2026. Collect and Find sources keep one each.
type Took map[string]int64

// Laps times the steps of one run as it tells them, one after another.
// The zero Laps is ready.
type Laps struct {
	took  Took
	step  string
	since time.Time
	going bool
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
