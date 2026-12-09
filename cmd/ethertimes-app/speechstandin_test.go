package main

import (
	"sync"
	"sync/atomic"

	"ethertimes/engine"
)

// speech is the stand-in speech model. It hears a word every 0.6 seconds,
// holds a piece for as long as a test says, so the test can close the app
// or press Cancel while it hears, and counts the seconds of audio it was
// given, so a test can tell whether anything was heard twice.
type speech struct {
	mu      sync.Mutex
	broken  error
	started chan struct{}
	// skip is how many pieces are heard before started is closed.
	skip    int
	gate    chan struct{}
	samples atomic.Int64
	// savesEach, set before the model is opened, saves the transcript
	// after every piece, see savesEach.
	savesEach atomic.Bool
}

// breaks makes the speech model fail to load, the way a missing or damaged
// model does.
func (s *speech) breaks(err error) {
	s.mu.Lock()
	s.broken = err
	s.mu.Unlock()
}

// hearingAfter gives a channel that is closed when the speech model is
// given audio once more after heard pieces, so those are heard to their
// end. A piece still being heard when the work stops is let go, so a test
// about what a stop keeps stops it after a piece was heard.
func (s *speech) hearingAfter(heard int) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.started = make(chan struct{})
	s.skip = heard
	return s.started
}

// hold holds the next piece the speech model is given until let is
// called, the way a real model is inside one call that takes no stop. in
// is closed once that piece is in.
func (s *speech) hold() (in <-chan struct{}, let func()) {
	return s.holdAfter(0)
}

// holdAfter holds the piece after heard pieces, which are heard to their
// end, so a test about what a stop keeps has something heard to keep.
func (s *speech) holdAfter(heard int) (in <-chan struct{}, let func()) {
	in = s.hearingAfter(heard)
	gate := make(chan struct{})
	s.mu.Lock()
	s.gate = gate
	s.mu.Unlock()
	return in, sync.OnceFunc(func() { close(gate) })
}

func (s *speech) open(string) (engine.Recognizer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broken != nil {
		return nil, s.broken
	}
	if s.savesEach.Load() {
		return savesEach{s}, nil
	}
	return s, nil
}

// savesEach is the stand-in speech model saving what it transcribed
// after every piece, in place of the clock, see engine/audio.go, so a test
// reads how far a video is transcribed from the disk the moment a piece
// is transcribed.
type savesEach struct{ *speech }

func (savesEach) SaveHeard() bool { return true }

// seconds is how much audio the speech model has been given in all.
func (s *speech) seconds() float64 {
	return float64(s.samples.Load()) / engine.SampleRate
}

func (s *speech) Recognize(samples []float32, rate int) []engine.Token {
	s.samples.Add(int64(len(samples)))
	s.mu.Lock()
	var gate chan struct{}
	if s.started != nil && s.skip > 0 {
		s.skip--
	} else {
		if s.started != nil {
			close(s.started)
			s.started = nil
		}
		gate, s.gate = s.gate, nil
	}
	s.mu.Unlock()
	if gate != nil {
		<-gate
	}
	length := float64(len(samples)) / float64(rate)
	var tokens []engine.Token
	for at := 0.1; at+0.35 < length; at += 0.6 {
		tokens = append(tokens, engine.Token{Text: " wort", Start: at, Duration: 0.3})
	}
	return tokens
}

func (*speech) Close() {}
