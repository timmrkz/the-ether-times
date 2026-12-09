package notices

import (
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func all(t *testing.T) []Notice {
	t.Helper()
	list, err := All(Built{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		t.Fatal("no notices. Run make notices")
	}
	return list
}

func find(list []Notice, name string) (Notice, bool) {
	for _, n := range list {
		if n.Name == name {
			return n, true
		}
	}
	return Notice{}, false
}

// A notice says what it is, where it is and what its licence is, and its
// texts are there. Every text is some notice's, so nothing is left over
// from a piece of work that has gone.
func TestEveryNoticeIsWhole(t *testing.T) {
	used := map[string]bool{}
	for _, n := range all(t) {
		if n.Name == "" || n.Version == "" || n.Licence == "" || n.URL == "" {
			t.Errorf("%+v is missing something", n)
		}
		if !slices.Contains(Parts, n.Part) {
			t.Errorf("%s is in a part the app does not show: %q", n.Name, n.Part)
		}
		if len(n.Texts) == 0 {
			t.Errorf("%s has no licence text", n.Name)
		}
		for _, name := range n.Texts {
			text, err := Text(Built{}, name)
			if err != nil || strings.TrimSpace(text) == "" {
				t.Errorf("%s: the text %s is missing or empty", n.Name, name)
			}
			used[name] = true
		}
	}
	entries, err := fs.ReadDir(files, "texts")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !used[e.Name()] {
			t.Errorf("texts/%s belongs to no notice", e.Name())
		}
	}
}

// What llama-server is built from is pinned in its build script, and the
// speech library in go.mod, and the notices are for exactly those
// versions.
//
// On the real disk: what is read is the repository's own build scripts and go.mod.
func TestTheToolsNoticesAreForTheVersionsBuilt(t *testing.T) {
	list := all(t)
	pinned := func(key, script string) string {
		body, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`(?m)^` + key + `=(\S+)`).FindSubmatch(body)
		if m == nil {
			t.Fatalf("no %s in %s", key, script)
		}
		return string(m[1])
	}
	mod, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if m := regexp.MustCompile(`k2-fsa/sherpa-onnx-go(?:/v\d+)? v(\S+)`).FindSubmatch(mod); m == nil {
		t.Error("go.mod pins no sherpa-onnx this test can read, so its notice is checked against nothing")
	} else {
		n, ok := find(list, "sherpa-onnx")
		if !ok || n.Version != string(m[1]) {
			t.Errorf("go.mod pins sherpa-onnx %s, and the notice is for %q", m[1], n.Version)
		}
	}
	n, ok := find(list, "llama.cpp")
	if want := pinned("LLAMA_VERSION", "../scripts/build-llama.sh"); !ok || n.Version != want {
		t.Errorf("llama-server is built from %s, and the notice is for %q", want, n.Version)
	}
}

// The notices the build wrote are shown with the ones kept here, each in
// its part and by name, and their texts are read from what the build
// wrote.
func TestTheNoticesTheBuildWroteAreShownWithTheRest(t *testing.T) {
	built, err := ReadBuilt([]byte(`{"notices": [
		{"name": "zerolog", "version": "1.35.1", "licence": "MIT", "url": "https://x", "part": "The app", "texts": ["zerolog.txt"]},
		{"name": "bits-ui", "version": "2.20.0", "licence": "MIT", "url": "https://y", "part": "The app's interface", "texts": ["npm-bits-ui.txt"]}],
		"texts": {"zerolog.txt": "MIT, zerolog", "npm-bits-ui.txt": "MIT, bits-ui"}}`))
	if err != nil {
		t.Fatal(err)
	}
	list, err := All(built)
	if err != nil {
		t.Fatal(err)
	}
	at := map[string]int{}
	for i, n := range list {
		at[n.Name] = i
	}
	if at["Go"] > at["zerolog"] || at["zerolog"] > at["bits-ui"] || at["bits-ui"] > at["llama.cpp"] {
		t.Errorf("Go, zerolog, bits-ui and llama.cpp stand at %d, %d, %d and %d", at["Go"], at["zerolog"], at["bits-ui"], at["llama.cpp"])
	}
	if text, err := Text(built, "npm-bits-ui.txt"); err != nil || text != "MIT, bits-ui" {
		t.Errorf("the built text reads %q, %v", text, err)
	}
	if text, err := Text(built, "go.txt"); err != nil || !strings.Contains(text, "Go Authors") {
		t.Errorf("the kept text reads %q, %v", text, err)
	}
	if empty, err := ReadBuilt(nil); err != nil || len(empty.Notices) != 0 {
		t.Errorf("a program built without make reads %+v, %v", empty, err)
	}
}
