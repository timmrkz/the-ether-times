package main

import (
	"strings"
	"testing"

	"ethertimes/engine"
)

// A change of the models in the settings has them kept again, and two
// changes ask once: one ask waiting is enough, whatever changed since.
func TestAChangeOfTheSettingsKeepsTheModelAgain(t *testing.T) {
	t.Parallel()
	st := memoryStore()
	k := newKeeping()
	st.changed = k.ask
	for _, model := range []string{"/m/a.gguf", "/m/b.gguf"} {
		if err := st.UpdateSettings(func(s *Settings) { s.LLMModel = model }); err != nil {
			t.Fatal(err)
		}
	}
	<-k.wake
	select {
	case <-k.wake:
		t.Error("two changes asked twice")
	default:
	}
	// An app made without it, as the tests make it, asks nothing.
	var none *keeping
	none.ask()
}

// The keeper says why it keeps no model, and the reason it returns is what
// keeps it from saying the same again every time it is asked.
func TestTheKeeperSaysWhyItKeepsNoModel(t *testing.T) {
	t.Parallel()
	st := memoryStore()
	if err := st.UpdateSettings(func(s *Settings) {
		s.LLMModel = "/nowhere/gemma.gguf"
		s.ASRModel = "/nowhere/parakeet"
	}); err != nil {
		t.Fatal(err)
	}
	k := newKeeping()
	said := k.keep(st, "")
	if !strings.Contains(said, "/nowhere/gemma.gguf") {
		t.Errorf("a model that is not there was kept, or said as %q", said)
	}
	if !strings.Contains(said, "speech model") {
		t.Errorf("a speech model that is not there was kept, or said as %q", said)
	}
	if again := k.keep(st, said); again != said {
		t.Errorf("the same reason came back as %q", again)
	}
}

// A Dictate asks the keeper for the models once it is written down, and the
// keeper loads a fresh speech model in place of the one it heard with,
// which gives its memory back, issue 631. A test with no keeper, like every
// other of Dictate, asks nobody.
func TestADictateHasAFreshSpeechModelLoaded(t *testing.T) {
	t.Parallel()
	f := listenTo(t, tone(3))
	loads, closes := 0, 0
	f.store.standIns = func(e *engine.Engine, _ *engine.Options) {
		e.OpenRecognizer = func(string) (engine.Recognizer, error) {
			loads++
			return heldSpeech{&speech{}, func() { closes++ }}, nil
		}
	}
	f.keeping = newKeeping()
	f.keeping.keep(f.store, "")
	if _, err := f.Listen("note#1"); err != nil {
		t.Fatal(err)
	}
	if d, err := f.StopListening(); err != nil || len(d.Said) == 0 {
		t.Fatalf("wrote down %q, %v", d.Said, err)
	}
	<-f.keeping.wake
	if loads != 1 || closes != 0 {
		t.Errorf("once written down %d loads and %d closes, want 1 and 0", loads, closes)
	}
	f.keeping.keep(f.store, "")
	if loads != 2 || closes != 1 {
		t.Errorf("once kept again %d loads and %d closes, want 2 and 1", loads, closes)
	}
}
