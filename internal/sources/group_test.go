package sources

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A fault in one piece is raised by Wait, once the others are done, on the
// goroutine that waits, where the collection recovers it.
func TestAFaultInAGroupIsRaisedByWait(t *testing.T) {
	t.Parallel()
	var g Group
	did := make([]bool, 8)
	for i := range did {
		g.Go(func() {
			if i == 3 {
				panic("a parser met an answer it did not expect")
			}
			did[i] = true
		})
	}
	defer func() {
		if fault := recover(); fault != "a parser met an answer it did not expect" {
			t.Errorf("raised %v", fault)
		}
		did[3] = true
		if slices.Contains(did, false) {
			t.Errorf("the others were not waited for: %v", did)
		}
	}()
	g.Wait()
	t.Error("Wait raised nothing")
}

// notTheApp are the packages under internal/ that never run inside the
// app: what builds it, and what only tests use.
var notTheApp = []string{"appbuild", "hangdump", "maccode", "machotest", "naming", "offdisk", "standin", "workflows"}

// Every goroutine of the packages that read from outside holds a fault: it
// runs in a Group, it recovers, or a comment over it that starts with "No
// recover:" says why it needs neither. One bare goroutine that read the
// prices of an exchange could close the whole app, issue 564.
//
// On the real disk: what this reads is the module's own source.
func TestNoGoroutineTakesTheAppDown(t *testing.T) {
	t.Parallel()
	read := 0
	for _, top := range []string{"../../internal", "../../updates"} {
		err := filepath.WalkDir(top, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || slices.Contains(notTheApp, d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			read++
			bare, err := bareGoroutines(path, nil)
			for _, line := range bare {
				t.Errorf("%s: a fault on this goroutine closes the app. Run it in a sources.Group, recover in it, or say why not in a comment that starts with \"No recover:\"", line)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if read < 100 {
		t.Fatalf("read %d Go files, too few to be the module's", read)
	}
}

func TestABareGoroutineIsFound(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		body string
		bare int
	}{
		"a go statement":           {"go func() { work() }()", 1},
		"a go of a function":       {"go work()", 1},
		"a plain WaitGroup":        {"var wg sync.WaitGroup\nwg.Go(func() { work() })", 1},
		"a Group":                  {"var wg sources.Group\nwg.Go(func() { work() })", 0},
		"one that recovers":        {"var wg sync.WaitGroup\nwg.Go(func() { defer func() { _ = recover() }(); work() })", 0},
		"a recover too deep":       {"go func() { func() { defer func() { _ = recover() }() }(); work() }()", 1},
		"one that says why":        {"// No recover: it reads nothing.\ngo work()", 0},
		"a comment about the work": {"// This one works.\ngo work()", 1},
		"one inside a Group":       {"var wg sources.Group\nwg.Go(func() { go work() })", 1},
	} {
		bare, err := bareGoroutines("a.go", "package a\nfunc f() {\n"+c.body+"\n}")
		if err != nil {
			t.Fatal(err)
		}
		if len(bare) != c.bare {
			t.Errorf("%s: found %v, want %d", name, bare, c.bare)
		}
	}
}

// bareGoroutines is where the Go file at path, or src when it is given,
// starts a goroutine nothing recovers.
func bareGoroutines(path string, src any) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	// said are the lines right under a comment that says why.
	said := map[int]bool{}
	for _, c := range f.Comments {
		if strings.HasPrefix(c.Text(), "No recover: ") {
			said[fset.Position(c.End()).Line+1] = true
		}
	}
	var bare []string
	for _, d := range f.Decls {
		groups := map[string]bool{}
		ast.Inspect(d, func(n ast.Node) bool {
			var work ast.Expr
			switch n := n.(type) {
			case *ast.ValueSpec:
				for _, name := range n.Names {
					groups[name.Name] = isGroup(n.Type)
				}
				return true
			case *ast.GoStmt:
				work = n.Call.Fun
			case *ast.CallExpr:
				on, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || on.Sel.Name != "Go" || len(n.Args) != 1 {
					return true
				}
				if name, ok := on.X.(*ast.Ident); ok && groups[name.Name] {
					return true
				}
				work = n.Args[0]
			default:
				return true
			}
			at := fset.Position(n.Pos())
			if !recovers(work) && !said[at.Line] {
				bare = append(bare, fmt.Sprintf("%s:%d", at.Filename, at.Line))
			}
			return true
		})
	}
	return bare, nil
}

// isGroup says whether typ is Group, in this package or from another.
func isGroup(typ ast.Expr) bool {
	if on, ok := typ.(*ast.SelectorExpr); ok {
		from, ok := on.X.(*ast.Ident)
		return ok && from.Name == "sources" && on.Sel.Name == "Group"
	}
	name, ok := typ.(*ast.Ident)
	return ok && name.Name == "Group"
}

// recovers says whether work is a function written in place that defers a
// recover of its own.
func recovers(work ast.Expr) bool {
	lit, ok := work.(*ast.FuncLit)
	if !ok {
		return false
	}
	for _, s := range lit.Body.List {
		d, ok := s.(*ast.DeferStmt)
		if !ok {
			continue
		}
		found := false
		ast.Inspect(d.Call.Fun, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				name, ok := call.Fun.(*ast.Ident)
				found = found || ok && name.Name == "recover"
			}
			return true
		})
		if found {
			return true
		}
	}
	return false
}
