// Command gen writes the licence notices, in two ways.
//
// With -built, make runs it for every build of the app, after the
// interface: it writes the notices of every Go module the programs compile
// on this system and of every npm package in the interface bundle into the
// build's own output, at the versions and with the texts that build really
// has, see built.go. Nothing of that is kept in the repository, so a
// Dependabot update needs no notice written by hand, and the build stops
// only on a licence nobody allowed, see notices/licence.
//
// Without it, make notices runs it to write notices/notices.json and
// notices/texts/ for everything else, the pieces whose versions are pinned
// by hand and change in a pull request that builds them anyway:
//
//   - the Go toolchain, at the version go.mod pins
//   - the source tree in .build/ that llama-server is built from, at the
//     version its build script pins, so make builds it first
//   - the speech runtime and the models the app fetches
//   - the few texts nothing on disk holds, fetched from their makers
//
// What it cannot place, it refuses, rather than write a notice that says
// less than the licence asks.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/spf13/afero"
)

// notice is notice, written again because the package it lives in
// embeds what this writes and cannot be built before it exists. The tests
// in notices read what this wrote with the real type.
type notice struct {
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Licence string   `json:"licence"`
	URL     string   `json:"url"`
	Part    string   `json:"part"`
	Note    string   `json:"note,omitempty"`
	Texts   []string `json:"texts"`
}

// The parts, as parts has them and in its order.
const (
	partApp      = "The app"
	partScreen   = "The app's interface"
	partSpeech   = "Speech recognition"
	partLlama    = "llama-server"
	partDownload = "Fetched by the app"
)

var parts = []string{partApp, partScreen, partSpeech, partLlama, partDownload}

// onnxruntimeVersion is the onnxruntime the sherpa-onnx libraries carry.
// It is not written anywhere a script can read, so it is read off the
// library by hand: strings libonnxruntime.dylib | grep '^1\.'.
const onnxruntimeVersion = "1.28.2"

var (
	out   = "notices"
	texts = filepath.Join(out, "texts")
	list  []notice
	// made are the texts made so far, by name. Two notices that ask for
	// the same file share it.
	made = map[string][]byte{}
)

func main() {
	into := flag.String("built", "", "write the notices of the Go modules and npm packages this build has into this file")
	flag.Parse()
	var err error
	if *into != "" {
		err = built(afero.NewOsFs(), *into)
	} else {
		err = run()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}

// run writes notices/. It makes everything first and writes it at the
// end, so a step that fails leaves notices/ as it was.
func run() error {
	steps := []func() error{goToolchain, treebanks, speech, llama, downloads}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	sortList()
	body, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	fresh := texts + ".new"
	if err := os.RemoveAll(fresh); err != nil {
		return err
	}
	if err := os.MkdirAll(fresh, 0o755); err != nil {
		return err
	}
	for name, body := range made {
		if err := os.WriteFile(filepath.Join(fresh, name), append(body, '\n'), 0o644); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(texts); err != nil {
		return err
	}
	if err := os.Rename(fresh, texts); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "notices.json"), append(body, '\n'), 0o644)
}

// sortList puts the notices in the order of parts, and by name within a
// part.
func sortList() {
	order := map[string]int{}
	for i, p := range parts {
		order[p] = i
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Part != list[j].Part {
			return order[list[i].Part] < order[list[j].Part]
		}
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})
}

// add records a notice, with each of its texts under the name given
// beside it.
func add(n notice, sources map[string][]byte) error {
	if n.Licence == "" || n.URL == "" || n.Part == "" || n.Version == "" {
		return fmt.Errorf("%s is missing its licence, address, part or version", n.Name)
	}
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		body := bytes.TrimSpace(sources[name])
		if len(body) == 0 {
			return fmt.Errorf("the text %s for %s is empty", name, n.Name)
		}
		made[name] = body
		n.Texts = append(n.Texts, name)
	}
	if len(n.Texts) == 0 {
		return fmt.Errorf("%s has no licence text", n.Name)
	}
	list = append(list, n)
	return nil
}

func read(path string) ([]byte, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w. Run make first, so the source trees are there", err)
	}
	return body, nil
}

// slug turns a name into a file name.
func slug(s string) string {
	s = strings.ToLower(s)
	s = regexp.MustCompile(`[^a-z0-9.]+`).ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func goEnv(key string) (string, error) {
	raw, err := exec.Command("go", "env", key).Output()
	return strings.TrimSpace(string(raw)), err
}

// goToolchain is Go itself, whose runtime and standard library are
// compiled into every Go program.
func goToolchain() error {
	root, err := goEnv("GOROOT")
	if err != nil {
		return err
	}
	// The version go.mod pins, rather than whichever toolchain ran this,
	// so the notices do not change with the machine that made them.
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		return err
	}
	m := regexp.MustCompile(`(?m)^go (\S+)`).FindSubmatch(mod)
	if m == nil {
		return fmt.Errorf("go.mod has no go line")
	}
	version := string(m[1])
	body, err := read(filepath.Join(root, "LICENSE"))
	if err != nil {
		return err
	}
	return add(notice{Name: "Go", Version: version,
		Licence: "BSD-3-Clause", URL: "https://go.dev", Part: partApp,
		Note: "The Go runtime and standard library are compiled into the app."},
		map[string][]byte{"go.txt": body})
}

// speech is what the sherpa-onnx libraries carry besides sherpa-onnx.
func speech() error {
	license, err := fetch("https://raw.githubusercontent.com/microsoft/onnxruntime/v" +
		onnxruntimeVersion + "/LICENSE")
	if err != nil {
		return err
	}
	third, err := fetch("https://raw.githubusercontent.com/microsoft/onnxruntime/v" +
		onnxruntimeVersion + "/ThirdPartyNotices.txt")
	if err != nil {
		return err
	}
	if err := add(notice{Name: "ONNX Runtime", Version: onnxruntimeVersion, Licence: "MIT",
		URL: "https://github.com/microsoft/onnxruntime", Part: partSpeech,
		Note: "Runs the speech model. It travels beside the app as a library of its own."},
		map[string][]byte{"onnxruntime.txt": license, "onnxruntime-third-party.txt": third}); err != nil {
		return err
	}
	sherpa, err := sherpaVersion()
	if err != nil {
		return err
	}
	// The speech library that travels beside the app is sherpa-onnx's
	// release without speech synthesis, see carry.go in internal/appbuild, and
	// these are what it is built from besides sherpa-onnx itself, at the
	// versions its cmake/ pins for this release. They were read off the
	// library too: each leaves its name in it, and espeak-ng and piper,
	// which the release with synthesis carries, leave none.
	type piece struct{ name, version, licence, url, text, note string }
	gh := "https://raw.githubusercontent.com/"
	pieces := []piece{
		{"sherpa-onnx", sherpa, "Apache-2.0", "https://github.com/k2-fsa/sherpa-onnx",
			gh + "k2-fsa/sherpa-onnx/" + sherpa + "/LICENSE",
			"Recognises the speech. What travels beside the app is its release built without " +
				"speech synthesis, so nothing of espeak-ng is in it."},
		{"kaldi-native-fbank", "1.23.3", "Apache-2.0", "https://github.com/csukuangfj/kaldi-native-fbank",
			gh + "csukuangfj/kaldi-native-fbank/v1.23.3/LICENSE", "Built into sherpa-onnx."},
		{"kaldi-native-io", "1.23.2", "Apache-2.0", "https://github.com/csukuangfj/kaldi_native_io",
			gh + "csukuangfj/kaldi_native_io/v1.23.2/LICENSE", "Built into sherpa-onnx."},
		{"kaldi-decoder", "0.6.5", "Apache-2.0", "https://github.com/k2-fsa/kaldi-decoder",
			gh + "k2-fsa/kaldi-decoder/v0.6.5/LICENSE", "Built into sherpa-onnx."},
		{"kaldi-hmm-gmm", "1.4.0", "Apache-2.0", "https://github.com/csukuangfj/kaldi-hmm-gmm",
			gh + "csukuangfj/kaldi-hmm-gmm/v1.4.0/LICENSE", "Built into sherpa-onnx."},
		{"kaldifst", "1.9.2", "Apache-2.0", "https://github.com/k2-fsa/kaldifst",
			gh + "k2-fsa/kaldifst/v1.9.2/LICENSE", "Built into sherpa-onnx."},
		{"OpenFst", "1.8.5", "Apache-2.0", "https://github.com/csukuangfj/openfst",
			gh + "csukuangfj/openfst/v1.8.5-2026-11-21/COPYING", "Built into sherpa-onnx."},
		{"KISS FFT", "febd4ca", "BSD-3-Clause", "https://github.com/mborgerding/kissfft",
			gh + "mborgerding/kissfft/febd4caeed32e33ad8b2e0bb5ea77542c40f18ec/LICENSES/BSD-3-Clause",
			"Built into sherpa-onnx. Copyright (c) 2003-2010 Mark Borgerding."},
		{"utf8proc", "2.12.0", "MIT", "https://github.com/JuliaStrings/utf8proc",
			gh + "JuliaStrings/utf8proc/v2.12.0/LICENSE.md",
			"Built into sherpa-onnx. Its Unicode data comes under Unicode's own terms, in the same text."},
		{"simple-sentencepiece", "0.7", "Apache-2.0", "https://github.com/pkufool/simple-sentencepiece",
			gh + "pkufool/simple-sentencepiece/v0.7/LICENSE", "Built into sherpa-onnx."},
		{"hclust-cpp", "2026-02-25", "BSD-2-Clause", "https://github.com/csukuangfj/hclust-cpp",
			gh + "csukuangfj/hclust-cpp/2026-02-25/LICENSE",
			"Built into sherpa-onnx. It carries fastcluster by Daniel Müllner."},
		{"JSON for Modern C++", "3.12.0", "MIT", "https://github.com/nlohmann/json",
			gh + "nlohmann/json/v3.12.0/LICENSE.MIT", "Built into sherpa-onnx."},
		{"Eigen", "5.0.1", "MPL-2.0", "https://gitlab.com/libeigen/eigen",
			"https://gitlab.com/libeigen/eigen/-/raw/5.0.1/COPYING.MPL2",
			"Built into sherpa-onnx, unmodified. Its source is at https://gitlab.com/libeigen/eigen."},
	}
	for _, p := range pieces {
		body, err := fetch(p.text)
		if err != nil {
			return err
		}
		if err := add(notice{Name: p.name, Version: strings.TrimPrefix(p.version, "v"), Licence: p.licence,
			URL: p.url, Part: partSpeech, Note: p.note},
			map[string][]byte{slug("speech-"+p.name) + ".txt": body}); err != nil {
			return err
		}
	}
	return nil
}

// sherpaVersion is the sherpa-onnx release go.mod pins, v and all.
func sherpaVersion() (string, error) {
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		return "", err
	}
	m := regexp.MustCompile(`k2-fsa/sherpa-onnx-go(?:/v\d+)? (v\S+)`).FindSubmatch(mod)
	if m == nil {
		return "", fmt.Errorf("go.mod does not pin sherpa-onnx")
	}
	return string(m[1]), nil
}

// version reads a pinned version out of a build script, the same way
// pack-source.sh does, so the two never disagree.
func version(key, script string) (string, error) {
	body, err := os.ReadFile(script)
	if err != nil {
		return "", err
	}
	m := regexp.MustCompile(`(?m)^` + key + `=(\S+)`).FindSubmatch(body)
	if m == nil {
		return "", fmt.Errorf("no %s in %s", key, script)
	}
	return string(m[1]), nil
}

func llama() error {
	v, err := version("LLAMA_VERSION", "scripts/build-llama.sh")
	if err != nil {
		return err
	}
	src := filepath.Join(".build", "llama", "work", "llama.cpp-"+v)
	body, err := read(filepath.Join(src, "LICENSE"))
	if err != nil {
		return err
	}
	if err := add(notice{Name: "llama.cpp", Version: v, Licence: "MIT",
		URL: "https://github.com/ggml-org/llama.cpp", Part: partLlama,
		Note: "Built by us and shipped beside the app, to run a language model on this machine."},
		map[string][]byte{"llama.cpp.txt": body}); err != nil {
		return err
	}
	vendor := filepath.Join(src, "vendor")
	httplibHeader, err := read(filepath.Join(vendor, "cpp-httplib", "httplib.h"))
	if err != nil {
		return err
	}
	httplibVersion := "unknown"
	if m := regexp.MustCompile(`CPPHTTPLIB_VERSION "([^"]+)"`).FindSubmatch(httplibHeader); m != nil {
		httplibVersion = string(m[1])
	}
	type piece struct {
		name, version, licence, url, file string
		// tail is where the licence starts in a header that carries it at
		// its end, and empty for a file that is only the licence.
		tail string
	}
	pieces := []piece{
		{"cpp-httplib", httplibVersion, "MIT", "https://github.com/yhirose/cpp-httplib", "cpp-httplib/LICENSE", ""},
		{"JSON for Modern C++", "vendored", "MIT", "https://github.com/nlohmann/json", "../licenses/LICENSE-jsonhpp", ""},
		{"stb_image", "vendored", "MIT OR Unlicense", "https://github.com/nothings/stb", "stb/stb_image.h", "This software is available under 2 licenses"},
		{"miniaudio", "vendored", "MIT-0 OR Unlicense", "https://github.com/mackron/miniaudio", "miniaudio/miniaudio.h", "This software is available as a choice of the following licenses"},
		{"subprocess.h", "vendored", "Unlicense", "https://github.com/sheredom/subprocess.h", "sheredom/subprocess.h", ""},
		{"xxHash", "vendored", "BSD-2-Clause", "https://github.com/Cyan4973/xxHash", "hash/xxhash/LICENSE", ""},
		{"rotate-bits", "vendored", "MIT", "https://github.com/jb55/rotate-bits.h", "hash/rotate-bits/LICENSE.md", ""},
		{"sha256", "vendored", "public domain", "https://github.com/jb55/sha256.c", "hash/sha256/LICENSE", ""},
	}
	for _, p := range pieces {
		body, err := read(filepath.Join(vendor, p.file))
		if err != nil {
			return err
		}
		switch {
		case p.tail != "":
			i := bytes.Index(body, []byte(p.tail))
			if i < 0 {
				return fmt.Errorf("the licence at the end of %s moved", p.file)
			}
			body = bytes.TrimSuffix(bytes.TrimSpace(body[i:]), []byte("*/"))
		case p.name == "subprocess.h":
			// The dedication is the comment the header opens with.
			end := bytes.Index(body, []byte("*/"))
			if end < 0 {
				return fmt.Errorf("the dedication at the top of %s moved", p.file)
			}
			body = bytes.TrimPrefix(body[:end], []byte("/*"))
		}
		if err := add(notice{Name: p.name, Version: p.version, Licence: p.licence, URL: p.url,
			Part: partLlama, Note: "Built into llama-server."},
			map[string][]byte{slug("llama-"+p.name) + ".txt": body}); err != nil {
			return err
		}
	}
	return nil
}

// treebanks are the texts the weights of internal/grammar learned from, and what else
// the app reads language by. None of
// them is in the app, but the weights made from them are, and the treebank asks
// that what is made from it is given on under its own licence.
func treebanks() error {
	bySA, err := fetch(spdx + "CC-BY-SA-4.0.txt")
	if err != nil {
		return err
	}
	apache, err := fetch(spdx + "Apache-2.0.txt")
	if err != nil {
		return err
	}
	for _, w := range []struct{ name, version, licence, url, note string }{
		{"Universal Dependencies English EWT", "2026-12-29", "CC-BY-SA-4.0", "https://github.com/UniversalDependencies/UD_English-EWT",
			"The weights that take a sentence apart, internal/grammar/model.bin, are made from its training part, and are themselves under CC BY-SA 4.0. Its test part is in the repository, internal/grammar/testdata/ewt-test.conllu, with only the words, their kinds and what they hang on, and is not in the app. By Natalia Silveira, Timothy Dozat, Christopher Manning and others."},
		{"SQuAD", "2.0", "CC-BY-SA-4.0", "https://rajpurkar.github.io/SQuAD-explorer/",
			"The weights that take a sentence apart, internal/grammar/model.bin, learned from 7,000 of its questions. Those that say what kind of thing a question asks for, internal/grammar/kinds.bin, are made from 48,684 of its answers. Both are themselves under CC BY-SA 4.0. By Pranav Rajpurkar, Jian Zhang, Konstantin Lopyrev and Percy Liang."},
		{"Wikipedia", "2023-11-01", "CC-BY-SA-4.0", "https://huggingface.co/datasets/wikimedia/wikipedia",
			"The weights that take a sentence apart, internal/grammar/model.bin, learned from 32,055 sentences of its English articles on crypto, companies, law and money, and are themselves under CC BY-SA 4.0. No sentence of it is in the app. By the people who write Wikipedia."},
		{"Stanza", "1.15.1", "Apache-2.0", "https://github.com/stanfordnlp/stanza",
			"It took apart the questions and the sentences of Wikipedia the weights in internal/grammar learned from. No part of it is in the app. By the Stanford NLP Group."},
		{"BERT", "uncased", "Apache-2.0", "https://github.com/google-research/bert",
			"The list of 30,522 pieces of words the reading model reads by, engine/reader/vocab.txt, unmodified. By the authors of BERT at Google."},
	} {
		texts := map[string][]byte{"cc-by-sa-4.0.txt": bySA}
		if w.licence == "Apache-2.0" {
			texts = map[string][]byte{"apache-2.0.txt": apache}
		}
		if err := add(notice{Name: w.name, Version: w.version, Licence: w.licence, URL: w.url, Part: partApp, Note: w.note}, texts); err != nil {
			return err
		}
	}
	return add(notice{Name: "WordNet", Version: "3.1", Licence: "WordNet", URL: "https://wordnet.princeton.edu/", Part: partApp,
		Note: "Which verbs share a meaning, internal/grammar/verbs.bin, is made from its verbs, without its explanations and examples. By Princeton University."},
		map[string][]byte{"wordnet.txt": bytes.TrimSpace(wordnet)})
}

// wordnet is the licence as it stands at the top of each file of WordNet 3.1.
//
//go:embed wordnet.txt
var wordnet []byte

// downloads are the models the app fetches from their makers on the
// user's say. Nothing of them is in the app, and the licence is between
// the user and the maker, but the attribution CC BY asks for is given
// here, where a user looks for it.
func downloads() error {
	ccby, err := fetch(spdx + "CC-BY-4.0.txt")
	if err != nil {
		return err
	}
	if err := add(notice{Name: "Parakeet TDT 0.6B v3", Version: "v3", Licence: "CC-BY-4.0",
		URL: "https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3", Part: partDownload,
		Note: "The speech model, © NVIDIA. Fetched in the int8 ONNX conversion published by the " +
			"sherpa-onnx project, which converted it to ONNX and quantised it to int8. Used unmodified " +
			"from there."},
		map[string][]byte{"cc-by-4.0.txt": ccby}); err != nil {
		return err
	}
	if err := add(notice{Name: "MiniLM SQuAD2", Version: "934656c", Licence: "CC-BY-4.0",
		URL: "https://huggingface.co/deepset/minilm-uncased-squad2", Part: partDownload,
		Note: "The reading model, by deepset. The app makes the file llama-server reads of the one deepset publishes, " +
			"with its larger weights rounded to 16 bits. " +
			"Its last layer, engine/reader/head.f32, is in the app, unmodified."},
		map[string][]byte{"cc-by-4.0.txt": ccby}); err != nil {
		return err
	}
	apache, err := fetch(spdx + "Apache-2.0.txt")
	if err != nil {
		return err
	}
	for _, m := range []struct{ name, url, note string }{
		{"Gemma 4", "https://ai.google.dev/gemma", "The language models Gemma 4 26B A4B and Gemma 4 12B, © Google."},
		{"Ministral 3 8B", "https://huggingface.co/mistralai", "A language model, © Mistral AI."},
		{"Qwen3 14B", "https://huggingface.co/Qwen", "A language model, © Alibaba Cloud."},
		{"Qwen3.6 35B A3B", "https://huggingface.co/Qwen/Qwen3.6-35B-A3B", "A language model, © Alibaba Cloud. " +
			"Fetched in the GGUF conversion published by ggml-org, the organisation of llama.cpp, " +
			"because Alibaba publishes none. Used unmodified from there."},
	} {
		if err := add(notice{Name: m.name, Version: "as fetched", Licence: "Apache-2.0", URL: m.url,
			Part: partDownload, Note: m.note},
			map[string][]byte{"apache-2.0.txt": apache}); err != nil {
			return err
		}
	}
	return nil
}

// spdx is where the texts of the licences themselves are taken from, the
// SPDX project's list, pinned to a release.
const spdx = "https://raw.githubusercontent.com/spdx/license-list-data/v3.27.0/text/"

var client = &http.Client{Timeout: 2 * time.Minute}

func fetch(url string) ([]byte, error) {
	response, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", url, response.Status)
	}
	return io.ReadAll(response.Body)
}
