package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"ethertimes/engine"
	"ethertimes/engine/runlog"
)

// fetching is a stand-in download: it says how far it came once, then
// waits until the test lets it end or the download is stopped.
type fetching struct {
	started chan struct{}
	end     chan error
}

func newFetching() *fetching {
	return &fetching{started: make(chan struct{}, 4), end: make(chan error, 4)}
}

func (f *fetching) speech(_ *engine.Machine, ctx context.Context, log *runlog.Log, _ engine.SpeechModel, _ string) error {
	log.ProgressOf("1.0 MB of 2.0 MB", 0.5, 1)
	f.started <- struct{}{}
	select {
	case err := <-f.end:
		return err
	case <-ctx.Done():
		return engine.ErrCancelled
	}
}

// modelsApp is the app with no model on the machine and the downloads
// stood in for, telling told every time the models change.
//
// On the real disk: the engine looks for the models in the models folder
// under HOME through the disk, so HOME is an empty folder of the test's.
func modelsApp(t *testing.T, f *fetching) (*EtherTimes, chan ModelsState) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ETHERTIMES_ASR_MODEL", "")
	s := &EtherTimes{store: memoryStore(), keeping: newKeeping(), installSpeech: f.speech}
	told := make(chan ModelsState, 64)
	s.downloads.changed = func() { told <- s.Models() }
	return s, told
}

// A download is said as it starts, as it moves and as it ends, and a
// second one of the same kind waits for the first rather than writing
// over its unpacking folder.
func TestADownloadIsSaidWhereItRuns(t *testing.T) {
	f := newFetching()
	s, told := modelsApp(t, f)
	name := engine.SpeechModels()[0].Name
	if err := s.InstallSpeechModel(name); err != nil {
		t.Fatal(err)
	}
	<-f.started
	if err := s.InstallSpeechModel(name); err == nil {
		t.Fatal("a second download of a speech model started beside the first")
	}
	f.end <- errors.New("the network went away")
	var last ModelsState
	for state := range told {
		last = state
		if len(state.Downloads) == 1 && state.Downloads[0].State == "failed" {
			break
		}
	}
	d := last.Downloads[0]
	if d.Kind != kindSpeech || d.Name != name || d.Error != "the network went away" {
		t.Fatalf("the download that failed is said as %+v", d)
	}
	// It can be started again, and stopped.
	if err := s.InstallSpeechModel(name); err != nil {
		t.Fatal(err)
	}
	<-f.started
	s.CancelDownload(kindSpeech)
	for state := range told {
		if len(state.Downloads) == 1 && state.Downloads[0].State == "stopped" {
			break
		}
	}
	if !slicesHas(s.Models().Downloads, "stopped") {
		t.Fatalf("the download stopped is said as %+v", s.Models().Downloads)
	}
}

func slicesHas(all []Download, state string) bool {
	for _, d := range all {
		if d.State == state {
			return true
		}
	}
	return false
}

// A download that ends well leaves no row: its model is installed, and
// the models are told again with it.
func TestADownloadThatEndsIsGone(t *testing.T) {
	f := newFetching()
	s, told := modelsApp(t, f)
	if err := s.InstallSpeechModel(engine.SpeechModels()[0].Name); err != nil {
		t.Fatal(err)
	}
	<-f.started
	f.end <- nil
	for state := range told {
		if len(state.Downloads) == 0 {
			break
		}
	}
}

// Downloads started, stopped and read from several goroutines at once
// leave one row of each kind at most.
func TestDownloadsFromSeveralGoroutines(t *testing.T) {
	var d downloads
	var wg sync.WaitGroup
	for i := range 16 {
		kind := kindSpeech
		if i%2 == 1 {
			kind = kindLanguage
		}
		wg.Go(func() {
			_ = d.start(kind, "m", 1, func(ctx context.Context, _ *runlog.Log) error {
				<-ctx.Done()
				return engine.ErrCancelled
			}, nil)
			_ = d.list()
			d.cancel(kind)
			_ = d.running(kind)
		})
	}
	wg.Wait()
	d.cancel(kindSpeech)
	d.cancel(kindLanguage)
	seen := map[string]int{}
	for _, dl := range d.list() {
		seen[dl.Kind]++
	}
	if seen[kindSpeech] > 1 || seen[kindLanguage] > 1 {
		t.Fatalf("the downloads are %+v", d.list())
	}
}

// Settings says which language model is in use: the one named, or with
// none named the only one there is, and removing it lets go of its name.
func TestTheLanguageModelInUse(t *testing.T) {
	// On the real disk: a model is a file in the models folder, which
	// llama-server reads.
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	models := engine.ModelsDir()
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &EtherTimes{store: memoryStore(), keeping: newKeeping()}
	if got := modelInUse(s.GetSettings()); got != "" {
		t.Fatalf("with no model the one in use is %q", got)
	}
	lm := engine.LanguageModels()[0]
	if err := os.WriteFile(filepath.Join(models, lm.Name), []byte("GGUF"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := modelInUse(s.GetSettings()); got != lm.Name {
		t.Fatalf("with one model the one in use is %q", got)
	}
	path, err := s.UseLanguageModel(lm.Name)
	if err != nil || path != filepath.Join(models, lm.Name) {
		t.Fatalf("Use gave %q, %v", path, err)
	}
	if err := s.RemoveLanguageModel(lm.Name); err != nil {
		t.Fatal(err)
	}
	if got := s.GetSettings().LLMModel; got != "" {
		t.Fatalf("the settings still name %q", got)
	}
}

// A download that fails says why in the app's log as well as in its row,
// so a report of a problem holds it. A speech model whose sum no longer
// matched failed with nothing in the report Tim sent, 10 December 2026.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func TestADownloadThatFailsIsInTheLog(t *testing.T) {
	_, read := testLog(t)
	f := newFetching()
	s, told := modelsApp(t, f)
	name := engine.SpeechModels()[0].Name
	if err := s.InstallSpeechModel(name); err != nil {
		t.Fatal(err)
	}
	<-f.started
	f.end <- errors.New("Parakeet TDT 0.6B v3 did not arrive as expected")
	for state := range told {
		if len(state.Downloads) == 1 && state.Downloads[0].State == "failed" {
			break
		}
	}
	has(t, find(read(), "a download failed"), map[string]any{
		"level": "warn", "from": "models", "model": name,
		"error": "Parakeet TDT 0.6B v3 did not arrive as expected",
	})
}

// A Mac that had the language model before there was a helper is offered
// the helper alone, by the same Download, and is not told the model is
// already here. A new one is fetched with it.
//
// On the real disk: the engine finds the models under HOME, through the disk.
func TestAModelThatIsHereGetsItsHelper(t *testing.T) {
	s, told := modelsApp(t, newFetching())
	s.store.machine.UseMemory(32 << 30)
	put := func(dir, name string) error {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, name), []byte("GGUF\x03\x00\x00\x00"), 0o644)
	}
	s.installLanguage = func(_ *engine.Machine, _ context.Context, _ *runlog.Log, m engine.LanguageModel, dir string) error {
		return put(engine.HelperDir(dir), m.Helper.Name)
	}
	const name = "gemma-4-26B_q4_0-it.gguf"
	view := func(state ModelsState) LanguageModelView {
		for _, m := range state.Language {
			if m.Name == name {
				return m
			}
		}
		t.Fatalf("%s is not offered", name)
		return LanguageModelView{}
	}
	m := view(s.Models())
	if m.Missing != m.Download+m.Helper.Download || m.OnDisk != 0 {
		t.Errorf("before anything is here %d bytes are missing", m.Missing)
	}
	if err := put(engine.ModelsDir(), name); err != nil {
		t.Fatal(err)
	}
	if m := view(s.Models()); !m.Installed || m.Missing != m.Helper.Download {
		t.Errorf("a model without its helper is said as %+v", m)
	}
	if err := s.InstallLanguageModel(name); err != nil {
		t.Fatal(err)
	}
	for state := range told {
		if len(state.Downloads) == 0 {
			break
		}
	}
	if m := view(s.Models()); m.Missing != 0 || m.HelperNeeds <= m.Helper.Download {
		t.Errorf("with its helper here %d bytes are missing, and it needs %d of memory", m.Missing, m.HelperNeeds)
	}
	if got := s.GetSettings().LLMModel; got != "" {
		t.Errorf("the helper made the settings name %q", got)
	}
	if err := s.InstallLanguageModel(name); err == nil {
		t.Error("a model that is whole was downloaded again")
	}
	if err := s.RemoveHelper(name); err != nil {
		t.Fatal(err)
	}
	if m := view(s.Models()); !m.Installed || m.HelperBytes != 0 || m.HelperNeeds != 0 || m.Missing != m.Helper.Download {
		t.Errorf("once its helper is removed the model is said as %+v", m)
	}
}

// The embedding model and the reading model are downloaded into a folder of their own each,
// so the language model stays the only model file in the models folder, and Settings says
// each is there once it is.
//
// On the real disk: their folders are under HOME, through the disk, as the engine finds
// them.
func TestTheSmallModelsLandInFoldersOfTheirOwn(t *testing.T) {
	for _, one := range []struct {
		kind            string
		model           engine.LanguageModel
		dir             func() string
		view            func(ModelsState) []SmallModelView
		install, remove func(*EtherTimes, string) error
	}{
		{"embedding", engine.EmbeddingModel(), engine.EmbeddingDir, func(m ModelsState) []SmallModelView { return m.Embedding },
			(*EtherTimes).InstallEmbeddingModel, (*EtherTimes).RemoveEmbeddingModel},
		{"reading", engine.ReadingModel(), engine.ReadingDir, func(m ModelsState) []SmallModelView { return m.Reading },
			(*EtherTimes).InstallReadingModel, (*EtherTimes).RemoveReadingModel},
	} {
		t.Run(one.kind, func(t *testing.T) {
			f := newFetching()
			s, told := modelsApp(t, f)
			var into string
			s.installLanguage = func(_ *engine.Machine, ctx context.Context, _ *runlog.Log, m engine.LanguageModel, dir string) error {
				into = dir
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
				// The head of a GGUF file, which is what Installed reads.
				return os.WriteFile(filepath.Join(dir, m.Name), []byte("GGUF\x03\x00\x00\x00"), 0o644)
			}
			if v := one.view(s.Models()); len(v) != 1 || v[0].Installed {
				t.Fatalf("before the download Settings says %+v", v)
			}
			if err := one.install(s, "another"); err == nil {
				t.Error("a model of another name was downloaded")
			}
			if err := one.install(s, one.model.Name); err != nil {
				t.Fatal(err)
			}
			for state := range told {
				if len(state.Downloads) == 0 && one.view(state)[0].Installed {
					break
				}
			}
			if into != one.dir() || len(engine.LocalModelFiles(engine.ModelsDir())) != 0 {
				t.Errorf("downloaded into %s, models folder holds %v", into, engine.LocalModelFiles(engine.ModelsDir()))
			}
			if err := one.remove(s, one.model.Name); err != nil {
				t.Fatal(err)
			}
			if one.view(s.Models())[0].Installed {
				t.Error("it is still said to be there once removed")
			}
		})
	}
}
