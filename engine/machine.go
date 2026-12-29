package engine

import (
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/spf13/afero"

	"ethertimes/engine/runes"
	"ethertimes/engine/runlog"
	"ethertimes/engine/tool"
)

// Machine is what a program keeps for its whole life and shares with
// every Engine it makes: the files, the programs it runs, the clock, the
// network, and the one language model and the one speech model it keeps
// loaded.
type Machine struct {
	// Files is where files are read and written, the real disk in the
	// app, memory in a test.
	Files afero.Fs
	// Runner runs llama-server and says how a program whose work is
	// called off is stopped.
	Runner tool.Runner
	// Tools finds the programs the engine runs and checks each is the one
	// the program was built with.
	Tools *tool.Finder
	// Said hears what the programs the engine starts write for the log,
	// see ProgramSaid. Nil hears nothing.
	Said ProgramSaid
	// Clock is the time kept for work that waits on its own.
	Clock Clock
	// Learned gives the layer a training made over the language model in the file
	// model, a file llama-server takes with --lora, "" for none. It is asked at
	// each load, and nil gives none. A question is answered with the layer only
	// when it says so, see Question.Learned.
	Learned func(model string) string

	// host is the one local model this program keeps loaded, see
	// modelhost.go.
	host modelHost
	// speechHost is the one speech model it keeps loaded, see
	// speechhost.go.
	speechHost speechHost
	// llama is how the program reaches the llama-servers it starts, and
	// notes are what it writes down of each, see leftover.go.
	llama llamaLink
	notes serverNotes
	// modelChecks lets one check of a model's file at a time read and
	// write what the checks found, see checkModel.
	modelChecks sync.Mutex
	// free, total and servers are what is known of this machine's
	// memory, each the system's when it is empty, see freemem.go.
	free, total func() int64
	servers     func() []string
	// inPlace is whether llama-server leaves the weights in their file,
	// see ReadInPlace.
	inPlace bool
	// slotsOf is how many asks the server of each language model, by its
	// file, was last started to answer at once, see Machine.Slots.
	slotsOf sync.Map
	// line is the order the asks of the language model take its slots
	// in, see line.go.
	line askLine
	// network is how a request leaves the program, for a model's
	// download. A machine NewMachine makes has none until UseSystem
	// hands it the system's.
	network http.RoundTripper
}

// UseSystem hands the machine the system's network. Each program calls
// it once, in main.
func (m *Machine) UseSystem() {
	m.network = http.DefaultTransport
}

// ReadInPlace has llama-server work from the weights where they lie in the
// model's file, which the system lets go of and reads again as it needs the
// memory. By itself it makes a copy of them in another order for a machine
// with no graphics chip, faster to work with and twice the memory. It is for
// a machine that barely holds the model once, a cloud session of 16 GB, and
// slow. The app never asks for it.
func (m *Machine) ReadInPlace() { m.inPlace = true }

// UseMemory has the machine take total for the memory it has, in bytes,
// in place of what the system says, so a test decides what fits on it.
func (m *Machine) UseMemory(total int64) {
	m.total = func() int64 { return total }
}

// transport is the machine's network, or offline when it was handed none.
func (m *Machine) transport() http.RoundTripper {
	if m.network == nil {
		return offline{}
	}
	return m.network
}

// errOffline is a request on a machine that was handed no network.
var errOffline = errors.New("this program was handed no network")

// offline is the network of a machine handed none: every request is
// refused, and nothing leaves the program.
type offline struct{}

func (offline) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		r.Body.Close()
	}
	return nil, errOffline
}

// NewMachine is the machine of a program whose files are on files, with
// the tools beside the program.
func NewMachine(files afero.Fs) *Machine {
	return &Machine{Files: files, Tools: tool.NewFinder(), Clock: SystemClock{}}
}

// Engine is one piece of work: the log it writes to and how it opens the
// speech model. What outlives it is on its Machine.
type Engine struct {
	// Machine is shared by every engine the program makes.
	*Machine
	Log *runlog.Log
	// OpenRecognizer loads the speech model. The app sets it, which
	// keeps the native speech library out of this package.
	OpenRecognizer func(modelDir string) (Recognizer, error)
}

// NewEngine is an engine on m that writes to log.
func NewEngine(log *runlog.Log, m *Machine) *Engine {
	return &Engine{Machine: m, Log: log}
}

// Options are what the models are asked with: which speech model hears,
// and which local model is kept loaded and how.
type Options struct {
	// ASRModel is the speech model's folder, the default one when empty.
	ASRModel string
	// LLMServer is the llama-server to run, the one beside the program
	// when empty, and LLMModel the model's file, the only one in the
	// models folder when empty. LLMURL is a server that runs already.
	LLMServer, LLMModel, LLMURL string
	// LLMLearned is a layer for LLMModel to wear in place of Machine.Learned's,
	// for a test that compares two, none when empty. The model with it and the one
	// without are two models to the host.
	LLMLearned string
	// MaxTokens is the most a model may answer.
	MaxTokens int
	// Seed and Temperature are as LocalModel has them. How long a model
	// thinks is each question's, Question.Think.
	Seed        int
	Temperature *float64
}

// speechModel is the speech model's folder opts name.
func speechModel(opts Options) string {
	if opts.ASRModel == "" {
		return DefaultModelDir()
	}
	return opts.ASRModel
}

// resolveLocal finds the local model opts name, and checks it and its
// server are there.
func (e *Engine) resolveLocal(opts Options) (*LocalModel, error) {
	m := &LocalModel{Server: opts.LLMServer, Model: opts.LLMModel, Learned: opts.LLMLearned, URL: opts.LLMURL,
		Seed: opts.Seed, Temperature: opts.Temperature}
	if m.URL != "" {
		return m, nil
	}
	if m.Model == "" {
		found, err := DefaultLocalModel()
		if err != nil {
			return nil, err
		}
		m.Model = found
	}
	if _, err := e.Files.Stat(m.Model); err != nil {
		return nil, renderErr("the language model %s cannot be read: %s", m.Model, err)
	}
	if _, err := e.serverToRun(m.Server); err != nil {
		return nil, err
	}
	return m, nil
}

// warmContext is the context, in tokens, a model is kept loaded with:
// room for a prompt of about 10,000 tokens and its answer.
// Frame Fairy sized it by the window of a search.
const warmContext = 16384

// warmSize is the context a model is loaded with ahead of work.
func (m *Machine) warmSize(string, float64, int) int { return warmContext }

// tail keeps the last lines a program wrote, which say best why it
// failed.
type tail struct {
	lines []string
}

func (t *tail) add(line string) {
	t.lines = append(t.lines, line)
	if len(t.lines) > 8 {
		t.lines = t.lines[1:]
	}
}

func (t *tail) String() string {
	return runes.Scrub(strings.Join(t.lines, " "), 400)
}
