// Package trace times the work of the app: each piece of it is a span,
// with its name, when it began, how long it took, how it ended and the
// span it is part of. A Collect is a span, so is each story judged in it,
// the ask of the language model for that story, and the wait of that ask
// for a slot. Put together by their IDs they say where the time of a run
// went, see Timings in docs/LOGGING.md.
//
// The span at work goes along in the context, so code that starts one
// knows nothing of what it is part of, and nothing of who hears of it: a
// Recorder is put on the context of a run once, by the app. On a context
// with none a span is nil, and all of it does nothing.
//
// It imports nothing of the app, so every part can use it, see
// docs/ARCHITECTURE.md. A name, and the text of a field, are the app's own
// words or an ID, never a word of an item, a story, a note or a draft, nor
// an address or an error, which may hold one.
package trace

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Outcome is how a span ended.
type Outcome string

const (
	// Done is work that did what it was to do.
	Done Outcome = "done"
	// Failed is work that ended with an error. Why is in the app's log.
	Failed Outcome = "failed"
	// Stopped is work called off: by Stop, or since what it was for was.
	Stopped Outcome = "stopped"
	// Running is a run that has just begun, so one that never ends, cut
	// by a crash or a quit, has its name all the same.
	Running Outcome = "running"
)

// Told is a span as its Recorder hears of it: as it ends, and a run, which
// is part of none, as it begins too.
type Told struct {
	// ID is the span's own, unique in one start of the app. In is the
	// span it is part of, and Run the outermost one, itself for that one,
	// so every span of a run is found without walking up.
	ID, In, Run string
	Name        string
	Began       time.Time
	Took        time.Duration
	Outcome     Outcome
	// Fields are what else is known of it, in the order they were given.
	Fields []Field
}

// Field is one thing known of a span: a number, a yes or no, or a word of
// the app's own.
type Field struct {
	Key string
	// Value is an int64, a bool or a string, see Int, Yes and Word.
	Value any
}

// Int is a count or an ID that is a number.
func Int[N int | int64](key string, n N) Field { return Field{key, int64(n)} }

// Yes is a yes or no.
func Yes(key string, is bool) Field { return Field{key, is} }

// Word is a word of the app's own, or an ID.
func Word(key, word string) Field { return Field{key, word} }

// Recorder hears of every span on the contexts it is on.
type Recorder struct {
	now  func() time.Time
	hear func(Told)
	last atomic.Int64
}

// NewRecorder is a Recorder that tells the time by now and hands what it
// hears to hear, which is called from many goroutines at once.
func NewRecorder(now func() time.Time, hear func(Told)) *Recorder {
	return &Recorder{now: now, hear: hear}
}

// key is the span a context is at work on.
type key struct{}

// On is ctx with r hearing of the spans started on it. They are part of
// none.
func (r *Recorder) On(ctx context.Context) context.Context {
	if r == nil {
		return ctx
	}
	return context.WithValue(ctx, key{}, &Span{rec: r})
}

// Span is one piece of work being timed. A nil one does nothing.
type Span struct {
	rec *Recorder
	// ctx is what the work was started on, which says whether it was
	// called off.
	ctx         context.Context
	id, in, run string
	name        string
	began       time.Time

	mu     sync.Mutex
	fields []Field
	ended  bool
}

// of is the span ctx is at work on, or the bare one a Recorder put there,
// which has no ID, or nil.
func of(ctx context.Context) *Span {
	s, _ := ctx.Value(key{}).(*Span)
	return s
}

// ID is the ID of the span ctx is at work on, "" for none.
func ID(ctx context.Context) string {
	if s := of(ctx); s != nil {
		return s.id
	}
	return ""
}

// Run is the ID of the run ctx is at work on, its outermost span, "" for
// none.
func Run(ctx context.Context) string {
	if s := of(ctx); s != nil {
		return s.run
	}
	return ""
}

// Start starts a span of the work name, part of the one ctx is at work on,
// and gives the context its own parts are started on. Whoever starts it
// ends it, once.
func Start(ctx context.Context, name string, fields ...Field) (context.Context, *Span) {
	in := of(ctx)
	if in == nil {
		return ctx, nil
	}
	return StartAt(ctx, name, in.rec.now(), fields...)
}

// StartAt is Start for work that began before anybody could time it: the
// app itself, whose program macOS starts.
func StartAt(ctx context.Context, name string, began time.Time, fields ...Field) (context.Context, *Span) {
	in := of(ctx)
	if in == nil {
		return ctx, nil
	}
	s := in.part(ctx, name, fields)
	s.began = began
	if s.in == "" {
		s.rec.hear(s.told(s.began, 0, Running))
	}
	return context.WithValue(ctx, key{}, s), s
}

// part is a span within s, not begun.
func (s *Span) part(ctx context.Context, name string, fields []Field) *Span {
	id := strconv.FormatInt(s.rec.last.Add(1), 36)
	run := s.run
	if run == "" {
		run = id
	}
	return &Span{rec: s.rec, ctx: ctx, id: id, in: s.id, run: run, name: name, fields: fields}
}

// Took records a span that somebody else timed, part of the one ctx is at
// work on, and the error it ended with, nil for work that was done, also
// when what it is part of was called off after it: llama-server says how
// long it read and how long it wrote.
func Took(ctx context.Context, name string, began time.Time, took time.Duration, err error, fields ...Field) {
	if in := of(ctx); in != nil {
		s := in.part(ctx, name, fields)
		outcome := Done
		if err != nil {
			outcome = s.outcome(err)
		}
		s.rec.hear(s.told(began, took, outcome))
	}
}

// Know adds what became known of the work while it ran.
func (s *Span) Know(fields ...Field) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fields = append(s.fields, fields...)
}

// End says the work is over, with the error it ended with, nil for none.
// Work called off while it ran is stopped, whether it gave an error or kept
// what it had and gave none. Only the first End counts, so one put off with
// defer may follow another.
func (s *Span) End(err error) {
	if s != nil {
		s.EndAt(s.rec.now(), err)
	}
}

// EndAt is End for work that was over at a moment known only later.
func (s *Span) EndAt(at time.Time, err error) {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	t := s.told(s.began, at.Sub(s.began), s.outcome(err))
	s.mu.Unlock()
	s.rec.hear(t)
}

// errPanicked is how work that panicked ended.
var errPanicked = errors.New("the work panicked")

// EndWith is End as the work's function returns, with the error at err by
// then, nil for work that gives none: defer s.EndWith(&err). Work that
// panics failed, whatever is at err, and the panic goes on.
func (s *Span) EndWith(err *error) {
	if p := recover(); p != nil {
		s.End(errPanicked)
		panic(p)
	}
	if err == nil {
		err = new(error)
	}
	s.End(*err)
}

// outcome is how work that gave err ended.
func (s *Span) outcome(err error) Outcome {
	switch {
	case s.ctx.Err() != nil:
		return Stopped
	case err != nil:
		return Failed
	}
	return Done
}

func (s *Span) told(began time.Time, took time.Duration, outcome Outcome) Told {
	return Told{ID: s.id, In: s.in, Run: s.run, Name: s.name, Began: began, Took: max(took, 0), Outcome: outcome, Fields: s.fields}
}
