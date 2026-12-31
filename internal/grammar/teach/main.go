// Command teach makes the weights the package grammar takes sentences apart
// with, internal/grammar/model.bin, from trees in the CoNLL-U format:
//
//	go run ./internal/grammar/teach -out internal/grammar/model.bin 1?:ewt-train.conllu 1?:questions.conllu 1:wikipedia.conllu 2:made.conllu
//
// Beside it, it writes model.txt, the strongest hints in words, so a person can read what
// was learned.
//
// The number in front of a file is how often its trees are gone through, and
// with a question mark its questions two times more. It is run by hand when the
// parser is taught again, a few minutes, and never by make, CI or the app.
//
// With -kinds it makes the weights that say which kind of thing a question asks for,
// internal/grammar/kinds.bin, from questions with their answers marked, a list in JSON of
// grammar.Answered:
//
//	go run ./internal/grammar/teach -kinds -out internal/grammar/kinds.bin squad.json
//
// With -verbs it makes the dictionary of verbs, internal/grammar/verbs.bin, from the
// files WordNet 3.1 keeps them in:
//
//	go run ./internal/grammar/teach -verbs -out internal/grammar/verbs.bin data.verb index.verb verb.exc
//
// With -degrees it makes the weights that say which words compare, "most" and "newer",
// internal/grammar/degrees.bin, from trees that mark the degree of each word:
//
//	go run ./internal/grammar/teach -degrees -out internal/grammar/degrees.bin ewt-train.conllu
//
// Every file is made of public texts, since the repository is public and a word somebody
// guesses can be checked against the weights. They are not in the repository. What is in each, who made it and under
// which licence is in the decision record,
// docs/decisions/2026-12-29-sentences-taken-apart-in-go.md.
package main

import (
	"bytes"
	"encoding/json"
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
	of := flag.Bool("kinds", false, "teach which kind of thing a question asks for")
	same := flag.Bool("verbs", false, "make the dictionary of verbs")
	compare := flag.Bool("degrees", false, "teach which words compare")
	flag.Parse()
	if *compare {
		if err := teachDegrees(*out, flag.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "teach:", err)
			os.Exit(1)
		}
		return
	}
	if *same {
		if err := writeVerbs(*out, flag.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "teach:", err)
			os.Exit(1)
		}
		return
	}
	if *of {
		if err := teachKinds(*out, flag.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "teach:", err)
			os.Exit(1)
		}
		return
	}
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
	m := grammar.Teach(trees, rounds, least)
	b := m.Write()
	fmt.Printf("%7d bytes\n", len(b))
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return err
	}
	var words bytes.Buffer
	if err := grammar.Explain(&words, m, trees, 25); err != nil {
		return err
	}
	return os.WriteFile(strings.TrimSuffix(out, ".bin")+".txt", words.Bytes(), 0o644)
}

func read(name string) ([]grammar.Tree, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return grammar.ReadTrees(f)
}

func teachKinds(out string, names []string) error {
	var all []grammar.Answered
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		var some []grammar.Answered
		if err := json.Unmarshal(b, &some); err != nil {
			return err
		}
		all = append(all, some...)
	}
	return os.WriteFile(out, grammar.TeachKinds(all), 0o644)
}

func teachDegrees(out string, names []string) error {
	var trees []grammar.Tree
	for _, name := range names {
		got, err := read(name)
		if err != nil {
			return err
		}
		trees = append(trees, got...)
	}
	return os.WriteFile(out, grammar.TeachDegrees(trees), 0o644)
}

func writeVerbs(out string, names []string) error {
	if len(names) != 3 {
		return fmt.Errorf("the verbs take data.verb, index.verb and verb.exc, not %d files", len(names))
	}
	var texts [3]string
	for i, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		texts[i] = string(b)
	}
	b, err := grammar.WriteVerbs(texts[0], texts[1], texts[2])
	if err != nil {
		return err
	}
	return os.WriteFile(out, b, 0o644)
}
