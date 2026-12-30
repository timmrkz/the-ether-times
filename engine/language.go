package engine

import (
	"bufio"
	"cmp"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"ethertimes/engine/runlog"
)

// The language models somebody can install, and installing one.
//
// No language model ships with the app. The smallest useful one is gigabytes
// and the good ones are more, which is not an installer, so the app fetches
// the one somebody chooses in Settings. See docs/PACKAGING.md.
//
// A model runs from memory, so what decides whether a machine can have one
// is not the download but what it takes to run. That is the whole of the
// capacity part below: the list is filtered by what this machine holds
// rather than offering somebody a model that will swap for minutes an
// answer.

// LanguageModel is one model that can judge and write.
type LanguageModel struct {
	// Name is the file it lands as, in the models folder.
	Name string `json:"name"`
	// Title is what it is called in the app, Maker who made it. They
	// are apart because a list of models is read by maker first: Google's
	// Gemma and Meta's Llama are the same kind of thing from two houses.
	Title string `json:"title"`
	Maker string `json:"maker"`
	// About is one line saying what it is for.
	About string `json:"about"`
	// Download is how big the file is, in bytes, read off the real file
	// rather than guessed. It is said before anything starts, because a
	// download nobody agreed to is a download nobody wanted.
	Download int64 `json:"download"`
	// Needs is the memory it takes to answer an ask, in bytes: the weights,
	// the cache the context lives in, the checkpoints of the window, and
	// llama.cpp's own working memory.
	// Worked out by NeedsAt at judgedContext, never written by hand.
	Needs int64 `json:"needs"`
	// Context is the most tokens the model holds at once, read off the
	// real file, where llama.cpp reads it too: the context_length in the
	// GGUF header. No ask may be longer.
	Context int `json:"-"`
	// Shape is what the model keeps in memory for every token of context.
	// It decides most of the difference between models, see Shape.
	Shape Shape `json:"-"`
	// URL is where it comes from, whoever published it rather than us. Nothing
	// is redistributed, so its licence is between the user and whoever
	// published it. It names the commit on Hugging Face, never main, because
	// a publisher can replace a file under the same name, and then every
	// download would fail its checksum, as ggml-org did with the Qwen3.6
	// file in November 2026.
	URL string `json:"url"`
	// SHA256 of the file, where it is pinned. Empty means it is not, and
	// then the check is that what arrived is a model at all rather than
	// that it is exactly the one expected.
	SHA256 string `json:"-"`
	// MadeFrom is the SHA-256 of what URL gives where that is another file, which the app
	// makes the model of once it is here. SHA256 is of the made one then,
	// and Download the bytes that are fetched.
	MadeFrom string `json:"-"`
	// Make makes the model of what was fetched, all its bytes, where there is a MadeFrom.
	Make func(from io.ReaderAt, size int64, to io.Writer) error `json:"-"`
	// OnTrial is a model being tried against the one a machine is offered,
	// on real stories. It can be downloaded and chosen like any other, and
	// it is never the one recommended until a test says it judges and
	// drafts better.
	OnTrial bool `json:"-"`
	// Helper is a small model that guesses what this one writes next, so
	// it answers sooner, or nil where there is none, see helper.go.
	Helper *LanguageModel `json:"-"`
}

// What a model needs in memory is its weights, plus the cache its context
// lives in, plus llama.cpp's working memory. The first is the file. The
// third is small, and so are the checkpoints below. The second is what differs, and by more than anything
// else about these models.
//
// It used to be a quarter of the file, taken from the eighteen gigabytes
// always quoted for Gemma 4 26B. That fit Gemma by the luck of its design
// and nothing else, and applied to the models added after it, it was wrong
// by more than half: it told a 16 GB Mac to install Ministral 3 8B and a
// 24 GB Mac to install Qwen3 14B, each as the best for that machine, and
// neither fits the machine it was offered to.
//
// The reason is how each model attends. Every layer that looks back over
// the whole context keeps a key and a value for every token in it, so its
// cache grows with the length of the ask. Gemma 4 lets most of its
// layers look back over only the last 1024 tokens, so a longer ask
// costs it almost nothing. Qwen3 and Ministral have no such layers, and
// every token of an ask costs them in every layer. Same file size,
// very different memory.

// Shape is what a model keeps in memory per token of context, read off
// the model's own config.json on Hugging Face rather than remembered.
type Shape struct {
	// Layers that look back over the whole context, and how many key and
	// value heads each has, how wide.
	FullLayers, FullKVHeads, FullHeadDim int
	// Layers that look back over only the last Window tokens.
	WindowLayers, WindowKVHeads, WindowHeadDim, Window int
	// Layers that keep no tokens at all but a state of their own, the
	// same size however long the context, RecurrentState numbers of four
	// bytes each, see stateBytes.
	RecurrentLayers, RecurrentState int
}

// judgedContext is the context a model is judged at when a machine is
// asked whether it can hold it. 65536 tokens is four times what the model
// is kept loaded with, see warmContext, so there is a lot to spare. An ask
// longer than that asks for more.
const judgedContext = 65536

// windowSpare is how many cells llama.cpp keeps beyond the window in a
// sliding window cache: one batch, 512 by default. With one slot the cache
// is the window plus this. See llama-kv-cache-iswa.cpp in llama.cpp.
const windowSpare = 512

// workingAllowance is llama.cpp's own working memory on top of the weights
// and the cache: the buffers a batch is computed in, and the output.
// Measured on an M2 Max with Gemma 4 26B A4B at 65536 tokens, it is 415 MiB
// on the graphics side, 77 to 153 MiB on the processor and 1 MiB of
// output, a little over half a gigabyte. The other models have not been
// measured, and a wider model or a larger vocabulary takes more, so the
// allowance is a whole gigabyte.
const workingAllowance = 1 << 30

// checkpoints is how many copies of the window llama-server keeps while it
// reads a prompt, in ordinary memory, so a following ask that shares the
// start of the prompt does not read it all again. It makes one where a
// user message starts and two near the end of the prompt, and an ask
// sends one user message, so it is three however long the ask. The
// measured three were 144, 200 and 200 MiB for Gemma 4 26B A4B. A model
// with no window and no recurrent layers keeps none, because its cache
// can be cut back instead. A checkpoint holds only what cannot: the
// server asks for LLAMA_STATE_SEQ_FLAGS_PARTIAL_ONLY, which leaves out
// the layers that look back over everything, see llama_kv_cache::
// state_write in llama.cpp b13177.
// The server is told to keep no more than these, --ctx-checkpoints, and
// lets the oldest go, since by itself it keeps 32.
const checkpoints = 3

func perToken(layers, heads, dim int) int64 { return int64(2 * layers * heads * dim * 2) }

// cacheBytesFor is the key and value cache for a context of ctx tokens, at
// two bytes a number, which is llama.cpp's default. Every layer keeps a key
// and a value for each of its heads. For Gemma 4 26B A4B at 65536 tokens
// this says 1280 MiB for the layers that see everything and 300 MiB for
// the window, and llama-server said the same to the MiB, with one slot.
// With slots slots they share one cache of slots times ctx tokens,
// --kv-unified: the layers that see everything
// keep every token of it, and the window keeps the last Window tokens of
// each slot and one batch more, see llama-kv-cache-iswa.cpp in llama.cpp,
// and every slot has a recurrent state of its own.
func (s Shape) cacheBytesFor(ctx, slots int) int64 {
	cells := min(ctx*slots, s.Window*slots+windowSpare)
	return perToken(s.FullLayers, s.FullKVHeads, s.FullHeadDim)*int64(ctx*slots) +
		perToken(s.WindowLayers, s.WindowKVHeads, s.WindowHeadDim)*int64(cells) +
		int64(slots)*s.stateBytes()
}

// stateBytes is the state of the recurrent layers, which llama.cpp keeps
// at four bytes a number, GGML_TYPE_F32 for recurrent_type_r and
// recurrent_type_s in llama-model.cpp, with one copy for the one slot.
func (s Shape) stateBytes() int64 {
	return int64(s.RecurrentLayers) * int64(s.RecurrentState) * 4
}

// checkpointBytes is what the checkpoints take, each the window's cache
// for Window tokens and the recurrent state, the parts of a model that
// cannot be cut back to an earlier point.
func (s Shape) checkpointBytes() int64 {
	return checkpoints * (perToken(s.WindowLayers, s.WindowKVHeads, s.WindowHeadDim)*int64(s.Window) +
		s.stateBytes())
}

// NeedsAt is the memory an ask with a context of ctx tokens takes with
// this model loaded.
func (m LanguageModel) NeedsAt(ctx int) int64 { return m.needsWith(ctx, 1) }

// needsWith is NeedsAt for a model that answers slots asks at once, each
// with a context of ctx tokens and checkpoints of its own, see
// Machine.slots.
func (m LanguageModel) needsWith(ctx, slots int) int64 {
	return m.Download + m.Shape.cacheBytesFor(ctx, slots) + int64(slots)*m.Shape.checkpointBytes() + workingAllowance
}

// LanguageModels is every model that can be installed, largest first.
//
// Five models from three houses. Which of them a given machine is offered
// is RecommendedFor below, and the smallest machine that is offered one at
// all has sixteen gigabytes.
//
// Every one is published by whoever made the model rather than quantised
// by somebody else afterwards, so what is fetched is what its maker meant
// to release. Where a maker publishes no GGUF, the one from llama.cpp's
// own organisation on Hugging Face, ggml-org, converted from the maker's
// weights, is the only other source taken, but for one helper, which says
// how it was checked. Nothing is redistributed, so
// each licence is between the user and its maker.
//
// The sizes and the checksums are read off the real files, through the
// Hugging Face API, not guessed. The first of these was guessed once and
// was a gigabyte out.
func LanguageModels() []LanguageModel {
	const hf = "https://huggingface.co/"
	models := []LanguageModel{{
		Name:  "Qwen3.6-35B-A3B-Q4_K_M.gguf",
		Title: "Qwen3.6 35B A3B",
		Maker: "Alibaba",
		About: "Thirty five billion parameters with three of them used per token, " +
			"so it runs like a far smaller model.",
		Download: 20_542_732_576,
		Context:  262_144,
		URL:      hf + "ggml-org/Qwen3.6-35B-A3B-GGUF/resolve/52f9f9b8052fb9c8b69bba4a95eda0f319ac3d2a/Qwen3.6-35B-A3B-Q4_K_M.gguf",
		SHA256:   "f4ffe03c9139e6a905a5d346f77d9fabdd179367c3280dfd005d1e75ca5ed8c8",
		// Being tried against Gemma 4 26B A4B.
		OnTrial: true,
		// Qwen3.6 35B A3B: 40 layers, 10 over the whole context with 2 heads
		// of 256, and 30 Gated DeltaNet layers. Each of those keeps the last
		// 3 steps of its convolution over the queries and the keys, 16 heads
		// of 128 each, and the values, 32 heads of 128, 3 × 8192 numbers,
		// and a state of 32 heads of 128 × 128, 524288 numbers. They are
		// n_embd_r and n_embd_s in llama-hparams.cpp, from the ssm keys of
		// the GGUF.
		Shape: Shape{FullLayers: 10, FullKVHeads: 2, FullHeadDim: 256,
			RecurrentLayers: 30, RecurrentState: 3*8192 + 524288},
	}, {
		Name:  "gemma-4-26B_q4_0-it.gguf",
		Title: "Gemma 4 26B A4B",
		Maker: "Google",
		About: "Twenty six billion parameters with four of them used per token, " +
			"so it runs like a far smaller model.",
		Download: 14_439_363_584,
		Context:  262_144,
		URL:      hf + "google/gemma-4-26B-A4B-it-qat-q4_0-gguf/resolve/d1c082be9cf3c8a514acf63b8761f4b41935842e/gemma-4-26B_q4_0-it.gguf",
		SHA256:   "3eca3b8f6d7baf218a7dd6bba5fb59a56ee25fe2d567b6f5f589b4f697eca51d",
		// Gemma 4 26B A4B: 30 layers, 5 over the whole context with 2 heads of
		// 512, and 25 over the last 1024 tokens with 8 heads of 256.
		Shape: Shape{FullLayers: 5, FullKVHeads: 2, FullHeadDim: 512, WindowLayers: 25, WindowKVHeads: 8, WindowHeadDim: 256, Window: 1024},
		// Google trained it to guess what this very model writes, the one
		// trained to be quantised, and publishes it with no GGUF, as
		// google/gemma-4-26B-A4B-it-qat-q4_0-unquantized-assistant.
		// ggml-org converted only the helper of the plain model, which
		// guesses this one worse, so this is unsloth's conversion. Every
		// weight in it was held against Google's own file at commit
		// 9537141506fe8875b3ed45b264af13580cb29166 on 24 December 2026 and
		// is the same to the rounding of eight bits, and the SHA-256 pins
		// that file.
		Helper: &LanguageModel{
			Name:     "mtp-gemma-4-26B-A4B-it-Q8_0.gguf",
			Title:    "The helper of Gemma 4 26B A4B",
			Maker:    "Google",
			About:    "Guesses the next words of Gemma 4 26B A4B, so it answers sooner.",
			Download: 461_785_600,
			Context:  262_144,
			URL:      hf + "unsloth/gemma-4-26B-A4B-it-qat-GGUF/resolve/7b92b5b28818151e8669af2e45e88d6086f490dd/MTP/mtp-gemma-4-26B-A4B-it-Q8_0.gguf",
			SHA256:   "75f58e20c32281d1adc086c0569d53f147e8d81a7b8493cf4a73a028415f67af",
		},
	}, {
		Name:     "Qwen3-14B-Q4_K_M.gguf",
		Title:    "Qwen3 14B",
		Maker:    "Alibaba",
		About:    "Fourteen billion parameters, quantised to four bits.",
		Download: 9_001_752_960,
		Context:  40_960,
		URL:      hf + "Qwen/Qwen3-14B-GGUF/resolve/530227a7d994db8eca5ab5ced2fb692b614357fd/Qwen3-14B-Q4_K_M.gguf",
		SHA256:   "500a8806e85ee9c83f3ae08420295592451379b4f8cf2d0f41c15dffeb6b81f0",
		// Qwen3 14B: 40 layers, every one over the whole context, 8 heads of 128.
		Shape: Shape{FullLayers: 40, FullKVHeads: 8, FullHeadDim: 128},
	}, {
		Name:  "gemma-4-12b-it-qat-q4_0.gguf",
		Title: "Gemma 4 12B",
		Maker: "Google",
		About: "Twelve billion parameters, trained to be quantised to four bits " +
			"rather than cut down to them afterwards.",
		Download: 6_975_879_296,
		Context:  262_144,
		URL:      hf + "google/gemma-4-12B-it-qat-q4_0-gguf/resolve/29d097773436b69ff9feafd636ab4cf873786537/gemma-4-12b-it-qat-q4_0.gguf",
		SHA256:   "93567e57a8fe10b23569b9d9ec38cd005deedf71e29477c421a4b83f418a538b",
		// Gemma 4 12B: 48 layers, 8 over the whole context with 1 head of 512,
		// and 40 over the last 1024 tokens with 8 heads of 256.
		Shape: Shape{FullLayers: 8, FullKVHeads: 1, FullHeadDim: 512, WindowLayers: 40, WindowKVHeads: 8, WindowHeadDim: 256, Window: 1024},
	}, {
		Name:  "Ministral-3-8B-Instruct-2512-Q4_K_M.gguf",
		Title: "Ministral 3 8B",
		Maker: "Mistral",
		About: "Eight billion parameters, quantised to four bits. The smallest " +
			"of these, for a machine with less to spare.",
		Download: 5_198_911_904,
		Context:  262_144,
		URL:      hf + "mistralai/Ministral-3-8B-Instruct-2512-GGUF/resolve/0102285ad796bd99af90f58de616092e5630e970/Ministral-3-8B-Instruct-2512-Q4_K_M.gguf",
		SHA256:   "33e7a72cf5e6e2cfc2f2847075acc013d68bba023e35310cef86b5cf8fdca761",
		// Ministral 3 8B: 34 layers, every one over the whole context, 8 heads
		// of 128.
		Shape: Shape{FullLayers: 34, FullKVHeads: 8, FullHeadDim: 128},
	}}
	for i := range models {
		models[i].Needs = models[i].NeedsAt(judgedContext)
	}
	return models
}

// RecommendedFor is the model to offer a machine with this much memory:
// the largest it can hold comfortably, or, where none of them is
// comfortable, the largest it can hold at all.
//
// Largest means the largest model, by its file, not the one that takes the
// most memory. Those used to be the same thing, because memory was worked
// out from the file. They are not: Ministral 3 8B takes more memory than
// Gemma 4 12B for an ask of any length, and is the smaller model.
//
// A machine that will not say how much memory it has is offered the
// smallest, because the smallest is the one most likely to run, and a
// recommendation that cannot be checked should be the cautious one.
//
// A model on trial is never the one offered, see OnTrial.
//
// It answers with nothing when nothing fits. Then the app says so and
// the Anthropic API is the way through, which is the whole reason there
// are two ways.
func RecommendedFor(total int64) (LanguageModel, bool) {
	models := slices.DeleteFunc(LanguageModels(), func(m LanguageModel) bool { return m.OnTrial })
	if len(models) == 0 {
		return LanguageModel{}, false
	}
	if total <= 0 {
		smallest := models[0]
		for _, m := range models {
			if m.Download < smallest.Download {
				smallest = m
			}
		}
		return smallest, true
	}
	var best LanguageModel
	var found bool
	for _, want := range []Fit{FitsWell, FitsTight} {
		for _, m := range models {
			if m.FitsIn(total) != want {
				continue
			}
			if !found || m.Download > best.Download {
				best, found = m, true
			}
		}
		if found {
			return best, true
		}
	}
	return LanguageModel{}, false
}

// LanguageModelByName finds one by the file it lands as.
func LanguageModelByName(name string) (LanguageModel, bool) {
	for _, m := range LanguageModels() {
		if m.Name == name {
			return m, true
		}
	}
	return LanguageModel{}, false
}

// Installed says whether this model is on the machine and is a model. A
// file of the right name is not enough: a download that stopped leaves one,
// and the app would then judge with a model that fails on the first ask.
func (m LanguageModel) Installed(dir string) bool {
	if dir == "" {
		dir = ModelsDir()
	}
	path := filepath.Join(dir, m.Name)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	// A model, and not a page saying no saved under a model's name. Not
	// the size: the size here is approximate, and a file judged against an
	// approximate size is a model that is there being called missing. A
	// download that stopped never gets this far anyway, because it lands
	// under a part name and is only moved once it is whole.
	return isGGUF(path)
}

// isGGUF says whether a file begins the way a model does. Four bytes, and
// they are the only thing that tells a model from an error page saved
// under a model's name.
func isGGUF(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	magic := make([]byte, 4)
	if _, err := file.Read(magic); err != nil {
		return false
	}
	return string(magic) == "GGUF"
}

// Fit is what a machine can do with a model.
type Fit string

const (
	// FitsWell means it runs with room to spare.
	FitsWell Fit = "fits"
	// FitsTight means it runs and the machine has little left. It will
	// work and everything else on the machine will feel it.
	FitsTight Fit = "tight"
	// TooBig means it does not fit in memory at all. Running it anyway
	// means swapping, which is minutes an answer rather than seconds.
	TooBig Fit = "too big"
	// FitUnknown means the machine did not say how much memory it has.
	// Then nothing is hidden and nothing is promised.
	FitUnknown Fit = "unknown"
)

// memoryHeadroom is how much a machine has to have left over for a model
// to be comfortable. A model is never the only thing running: the system,
// the app, its webview, a browser and whatever else is open. Below this the
// machine swaps, and a model that swaps is a model that takes minutes to
// answer.
const memoryHeadroom = 8 << 30

// FitsIn says what a machine with this much memory can do with the model.
func (m LanguageModel) FitsIn(total int64) Fit {
	switch {
	case total <= 0:
		return FitUnknown
	case m.Needs+memoryHeadroom <= total:
		return FitsWell
	case m.Needs <= total:
		return FitsTight
	default:
		return TooBig
	}
}

// MachineMemory is how much memory this machine has, in bytes, or zero
// when it will not say. Zero is an answer: it means nothing is hidden and
// nothing is promised, which is better than guessing on somebody's behalf.
func MachineMemory() int64 { return systemMemory() }

// memTotal reads MemTotal out of a meminfo file, which is in kibibytes.
func memTotal(path string) int64 {
	return meminfo(path, "MemTotal:")
}

// meminfo reads one field of a meminfo file, in bytes, or zero.
func meminfo(path, field string) int64 {
	file, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		line := lines.Text()
		if !strings.HasPrefix(line, field) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		n, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return 0
		}
		return n * 1024
	}
	return 0
}

// InstallLanguageModel fetches a model through the machine's network,
// and then its helper where this machine would start it with one, see
// HelperFor, reporting as it goes. What is there already is left alone, so
// a model that came before there was a helper gets the helper alone. A
// helper that fails leaves the model, which answers without it.
func (mc *Machine) InstallLanguageModel(ctx context.Context, log *runlog.Log, m LanguageModel, dir string) error {
	if dir == "" {
		dir = ModelsDir()
	}
	of := span{whole: mc.Missing(m, dir)}
	if !m.Installed(dir) {
		if err := mc.installFile(ctx, log, m, dir, of); err != nil {
			return err
		}
		of.before = m.Download
	}
	if helper, ok := mc.HelperFor(m); ok && !helper.Installed(HelperDir(dir)) {
		if err := mc.installFile(ctx, log, helper, HelperDir(dir), of); err != nil {
			return err
		}
		// A server that runs without it is started anew for it: the model
		// was here before, or an ask started it while its helper came.
		mc.host.renew(filepath.Join(dir, m.Name))
	}
	return nil
}

// installFile fetches the one file of m into dir, of saying where it
// stands in the whole download.
//
// Like the speech model it is written to be interrupted: the download lands
// under a part name and is only moved into place once it is whole, so a
// machine that loses power or a person who presses cancel is left with no
// model rather than half of one. Half a model is worse than none, because
// it looks installed.
func (mc *Machine) installFile(ctx context.Context, log *runlog.Log, m LanguageModel, dir string, of span) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	part := filepath.Join(dir, m.Name+".part")
	final := filepath.Join(dir, m.Name)

	// Bytes that turned out to be the wrong ones go, so a second try does
	// not carry on from them for ever. Bytes that simply stopped arriving
	// stay, because that is what makes the next try carry on rather than
	// begin again at nothing.
	wrong := func(err error) error {
		os.Remove(part)
		return err
	}

	return log.Step("language model", func() error {
		sum, err := mc.download(ctx, log, m.URL, m.Download, part, m.Title, of)
		if err != nil {
			return err
		}
		if want := cmp.Or(m.MadeFrom, m.SHA256); want != "" && !strings.EqualFold(sum, want) {
			return wrong(renderErr("%s did not arrive as expected. It should be %s and came to %s.",
				m.Title, want, sum))
		}
		if m.MadeFrom != "" {
			if err := makeModel(part, m); err != nil {
				return wrong(err)
			}
		}
		// Whether a checksum is pinned or not, what arrived has to be a
		// model. A page saying no, saved under a model's name, is the
		// thing this catches.
		if !isGGUF(part) {
			return wrong(renderErr("what came back from %s is not a model file.", m.URL))
		}
		log.ClearProgress()
		if err := os.Rename(part, final); err != nil {
			return err
		}
		mc.modelArrived(dir, m, final)
		return nil
	})
}
