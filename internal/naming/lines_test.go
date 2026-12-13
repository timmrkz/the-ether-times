package naming_test

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// longestLine is the most characters a line of the docs may have. Git
// merges a file line by line, so two pull requests that change the same
// line always conflict, whatever each one adds. Prose is wrapped and
// never comes near it. A row of a table cannot be wrapped, so a row that
// lists everything a part does grows with every pull request and ends up
// in every conflict: the walks in docs/TESTING.md and the code map in
// docs/ARCHITECTURE.md did, in 14 of 18 merges that conflicted in
// December 2026. A row says what a thing is in a sentence or two, and the
// details live in the code's own comments.
const longestLine = 500

// Every Markdown file the repository keeps for its own work, but for the
// skills in .claude/skills/, which are written for any project and copied
// whole, and for the files tests read.
//
// On the real disk: what is read is the repository's own docs.
func TestNoLineOfTheDocsIsTooLong(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	files := []string{"README.md", "CLAUDE.md"}
	for _, dir := range []string{"docs", ".github"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(path, ".md") {
				rel, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				files = append(files, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(files) < 10 {
		t.Fatalf("found only %d docs, so this test reads the wrong folders", len(files))
	}
	for _, name := range files {
		f, err := os.Open(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		lines := bufio.NewScanner(f)
		lines.Buffer(nil, 1<<20)
		for n := 1; lines.Scan(); n++ {
			if got := utf8.RuneCountInString(lines.Text()); got > longestLine {
				t.Errorf("%s:%d has %d characters, over %d. Say what the thing is in a sentence and leave the details to the code's comments", filepath.ToSlash(name), n, got, longestLine)
			}
		}
		if err := lines.Err(); err != nil {
			t.Error(err)
		}
		f.Close()
	}
}
