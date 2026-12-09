package engine

import (
	"context"
	"time"
)

// What the clip search held the model with in Frame Fairy, kept for the
// tests of the model host, which load, keep and stop a model through it.
// The brief's judging will hold the model the same way, and these move
// back beside the model host with the first code that does.

// warmKeep is how long a model loaded ahead of a search waits for it.
const warmKeep = 5 * time.Minute

// modelReady says whether this model is loaded already, big enough for an
// ask of size, so the ask has nothing to wait for.
func (host *modelHost) modelReady(model string, size int) bool {
	host.mu.Lock()
	defer host.mu.Unlock()
	h := host.model
	if h == nil || h.model != model || h.size < size || !loaded(h) {
		return false
	}
	return h.err == nil
}

// holdModel gives the address of llama-server with this model loaded,
// starting it if nobody has, and the release that lets go of it. keep is
// how long it may stay loaded after the last holder lets go, and for that
// long no read ahead takes it, see saved.
func (e *Engine) holdModel(ctx context.Context, m LocalModel, size int) (string, func(keep time.Duration), error) {
	return e.hold(ctx, m, size, false)
}

// holdIdle is holdModel for the transcript read ahead of a search, see
// readahead.go: the address of llama-server with this model, and the
// release, only while it is loaded, big enough and held by nobody, and
// no search has let go of it for a moment only. It never loads a model,
// waits for one or puts one aside, so a search never waits for a load a
// read started. Any search that asks for a model while the read is under
// way, this one or another, of any size, calls the read off with giveWay
// first, so it never waits behind a read either.
func (host *modelHost) holdIdle(model string, size int, giveWay context.CancelCauseFunc) (string, func(keep time.Duration), bool) {
	host.mu.Lock()
	defer host.mu.Unlock()
	h := host.model
	if host.closed || h == nil || h.model != model || h.size < size || !loaded(h) || h.err != nil ||
		h.users > 0 || h.saved != nil {
		return "", nil, false
	}
	h.users++
	h.giveWay = giveWay
	if h.idle != nil {
		h.idle()
		h.idle = nil
	}
	return h.url, func(keep time.Duration) {
		host.mu.Lock()
		h.giveWay = nil
		host.mu.Unlock()
		h.release(keep)
	}, true
}
