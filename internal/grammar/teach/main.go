// Command teach makes the weights the package grammar takes sentences apart
// with, internal/grammar/model.bin, from trees in the CoNLL-U format:
//
//	go run ./internal/grammar/teach -out internal/grammar/model.bin 1?:ewt-train.conllu 1?:public.conllu 1:made.conllu 6:own.conllu
//
// The number in front of a file is how often its trees are gone through, and
// with a question mark its questions two times more. It is run by hand when the
// parser is taught again, a few minutes, and never by make, CI or the app.
//
// The files are not in the repository. What is in each, who made it and under
// which licence is in the decision record,
// docs/decisions/2026-12-29-sentences-taken-apart-in-go.md.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"ethertimes/internal/grammar"
)

func main() {
	out := flag.String("out", "internal/grammar/model.bin", "the file to write")
	rounds := flag.Int("rounds", 4, "how often the trees are gone through")
	least := flag.Float64("least", grammar.Least, "the smallest weight kept")
	flag.Parse()
	if err := teach(*out, *rounds, float32(*least), flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "teach:", err)
		os.Exit(1)
	}
}

func teach(out string, rounds int, least float32, lots []string) error {
	var trees []grammar.Tree
	for _, lot := range lots {
		times, name, ok := strings.Cut(lot, ":")
		more := strings.HasSuffix(times, "?")
		n, err := strconv.Atoi(strings.TrimSuffix(times, "?"))
		if !ok || err != nil {
			return fmt.Errorf("%q is not a number, a colon and a file", lot)
		}
		got, err := read(name)
		if err != nil {
			return err
		}
		for range n {
			trees = append(trees, got...)
		}
		for _, t := range got {
			if more && t.Question() {
				trees = append(trees, t, t)
			}
		}
		fmt.Printf("%7d trees from %s\n", len(got), name)
	}
	b := grammar.Teach(trees, rounds, least).Write()
	fmt.Printf("%7d bytes\n", len(b))
	return os.WriteFile(out, b, 0o644)
}

func read(name string) ([]grammar.Tree, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return grammar.ReadTrees(f)
}
