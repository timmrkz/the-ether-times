package main

import (
	"slices"
	"sync"
	"time"

	"ethertimes/engine/trace"
)

// Nothing works unseen, as the user made it a hard rule on 29 December
// 2026, when the fan ran and the app said nothing: "I have to be able to
// trust the app". What the app works on now is read from the runs it
// times, see timings.go, so work that is timed shows without a line of its
// own, and an ask of the language model outside of any run is made one, see
// asksTimed. How each run is said is runsSaid in
// frontend/src/lib/working.ts, which has every job here or a test fails.

// job is a kind of run the app starts, by its name in the timings. Only a
// job is timed as a run, so a new kind is a line here, and that line needs
// its words on the screen.
type job struct{ name string }

var (
	jobCollect     = job{"collect"}
	jobStories     = job{"work on the stories"}
	jobResearch    = job{"research"}
	jobWrite       = job{"write"}
	jobPolish      = job{"polish"}
	jobWords       = job{"check the user's words"}
	jobFindSources = job{"find sources"}
	jobDictate     = job{"dictate"}
	jobLaboratory  = job{"laboratory"}
)

// Working is a run at work now.
type Working struct {
	// ID is the run's, one of a kind within a start of the app, and Name
	// its name in the timings.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Story is the story it works on, "" for none.
	Story string    `json:"story"`
	Began time.Time `json:"began"`
}

// atWork is the runs at work now, the one begun first first.
type atWork struct {
	mu   sync.Mutex
	runs []Working
	// told hears the runs each time one begins or ends, one call at a
	// time and in that order, under telling: the last it heard is how
	// things stand, or work long over would show for good.
	told    func([]Working)
	telling sync.Mutex
}

// theWork is what this start of the app works on, as theTimes hears it.
var theWork atWork

// heard takes in a span: a run that begins or ends, and no step of one.
func (a *atWork) heard(e trace.Told) {
	if e.In != "" {
		return
	}
	a.telling.Lock()
	defer a.telling.Unlock()
	a.mu.Lock()
	a.runs = slices.DeleteFunc(a.runs, func(w Working) bool { return w.ID == e.ID })
	if e.Outcome == trace.Running {
		w := Working{ID: e.ID, Name: e.Name, Began: e.Began}
		for _, f := range e.Fields {
			if id, ok := f.Value.(string); ok && f.Key == "story" {
				w.Story = id
			}
		}
		a.runs = append(a.runs, w)
	}
	now, told := slices.Clone(a.runs), a.told
	a.mu.Unlock()
	if told != nil {
		told(now)
	}
}

// now is the runs at work, never nil, since the window reads a list.
func (a *atWork) now() []Working {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]Working{}, a.runs...)
}

// tell has fn told of the runs from here on.
func (a *atWork) tell(fn func([]Working)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.told = fn
}

// Working is what the app works on now, for a window that opens while it
// does. After that it is told, see workingEvent.
func (s *EtherTimes) Working() []Working { return theWork.now() }
