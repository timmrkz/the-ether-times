// Command teach makes the last layer the package reader marks answers with,
// engine/reader/taught.f32, from questions with their answers marked:
//
//	go run ./engine/reader/teach -server bin/llama-server questions.json
//
// The file is a list in JSON of reader.Asked. The reading model has to be on the machine,
// fetched from Settings. It is run by hand when the layer is taught again, a few minutes,
// and never by make, CI or the app. What it was taught with, who made that and under which
// licence is in docs/decisions/2026-12-30-a-small-model-that-reads.md.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/spf13/afero"

	"ethertimes/engine"
	"ethertimes/engine/reader"
	"ethertimes/engine/runlog"
)

func main() {
	out := flag.String("out", "engine/reader/taught.f32", "the file to write")
	server := flag.String("server", "bin/llama-server", "the llama-server to run")
	flag.Parse()
	if err := teach(context.Background(), *server, *out, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "teach:", err)
		os.Exit(1)
	}
}

func teach(ctx context.Context, server, out string, files []string) error {
	if len(files) == 0 {
		return errors.New("name a file of questions")
	}
	var asked []reader.Asked
	for _, name := range files {
		raw, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		var of []reader.Asked
		if err := json.Unmarshal(raw, &of); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		asked = append(asked, of...)
	}
	machine := engine.NewMachine(afero.NewOsFs())
	machine.UseSystem()
	defer machine.CloseModels()
	on, err := engine.NewEngine(runlog.New(os.Stderr, false, false), machine).StartReading(ctx, server)
	if err != nil {
		return err
	}
	defer on.Stop()
	lessons, err := on.Lessons(ctx, asked)
	if err != nil {
		return err
	}
	fmt.Printf("%d lessons of %d questions\n", len(lessons), len(asked))
	return os.WriteFile(out, reader.Teach(lessons), 0o644)
}
