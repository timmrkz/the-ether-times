package main

import (
	"slices"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine/trace"
	"ethertimes/internal/timings"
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
	jobAnswers     = job{"mark the answers"}
	jobLight       = job{"follow a story's light"}
	jobFindSources = job{"find sources"}
	jobDictate     = job{"dictate"}
	jobLaboratory  = job{"laboratory"}
	jobPublish     = job{"publish"}
	jobPost        = job{"post the brief"}
)

// Working is a run at work now.
type Working struct {
	// ID is the run's, one of a kind within a start of the app, and Name
	// its name in the timings.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Story is the story it works on, "" for none, and By who started the
	// research of it, see workAs.by.
	Story string `json:"story"`
	By    string `json:"by"`
	// Began is moved on by what the run waited in line, so the time since
	// is the time it worked, as Performance has it.
	Began time.Time `json:"began"`
}

// Worked is a run that ended, so whoever heard the fan a moment ago finds
// what it was.
type Worked struct {
	Working
	Took    int64         `json:"took"` // milliseconds
	Outcome trace.Outcome `json:"outcome"`
}

// Works is what the window shows of the app at work: the runs at work now,
// the one begun first first, and those of this start of the app that ended,
// the latest first.
type Works struct {
	Now    []Working `json:"now"`
	Before []Worked  `json:"before"`
	// Usual is how long each kind of run usually takes, in milliseconds, by
	// its name, for how long the work still takes, see timings.Usual.
	Usual map[string]int64 `json:"usual"`
}

// worksKept is how many ended runs of one name are kept. It counts by name,
// so twenty researches leave the one Collect before them.
const worksKept = 2

// atWork is what the app works on, now and before.
type atWork struct {
	mu   sync.Mutex
	runs Works
	// usual is worked out from the timings and from every run that is done
	// since, see learns.
	usual timings.Usual
	// told hears the runs each time one begins or ends, one call at a
	// time and in that order, under telling: the last it heard is how
	// things stand, or work long over would show for good.
	told    func(Works)
	telling sync.Mutex
}

// theWork is what this start of the app works on, as theTimes hears it.
var theWork atWork

// inLine is the step of a run that waits its turn, see turn.takeBehind.
const inLine = "wait in line"

// heard takes in a span: a run that begins or ends, and of its steps only
// that it waited in line.
func (a *atWork) heard(e trace.Told) {
	if e.In != "" && e.Name != inLine {
		return
	}
	a.telling.Lock()
	defer a.telling.Unlock()
	a.mu.Lock()
	w := Working{ID: e.Run, Name: e.Name, Began: e.Began}
	for _, f := range e.Fields {
		word, _ := f.Value.(string)
		switch f.Key {
		case "story":
			w.Story = word
		case "by":
			w.By = word
		}
	}
	at := slices.IndexFunc(a.runs.Now, func(w Working) bool { return w.ID == e.Run })
	switch {
	case e.In != "":
		if at >= 0 {
			a.runs.Now[at].Began = a.runs.Now[at].Began.Add(e.Took)
		}
	case e.Outcome == trace.Running:
		a.runs.Now = append(a.runs.Now, w)
	default:
		if at >= 0 {
			w.Began = a.runs.Now[at].Began
			a.runs.Now = slices.Delete(a.runs.Now, at, at+1)
		}
		worked := e.Began.Add(e.Took).Sub(w.Began)
		if e.Outcome == trace.Done {
			a.usual.Took(e.Name, worked)
		}
		a.runs.Before = slices.Insert(a.runs.Before, 0, Worked{Working: w, Took: worked.Milliseconds(), Outcome: e.Outcome})
		same := 0
		a.runs.Before = slices.DeleteFunc(a.runs.Before, func(w Worked) bool {
			if w.Name == e.Name {
				same++
			}
			return w.Name == e.Name && same > worksKept
		})
	}
	now, told := a.copied(), a.told
	a.mu.Unlock()
	if told != nil {
		told(now)
	}
}

// learns takes in how long the runs before this start of the app took, and
// tells the window what is usual.
func (a *atWork) learns(before timings.Usual) {
	a.telling.Lock()
	defer a.telling.Unlock()
	a.mu.Lock()
	before.Then(a.usual)
	a.usual = before
	now, told := a.copied(), a.told
	a.mu.Unlock()
	if told != nil {
		told(now)
	}
}

// copied is how things stand for whoever keeps it, with no list nil, since
// the window reads lists. It is called under mu.
func (a *atWork) copied() Works {
	return Works{Now: append([]Working{}, a.runs.Now...), Before: append([]Worked{}, a.runs.Before...), Usual: a.usual.Millis()}
}

// now is how things stand.
func (a *atWork) now() Works {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.copied()
}

// tell has fn told of the runs from here on.
func (a *atWork) tell(fn func(Works)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.told = fn
}

// Working is what the app works on, for a window that opens while it
// does. After that it is told, see workingEvent.
func (s *EtherTimes) Working() Works { return theWork.now() }

// usualAtStart reads from the timings how long each kind of run usually
// takes, once Today is on the screen, see opening.afterDrawn.
func (s *EtherTimes) usualAtStart() {
	s.opening.afterDrawn(func() {
		go behind("performance", "reading how long the work usually takes", func() {
			before, err := timings.ReadUsual(theLog.run, theLog.readTimings)
			if err != nil {
				// What was read says what is usual all the same.
				theLog.line(zerolog.WarnLevel, "performance").Err(err).Msg("how long the work usually takes could not be read whole")
			}
			theWork.learns(before)
		})
	})
}
