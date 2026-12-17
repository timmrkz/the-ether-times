package asr

import (
	"slices"
	"testing"

	"ethertimes/engine"
)

// The app fetches a speech model file by file, so every file the
// recogniser opens has to be one the catalogue fetches, or a download
// that finished is a model that will not load.
func TestTheSpeechModelFetchesEveryFileTheRecogniserOpens(t *testing.T) {
	m, ok := engine.SpeechModelByName(engine.ModelName)
	if !ok {
		t.Fatalf("the catalogue has no %s", engine.ModelName)
	}
	var fetched []string
	for _, f := range m.Files {
		fetched = append(fetched, f.Name)
	}
	for _, name := range Files {
		if !slices.Contains(fetched, name) {
			t.Errorf("%s opens %s and the catalogue fetches only %v", m.Title, name, fetched)
		}
	}
}
