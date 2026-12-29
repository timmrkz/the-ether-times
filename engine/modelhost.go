package engine

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/wake"
)

// ---------------------------------------------------------------------------
// The local model, kept running between the asks that want it
//
// Loading the model takes llama-server 9 to 24 seconds on an M2 Max. An
// ask that started it, asked it and stopped it began with those seconds
// every time, so the running server belongs to the program, not to one
// ask: the app makes an engine per job, and a model loaded by one has to
// be there for the next. One model runs at a time, because two of them
// do not fit in the memory of the machines this is for. Whoever holds it
// says how long it may stay when they are done.
//
// The app keeps its model loaded for as long as it is open, see
// KeepModel, so judging, research and drafting find it loaded. A model
// kept idle costs less than its size: llama.cpp maps the weights from the
// file and holds them wired for the graphics chip only for three minutes
// after they were last used, so the system can take the memory back for
// another program, and the model reads the weights from the disk again
// when it is next asked.
//
// A server that ends by itself, or stops answering, is replaced by the
// next ask, see buryLocked and stalled.
// ---------------------------------------------------------------------------

// idleFor starts the wait a model nobody holds is kept for, which runs
// gone at its end, and gives what calls the wait off. It is the host's
// idle when a test takes the wait in hand itself, and time.AfterFunc when
// it is empty.
func (host *modelHost) idleFor(keep time.Duration, gone func()) (callOff func() bool) {
	if host.idle != nil {
		return host.idle(keep, gone)
	}
	// No recover: gone reads nothing from outside, it stops a server the app started.
	return time.AfterFunc(keep, gone).Stop
}

// launchFor starts llama-server, through the host's launch when a test
// put a stand-in there, so what is held and let go of can be tested
// without a model, and through Engine.startServer when it is empty.
func (host *modelHost) launchFor(e *Engine, ctx context.Context, m LocalModel, size int) (llamaServer, error) {
	if host.launch != nil {
		return host.launch(e, ctx, m, size)
	}
	if m.Embeddings {
		return e.launchEmbedding(ctx, m, size)
	}
	return e.startServer(ctx, m, size)
}

// errModelBusy is a warm-up finding another model in use. A warm-up is
// only a head start, so it gives up rather than wait or load a second one.
var errModelBusy = errors.New("another model is in use")

// llamaServer is a llama-server that is up: where it answers, what stops
// it, and gone, closed once its process has ended, whoever ended it. gone
// is nil for a stand-in that never ends by itself.
type llamaServer struct {
	url  string
	stop func()
	gone <-chan struct{}
}

type hostedModel struct {
	// host is the one that loaded it.
	host  *modelHost
	model string
	// learned is the layer it wears, see Machine.Learned, and pinned the one it
	// was asked for with by name, see Options.LLMLearned.
	learned, pinned string
	// size is the context the server was started with. An ask that needs
	// more starts it again.
	size int
	llamaServer
	err error
	// ending is set when no ask may join it any more and the last to let
	// go of it stops it, kept or not: it stopped answering in the middle
	// of an ask, see modelHost.stalled, or it would start another way now,
	// see modelHost.renew.
	ending bool
	// ready is closed when the server has loaded the model, or failed to.
	ready chan struct{}
	users int
	idle  func() bool
	// giveBack asks for the memory back, nil for a model: this is not one but
	// the memory lent to other work, see Machine.Borrow.
	giveBack func()
}

// One language model at a time, never two. The embedding model, about
// 0.6 GB, is the one exception: it runs beside it for as long as one
// grouping takes, started by the host under its guard but not counted as
// its model, see modelHost.embed. Two language models do not fit in the memory of
// the machines this is for: a second llama-server beside the first is
// swapping, a frozen machine or one of the two killed for memory. So an
// ask that needs another model, or more room, waits until the one loaded
// is free and then takes its place. There is one host on each machine, so
// one in each program, see Machine.host.
type modelHost struct {
	mu    sync.Mutex
	model *hostedModel
	// changed wakes whoever waits for the model whenever it is let go of,
	// stopped or loaded, so they look again.
	changed wake.Wake
	// news wakes a test on every change to the host, an ask that starts
	// waiting, joins a load or lets go included, so the test goes on when
	// that happens rather than after a guess at the time. changed is not
	// told of those, since an ask woken by another ask starting to wait
	// would only wait again, and two asks would wake each other forever.
	news wake.Wake
	// down ends every load under way when the app stops the models.
	down    context.Context
	stopAll context.CancelFunc
	// closed is set when the app quits. No model is loaded after it, and
	// no embedding model's server started.
	closed bool
	// embeds is the embedding model's servers running or starting, one
	// shared by everyone who needs it, and beside it one that did not answer
	// until its last user has let it go, see embed.
	embeds map[*embedServer]struct{}
	// kept is the model that stays loaded when nobody holds it, see
	// KeepModel, empty for none.
	kept string
	// waiting is how many asks wait for the model in use to be let go
	// of, which a test waits for on news.
	waiting int
	// idled is called by an idle timer once it has decided whether the
	// model goes, so a test waits for that rather than for the clock.
	idled func()
	// unfit is a layer the server could not start with, so it is not tried
	// at every load.
	unfit string
	// launch and idle are the host's seams, see launchFor and idleFor.
	// A test puts its own on its own machine.
	launch func(e *Engine, ctx context.Context, m LocalModel, size int) (llamaServer, error)
	idle   func(keep time.Duration, gone func()) (callOff func() bool)
}

// downLocked is what ends every load under way when the models are
// stopped, made the first time a load asks. host.mu is held.
func (host *modelHost) downLocked() context.Context {
	if host.down == nil {
		host.down, host.stopAll = context.WithCancel(context.Background())
	}
	return host.down
}

// changedLocked wakes whoever waits on the model. host.mu is held.
func (host *modelHost) changedLocked() {
	host.changed.WakeLocked()
	host.news.WakeLocked()
}

func loaded(h *hostedModel) bool {
	select {
	case <-h.ready:
		return true
	default:
		return false
	}
}

// buryLocked lets go of a model whose server has ended by itself, a
// crash or a kill, so the next ask loads it again. It stayed the host's
// model, and every ask failed until the app was started again, issue 493.
// Whoever still holds it lets go as ever. host.mu is held.
func (host *modelHost) buryLocked() {
	h := host.model
	if h == nil || !loaded(h) {
		return
	}
	select {
	case <-h.gone:
		h.shutLocked()
		host.model = nil
		host.changedLocked()
	default:
	}
}

// stalled marks the model whose server is at url as one that stopped
// answering in the middle of an ask. No ask joins it any more, and the
// last to let go of it stops it, kept or not, so the next loads it again.
func (host *modelHost) stalled(url string) {
	host.mu.Lock()
	defer host.mu.Unlock()
	if h := host.model; h != nil && loaded(h) && h.url == url {
		h.ending = true
	}
}

// renew has the model in the file model started anew by the next ask: it
// stops at once when nobody holds it, and otherwise once the last ask it is
// answering is done, for what it is started with changed: its helper came
// or went, see helper.go.
func (host *modelHost) renew(model string) {
	host.mu.Lock()
	defer host.mu.Unlock()
	h := host.model
	if h == nil || h.model != model {
		return
	}
	h.ending = true
	if h.users > 0 || !loaded(h) {
		return
	}
	h.shutLocked()
	host.model = nil
	host.changedLocked()
}

// modelThere says whether this model is loaded or on its way, at any size.
func (host *modelHost) modelThere(model string) bool {
	host.mu.Lock()
	defer host.mu.Unlock()
	host.buryLocked()
	h := host.model
	return h != nil && h.model == model && (!loaded(h) || h.err == nil)
}

// warmModel is hold for a warm-up. It never waits for another model
// in use and never puts one aside: it gives up with errModelBusy.
func (e *Engine) warmModel(ctx context.Context, m LocalModel, size int) (string, func(keep time.Duration), error) {
	return e.hold(ctx, m, size, true)
}

func (e *Engine) hold(ctx context.Context, m LocalModel, size int,
	warmUp bool) (string, func(keep time.Duration), error) {
	host := &e.host
	for {
		host.mu.Lock()
		host.buryLocked()
		h := host.model
		switch {
		case host.closed:
			host.mu.Unlock()
			return "", nil, ErrCancelled
		case h == nil:
			return e.load(ctx, m, size)
		case h.model == m.Model && h.pinned == m.Learned && h.size >= size && !h.ending:
			h.users++
			host.news.WakeLocked()
			if h.idle != nil {
				h.idle()
				h.idle = nil
			}
			// Loaded for another ask, or on its way for one, which this one
			// then waits out.
			var other *trace.Span
			if !loaded(h) {
				_, other = trace.Start(ctx, "wait for the language model to load")
			}
			host.mu.Unlock()
			select {
			case <-h.ready:
				other.End(nil)
			case <-ctx.Done():
				other.End(nil)
				h.release(0)
				return "", nil, ctx.Err()
			}
			if h.err != nil {
				// Whoever was loading it gave up or failed. Their failure is
				// not this ask's, so it tries again for itself.
				h.release(0)
				if ctx.Err() != nil {
					return "", nil, ctx.Err()
				}
				continue
			}
			return h.url, h.release, nil
		case loaded(h) && h.users == 0:
			// Another model, or this one with too little room, and nobody
			// is using it. It goes, and this one takes its place.
			h.shutLocked()
			host.model = nil
			host.changedLocked()
			host.mu.Unlock()
		case warmUp:
			host.mu.Unlock()
			return "", nil, errModelBusy
		default:
			// Another model in use or on its way. This ask waits for it to
			// be let go of rather than load a second one beside it. Work that
			// only borrowed the memory gives it back for the ask.
			if h.giveBack != nil {
				h.giveBack()
			}
			wait := host.changed.WaitLocked()
			host.waiting++
			host.news.WakeLocked()
			host.mu.Unlock()
			_, busy := trace.Start(ctx, "wait for another language model")
			select {
			case <-wait:
			case <-ctx.Done():
			}
			busy.End(nil)
			host.mu.Lock()
			host.waiting--
			host.news.WakeLocked()
			host.mu.Unlock()
			if ctx.Err() != nil {
				return "", nil, ctx.Err()
			}
		}
	}
}

// wears is the layer the model whose server is at url wears, "" for none.
func (host *modelHost) wears(url string) string {
	host.mu.Lock()
	defer host.mu.Unlock()
	if h := host.model; h != nil && loaded(h) && h.url == url {
		return h.learned
	}
	return ""
}

// load starts the model with nobody else holding one. host.mu is held on
// the way in and let go of here.
func (e *Engine) load(ctx context.Context, m LocalModel, size int) (string, func(keep time.Duration), error) {
	host := &e.host
	h := &hostedModel{host: host, model: m.Model, pinned: m.Learned, size: size, ready: make(chan struct{}), users: 1}
	host.model = h
	down, unfit := host.downLocked(), host.unfit
	host.mu.Unlock()
	// The layer is looked up as the model is loaded and worn until the next
	// load, so a new one never takes a model from the work it is doing.
	if m.Learned == "" && e.Learned != nil {
		if m.Learned = e.Learned(m.Model); m.Learned == unfit {
			m.Learned = ""
		}
	}

	// The load ends when the ask gives up or when the app stops the models,
	// and its span is on the context both end, so a load the app closes on
	// is timed as stopped and never as one that failed.
	loading, cancel := context.WithCancel(ctx)
	// No recover: it calls the load off.
	unwatch := context.AfterFunc(down, cancel)
	loading, load := trace.Start(loading, "load the language model", trace.Word("model", filepath.Base(m.Model)), trace.Int("context", size))
	up, err := host.launchFor(e, loading, m, size)
	if err != nil && m.Learned != "" && h.pinned == "" && loading.Err() == nil && !errors.Is(err, ErrNoRoom) {
		// What the model learned is never worth a day without it.
		bare := m
		bare.Learned = ""
		if again, failed := host.launchFor(e, loading, bare, size); failed == nil {
			e.Log.Warn("the language model starts without what it learned: %s", err)
			up, err, unfit, m = again, nil, m.Learned, bare
		}
	}
	load.End(err)
	unwatch()
	cancel()

	host.mu.Lock()
	host.unfit, h.learned = unfit, m.Learned
	if err == nil && (host.model != h || down.Err() != nil) {
		// Stopped while it loaded, because the app is closing.
		up.stop()
		up, err = llamaServer{}, ErrCancelled
	}
	h.llamaServer, h.err = up, err
	if err != nil {
		h.users--
		if host.model == h {
			host.model = nil
		}
	}
	close(h.ready)
	host.changedLocked()
	host.mu.Unlock()
	if err != nil {
		return "", nil, err
	}
	return up.url, h.release, nil
}

// ErrGaveBack is work that gave the memory back, since a model was asked for.
var ErrGaveBack = errors.New("the language model was asked for")

// Borrow runs work with the language model out of the memory, for work that
// needs need bytes of it, as a training does, and no second model fits beside.
// It waits until nobody has asked a model for quiet and may says yes, and never
// holds up an ask: the first one ends the context of work, waits until work has
// ended, and loads its model. Work ended that way is ErrGaveBack. Where the memory
// would not do, ErrNoRoom, the model stays.
func (m *Machine) Borrow(ctx context.Context, need int64, quiet time.Duration, may func() bool, work func(ctx context.Context) error) error {
	host := &m.host
	lent, working, end, err := host.lend(ctx, quiet, may, func(h *hostedModel) error {
		free := m.freeMemory()
		if h != nil && free > 0 {
			free += modelNeedsWith(h.model, h.size, m.Slots(h.model))
		}
		if free > 0 && need > free {
			return tooLittleMemory(need, free, nil)
		}
		return nil
	})
	if err != nil {
		return err
	}
	defer func() {
		end()
		host.mu.Lock()
		defer host.mu.Unlock()
		if host.model == lent {
			host.model = nil
		}
		close(lent.ready)
		host.changedLocked()
	}()
	err = work(working)
	if why := context.Cause(working); ctx.Err() == nil && why != nil && err != nil {
		return why
	}
	return err
}

// lend takes the model out of the memory once nobody has asked one for quiet, may
// says yes and fits has nothing against the one there going, and gives what stands
// in its place, the context an ask for a model ends, and what to call once the work
// is over.
func (host *modelHost) lend(ctx context.Context, quiet time.Duration, may func() bool, fits func(h *hostedModel) error) (lent *hostedModel, working context.Context, end func(), err error) {
	host.mu.Lock()
	defer host.mu.Unlock()
	for {
		if host.closed {
			return nil, nil, nil, ErrCancelled
		}
		host.buryLocked()
		h := host.model
		if h == nil || loaded(h) && h.users == 0 {
			// Every ask that ends, and every model that comes or goes, wakes
			// whoever waits on changed, so a quiet that ends undisturbed was one.
			waited, wait := make(chan struct{}), host.changed.WaitLocked()
			// No recover: it closes a channel.
			callOff := host.idleFor(quiet, func() { close(waited) })
			host.news.WakeLocked()
			host.mu.Unlock()
			select {
			case <-waited:
			case <-wait:
			case <-ctx.Done():
			}
			callOff()
			yes := ctx.Err() == nil && may()
			host.mu.Lock()
			if ctx.Err() != nil {
				return nil, nil, nil, ctx.Err()
			}
			select {
			case <-wait:
				continue
			default:
			}
			if !yes || host.closed || host.model != h || h != nil && h.users > 0 {
				continue
			}
			if err := fits(h); err != nil {
				return nil, nil, nil, err
			}
			if h != nil {
				h.shutLocked()
			}
			working, giveBack := context.WithCancelCause(ctx)
			// No recover: it calls the work off.
			unwatch := context.AfterFunc(host.downLocked(), func() { giveBack(ErrCancelled) })
			lent := &hostedModel{host: host, ready: make(chan struct{}), users: 1, giveBack: func() { giveBack(ErrGaveBack) }}
			host.model = lent
			host.changedLocked()
			return lent, working, func() { unwatch(); giveBack(nil) }, nil
		}
		wait := host.changed.WaitLocked()
		host.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
		}
		host.mu.Lock()
		if ctx.Err() != nil {
			return nil, nil, nil, ctx.Err()
		}
	}
}

// release lets go of the model. The last one to let go decides how long it
// stays.
func (h *hostedModel) release(keep time.Duration) {
	host := h.host
	host.mu.Lock()
	defer host.mu.Unlock()
	h.users--
	host.news.WakeLocked()
	if h.users > 0 {
		return
	}
	defer host.changedLocked()
	if host.model != h {
		// It was replaced or stopped. Nothing of it is running.
		return
	}
	if host.kept == h.model && !h.ending {
		return
	}
	if keep <= 0 || h.ending {
		h.shutLocked()
		host.model = nil
		return
	}
	h.idle = host.idleFor(keep, func() {
		host.mu.Lock()
		defer host.mu.Unlock()
		if host.model == h && h.users == 0 && host.kept != h.model {
			h.shutLocked()
			host.model = nil
			host.changedLocked()
		}
		if host.idled != nil {
			host.idled()
		}
	})
}

// shutLocked stops the server. host.mu is held.
func (h *hostedModel) shutLocked() {
	if h.idle != nil {
		h.idle()
		h.idle = nil
	}
	if h.stop != nil {
		h.stop()
		h.stop = nil
	}
}

// keepOnly makes model the one kept loaded when nobody holds it, none for
// empty. A model kept before that nobody holds now goes at once, so a
// model given up in the settings does not hold the memory for the new one.
func (host *modelHost) keepOnly(model string) {
	host.mu.Lock()
	defer host.mu.Unlock()
	if host.closed {
		return
	}
	was := host.kept
	host.kept = model
	h := host.model
	if was == "" || was == model || h == nil || h.model != was || h.users > 0 || !loaded(h) {
		return
	}
	h.shutLocked()
	host.model = nil
	host.changedLocked()
}

// KeepModel loads the local model opts ask for, if it is not loaded, and
// keeps it loaded when nobody holds it, until it is called again for
// another model or none, or the models are stopped. It says whether it
// loaded the model now. The model is loaded with warmContext,
// which only sizes its memory: an ask that needs more loads it again
// with more, and that is kept. With a server that runs already,
// nothing is kept, and a model kept before goes. A model that
// does not fit in the memory free now is not loaded, the error says why,
// and the first ask loads it when it fits. The speech model is kept
// the same way, by KeepSpeech.
func (e *Engine) KeepModel(ctx context.Context, opts Options) (bool, error) {
	if opts.LLMURL != "" {
		e.host.keepOnly("")
		return false, nil
	}
	local, err := e.resolveLocal(opts)
	if err != nil {
		e.host.keepOnly("")
		return false, err
	}
	return e.keep(ctx, *local, opts.MaxTokens)
}

// KeepNone gives up the local model kept loaded, and stops it now when
// nobody holds it. The app calls it before it removes the model's file,
// which a server that maps it could otherwise keep from being removed.
// The speech model is given up the same way by KeepNoSpeech.
func (m *Machine) KeepNone() {
	m.host.keepOnly("")
}

// keep is KeepModel with the model found. A model loaded or loading
// already is left as it is, at whatever size: it is kept by its name, and
// loading it again at another size would cost the whole load, and what was
// read into it, for nothing an ask needs.
func (e *Engine) keep(ctx context.Context, local LocalModel, maxTokens int) (bool, error) {
	e.host.keepOnly(local.Model)
	if e.host.modelThere(local.Model) {
		return false, nil
	}
	size := e.warmSize(local.Model, 0, maxTokens)
	if err := e.roomForModel(local.Model, size); err != nil {
		return false, err
	}
	_, release, err := e.warmModel(ctx, local, size)
	if errors.Is(err, errModelBusy) {
		// Another model in use, which the first ask after it replaces.
		return false, nil
	}
	if err != nil {
		return false, err
	}
	release(0)
	return true, nil
}

// StopModels stops the local model, loaded or still loading, and every
// embedding model's server, running or starting, and returns once they
// are stopped. The app calls it on the way out, so no server is left
// holding the memory after it. A model still loading used to be left to
// its loader, which never ran again once the app had quit, and a
// llama-server held its memory until the machine was restarted.
func (m *Machine) StopModels() {
	host := &m.host
	host.mu.Lock()
	host.kept = ""
	if host.stopAll != nil {
		host.stopAll()
	}
	h := host.model
	host.model = nil
	if h != nil && loaded(h) {
		h.shutLocked()
	}
	var stopping sync.WaitGroup
	var starts []chan struct{}
	for s := range host.embeds {
		if s.stop != nil {
			// No recover: it stops a server the app started.
			stopping.Go(s.stop)
		} else {
			// Its start sees it was stopped and stops its server.
			starts = append(starts, s.loaded)
		}
	}
	clear(host.embeds)
	host.changedLocked()
	host.mu.Unlock()
	// A loader stops its server once it sees it was stopped. That takes
	// llama-server at most five seconds and then it is killed.
	bound, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	if h != nil {
		select {
		case <-h.ready:
		case <-bound.Done():
		}
	}
	for _, loaded := range starts {
		select {
		case <-loaded:
		case <-bound.Done():
		}
	}
	stopping.Wait()
	host.mu.Lock()
	host.down, host.stopAll = context.WithCancel(context.Background())
	host.mu.Unlock()
}

// CloseModels is StopModels for good, on the way out of the app. An ask
// that has not yet seen that it was stopped could otherwise ask for the
// model again after StopModels and load a new llama-server with nobody
// left to stop it, and so could a grouping or a research ask for the
// embedding model.
func (m *Machine) CloseModels() {
	m.host.mu.Lock()
	m.host.closed = true
	m.host.mu.Unlock()
	m.speechHost.keepNoSpeech(true)
	m.StopModels()
}
