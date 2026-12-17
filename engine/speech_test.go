package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"ethertimes/engine/runlog"

	"github.com/spf13/afero"
)

// modelFiles are a speech model's files as a test serves them: a
// tokens.txt the recogniser opens first and a model.
var modelFiles = map[string]string{
	"tokens.txt": "a 0\nb 1\n",
	"model.onnx": "not really a model, but long enough to be cut in two",
}

// testModel is a model of files, each held to its real size and sum,
// fetched from url.
func testModel(url string, files map[string]string) SpeechModel {
	m := SpeechModel{Name: "test-model", Title: "Test", URL: url + "/at/commit/"}
	for _, name := range []string{"tokens.txt", "model.onnx"} {
		sum := sha256.Sum256([]byte(files[name]))
		m.Files = append(m.Files, ModelFile{name, int64(len(files[name])), hex.EncodeToString(sum[:])})
		m.Download += int64(len(files[name]))
	}
	m.Unpacked = m.Download
	return m
}

// serving serves files under the folder testModel names, so the whole
// install runs without reaching the real internet. Tests need no
// network, which is a rule. answer, when not nil, answers a request
// itself when it gives true. asked counts the requests for each file.
func serving(t *testing.T, files map[string]string, answer func(w http.ResponseWriter, name string) bool) (*httptest.Server, map[string]int) {
	t.Helper()
	var mu sync.Mutex
	asked := map[string]int{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/at/commit/")
		mu.Lock()
		asked[name]++
		mu.Unlock()
		if answer != nil && answer(w, name) {
			return
		}
		body, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("content-length", strconv.Itoa(len(body)))
		w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s, asked
}

func quietLog() *runlog.Log { return runlog.New(io.Discard, false, false) }

// online is a machine handed the network, for a test whose download
// comes from a server of its own.
func online() *Machine {
	m := NewMachine(afero.NewMemMapFs())
	m.network = http.DefaultTransport
	return m
}

// On the real disk: the speech model is written into the folder the speech library loads.
func TestInstallingASpeechModel(t *testing.T) {
	t.Run("it arrives and is usable", func(t *testing.T) {
		dir := t.TempDir()
		s, _ := serving(t, modelFiles, nil)
		m := testModel(s.URL, modelFiles)
		if m.Installed(dir) {
			t.Fatal("said it was there before anything happened")
		}
		if err := online().InstallSpeechModel(context.Background(), quietLog(), m, dir); err != nil {
			t.Fatal(err)
		}
		if !m.Installed(dir) {
			t.Fatal("installed and then said it was not there")
		}
		for name, want := range modelFiles {
			if body, err := os.ReadFile(filepath.Join(dir, m.Name, name)); err != nil || string(body) != want {
				t.Errorf("%s came out as %q, %v", name, body, err)
			}
		}
		// Nothing half finished is left lying about.
		entries, _ := os.ReadDir(dir)
		if len(entries) != 1 {
			t.Errorf("left %d things, want only the model", len(entries))
		}
	})

	t.Run("installing again does nothing and does not fetch", func(t *testing.T) {
		dir := t.TempDir()
		s, asked := serving(t, modelFiles, nil)
		m := testModel(s.URL, modelFiles)
		for range 2 {
			if err := online().InstallSpeechModel(context.Background(), quietLog(), m, dir); err != nil {
				t.Fatal(err)
			}
		}
		for name := range modelFiles {
			if asked[name] != 1 {
				t.Errorf("fetched %s %d times, want 1", name, asked[name])
			}
		}
	})

	// The bytes behind a URL its publisher can replace changed twice,
	// issue 15. Pinned or not, a file that is not what it claims is
	// refused, and nothing of it is kept.
	t.Run("a model that is not what it claims is refused", func(t *testing.T) {
		dir := t.TempDir()
		rebuilt := maps.Clone(modelFiles)
		rebuilt["model.onnx"] = strings.Repeat("x", len(modelFiles["model.onnx"]))
		s, _ := serving(t, rebuilt, nil)
		m := testModel(s.URL, modelFiles)
		err := online().InstallSpeechModel(context.Background(), quietLog(), m, dir)
		if err == nil || !strings.Contains(err.Error(), "Its model.onnx should be") {
			t.Fatalf("took a model with the wrong sum: %v", err)
		}
		if m.Installed(dir) {
			t.Error("and installed it anyway")
		}
		if _, err := os.Stat(filepath.Join(dir, m.Name+".part", "model.onnx.part")); err == nil {
			t.Error("and kept the wrong bytes to carry on from")
		}
	})

	t.Run("a model without its tokens is refused", func(t *testing.T) {
		dir := t.TempDir()
		empty := map[string]string{"tokens.txt": "", "model.onnx": modelFiles["model.onnx"]}
		s, _ := serving(t, empty, nil)
		m := testModel(s.URL, empty)
		if err := online().InstallSpeechModel(context.Background(), quietLog(), m, dir); err == nil {
			t.Fatal("took a model with an empty tokens.txt")
		}
		if m.Installed(dir) {
			t.Error("and said it was installed")
		}
	})

	t.Run("a server that says no leaves nothing behind", func(t *testing.T) {
		dir := t.TempDir()
		s, _ := serving(t, nil, nil)
		m := testModel(s.URL, modelFiles)
		if err := online().InstallSpeechModel(context.Background(), quietLog(), m, dir); err == nil {
			t.Fatal("took a 404 for a model")
		}
		entries, _ := os.ReadDir(dir)
		if len(entries) != 0 {
			t.Errorf("left %d things behind", len(entries))
		}
	})

	// A second try asks only for what the first did not finish: the
	// files it checked stay, and the one that stopped carries on.
	t.Run("a second try keeps the files already checked", func(t *testing.T) {
		dir := t.TempDir()
		down := true
		s, asked := serving(t, modelFiles, func(w http.ResponseWriter, name string) bool {
			if name == "model.onnx" && down {
				http.Error(w, "busy", http.StatusServiceUnavailable)
				return true
			}
			return false
		})
		m := testModel(s.URL, modelFiles)
		if err := online().InstallSpeechModel(context.Background(), quietLog(), m, dir); err == nil {
			t.Fatal("a model with a file missing was installed")
		}
		if m.Installed(dir) {
			t.Fatal("half a model looks installed")
		}
		down = false
		if err := online().InstallSpeechModel(context.Background(), quietLog(), m, dir); err != nil {
			t.Fatal(err)
		}
		if asked["tokens.txt"] != 1 || asked["model.onnx"] != 2 {
			t.Errorf("asked for %v, want tokens.txt once and model.onnx twice", asked)
		}
		if !m.Installed(dir) {
			t.Error("the second try did not install it")
		}
	})

	// A build that fetched the model as one archive left it under the
	// name the folder of files now has. It is no folder to fetch into.
	t.Run("an archive an earlier build left is no obstacle", func(t *testing.T) {
		dir := t.TempDir()
		s, _ := serving(t, modelFiles, nil)
		m := testModel(s.URL, modelFiles)
		if err := os.WriteFile(filepath.Join(dir, m.Name+".part"), []byte("half a tar.bz2"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, m.Name+".unpacking", m.Name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := online().InstallSpeechModel(context.Background(), quietLog(), m, dir); err != nil {
			t.Fatal(err)
		}
		entries, _ := os.ReadDir(dir)
		if !m.Installed(dir) || len(entries) != 1 {
			t.Errorf("installed %v, with %d things in the folder, want only the model", m.Installed(dir), len(entries))
		}
	})

	// Cancel has to leave no model rather than half of one, because half a
	// model looks installed and fails on the first second of audio.
	t.Run("cancelling leaves no model at all", func(t *testing.T) {
		dir := t.TempDir()
		ctx, stop := context.WithCancel(context.Background())
		body := modelFiles["model.onnx"]
		s, _ := serving(t, modelFiles, func(w http.ResponseWriter, name string) bool {
			if name != "model.onnx" {
				return false
			}
			w.Header().Set("content-length", strconv.Itoa(len(body)))
			w.Write([]byte(body[:10]))
			w.(http.Flusher).Flush()
			stop()
			// The rest never comes before the stop is heard.
			return true
		})
		m := testModel(s.URL, modelFiles)
		err := online().InstallSpeechModel(ctx, quietLog(), m, dir)
		if err == nil {
			t.Fatal("a cancelled install reported success")
		}
		if m.Installed(dir) {
			t.Error("a cancelled install left a model")
		}
	})
}

// pinnedFolder is a folder of a model on Hugging Face at one commit.
var pinnedFolder = regexp.MustCompile(`^https://huggingface\.co/[^/]+/[^/]+/resolve/[0-9a-f]{40}/$`)

// The list is what the app offers, so it has to be offerable: every
// entry needs the words a person reads before agreeing to a download, and
// exactly one is the one to reach for when nobody has chosen.
func TestEverySpeechModelCanBeOffered(t *testing.T) {
	models := SpeechModels()
	if len(models) == 0 {
		t.Fatal("no speech models at all")
	}
	recommended := 0
	seen := map[string]bool{}
	for _, m := range models {
		if m.Name == "" || m.Title == "" || m.About == "" || m.Languages == "" {
			t.Errorf("%q cannot be shown: %+v", m.Name, m)
		}
		// Untrusted input, from a folder at one commit, so the bytes
		// behind it can never change, issue 15. A file with no sum is a
		// file nothing checks.
		if !pinnedFolder.MatchString(m.URL) {
			t.Errorf("%s is not fetched from a folder at one commit: %q", m.Name, m.URL)
		}
		total := int64(0)
		for _, f := range m.Files {
			if f.Name == "" || strings.ContainsAny(f.Name, "/\\") || f.Size <= 0 || len(f.SHA256) != 64 {
				t.Errorf("%s has a file it cannot check: %+v", m.Name, f)
			}
			total += f.Size
		}
		// Without this the app cannot say what the download costs, and
		// a download nobody agreed to is a download nobody wanted.
		if len(m.Files) == 0 || m.Download != total || m.Unpacked != total {
			t.Errorf("%s says it is %d to fetch and %d on disk, and its files are %d", m.Name, m.Download, m.Unpacked, total)
		}
		if seen[m.Name] {
			t.Errorf("%s is listed twice", m.Name)
		}
		seen[m.Name] = true
		if m.Recommended {
			recommended++
		}
		if found, ok := SpeechModelByName(m.Name); !ok || found.Name != m.Name {
			t.Errorf("%s cannot be found by name", m.Name)
		}
	}
	if recommended != 1 {
		t.Errorf("%d models are recommended, want exactly 1", recommended)
	}
	if _, ok := SpeechModelByName("no-such-model"); ok {
		t.Error("found a model that does not exist")
	}
}

// The one in the catalogue has to be the one the rest of the app already
// looks for, or the app downloads a model and then says none is installed.
func TestTheRecommendedModelIsTheOneTheAppLooksFor(t *testing.T) {
	var recommended SpeechModel
	for _, m := range SpeechModels() {
		if m.Recommended {
			recommended = m
		}
	}
	if want := filepath.Base(DefaultModelDir()); recommended.Name != want {
		t.Errorf("the catalogue installs %s and the engine opens %s", recommended.Name, want)
	}
}

// A speech model folder is ready once its tokens.txt is there and not
// empty. The app checked the same thing its own way and took an empty
// file, which a download cut short leaves, for a model.
//
// On the real disk: the speech library loads the model folder, so it is looked at on the disk.
func TestASpeechModelIsReadyByItsTokens(t *testing.T) {
	dir := t.TempDir()
	if SpeechModelReady(dir) {
		t.Error("an empty folder is ready")
	}
	tokens := filepath.Join(dir, "tokens.txt")
	if err := os.WriteFile(tokens, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if SpeechModelReady(dir) {
		t.Error("an empty tokens.txt is ready")
	}
	if err := os.WriteFile(tokens, []byte("a 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !SpeechModelReady(dir) {
		t.Error("a model with its tokens is not ready")
	}
}
