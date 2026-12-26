// Package asr runs NVIDIA's Parakeet speech recogniser on the machine, through
// sherpa-onnx. It is the only package that needs cgo, which keeps the engine
// itself plain Go.
package asr

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"

	"ethertimes/engine"
)

// Files the model folder has to contain.
var Files = []string{"encoder.int8.onnx", "decoder.int8.onnx", "joiner.int8.onnx", "tokens.txt"}

// Check reports what is missing from a model folder, if anything.
func Check(dir string) error {
	var missing []string
	for _, name := range Files {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.IsDir() {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: the speech model folder %s is missing %v", engine.ErrNoSpeechModel, dir, missing)
	}
	return nil
}

// Recognizer wraps one loaded model. It hears one piece at a time, and a
// second hearing waits for the first, so every hearing at once can share
// it.
type Recognizer struct {
	mu   sync.Mutex
	impl *sherpa.OfflineRecognizer
}

// Options choose how the model runs. The zero value is what the app uses.
type Options struct {
	// Provider is cpu, or coreml for Apple's route to the graphics chip and
	// the Neural Engine. Empty reads ETHERTIMES_ASR_PROVIDER, then cpu.
	Provider string
	// Threads for the model's own work. 0 is the processor's cores, at most 8.
	Threads int
}

// Open loads the model in dir the way the app runs it on this machine:
// one copy, with as many threads as Threads says for its cores.
// Dictation hears one pass at a time, so a second copy would only hold
// the model in memory once more, about 0.75 GB each, measured on Linux.
// Four were kept on Tim's M2 Max, and the app held 4.12 GB, his report of
// 15 December 2026.
func Open(dir string) (engine.Recognizer, error) {
	r, err := OpenWith(dir, Options{Threads: Threads(ThisMachine())})
	if err != nil {
		// A nil *Recognizer in the interface would not read as nil.
		return nil, err
	}
	return r, nil
}

// Machine is what the threads are counted from.
type Machine struct {
	// Cores is every core, and Fast the performance cores where the system
	// tells them apart, zero where it does not.
	Cores, Fast int
}

// ThisMachine is the machine the app is running on.
func ThisMachine() Machine {
	return Machine{Cores: runtime.NumCPU(), Fast: fastCores()}
}

// maxThreads is the most threads measured to help one copy.
const maxThreads = 8

// Threads is how many threads the one copy of the model hears with on a
// machine: the performance cores, or every core where the system does
// not tell them apart, and at most 8. Measured in Frame Fairy, the app
// this one began as: on an M2 Max one copy of 8 threads heard 47 times
// real time, and more threads than its 8 performance cores were slower.
func Threads(m Machine) int {
	total := m.Fast
	if total <= 0 {
		total = m.Cores
	}
	return min(max(total, 1), maxThreads)
}

// OpenWith loads the model in dir to run the way o says.
func OpenWith(dir string, o Options) (*Recognizer, error) {
	if err := Check(dir); err != nil {
		return nil, err
	}
	provider := o.Provider
	if provider == "" {
		provider = os.Getenv("ETHERTIMES_ASR_PROVIDER")
	}
	if provider == "" {
		provider = "cpu"
	}
	threads := o.Threads
	if threads <= 0 {
		threads = min(runtime.NumCPU(), 8)
	}
	config := sherpa.OfflineRecognizerConfig{}
	config.FeatConfig.SampleRate = 16000
	config.FeatConfig.FeatureDim = 80
	config.ModelConfig.Transducer.Encoder = filepath.Join(dir, "encoder.int8.onnx")
	config.ModelConfig.Transducer.Decoder = filepath.Join(dir, "decoder.int8.onnx")
	config.ModelConfig.Transducer.Joiner = filepath.Join(dir, "joiner.int8.onnx")
	config.ModelConfig.Tokens = filepath.Join(dir, "tokens.txt")
	config.ModelConfig.ModelType = "nemo_transducer"
	config.ModelConfig.NumThreads = threads
	provider, loaded := givesBack(provider)
	defer loaded()
	config.ModelConfig.Provider = provider
	config.DecodingMethod = "greedy_search"
	impl := sherpa.NewOfflineRecognizer(&config)
	if impl == nil {
		return nil, fmt.Errorf("the speech model in %s could not be loaded", dir)
	}
	return &Recognizer{impl: impl}, nil
}

// keepsNothing has onnxruntime ask the system for the memory of a pass and
// give it back after, in place of an arena of its own, which only grows: a
// pass hears more of the recording than the one before, each length needs
// blocks of other sizes, and the arena kept every one until the model was
// closed. On Tim's Mac the app held 262 to 1,061 MB more after the first
// Dictate of a start, issue 631.
const keepsNothing = "EnableCpuMemArena=0\n"

// givesBack is provider with keepsNothing said to it, and what to call once
// the model is loaded. sherpa-onnx reads such a line only from a file it is
// given the path of, behind the provider's name, and only while it loads,
// so the file is there for no longer. A provider that names a file already
// keeps its own, and without one, on a disk with no room, the model hears as
// well and holds more memory.
func givesBack(provider string) (string, func()) {
	nothing := func() {}
	if strings.Contains(provider, ":") {
		return provider, nothing
	}
	f, err := os.CreateTemp("", "ethertimes-speech-*.conf")
	if err != nil {
		return provider, nothing
	}
	remove := func() { _ = os.Remove(f.Name()) }
	_, err = f.WriteString(keepsNothing)
	if closed := f.Close(); err != nil || closed != nil {
		remove()
		return provider, nothing
	}
	return provider + ":" + f.Name(), remove
}

// Recognize transcribes one piece of 16 kHz mono audio. Times are seconds
// from the start of the samples.
func (r *Recognizer) Recognize(samples []float32, sampleRate int) []engine.Token {
	if len(samples) == 0 {
		return nil
	}
	return r.RecognizeMany([][]float32{samples}, sampleRate)[0]
}

// RecognizeMany transcribes several pieces in one pass of the model, which
// can be faster than one after another. Each answer's times are seconds
// from the start of its own piece.
func (r *Recognizer) RecognizeMany(pieces [][]float32, sampleRate int) [][]engine.Token {
	r.mu.Lock()
	defer r.mu.Unlock()
	streams := make([]*sherpa.OfflineStream, len(pieces))
	for i, samples := range pieces {
		streams[i] = sherpa.NewOfflineStream(r.impl)
		defer sherpa.DeleteOfflineStream(streams[i])
		streams[i].AcceptWaveform(sampleRate, samples)
	}
	r.impl.DecodeStreams(streams)
	out := make([][]engine.Token, len(pieces))
	for i, stream := range streams {
		out[i] = tokensOf(stream)
	}
	return out
}

func tokensOf(stream *sherpa.OfflineStream) []engine.Token {
	result := stream.GetResult()
	tokens := make([]engine.Token, 0, len(result.Tokens))
	for i, text := range result.Tokens {
		token := engine.Token{Text: text}
		if i < len(result.Timestamps) {
			token.Start = float64(result.Timestamps[i])
		}
		if i < len(result.Durations) {
			token.Duration = float64(result.Durations[i])
		}
		tokens = append(tokens, token)
	}
	return tokens
}

// Close frees the model.
func (r *Recognizer) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.impl != nil {
		sherpa.DeleteOfflineRecognizer(r.impl)
		r.impl = nil
	}
}
