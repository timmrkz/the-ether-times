// Command models downloads the speech, the language, the embedding and the
// reading model into ~/.ethertimes/models, where the programs look for them, for the command
// line, which has no window to ask in. The app fetches its own on its first
// run.
//
//	make models
//
// With -language it fetches the language model alone, all that a cloud
// session needs for make prompts.
//
// It goes through the engine's own installers, the ones the app uses, so
// every download is held to the size and the SHA-256 pinned beside the
// model and nothing that fails them is kept. It was a shell script that
// checked nothing, and a file from a branch that could change. A model
// already there is left alone, and a download that stopped carries on.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"ethertimes/engine"
	"ethertimes/engine/runlog"

	"github.com/spf13/afero"
)

// language is the model fetched for the command line, the one the app
// offers a machine with room for it.
const language = "gemma-4-26B_q4_0-it.gguf"

func main() {
	languageAlone := flag.Bool("language", false, "fetch the language model alone")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	log := runlog.New(os.Stderr, true, false)
	if err := fetch(ctx, log, *languageAlone); err != nil {
		fmt.Fprintln(os.Stderr, "models:", err)
		os.Exit(1)
	}
	fmt.Println("Models are in", engine.ModelsDir())
}

func fetch(ctx context.Context, log *runlog.Log, languageAlone bool) error {
	// The models come over the network, which a machine is handed here.
	machine := engine.NewMachine(afero.NewOsFs())
	machine.UseSystem()
	if !languageAlone {
		if err := fetchOthers(ctx, log, machine); err != nil {
			return err
		}
	}
	if found := engine.LocalModelFiles(engine.ModelsDir()); len(found) > 0 {
		fmt.Println("Language model already there")
		return nil
	}
	m, ok := engine.LanguageModelByName(language)
	if !ok {
		return fmt.Errorf("%s is not among the language models the engine knows", language)
	}
	fmt.Printf("Downloading %s, %.1f GB.\n", m.Title, float64(m.Download)/1e9)
	return machine.InstallLanguageModel(ctx, log, m, "")
}

// fetchOthers fetches the speech model, the embedding model and the reading model.
func fetchOthers(ctx context.Context, log *runlog.Log, machine *engine.Machine) error {
	for _, m := range engine.SpeechModels() {
		if !m.Recommended {
			continue
		}
		if m.Installed("") {
			fmt.Println("Speech model already there")
		} else if err := machine.InstallSpeechModel(ctx, log, m, ""); err != nil {
			return err
		}
	}
	// The embedding model, which groups items by meaning, and the reading model, which marks
	// what answers a question, each in its folder.
	for _, small := range []struct {
		says, dir string
		model     engine.LanguageModel
	}{
		{"Embedding model", engine.EmbeddingDir(), engine.EmbeddingModel()},
		{"Reading model", engine.ReadingDir(), engine.ReadingModel()},
	} {
		if small.model.Installed(small.dir) {
			fmt.Println(small.says, "already there")
		} else if err := machine.InstallLanguageModel(ctx, log, small.model, small.dir); err != nil {
			return err
		}
	}
	return nil
}
