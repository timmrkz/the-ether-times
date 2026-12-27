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
// name: a step renamed where it is timed would leave its card empty with no
// word of it.
//
// On the real disk: it is the source of the app that it reads.
func TestEveryStepReadIsOneTheAppTimes(t *testing.T) {
	timed := map[string]bool{}
	for _, dir := range []string{"cmd/ethertimes-app", "engine", "internal"} {
		err := filepath.WalkDir(filepath.Join("..", "..", dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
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
		writing, polishing, asking, waitForSlot, loading, readPrompt, writeAnswer, writeRest, opening, drawing} {
		if !timed[name] {
			t.Errorf("the page reads %q, which nothing in the app times", name)
		}
	}
}

// namesTimed adds the names of the spans fn starts: the words themselves,
// or what is put into the variable name, as a run of two names does.
func namesTimed(fn ast.Decl, timed map[string]bool) {
	named := map[string]bool{}
	word := func(e ast.Expr) (string, bool) {
		lit, ok := e.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(lit.Value)
		return s, err == nil
	}
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		starts := false
		switch f := call.Fun.(type) {
		case *ast.Ident:
			starts = f.Name == "startTimed"
		case *ast.SelectorExpr:
			in, ok := f.X.(*ast.Ident)
			starts = ok && in.Name == "trace" && (f.Sel.Name == "Start" || f.Sel.Name == "StartAt" || f.Sel.Name == "Took")
		}
		if !starts {
			return true
		}
		if s, ok := word(call.Args[1]); ok {
			timed[s] = true
		} else if v, ok := call.Args[1].(*ast.Ident); ok {
			named[v.Name] = true
		}
		return true
	})
	ast.Inspect(fn, func(n ast.Node) bool {
		set, ok := n.(*ast.AssignStmt)
		if !ok || len(set.Lhs) != len(set.Rhs) {
			return true
		}
		for i := range set.Lhs {
			v, ok := set.Lhs[i].(*ast.Ident)
			if s, is := word(set.Rhs[i]); ok && is && named[v.Name] {
				timed[s] = true
			}
		}
		return true
	})
}
