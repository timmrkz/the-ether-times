package main

import (
	"strings"
	"testing"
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
