// Package engine runs the models of the app on the Mac: the language model
// that judges, researches and drafts, the embedding model that groups, both
// through llama-server, and the speech model that writes down a dictation.
// It finds, checks and downloads them, loads one language model at a time
// and keeps it, and asks it. What is asked, and what is done with an
// answer, is the work of the packages above it, see docs/ARCHITECTURE.md.
//
// A note on arm64, which is what Apple Silicon runs. The Go compiler may
// fuse a multiplication and an addition into one instruction there, and a
// fused result can round differently from the two steps one after the
// other. An explicit float64() conversion prevents the fusion, which is why
// some products are wrapped in one that looks redundant.
package engine

// Version of the engine.
const Version = "0.3.0"
