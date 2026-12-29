package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/runlog"
	"ethertimes/internal/standin"
)

func TestServerStamp(t *testing.T) {
	got, ok := serverStamp("0.19.335.706 I srv    load_model: loading model '/models/gemma.gguf'")
	if !ok || got < 19.3357 || got > 19.3358 {
		t.Errorf("read %v %v", got, ok)
	}
	if got, _ := serverStamp("1.02.949.664 I slot print_timing"); got < 62.94 || got > 62.95 {
		t.Errorf("a minute in read %v", got)
	}
	for _, bad := range []string{"", "load_model: loading", "a.b.c.d x", "0.19.335 x"} {
		if _, ok := serverStamp(bad); ok {
			t.Errorf("%q read as a time", bad)
		}
	}
}

// heardSaying is a machine whose programs say their lines into the
// lines it returns, one "from pid level: line" each, see ProgramSaid.
//
// On the real disk: it starts stand-in programs, which read their model
// from the disk.
func heardSaying() (*Machine, func() []string) {
	m := memoryUnasked(NewMachine(disk))
	var mu sync.Mutex
	var lines []string
	m.Said = func(from string, pid int, level slog.Level, line string) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf("%s %d %s: %s", from, pid, level, line))
	}
	return m, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(lines)
	}
}

// Every line llama-server writes reaches the program's log as
// "llama-server", with its process, at the level llama.cpp marks it with,
// without the time it puts before it, and with the model's description
// when the load fails. The error quotes its last lines, since a report of
// a problem holds the log and nothing else.
//
// On the real disk: the stand-in llama-server is a program that is run.
func TestWhatTheServerSaysIsInTheLog(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for llama-server is a shell script")
	}
	dir := t.TempDir()
	server := filepath.Join(dir, "llama-server")
	// It says what it was started with and ends, so the start is over
	// once it has said it.
	script := "#!/bin/sh\n" +
		"echo \"0.00.000.100 I build: 11430 args $*\"\n" +
		"echo \"0.00.001.000 I print_info: file type   = Q4_K - Medium\"\n" +
		"echo \"0.00.002.000 W llama_context: n_ctx_seq (16384) < n_ctx_train\"\n" +
		"echo \"0.00.003.000 E llama_model_load: error loading model\" >&2\n" +
		"printf 'srv    main: exiting'\n"
	if err := standin.Write(server, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(dir, "model.gguf")
	if err := os.WriteFile(model, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m, said := heardSaying()
	e := NewEngine(runlog.New(io.Discard, false, false), m)
	_, err := e.startServer(context.Background(), LocalModel{Server: server, Model: model}, 16384)
	if err == nil {
		t.Fatal("a server that ended while it loaded was taken for loaded")
	}
	lines := said()
	if len(lines) == 0 {
		t.Fatal("the server said nothing into the log")
	}
	var pid int
	if _, err := fmt.Sscanf(lines[0], "llama-server %d DEBUG: started, process", &pid); err != nil || pid <= 0 {
		t.Fatalf("the first line says no start with its process: %q", lines[0])
	}
	for _, want := range []string{
		"DEBUG: build: 11430 args ",
		"DEBUG: print_info: file type   = Q4_K - Medium",
		"WARN: llama_context: n_ctx_seq (16384) < n_ctx_train",
		"ERROR: llama_model_load: error loading model",
		"DEBUG: srv    main: exiting",
	} {
		prefix := fmt.Sprintf("llama-server %d %s", pid, want)
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) }) {
			t.Errorf("no line %q in %q", want, lines)
		}
	}
	// What the model took from memory is only said from level 4, and at
	// level 5 the server writes every request and answer whole, which is
	// the day's stories, and a report must never hold it.
	if !strings.Contains(strings.Join(lines, "\n"), " -lv 4 ") {
		t.Errorf("llama-server was not started at level 4: %q", lines)
	}
	if !strings.Contains(err.Error(), "error loading model") {
		t.Errorf("the error does not say what the server said last: %v", err)
	}
}

// The description of a model file the app knows is left out of the log
// of a load that works: it is the same on every load, and the file is
// held to its SHA256 before it starts. It is said when the load fails.
// Everything else is said as it comes, and a mark that the server is
// ready is heard however its line is split over writes.
func TestTheModelsDescriptionIsSaidOnlyWhenTheLoadFails(t *testing.T) {
	t.Parallel()
	for _, failed := range []bool{false, true} {
		var lines []string
		ready := make(chan struct{}, 8)
		o := &serverOutput{ready: ready, said: func(_ int, level slog.Level, line string) {
			lines = append(lines, level.String()+": "+line)
		}}
		o.begin(7)
		lines = nil
		for _, w := range []string{
			"0.00.001.000 I llama_model_loader: - kv   0: general.architecture str = gemma3\n",
			"0.00.002.000 I print_info: n_ctx_train = 131072\n0.00.003.000 I load_tensors: loading model ",
			"tensors\n0.00.004.000 I main: model lo", "aded\n",
		} {
			if n, err := o.Write([]byte(w)); n != len(w) || err != nil {
				t.Fatalf("Write(%q) = %d, %v", w, n, err)
			}
		}
		o.settle(failed)
		_, _ = o.Write([]byte("0.00.005.000 I print_info: said after the load\n"))
		want := []string{"DEBUG: load_tensors: loading model tensors", "DEBUG: main: model loaded"}
		if failed {
			want = append(want, "DEBUG: llama_model_loader: - kv   0: general.architecture str = gemma3",
				"DEBUG: print_info: n_ctx_train = 131072")
		}
		want = append(want, "DEBUG: print_info: said after the load")
		if !slices.Equal(lines, want) {
			t.Errorf("failed %v: the log holds %q, want %q", failed, lines, want)
		}
		if len(ready) != 1 {
			t.Errorf("failed %v: heard ready %d times, want once", failed, len(ready))
		}
		if got := o.loadLines(); len(got) != 2 {
			t.Errorf("failed %v: the lines that begin a part of the load are %q", failed, got)
		}
	}
}

// A llama-server that will not go when asked is killed a moment later.
// The app waited five seconds for one, frozen, on Cmd+Q.
//
// On the real disk: the stand-in llama-server is a program that is run, with its model as a file.
func TestAServerThatWillNotStopIsKilledAtOnce(t *testing.T) {
	machine, _ := noteIn(t)
	// Not parallel: t.Setenv rules it out.
	t.Setenv("ETHERTIMES_STUBBORN_SERVER", "1")
	// stopGrace is up the moment it is asked about, on the engine's own
	// runner.
	up := make(chan time.Time)
	close(up)
	// The start ends on the server's word that it is listening, and never
	// on a look of the clock, which here never comes.
	machine.llama.lookAgain = func(time.Duration) <-chan time.Time { return nil }
	model := filepath.Join(t.TempDir(), "model.gguf")
	if err := os.WriteFile(model, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	e := NewEngine(runlog.New(io.Discard, false, false), machine)
	e.Runner.Leave = func(time.Duration) <-chan time.Time { return up }
	server, err := e.startServer(context.Background(), LocalModel{Server: os.Args[0], Model: model}, 4096)
	if err != nil {
		t.Fatal(err)
	}
	// A server that is never killed hangs here until go test's -timeout.
	// It is killed once stopGrace is up, at once here, rather than after
	// half a second of the clock.
	server.stop()
}

// A server that ends once it is up, though nobody stopped it, says so in
// the log and to the model host, which starts another, see buryLocked.
// One the app stops does not.
//
// On the real disk: the stand-in llama-server is a program that is run, with its model as a file.
func TestAServerThatEndsByItselfIsHeard(t *testing.T) {
	// Not parallel: t.Setenv rules it out.
	t.Setenv("ETHERTIMES_STUBBORN_SERVER", "1")
	model := filepath.Join(t.TempDir(), "model.gguf")
	if err := os.WriteFile(model, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, killed := range []bool{true, false} {
		machine, _ := noteIn(t)
		machine.llama.lookAgain = func(time.Duration) <-chan time.Time { return nil }
		var mu sync.Mutex
		var pid int
		said := ""
		machine.Said = func(_ string, from int, level slog.Level, line string) {
			mu.Lock()
			defer mu.Unlock()
			pid = from
			if level == slog.LevelWarn {
				said += line
			}
		}
		e := NewEngine(runlog.New(io.Discard, false, false), machine)
		up := make(chan time.Time)
		close(up)
		e.Runner.Leave = func(time.Duration) <-chan time.Time { return up }
		server, err := e.startServer(context.Background(), LocalModel{Server: os.Args[0], Model: model}, 4096)
		if err != nil {
			t.Fatal(err)
		}
		if killed {
			mu.Lock()
			process, err := os.FindProcess(pid)
			mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			if err := process.Kill(); err != nil {
				t.Fatal(err)
			}
		} else {
			server.stop()
		}
		<-server.gone
		mu.Lock()
		if strings.Contains(said, "ended by itself, signal: killed") != killed {
			t.Errorf("killed from outside %v: the log says %q", killed, said)
		}
		mu.Unlock()
		server.stop()
	}
}

// A load that fails quotes what the server said last that says why: its
// newest errors, or its newest lines when it said no error, cut from the
// front, so the end of a long line is never what is lost. The quote is
// what the toast says to the person whose model did not load.
func TestAFailedLoadQuotesTheNewestOfWhatTheServerSaid(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("ggml_metal_init: loaded kernel_mul_mv_q4_0_f32 ", 6)
	for _, c := range []struct {
		name, last string
		lines      []string
	}{
		{"its errors", "ggml_metal_buffer_init: error: failed to allocate buffer, size = 15360.00 MiB",
			[]string{long, "ggml_metal_buffer_init: error: failed to allocate buffer, size = 15360.00 MiB", long}},
		{"its last lines without an error", "srv load_model: the model has no vocabulary", []string{long, long, long,
			"srv load_model: the model has no vocabulary"}},
	} {
		o := &serverOutput{ready: make(chan struct{}, 1), said: func(int, slog.Level, string) {}}
		o.begin(7)
		for i, line := range c.lines {
			mark := "I"
			if strings.Contains(line, "error") {
				mark = "E"
			}
			_, _ = fmt.Fprintf(o, "0.00.%03d.000 %s %s\n", i, mark, line)
		}
		quote := o.lastLines()
		if !strings.HasSuffix(quote, c.last) {
			t.Errorf("%s: the quote ends %q, want it to end with %q", c.name, quote, c.last)
		}
		if n := len([]rune(quote)); n > 401 {
			t.Errorf("%s: the quote is %d letters long", c.name, n)
		}
	}
}

// The wait for a loading server ends on its own word that it may be ready,
// however its output is split into writes, and each such line is heard
// once. Everything it says still reaches the log.
func TestTheServerIsHeardSayingItIsReady(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		writes []string
		heard  int
	}{
		{"nothing of note", []string{"load_tensors: loading model tensors\n", "warming up the model\n"}, 0},
		{"one line", []string{"main: model loaded\n"}, 1},
		{"split over writes", []string{"main: model lo", "aded\n"}, 1},
		{"a byte at a time", strings.Split("srv  server_on_li: listening on http://127.0.0.1:1\n", ""), 1},
		// As b13177 says them, one right after the other.
		{"both lines", []string{"srv  server_run_i: model loaded\nsrv  server_on_li: listening on http://127.0.0.1:1\n"}, 2},
		{"both, apart", []string{"srv  server_run_i: model loaded\n", "srv init: ready\n", "srv  server_on_li: listening on http://127.0.0.1:1\n"}, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var log strings.Builder
			ready := make(chan struct{}, 8)
			o := &serverOutput{ready: ready, said: func(_ int, _ slog.Level, line string) { log.WriteString(line + "\n") }}
			o.begin(7)
			log.Reset()
			for _, w := range c.writes {
				if n, err := o.Write([]byte(w)); n != len(w) || err != nil {
					t.Fatalf("Write(%q) = %d, %v", w, n, err)
				}
			}
			if len(ready) != c.heard {
				t.Errorf("heard %d times, want %d", len(ready), c.heard)
			}
			if want := strings.Join(c.writes, ""); log.String() != want {
				t.Errorf("the log holds %q, want %q", log.String(), want)
			}
		})
	}
}

// A server that takes the connection and never answers holds a look at
// its health no longer than healthWait, and not a moment once the load is
// cancelled. Without a limit, a load that hung there outlived Cancel and
// quitting.
//
// It runs in a bubble, with healthWait as the app has it, on the bubble's
// clock, and its machine reaches llama-server through a transport that
// never answers.
func TestAHealthCheckThatGetsNoAnswerGivesUp(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := NewMachine(afero.NewMemMapFs())
		m.llama.client = &http.Client{Transport: neverAnswers{}}

		began := time.Now() //nolint:forbidigo // synctest bubble
		if m.healthy(context.Background(), "http://llama-server") {
			t.Error("a server that never answered was taken for ready")
		}
		if took := time.Since(began); took != healthWait { //nolint:forbidigo // synctest bubble
			t.Errorf("a look at a server that never answers took %s on the bubble's clock, want %s", took, healthWait)
		}

		ctx, cancel := context.WithCancel(context.Background())
		looked := make(chan bool)
		began = time.Now() //nolint:forbidigo // synctest bubble
		go func() { looked <- m.healthy(ctx, "http://llama-server") }()
		// Cancelled while it waits for the answer, not before it asks.
		synctest.Wait()
		cancel()
		if <-looked {
			t.Error("a server that never answered was taken for ready once the load was cancelled")
		}
		if took := time.Since(began); took != 0 { //nolint:forbidigo // synctest bubble
			t.Errorf("a cancelled look waited %s on the bubble's clock, want none", took)
		}
	})
}

// neverAnswers takes every request and answers none, until the request is
// called off. No network, so it runs in a bubble.
type neverAnswers struct{}

func (neverAnswers) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

// launchStandIn starts a stand-in llama-server that says what it was
// handed and ends, and returns what it said. Each name is a launch of its
// own.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func launchStandIn(t *testing.T, dir, name string) string {
	t.Helper()
	return launchStandInFor(t, dir, false)
}

// launchStandInFor is launchStandIn for the language model, or for the
// embedding model when embeddings is set.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func launchStandInFor(t *testing.T, dir string, embeddings bool) string {
	t.Helper()
	return launchStandInWith(t, dir, "model.gguf", embeddings, nil)
}

// launchStandInWith is launchStandInFor with a model file of the name
// given, on a machine set as set says, when it is not nil.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func launchStandInWith(t *testing.T, dir, name string, embeddings bool, set func(*Machine)) string {
	t.Helper()
	server := filepath.Join(dir, "llama-server")
	if _, err := os.Stat(server); err != nil {
		// It says what it was handed and ends, so the start is over once
		// it has said it.
		script := "#!/bin/sh\necho \"key=$LLAMA_API_KEY args=$*\"\n"
		if err := standin.Write(server, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	model := filepath.Join(dir, name)
	if err := os.WriteFile(model, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m, said := heardSaying()
	if set != nil {
		set(m)
	}
	e := NewEngine(runlog.New(io.Discard, false, false), m)
	_, _ = e.startServer(context.Background(), LocalModel{Server: server, Model: model, Embeddings: embeddings}, 16384)
	return strings.Join(said(), "\n")
}

// A llama-server the app starts answers only to the app: it is handed a
// key of its own in its environment, a new one every launch, never on its
// command line, and it lists nothing of what it is working on.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func TestTheServerIsHandedAKeyOfItsOwn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for llama-server is a shell script")
	}
	dir := t.TempDir()
	keyOf := func(out string) string {
		_, after, _ := strings.Cut(out, "key=")
		key, _, _ := strings.Cut(after, " ")
		return key
	}
	first, second := launchStandIn(t, dir, "one"), launchStandIn(t, dir, "two")
	key := keyOf(first)
	if len(key) != 64 {
		t.Fatalf("the server was handed no key of 64 hex digits: %q", first)
	}
	if strings.Contains(first[strings.Index(first, "args="):], key) {
		t.Errorf("the key is on the command line, where any program can read it: %q", first)
	}
	if !strings.Contains(first, "--no-slots") {
		t.Errorf("the server lists what it is working on: %q", first)
	}
	if !strings.Contains(first, "-b "+itoa(promptBatch)) {
		t.Errorf("the server reads the prompt in batches of its own size, and says how far it is only after each: %q", first)
	}
	if other := keyOf(second); other == key || len(other) != 64 {
		t.Errorf("a second launch was handed %q after %q, not a key of its own", other, key)
	}
}

// The server is told how much it may keep of earlier prompts, so an
// ask that starts as one before it did is not read whole again, issue
// 187, and it copies a slot only when an ask would throw it away, never
// at every idle. Started on a Mac of 64 GiB with Gemma 4 26B A4B, on two
// slots, it may keep 6 GiB, and where how much memory there is is not known, none.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func TestTheServerIsToldWhatItMayKeepOfEarlierPrompts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for llama-server is a shell script")
	}
	for _, c := range []struct {
		total int64
		want  string
	}{{64 << 30, " --cache-ram 6144 "}, {0, " --cache-ram 0 "}} {
		out := launchStandInWith(t, t.TempDir(), "gemma-4-26B_q4_0-it.gguf", false,
			func(m *Machine) { m.total = func() int64 { return c.total } })
		if !strings.Contains(out, c.want) {
			t.Errorf("with %d GiB the server is not told%s: %q", c.total>>30, c.want, out)
		}
		if !strings.Contains(out, " --no-cache-idle-slots") {
			t.Errorf("the server copies its slot each time it goes idle: %q", out)
		}
	}
}

// The model answers two asks at once where the machine has the memory
// for the second slot's cache and checkpoints and still keeps room for
// two copies of earlier prompts, as on Tim's Mac of 32 GiB, and one at a
// time where it has not, where it does not say, or for a model the
// engine does not know. The server is started that way, with a context
// for each slot in one cache they share.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func TestTheModelAnswersTwoAsksAtOnceWhereTheMemoryAllows(t *testing.T) {
	const gemma = "/models/gemma-4-26B_q4_0-it.gguf"
	one, two := modelNeedsWith(gemma, 16384, 1), modelNeedsWith(gemma, 16384, 2)
	for _, c := range []struct {
		name  string
		model string
		total int64
		want  int
	}{
		{"Tim's Mac", gemma, 32 << 30, 2},
		{"room for two slots and two copies each", gemma, two + memoryHeadroom + 2*promptCacheLeast<<20, 2},
		{"room for two slots and two copies in all", gemma, two + memoryHeadroom + promptCacheLeast<<20, 1},
		{"room for one slot and two copies", gemma, one + memoryHeadroom + promptCacheLeast<<20, 1},
		{"memory not known", gemma, 0, 1},
		{"a model not known", "/nowhere/own.gguf", 64 << 30, 1},
	} {
		m := NewMachine(afero.NewMemMapFs())
		m.total = func() int64 { return c.total }
		if got := m.slots(c.model, 16384); got != c.want {
			t.Errorf("%s: %d slots, want %d", c.name, got, c.want)
		}
	}
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for llama-server is a shell script")
	}
	for _, c := range []struct {
		total int64
		want  string
	}{{64 << 30, " -c 32768 -ngl 999 -np 2 --kv-unified "}, {0, " -c 16384 -ngl 999 -np 1 --kv-unified "}} {
		out := launchStandInWith(t, t.TempDir(), "gemma-4-26B_q4_0-it.gguf", false,
			func(m *Machine) { m.total = func() int64 { return c.total } })
		if !strings.Contains(out, c.want) {
			t.Errorf("with %d GiB the server is not started with%s: %q", c.total>>30, c.want, out)
		}
	}
}

// On a machine too small for a second copy of the weights the server works
// from them in their file, and what has to be free is only what it holds
// beside them.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func TestAServerThatReadsInPlaceNeedsNoRoomForTheWeights(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for llama-server is a shell script")
	}
	const size = 40 << 20
	dir := t.TempDir()
	model := filepath.Join(dir, "of-its-own.gguf")
	if err := os.WriteFile(model, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ := heardSaying()
	m.free = func() int64 { return size + workingAllowance - 1 }
	if err := m.roomForModel(model, 16384); !errors.Is(err, ErrNoRoom) {
		t.Errorf("a model that does not fit is taken to: %v", err)
	}
	m.ReadInPlace()
	if err := m.roomForModel(model, 16384); err != nil {
		t.Errorf("weights left in their file are asked room for: %v", err)
	}
	m.free = func() int64 { return workingAllowance - 1 }
	if err := m.roomForModel(model, 16384); !errors.Is(err, ErrNoRoom) {
		t.Errorf("what the server holds beside the weights is not asked room for: %v", err)
	}
	if out := launchStandInWith(t, dir, "model.gguf", false, (*Machine).ReadInPlace); !strings.Contains(out, " --no-repack") {
		t.Errorf("the server is not told to leave the weights where they are: %q", out)
	}
	if out := launchStandIn(t, dir, "two"); strings.Contains(out, "--no-repack") {
		t.Errorf("a server of the app is told to: %q", out)
	}
}

// The language model is started with the layer it learned beside its file and with
// the layer off, since each question says whether it wants it, and without one is
// started as before.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func TestTheServerGetsWhatTheModelLearned(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for llama-server is a shell script")
	}
	dir := t.TempDir()
	server, model := filepath.Join(dir, "llama-server"), filepath.Join(dir, "model.gguf")
	if err := standin.Write(server, []byte("#!/bin/sh\necho \"args=$*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(model, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for layer, want := range map[string]string{"/app/learned/write-3.gguf": " --lora /app/learned/write-3.gguf --lora-init-without-apply", "": ""} {
		m, said := heardSaying()
		_, _ = NewEngine(runlog.New(io.Discard, false, false), m).startServer(context.Background(), LocalModel{Server: server, Model: model, Learned: layer}, 16384)
		out := strings.Join(said(), "\n")
		if !strings.Contains(out, "args=-m") || !strings.Contains(out, want) || want == "" && strings.Contains(out, "--lora") {
			t.Errorf("with the layer %q the server was started with: %s", layer, out)
		}
	}
}

// A server started where the memory free then has room for one slot
// answers one ask at a time, and the app hears so from Slots, so two
// researches never share the one slot. One started with room for two is
// heard with two.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func TestAServerStartedWithOneSlotIsHeardAsOne(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for llama-server is a shell script")
	}
	const name = "gemma-4-26B_q4_0-it.gguf"
	dir := t.TempDir()
	model := filepath.Join(dir, name)
	for _, c := range []struct {
		name string
		free int64
		want string
		hear int
	}{
		{"room for one", modelNeedsWith(name, 16384, 1), " -np 1 ", 1},
		{"room for two", 64 << 30, " -np 2 ", 2},
	} {
		var machine *Machine
		out := launchStandInWith(t, dir, name, false, func(m *Machine) {
			machine = m
			m.total = func() int64 { return 32 << 30 }
			m.free = func() int64 { return c.free }
		})
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: the server is not started with%s: %q", c.name, c.want, out)
		}
		if got := machine.Slots(model); got != c.hear {
			t.Errorf("%s: the app hears %d slots, want %d", c.name, got, c.hear)
		}
	}
}

// A second slot costs Gemma 4 26B A4B its share of the cache that sees
// everything, 320 MiB at 16,384 tokens, the window of 1,024 tokens, 200
// MiB, and three checkpoints of the window, 600 MiB.
func TestASecondSlotNeedsItsCacheAndCheckpoints(t *testing.T) {
	const mib = 1 << 20
	gemma, ok := LanguageModelByName("gemma-4-26B_q4_0-it.gguf")
	if !ok {
		t.Fatal("Gemma 4 26B A4B is not known by its file")
	}
	if got := (gemma.needsWith(16384, 2) - gemma.NeedsAt(16384)) / mib; got != 320+200+600 {
		t.Errorf("a second slot needs %d MiB more, want 1120", got)
	}
}

// The copies of earlier prompts take what the machine has beyond what
// the model needs and the headroom kept for everything else, at most
// 3 GiB a slot, two prompts of Gemma 4 of up to 16,384 tokens. A Mac with room
// for less than two copies keeps none, as does one on which the model
// fits only tightly, and so does one that does not
// say how much memory it has, or a model that is not known.
func TestEarlierPromptsAreKeptInMemoryToSpare(t *testing.T) {
	const gemma = "/models/gemma-4-26B_q4_0-it.gguf"
	need := modelNeedsWith(gemma, 16384, 1)
	for _, c := range []struct {
		name  string
		model string
		total int64
		want  int
	}{
		{"much to spare, with two slots", gemma, need + memoryHeadroom + 16<<30, 6144},
		{"2.5 GiB to spare", gemma, need + memoryHeadroom + 5<<29, 2560},
		{"room for one copy", gemma, need + memoryHeadroom + 1<<30, 0},
		{"a tight fit", gemma, need + memoryHeadroom - 1<<20, 0},
		{"memory not known", gemma, 0, 0},
		{"a model not known", "/nowhere/own.gguf", need + memoryHeadroom + 16<<30, 0},
	} {
		m := NewMachine(afero.NewMemMapFs())
		m.total = func() int64 { return c.total }
		if got := m.promptCacheWith(c.model, 16384, m.slots(c.model, 16384), 0); got != c.want {
			t.Errorf("%s: %d MiB, want %d", c.name, got, c.want)
		}
	}
}

// The key goes with a request to the server it belongs to and to no other
// address, and it is gone once that server is.
func TestTheKeyGoesOnlyToItsServer(t *testing.T) {
	var got []string
	answer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Authorization"))
	}))
	defer answer.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, "other:"+r.Header.Get("Authorization"))
	}))
	defer other.Close()

	m := NewMachine(afero.NewMemMapFs())
	m.llama.keys.Store(answer.URL, "the-key")
	m.healthy(context.Background(), answer.URL)
	m.healthy(context.Background(), other.URL)
	m.llama.keys.Delete(answer.URL)
	m.healthy(context.Background(), answer.URL)

	want := []string{"Bearer the-key", "other:", ""}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the requests carried %q, want %q", got, want)
	}
}

// stopsAfter answers every request with first and then nothing more, until
// the request is called off, the way a server that stopped answering
// keeps its connection open. No network and no goroutine, so it runs in a
// bubble.
type stopsAfter string

func (first stopsAfter) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
		Body: io.NopCloser(io.MultiReader(strings.NewReader(string(first)), calledOff{r.Context()})), Request: r}, nil
}

// calledOff is a body that brings nothing until its request is called off.
type calledOff struct{ ctx context.Context }

func (c calledOff) Read([]byte) (int, error) {
	<-c.ctx.Done()
	return 0, c.ctx.Err()
}

// The time a model took to load is told in its parts, from the lines
// llama-server writes as it begins each, so the part to make shorter is
// known. A part whose line is missing goes to the part before it.
func TestLoadingIsToldInItsParts(t *testing.T) {
	t.Parallel()
	lines := []string{
		"0.01.500.000 I srv    load_model: loading model '/models/gemma.gguf'",
		"0.02.000.000 I load_tensors: loading model tensors, this can take a while... (load_mode = mmap)",
		"0.17.000.000 I llama_context: constructing llama_context",
		"0.18.000.000 I common_init_from_params: warming up the model with an empty run - please wait",
		"0.23.500.000 I srv    main: model loaded",
	}
	got := loadPhases(lines, 24)
	want := []loadPhase{{"starting", 2}, {"reading the model", 15}, {"making room for the context", 1},
		{"warming up", 5.5}, {"getting ready to answer", 0.5}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the parts are %v, want %v", got, want)
	}
	// No warm-up line: its time is the context's.
	short := slices.Clone(lines)
	short[3] = strings.Replace(short[3], "warming up the model", "something else", 1)
	if got := loadPhases(short, 24); len(got) != 4 || got[2].seconds != 6.5 {
		t.Errorf("without the warm-up's line the parts are %v", got)
	}
	if loadPhases(nil, 24) != nil {
		t.Error("a load that said nothing has parts")
	}
}
