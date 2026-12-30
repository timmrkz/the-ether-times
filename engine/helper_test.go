package engine

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/afero"

	"ethertimes/engine/runlog"
)

const gemma26 = "gemma-4-26B_q4_0-it.gguf"

// A helper is held to what every model is: pinned to one commit and one
// checksum, from the maker or ggml-org or, the one checked by hand against
// its maker's weights, from unsloth, and it never lands beside the
// language models, where the app takes the only model there for the one to
// judge with.
func TestEveryHelperIsPinnedAndLandsInAFolderOfItsOwn(t *testing.T) {
	pinned := regexp.MustCompile(`^https://huggingface\.co/(google|ggml-org|unsloth)/[^/]+/resolve/[0-9a-f]{40}/([^/]+/)?[^/]+\.gguf$`)
	helped := 0
	for _, m := range LanguageModels() {
		h := m.Helper
		if h == nil {
			continue
		}
		helped++
		if !pinned.MatchString(h.URL) || filepath.Base(h.URL) != h.Name {
			t.Errorf("the helper of %s comes from %s", m.Title, h.URL)
		}
		if len(h.SHA256) != 64 || h.Download <= 0 || h.Title == "" {
			t.Errorf("the helper of %s is not pinned, or says nothing of itself: %+v", m.Title, h)
		}
		if h.Download > m.Download/10 {
			t.Errorf("the helper of %s is %d bytes, too big to guess for %d", m.Title, h.Download, m.Download)
		}
		if _, ok := LanguageModelByName(h.Name); ok {
			t.Errorf("%s is offered to judge with", h.Name)
		}
	}
	if helped == 0 {
		t.Error("no model has a helper")
	}
	if HelperDir("/models") == filepath.Clean("/models") {
		t.Error("the helpers are beside the language models")
	}
}

// A helper is only for a machine with room for it beyond the slots and the
// copies of earlier prompts, so it never costs either. Tim's Mac of 32 GiB
// has it and keeps both slots and all of its copies.
func TestAHelperNeverCostsASlotOrTheEarlierPrompts(t *testing.T) {
	gemma, _ := LanguageModelByName(gemma26)
	qwen, _ := LanguageModelByName("Qwen3-14B-Q4_K_M.gguf")
	full := gemma.needsWith(warmContext, 2) + gemma.Helper.helperNeeds() + memoryHeadroom + 2*promptCacheLeast<<20
	for _, c := range []struct {
		name  string
		model LanguageModel
		total int64
		want  bool
	}{
		{"Tim's Mac", gemma, 32 << 30, true},
		{"just enough", gemma, full, true},
		{"a MiB short", gemma, full - 1<<20, false},
		{"a tight fit", gemma, 24 << 30, false},
		{"memory not known", gemma, 0, false},
		{"a model with no helper", qwen, 64 << 30, false},
	} {
		m := NewMachine(afero.NewMemMapFs())
		m.UseMemory(c.total)
		if _, got := m.HelperFor(c.model); got != c.want {
			t.Errorf("%s: a helper is %v, want %v", c.name, got, c.want)
		}
	}
	m := NewMachine(afero.NewMemMapFs())
	m.UseMemory(32 << 30)
	if slots := m.slots(gemma26, warmContext); slots != 2 {
		t.Errorf("Tim's Mac answers %d at once", slots)
	}
	if keep := m.promptCacheWith(gemma26, warmContext, 2, gemma.Helper.helperNeeds()); keep != 2*promptCacheMost {
		t.Errorf("Tim's Mac keeps %d MiB of earlier prompts beside the helper, want %d", keep, 2*promptCacheMost)
	}
}

// putHelper puts a stand-in for the helper of Gemma 4 26B A4B beside the
// models in dir, said to have been checked where checked is set, since the real one is 462 MB.
//
// On the real disk: llama-server is handed the file, see its callers.
func putHelper(t *testing.T, dir string, checked bool) string {
	t.Helper()
	gemma, _ := LanguageModelByName(gemma26)
	into := HelperDir(dir)
	if err := os.MkdirAll(into, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(into, gemma.Helper.Name)
	if err := os.WriteFile(path, ggufBytes(64), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if checked {
		body, err := json.Marshal(map[string]modelCheck{gemma.Helper.Name: {Size: info.Size(), Mod: info.ModTime(), SHA256: gemma.Helper.SHA256}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(into, checkedModels), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

// The language model starts with its helper when it is there, is the file
// it should be and fits, and without it otherwise, never not at all.
//
// On the real disk: the stand-in llama-server is a program that is run, and
// it is handed the files of the models.
func TestTheModelStartsWithItsHelperOrWithoutIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for llama-server is a shell script")
	}
	gemma, _ := LanguageModelByName(gemma26)
	needs := gemma.needsWith(warmContext, 2)
	for _, c := range []struct {
		name        string
		there, good bool
		total, free int64
		embeddings  bool
		want        bool
	}{
		{name: "there and good", there: true, good: true, total: 32 << 30, free: 28 << 30, want: true},
		{name: "not downloaded", total: 32 << 30, free: 28 << 30},
		{name: "not the file it should be", there: true, total: 32 << 30, free: 28 << 30},
		{name: "no room for it on this Mac", there: true, good: true, total: 24 << 30, free: 23 << 30},
		{name: "no room for it now", there: true, good: true, total: 32 << 30, free: needs + 1<<20},
		{name: "the embedding model", there: true, good: true, total: 32 << 30, free: 28 << 30, embeddings: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			helper := filepath.Join(HelperDir(dir), gemma.Helper.Name)
			if c.there {
				putHelper(t, dir, c.good)
			}
			out := launchStandInWith(t, dir, LocalModel{Model: gemma26, Embeddings: c.embeddings}, func(m *Machine) {
				m.total = func() int64 { return c.total }
				m.free = func() int64 { return c.free }
			})
			if !strings.Contains(out, "args=-m "+filepath.Join(dir, gemma26)) {
				t.Fatalf("the server was not started: %q", out)
			}
			want := " -md " + helper + " --spec-type draft-mtp --spec-draft-n-max 3 --spec-draft-ngl 999"
			if got := strings.Contains(out, want); got != c.want {
				t.Errorf("started with its helper is %v, want %v: %q", got, c.want, out)
			}
			if !c.want && strings.Contains(out, "-md") {
				t.Errorf("started with a helper: %q", out)
			}
		})
	}
}

// ggufs is a network that answers every address with a model file, and
// says which were asked for.
type ggufs struct{ asked []string }

func (g *ggufs) RoundTrip(r *http.Request) (*http.Response, error) {
	name := filepath.Base(r.URL.Path)
	g.asked = append(g.asked, name)
	if strings.Contains(name, "gone") {
		return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody, Header: http.Header{}, Request: r}, nil
	}
	return &http.Response{StatusCode: http.StatusOK, ContentLength: 256, Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(string(ggufBytes(252)))), Request: r}, nil
}

// A model is downloaded with its helper, one that is there gets its helper
// alone, a helper that does not come leaves the model, and removing the
// model takes both.
//
// On the real disk: a model is downloaded to the folder llama-server loads it from.
func TestAHelperComesAndGoesWithItsModel(t *testing.T) {
	const mib = 1 << 20
	model := func(helper string) LanguageModel {
		return LanguageModel{Name: "big.gguf", Title: "Big", URL: "http://models/big.gguf", Download: 256,
			Helper: &LanguageModel{Name: helper, Title: "The helper of Big", URL: "http://models/" + helper, Download: 256}}
	}
	network := &ggufs{}
	mc := NewMachine(afero.NewOsFs())
	mc.network = network
	mc.UseMemory(64 << 30)
	quiet := runlog.New(io.Discard, false, false)
	install := func(m LanguageModel, dir string) error {
		return mc.InstallLanguageModel(context.Background(), quiet, m, dir)
	}

	dir, m := t.TempDir(), model("small.gguf")
	if got := mc.Missing(m, dir); got != 512 {
		t.Errorf("%d bytes are missing before anything is here, want both files", got)
	}
	if err := install(m, dir); err != nil {
		t.Fatal(err)
	}
	if mc.Missing(m, dir) != 0 || m.OnDisk(dir) != 512 {
		t.Errorf("after the download %d bytes are missing and %d are here", mc.Missing(m, dir), m.OnDisk(dir))
	}
	if found := LocalModelFiles(dir); len(found) != 1 || filepath.Base(found[0]) != "big.gguf" {
		t.Errorf("the models to judge with are %v", found)
	}

	if err := os.Remove(filepath.Join(HelperDir(dir), "small.gguf")); err != nil {
		t.Fatal(err)
	}
	if got := mc.Missing(m, dir); got != 256 {
		t.Errorf("%d bytes are missing, want the helper alone", got)
	}
	network.asked = nil
	if err := install(m, dir); err != nil {
		t.Fatal(err)
	}
	if strings.Join(network.asked, " ") != "small.gguf" {
		t.Errorf("fetched %v beside a model that is here", network.asked)
	}

	if err := mc.RemoveHelper(m, dir); err != nil {
		t.Fatal(err)
	}
	if !m.Installed(dir) || m.HelperOnDisk(dir) != 0 || m.OnDisk(dir) != 256 {
		t.Errorf("without its helper the model takes %d bytes, %d of them the helper's", m.OnDisk(dir), m.HelperOnDisk(dir))
	}
	if err := install(m, dir); err != nil {
		t.Fatal(err)
	}

	if err := RemoveLanguageModel(m, dir); err != nil {
		t.Fatal(err)
	}
	if m.OnDisk(dir) != 0 || m.Installed(dir) || m.Helper.Installed(HelperDir(dir)) {
		t.Error("something of the model is left once it is removed")
	}

	bad, dir := model("gone.gguf"), t.TempDir()
	if err := install(bad, dir); err == nil {
		t.Error("a helper that did not come was not said")
	}
	if !bad.Installed(dir) || mc.Missing(bad, dir) != 256 {
		t.Error("the model went with the helper that did not come")
	}

	// A Mac with no room for the helper is not asked to fetch it.
	mc.UseMemory(8<<30 + 8*mib)
	if got := mc.Missing(m, t.TempDir()); got != 256 {
		t.Errorf("a Mac with no room for the helper is told of %d bytes", got)
	}
}

// A server that runs without the helper goes once the helper came, and one
// that runs with it once the helper is removed, so the next ask starts it
// the other way, though the app keeps the model.
//
// On the real disk: a model is downloaded to the folder llama-server loads it from.
func TestTheModelIsStartedAnewOnceItsHelperCameOrWent(t *testing.T) {
	s := useStandIn(t)
	s.machine.network = &ggufs{}
	s.machine.UseMemory(64 << 30)
	dir := t.TempDir()
	m := LanguageModel{Name: "big.gguf", Title: "Big", URL: "http://models/big.gguf", Download: 256,
		Helper: &LanguageModel{Name: "small.gguf", Title: "The helper of Big", URL: "http://models/small.gguf", Download: 256}}
	running := LocalModel{Model: filepath.Join(dir, m.Name)}
	s.machine.host.keepOnly(running.Model)
	for i, change := range []func() error{
		func() error {
			return s.machine.InstallLanguageModel(context.Background(), runlog.New(io.Discard, false, false), m, dir)
		},
		func() error { return s.machine.RemoveHelper(m, dir) },
	} {
		_, release, err := s.engine().holdModel(context.Background(), running, 4096)
		if err != nil {
			t.Fatal(err)
		}
		release(0)
		if s.running.Load() != 1 {
			t.Fatal("the model kept is not running")
		}
		if err := change(); err != nil {
			t.Fatal(err)
		}
		if s.running.Load() != 0 {
			t.Errorf("change %d: the server still runs as it was started before", i)
		}
	}
}
