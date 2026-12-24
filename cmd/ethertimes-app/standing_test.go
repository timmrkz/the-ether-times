package main

import "testing"

// How each choice of model stands, as Settings says it under the choice.
func TestHowAChoiceOfModelStands(t *testing.T) {
	ok, missing := Check{OK: true, Detail: "/models/gemma.gguf"}, Check{Detail: "/models/gone.gguf"}
	for _, c := range []struct {
		name string
		got  Standing
		want Standing
	}{
		{"a model here not downloaded", hereStanding(false, true, missing, true, false), Standing{State: "warn", Says: "fetch"}},
		{"a model here, and llama-server", hereStanding(true, true, ok, true, false), Standing{State: "ok", Says: "ready"}},
		{"a model here, its helper still to come", hereStanding(true, true, ok, true, true), Standing{State: "ok", Says: "helper"}},
		{"a model not here, nor its helper", hereStanding(false, true, missing, true, true), Standing{State: "warn", Says: "fetch"}},
		{"a model here, no llama-server", hereStanding(true, false, ok, false, false), Standing{State: "err", Says: "ready"}},
		// A model named by hand whose file is gone: the check says so.
		{"the model in use, its file gone", hereStanding(true, true, missing, true, false),
			Standing{State: "err", Says: "problem", Detail: "/models/gone.gguf"}},
		// The check is made for the model in use only, so another model
		// that is here is judged by being here.
		{"another model here, the one in use broken", hereStanding(true, false, missing, true, false), Standing{State: "ok", Says: "ready"}},
		{"the speech model, here", speechStanding(Check{OK: true}, false, true), Standing{State: "ok", Says: "ready"}},
		{"the speech model, not downloaded", speechStanding(Check{OK: true}, false, false), Standing{State: "warn", Says: "fetch"}},
		{"the speech model, its folder named", speechStanding(Check{OK: true, Detail: "/speech"}, true, false),
			Standing{State: "ok", Says: "folder", Detail: "/speech"}},
		{"the speech model, not found", speechStanding(Check{Detail: "not found in /speech\nmore"}, true, true),
			Standing{State: "err", Says: "problem", Detail: "not found in /speech"}},
	} {
		if c.got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, c.got, c.want)
		}
	}
}
