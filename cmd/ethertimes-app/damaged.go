package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"

	istore "ethertimes/internal/store"
)

// damage says what the store found damaged: every time in the app's log, by
// its id and never its words, and a damaged brief in a toast too, once.
// One found before the window listens, as the app starts, is said once it
// does. A line of the decision log is said in the app's log alone: it is
// passed over at every start, and there is nothing to do about it.
type damage struct {
	mu   sync.Mutex
	tell func(text string)
	// waiting is what the window has not been told yet, and listening says
	// it hears.
	waiting   []string
	listening bool
}

// heard is what the store tells, see store.HearDamage.
func (d *damage) heard(found istore.Damage) {
	if found.File != "" {
		theLog.line(zerolog.ErrorLevel, "store").Str("file", found.File).Msg("a file is damaged, so it was set aside and begins anew")
		return
	}
	if found.Brief == "" {
		theLog.line(zerolog.WarnLevel, "store").Int("lines", found.Lines).Int("first", found.First).
			Msg("lines of the decision log cannot be read, so they are passed over")
		return
	}
	theLog.line(zerolog.ErrorLevel, "store").Str("brief", found.Brief).
		Msg("a brief is damaged, and the app goes on without it")
	day := found.Brief
	if at, err := time.Parse(time.DateOnly, day[:len(time.DateOnly)]); err == nil {
		day = at.Format("2 January 2006")
	}
	d.mu.Lock()
	d.waiting = append(d.waiting, fmt.Sprintf("The brief of %s is damaged, so the app goes on without it. Its file is kept, and a report brings it along.", day))
	d.mu.Unlock()
	d.say()
}

// listen is the window hearing from now on.
func (d *damage) listen() {
	d.mu.Lock()
	d.listening = true
	d.mu.Unlock()
	d.say()
}

// say tells the window what waits, each once.
func (d *damage) say() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.listening || d.tell == nil {
		return
	}
	for _, text := range d.waiting {
		d.tell(text)
	}
	d.waiting = nil
}
