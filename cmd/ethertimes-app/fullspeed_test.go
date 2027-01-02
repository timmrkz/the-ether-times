package main

import (
	"context"
	"slices"
	"testing"

	"ethertimes/engine/trace"
)

// macOS slows an app nobody sees unless the app says that it works, so a
// Collect or a research with the app covered took several times as long, issue
// 795. It is told from the first run to the end of the last, once, however many
// run side by side, and never of an app at rest, which may be napped.
func TestTheMacIsToldWhileTheAppWorks(t *testing.T) {
	// Not beside other tests: what the app works on is one for the program.
	var said []string
	s := &EtherTimes{store: memoryStore()}
	s.newReport()
	s.speed.ask = func() func() {
		said = append(said, "works")
		return func() { said = append(said, "rests") }
	}
	s.tellWindow(&heardWindow{})
	t.Cleanup(func() { theWork.tell(nil) })
	ctx := trace.NewRecorder(noTime, theWork.heard).On(context.Background())
	_, collect := trace.Start(ctx, "collect")
	_, research := trace.Start(ctx, "research")
	collect.End(nil)
	if want := []string{"works"}; !slices.Equal(said, want) {
		t.Errorf("with one of two runs over macOS was told %q, want %q", said, want)
	}
	research.End(nil)
	_, write := trace.Start(ctx, "write")
	write.End(context.Canceled)
	if want := []string{"works", "rests", "works", "rests"}; !slices.Equal(said, want) {
		t.Errorf("macOS was told %q, want %q", said, want)
	}
}
