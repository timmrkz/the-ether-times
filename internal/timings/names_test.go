package timings

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Every step the page reads by its name is one the app times under that
// name, and every ask it knows a part for one the app asks: one renamed where
// it is timed would leave its card empty with no word of it.
//
// On the real disk: it is the source of the app that it reads.
func TestEveryStepReadIsOneTheAppTimes(t *testing.T) {
	timed, words := map[string]bool{}, map[string]bool{}
	for _, dir := range []string{"cmd/ethertimes-app", "engine", "internal"} {
		err := filepath.WalkDir(filepath.Join("..", "..", dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			if f.Name.Name != "timings" {
				ast.Inspect(f, func(n ast.Node) bool {
					if s, ok := word(n); ok {
						words[s] = true
					}
					return true
				})
			}
			for _, fn := range f.Decls {
				namesTimed(fn, timed)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{collecting, readSources, readSource, grouping, judging, judgeStory, researching, waitInLine, findSources,
		writing, polishing, dictating, asking, waitForSlot, waitForLoad, loading, loadingSpeech, readPrompt, writeAnswer, writeRest, opening, takeTurn, notePage,
		pouring, weighing, gathering, learning, shining, trying, drafting} {
		if !timed[name] {
			t.Errorf("the page reads %q, which nothing in the app times", name)
		}
	}
	if !words[wordingLit] {
		t.Errorf("the page reads the ask %q, which nothing in the app asks", wordingLit)
	}
	for name := range partOf {
		if !timed[name] && !words[name] {
			t.Errorf("the page has a part for %q, which nothing in the app times or asks", name)
		}
	}
}

// word is the text of e, where it is a string written out.
func word(e ast.Node) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

// namesTimed adds the names of the spans fn starts, and the name of a job,
// which a run is started by, see cmd/ethertimes-app/working.go. A job no run
// is started by is code nothing uses, which make lint fails.
func namesTimed(fn ast.Decl, timed map[string]bool) {
	add := func(e ast.Expr) {
		if s, ok := word(e); ok {
			timed[s] = true
		}
	}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			if of, ok := n.Type.(*ast.Ident); ok && of.Name == "job" && len(n.Elts) == 1 {
				add(n.Elts[0])
			}
		case *ast.CallExpr:
			f, ok := n.Fun.(*ast.SelectorExpr)
			if !ok || len(n.Args) < 2 {
				return true
			}
			in, ok := f.X.(*ast.Ident)
			if ok && in.Name == "trace" && (f.Sel.Name == "Start" || f.Sel.Name == "StartAt" || f.Sel.Name == "Took") {
				add(n.Args[1])
			}
		}
		return true
	})
}
