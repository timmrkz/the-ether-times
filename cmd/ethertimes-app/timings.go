package main

import (
	"context"
	"errors"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine"
	"ethertimes/engine/trace"
	"ethertimes/internal/stories"
)

// How long everything the app does takes, a line for each piece of work in
// timings.log beside the app's log, see engine/trace and Timings in
// docs/LOGGING.md. A Collect, a Research, a Write is a run, and each step
// in it a span of that run, down to what an ask of the language model
// waited for:
//
//	{"time":"2026-12-25T19:25:07.512+01:00","run":"9f3a01","span":"2f","in":"2e","of":"1","name":"ask","began":"2026-12-25T19:25:01.100+01:00","ms":6412,"end":"done","ask":"the judge's word on a story"}
//
// It is a file of its own since a Collect alone writes a few thousand
// lines, which would push what the user did out of the log, as the steps
// of the language model did, see appLog.steps.

// theTimes hears of every span there is, for the timings and for what the
// window shows the app works on, see working.go.
var theTimes = trace.NewRecorder(time.Now, func(e trace.Told) {
	theLog.took(e)
	theWork.heard(e)
})

// startTimed starts the span of a run of what on ctx, with the act of the user's that
// started it when pressed says one did.
func startTimed(ctx context.Context, what job, pressed bool, fields ...trace.Field) (context.Context, *trace.Span) {
	if act := theLog.acting(); pressed && act != "" {
		fields = append(fields, trace.Word("act", act))
	}
	return trace.Start(theTimes.On(ctx), what.name, fields...)
}

// failedWith is the error of a run that keeps why it failed as words, ""
// when it did not.
func failedWith(why string) error {
	if why == "" {
		return nil
	}
	return errors.New(why)
}

// asksTimed is a model that asks ask, each time a span: which ask it was,
// the print of its standing instructions, which try, and whether the answer
// fitted. The log has a line of it too, see askEnded. One asked outside of
// any run is a run itself, so the language model never works unseen.
func asksTimed(ask func(ctx context.Context, a stories.Ask) (string, engine.Answer, error)) stories.Model {
	return func(ctx context.Context, a stories.Ask) (string, error) {
		of := []trace.Field{trace.Word("ask", a.Name), trace.Word("prompt", a.Print()), trace.Int("try", a.Try)}
		at, asked := trace.Start(ctx, "ask", of...)
		if asked == nil {
			at, asked = trace.Start(theTimes.On(ctx), "ask", of...)
		}
		ctx = at
		text, answer, err := ask(ctx, a)
		fits := err == nil && (a.Fits == nil || a.Fits(text) == nil)
		if err == nil {
			asked.Know(trace.Yes("fits", fits))
		}
		asked.End(err)
		askEnded(trace.ID(ctx), a, answer, fits, err)
		return text, err
	}
}

// took writes the line of a span that ended, at the moment it did, or of a
// run that begins. One that is part of none says the build too, so the
// times of two builds can be told apart.
func (l *appLog) took(e trace.Told) {
	// Who is told is read before the line is written, so whoever asks only
	// once the line is there to read is not told of it as well.
	lg, ran := l.timesRoot.Load(), l.ran.Load()
	if lg == nil {
		return
	}
	ev := lg.Log().Time(zerolog.TimestampFieldName, e.Began.Add(e.Took)).Str("run", l.run).Str("span", e.ID)
	if e.In == "" {
		ev = ev.Str("build", runningVersion())
	} else {
		ev = ev.Str("in", e.In).Str("of", e.Run)
	}
	ev = ev.Str("name", e.Name).Time("began", e.Began).Int64("ms", e.Took.Milliseconds()).Str("end", string(e.Outcome))
	for _, f := range e.Fields {
		ev = ev.Interface(f.Key, f.Value)
	}
	// What the app takes of the Mac is said by a run and by the steps right
	// under it, a few dozen a run, not by the thousands under those: so it
	// is known which part of a run it went up in, with nothing that looks
	// by the clock.
	if uses := l.uses.Load(); uses != nil && (e.In == "" || e.In == e.Run) {
		ev = (*uses)().on(ev)
	}
	ev.Send()
	if ran != nil && e.In == "" {
		(*ran)()
	}
}

// hearRuns has fn told of every run that begins or ends, whatever it is, so
// Performance never says one still runs that is over.
func (l *appLog) hearRuns(fn func()) { l.ran.Store(&fn) }

// sayUse has the timings say what uses gives, see took.
func (l *appLog) sayUse(uses func() macUse) { l.uses.Store(&uses) }
