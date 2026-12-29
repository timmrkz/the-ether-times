package main

import (
	"testing"

	"github.com/spf13/afero"
)

func TestWhatATrainingLeftIsTakenAway(t *testing.T) {
	t.Parallel()
	files := afero.NewMemMapFs()
	left := []string{"/app/learned.json", "/app/learned/asked.json", "/app/learned/write-3.gguf", "/caches/The Ether Times/training/course/lessons.json"}
	keeps := []string{"/app/ethertimes.json", "/app/laboratory.json", "/app/briefs/b/brief.json", "/caches/The Ether Times/updates/build.zip"}
	for _, path := range append(left, keeps...) {
		if err := afero.WriteFile(files, path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The second start finds nothing, and a Mac may name no folder for caches.
	clearTraining(files, "/app", "/caches")
	clearTraining(files, "/app", "")
	for _, path := range left {
		if there, _ := afero.Exists(files, path); there {
			t.Errorf("%s is still there", path)
		}
	}
	for _, path := range keeps {
		if there, _ := afero.Exists(files, path); !there {
			t.Errorf("%s went with it", path)
		}
	}
}
