package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine"
)

// keeping keeps the models loaded while the app is open, the speech model
// and the local model, see KeepSpeech in engine/speechhost.go and
// KeepModel in engine/modelhost.go: once Today is on the screen, see
// opening.afterDrawn, again whenever the settings or an install change
// which models the app runs, and after every Dictate, for a fresh speech
// model, see speechHost.heard. Dictate then hears at once, without waiting
// for its model to load.
type keeping struct {
	// wake asks for the model the settings name to be kept. One ask
	// waiting is enough, whatever changed since.
	wake chan struct{}
	// loaded hears that the local model was loaded, so what waited for
	// one can carry on, see collecting.modelHere. Set before run starts.
	loaded func()
}

func newKeeping() *keeping {
	return &keeping{wake: make(chan struct{}, 1)}
}

// ask has the model the settings name kept, or none, in the background.
func (k *keeping) ask() {
	if k == nil {
		return
	}
	select {
	case k.wake <- struct{}{}:
	default:
	}
}

// modelsAtStart has the models loaded as the app starts, once Today is on
// the screen, see opening.afterDrawn.
func (s *EtherTimes) modelsAtStart() { s.opening.afterDrawn(s.keeping.ask) }

// run keeps what each ask finds in the settings, one ask at a time, for
// as long as the app runs.
func (k *keeping) run(st *store) {
	said := ""
	for range k.wake {
		said = k.keep(st, said)
	}
}

// keep keeps the models the settings name, the speech model first and
// then the local model, and says what it did in the app's log, for each
// by its name: the load when it loaded one, and why not when it could
// not, once for each kind of reason rather than after every search. Too
// little memory is one kind, whatever the numbers. said is the reasons
// said last, one a line, and what is said now is returned.
func (k *keeping) keep(st *store, said string) string {
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "model").Interface("panic", v).
				Msg("keeping the models loaded stopped unexpectedly")
		}
	}()
	// The engine says how long each load took and its parts, and what
	// went wrong on the way.
	e := engine.NewEngine(engineLog("model"), st.machine)
	opts := st.Settings().options()
	st.setUp(e, &opts)
	models := []struct {
		name string
		keep func(context.Context, engine.Options) (bool, error)
		then func()
	}{
		{"the speech model", e.KeepSpeech, nil},
		{"the local model", e.KeepModel, k.loaded},
	}
	var reasons []string
	for _, m := range models {
		started := time.Now()
		loaded, err := m.keep(theTimes.On(context.Background()), opts)
		switch {
		case err != nil:
			reason := err.Error()
			if errors.Is(err, engine.ErrNoRoom) {
				reason = engine.ErrNoRoom.Error()
			}
			if !slices.Contains(strings.Split(said, "\n"), reason) {
				theLog.line(zerolog.InfoLevel, "model").Err(err).Msgf("%s is not loaded now", m.name)
			}
			reasons = append(reasons, reason)
		case loaded:
			theLog.line(zerolog.InfoLevel, "model").Int64("ms", time.Since(started).Milliseconds()).
				Msgf("%s is loaded and kept while the app is open", m.name)
			if m.then != nil {
				m.then()
			}
		}
	}
	return strings.Join(reasons, "\n")
}
