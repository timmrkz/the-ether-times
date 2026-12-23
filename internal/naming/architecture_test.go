package naming_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// docs/ARCHITECTURE.md is read before a change, so a path it names that
// is not there sends a session to look for code that moved. Every path in
// backticks that names a folder or a file of the repository has to exist.
// A name with no folder in it, like `api.ts`, and a placeholder, like
// `<video>.ethertimes/` or `~/.ethertimes/`, are not paths of the
// repository. A drawing it shows, `![...](diagrams/app.svg)`, has to be
// there too, or the reader sees a broken picture where the layers were.
//
// On the real disk: what is read is the repository's own source.
func TestTheArchitectureNamesWhatIsThere(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	doc, err := os.ReadFile(filepath.Join(root, "docs", "ARCHITECTURE.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(doc)
	named := regexp.MustCompile("`([^`<~ ]+/[^`< ]*)`").FindAllStringSubmatch(text, -1)
	if len(named) == 0 {
		t.Fatal("docs/ARCHITECTURE.md names no path, so this test reads it wrong")
	}
	for _, m := range named {
		path := m[1]
		if strings.HasPrefix(path, "/") || strings.HasPrefix(path, ".") {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
			t.Errorf("docs/ARCHITECTURE.md names %s, which is not in the repository", path)
		}
	}
	shown := regexp.MustCompile(`!\[[^\]]*\]\(([^)]+)\)`).FindAllStringSubmatch(text, -1)
	if len(shown) == 0 {
		t.Fatal("docs/ARCHITECTURE.md shows no drawing, so this test reads it wrong")
	}
	for _, m := range shown {
		if _, err := os.Stat(filepath.Join(root, "docs", filepath.FromSlash(m[1]))); err != nil {
			t.Errorf("docs/ARCHITECTURE.md shows docs/%s, which is not in the repository", m[1])
		}
	}
}

// The drawings in docs/diagrams/ are the bird's eye view a person reads
// first, so a folder they name that has moved sends them to the wrong
// place. Every word of a drawing's text with a slash in it is a path from
// the top of the repository and has to exist, so a folder renamed at the
// top fails here too. A drawing names a folder inside a box without a
// slash, `frames`, never as `frames/`.
//
// On the real disk: what is read is the repository's own source.
func TestTheDrawingsNameWhatIsThere(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	drawings, err := filepath.Glob(filepath.Join(root, "docs", "diagrams", "*.svg"))
	if err != nil {
		t.Fatal(err)
	}
	if len(drawings) == 0 {
		t.Fatal("docs/diagrams/ has no drawing, so this test reads the wrong folder")
	}
	texts := regexp.MustCompile(`<text[^>]*>([^<]*)</text>`)
	paths := regexp.MustCompile(`[a-z][a-z0-9_.-]*/[A-Za-z0-9_./-]*`)
	checked := 0
	for _, name := range drawings {
		svg, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range texts.FindAllStringSubmatch(string(svg), -1) {
			for _, path := range paths.FindAllString(m[1], -1) {
				checked++
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
					t.Errorf("%s names %s, which is not in the repository", filepath.Base(name), path)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no drawing names a path, so this test reads them wrong")
	}
}

// built are folders a build or an install makes, which the docs name and
// the repository does not hold, see .gitignore.
var built = []string{"cmd/ethertimes-app/dist", "frontend/node_modules", "frontend/preview/dist"}

// namesPaths is the paths of the repository a line names: a word that
// starts with one of its folders at the top, tops, and a slash. One in a
// longer path, an address or another program's folder, is none, nor is a
// pattern, *_test.go. A name in a package, engine/num.InK, names its
// folder.
func namesPaths(line string, tops map[string]bool) []string {
	var out []string
	for _, m := range pathWord.FindAllStringIndex(line, -1) {
		word := line[m[0]:m[1]]
		if m[0] > 0 && strings.ContainsRune("*{}<$@:\\", rune(line[m[0]-1])) || m[1] < len(line) && strings.ContainsRune("*{<$", rune(line[m[1]])) {
			continue
		}
		top, _, ok := strings.Cut(word, "/")
		if !ok || !tops[top] {
			continue
		}
		word = strings.TrimRight(word, "./-")
		if at := nameIn.FindStringIndex(word); at != nil {
			word = word[:at[0]]
		}
		out = append(out, word)
	}
	return out
}

var (
	pathWord = regexp.MustCompile(`[\w./~-]+`)
	nameIn   = regexp.MustCompile(`\.[A-Z]\w*$`)
	comment  = regexp.MustCompile(`(?:^|\s)(?://|#|\*|<!--)(.*)`)
)

// A path a doc or a comment names is where a session goes next, and one
// that moved or was removed sends it to look for a file that is not
// there: a lock taken out, a test gone, a decision record never written.
// Every path of the repository named in the docs and in the comments of
// the code has to exist. A decision record tells what was there on its
// day, so the paths in one are not read, and what a comment says was
// there once it names without its folder.
//
// On the real disk: what is read is the repository's own source.
func TestTheDocsAndTheCodeNameWhatIsThere(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	tops := map[string]bool{}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() && !skipped[e.Name()] {
			tops[e.Name()] = true
		}
	}
	inDocs, inCode := 0, 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipped[d.Name()] || strings.HasPrefix(d.Name(), "dist") || rel == "docs/decisions" {
				return filepath.SkipDir
			}
			return nil
		}
		doc := strings.HasSuffix(rel, ".md")
		switch filepath.Ext(rel) {
		case ".md", ".go", ".ts", ".svelte", ".css", ".js", ".mjs", ".html", ".sh", ".yml", ".py":
		default:
			if d.Name() != "Makefile" && d.Name() != "Dockerfile" {
				return nil
			}
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		n := 0
		for line := range strings.Lines(string(src)) {
			n++
			if !doc {
				m := comment.FindStringSubmatch(line)
				if m == nil {
					continue
				}
				line = m[1]
			}
			for _, named := range namesPaths(line, tops) {
				if doc {
					inDocs++
				} else {
					inCode++
				}
				if slices.ContainsFunc(built, func(b string) bool { return strings.HasPrefix(named, b) }) {
					continue
				}
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(named))); err != nil {
					t.Errorf("%s:%d names %s, which is not in the repository", rel, n, named)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if inDocs == 0 || inCode == 0 {
		t.Fatalf("the docs name %d paths and the code %d, so this test reads them wrong", inDocs, inCode)
	}
}

// skipped are folders of what is not the repository's own source.
var skipped = map[string]bool{".git": true, ".build": true, "node_modules": true, "testdata": true, "bin": true}

// Only a path of the repository is taken for one.
func TestAPathIsToldFromWhatLooksLikeOne(t *testing.T) {
	t.Parallel()
	tops := map[string]bool{"engine": true, "docs": true, ".github": true}
	for line, want := range map[string][]string{
		"see engine/clock.go, and docs/BUILD.md.":                 {"engine/clock.go", "docs/BUILD.md"},
		"`engine/` and [the build](docs/BUILD.md#one-way)":        {"engine", "docs/BUILD.md"},
		"writes it through engine/num.InK.":                       {"engine/num"},
		"the template .github/pull_request_template.md":           {".github/pull_request_template.md"},
		"https://example.org/docs/a.md and ~/engine/b, ../docs/c": nil,
		"engine/*_test.go, docs/<day>.md, $DIR/engine/x":          nil,
		"either/or, and/or, the engine":                           nil,
	} {
		if got := namesPaths(line, tops); !slices.Equal(got, want) {
			t.Errorf("%q names %q, want %q", line, got, want)
		}
	}
}
