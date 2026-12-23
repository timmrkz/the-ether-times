// Package timed holds what a dictation is measured in: a piece of text
// with its times, and how long one loudness measurement is. It imports
// nothing of the engine, so every part of it can use them, see
// docs/ARCHITECTURE.md.
package timed

// Cue is a word heard, with its start and end in seconds.
type Cue struct {
	Start float64
	End   float64
	Text  string
}

// FrameSeconds is the resolution of the loudness measurement.
const FrameSeconds = 0.01
