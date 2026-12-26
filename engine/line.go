package engine

import (
	"context"
	"slices"
	"strings"
	"sync"

	"ethertimes/engine/trace"
	"ethertimes/internal/wake"
)

// ---------------------------------------------------------------------------
// The line to the language model's slots
//
// llama-server answers as many asks at once as it has slots, two on the user's
// Mac, and takes the others in the order they came. Research asks for 10
// to 20 seconds at a time, two runs at once, so a Collect's judging waited
// behind it: on 21 December 2026 its median ask took 5.1 s against 0.7 s
// with nothing else running, and the stories 470 s against 62, issue 393.
// So the program keeps its own line in front of the slots, and an ask
// marked Behind, research's, waits while any other waits, and while a run
// the user waits on is under way, Machine.HoldBehind: a Collect's work on the
// stories, a Write they pressed. Such a run asks one thing after another,
// and a slot freed between two of its asks would go to research again, so
// the run holds research back for as long as it lasts, not only while one
// of its asks waits. An ask already answering is never cut short.
// ---------------------------------------------------------------------------

type askLine struct {
	mu sync.Mutex
	// slots is how many asks the server answers at once, as the last ask
	// said.
	slots int
	// asking are the asks it answers now, so one that waits says what it
	// waited behind.
	asking []*askTurn
	// ahead is how many runs the user waits on are under way.
	ahead   int
	waiting []*askTurn
	// news is told when an ask joins the line or leaves it, for a test.
	news wake.Wake
}

// askTurn is one ask in the line, which granted closes when it may go.
type askTurn struct {
	behind  bool
	granted chan struct{}
	// run is the ID of the run the ask is part of, "" when its time is not
	// kept, see engine/trace.
	run string
	// What it waited for: how many asks had a slot before it, those there as
	// it came and those let past it since, the runs they were part of, and
	// whether a run the user waits on held it back.
	after    int
	runs     []string
	heldBack bool
}

// follows notes that the ask o has a slot while t waits.
func (t *askTurn) follows(o *askTurn) {
	t.after++
	if o.run != "" && !slices.Contains(t.runs, o.run) {
		t.runs = append(t.runs, o.run)
	}
}

// behindKey marks a context whose asks give way, see Behind.
type behindKey struct{}

// Behind is ctx with its asks of the language model behind every other
// ask, and behind every run Machine.HoldBehind holds: research's, which
// nobody waits on ask by ask.
func Behind(ctx context.Context) context.Context {
	return context.WithValue(ctx, behindKey{}, true)
}

// IsBehind says ctx's asks give way, see Behind.
func IsBehind(ctx context.Context) bool {
	b, _ := ctx.Value(behindKey{}).(bool)
	return b
}

// HoldBehind holds every ask Behind back until done is called: a run of asks
// the user waits on, one after another, like the judging of a Collect, so a
// slot freed between two of them is not taken by research. Asks already
// answering go on.
func (m *Machine) HoldBehind() (done func()) {
	l := &m.line
	l.mu.Lock()
	l.ahead++
	for _, t := range l.waiting {
		t.heldBack = t.heldBack || t.behind
	}
	l.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			l.ahead--
			l.handLocked()
			l.mu.Unlock()
		})
	}
}

// take waits for a slot of a server that answers slots asks at once, in
// turn, behind every ask that is not when behind says so. release gives
// the slot back. It fails only when ctx ends first.
func (l *askLine) take(ctx context.Context, behind bool, slots int) (release func(), err error) {
	t, waits := l.join(trace.Run(ctx), behind, slots)
	if !waits {
		return l.wait(ctx, t)
	}
	_, waiting := trace.Start(ctx, "wait for a slot")
	release, err = l.wait(ctx, t)
	l.mu.Lock()
	waiting.Know(trace.Int("after", t.after), trace.Word("behind", strings.Join(t.runs, " ")), trace.Yes("held_back", t.heldBack))
	l.mu.Unlock()
	waiting.End(err)
	return release, err
}

// join puts an ask of run in the line, and gives it a slot at once when one
// is free and it may have it. waits says it has none yet.
func (l *askLine) join(run string, behind bool, slots int) (t *askTurn, waits bool) {
	t = &askTurn{behind: behind, run: run, granted: make(chan struct{})}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.slots = max(slots, 1)
	l.waiting = append(l.waiting, t)
	l.handLocked()
	l.news.WakeLocked()
	waits = slices.Contains(l.waiting, t)
	if waits {
		for _, o := range l.asking {
			t.follows(o)
		}
		t.heldBack = behind && l.ahead > 0
	}
	return t, waits
}

// wait is take for the ask t in the line.
func (l *askLine) wait(ctx context.Context, t *askTurn) (release func(), err error) {
	var once sync.Once
	release = func() { once.Do(func() { l.leave(t) }) }
	select {
	case <-t.granted:
		return release, nil
	case <-ctx.Done():
	}
	l.mu.Lock()
	if i := slices.Index(l.waiting, t); i >= 0 {
		l.waiting = slices.Delete(l.waiting, i, i+1)
		// An ask behind it may go now.
		l.handLocked()
		l.news.WakeLocked()
		l.mu.Unlock()
		return nil, ctx.Err()
	}
	// Its slot came as ctx ended, and goes to the next.
	l.mu.Unlock()
	release()
	return nil, ctx.Err()
}

// leave gives back the slot of the ask t, to the next ask that may have it.
func (l *askLine) leave(t *askTurn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asking = slices.DeleteFunc(l.asking, func(o *askTurn) bool { return o == t })
	l.handLocked()
	l.news.WakeLocked()
}

// handLocked gives each free slot to the next ask that may have it: the
// first not behind, or else the first behind while no run the user waits on
// is under way. l.mu is held.
func (l *askLine) handLocked() {
	for len(l.asking) < l.slots {
		i := slices.IndexFunc(l.waiting, func(t *askTurn) bool { return !t.behind })
		if i < 0 && l.ahead == 0 && len(l.waiting) > 0 {
			i = 0
		}
		if i < 0 {
			return
		}
		t := l.waiting[i]
		l.waiting = slices.Delete(l.waiting, i, i+1)
		l.asking = append(l.asking, t)
		for _, o := range l.waiting {
			o.follows(t)
		}
		close(t.granted)
	}
}
