package main

import (
	"maps"
	"os/exec"
	"path"
	"slices"
	"strings"
	"testing"
)

// goSource is a module's Go, written out as a test needs it.
func goSource(files map[string]string) source {
	s := source{module: "ethertimes", files: map[string][]byte{}}
	for name, text := range files {
		s.files[name] = []byte(text)
	}
	return s
}

// A module shaped like ours: the app, the engine it imports, the release tool, which imports updates too,
// a test helper only the app's tests import, and the steps of the build
// make runs around the compiler.
var shaped = goSource(map[string]string{
	"cmd/ethertimes-app/main.go":          "package main\nimport (\n\t\"fmt\"\n\t\"ethertimes/engine\"\n\t\"ethertimes/updates\"\n)\n",
	"cmd/ethertimes-app/main_test.go":     "package main\nimport \"ethertimes/internal/standin\"\n",
	"cmd/ethertimes-app/mac_darwin.go":    "//go:build darwin\n\npackage main\nimport \"ethertimes/asr\"\n",
	"engine/run.go":                       "package engine\nimport \"ethertimes/engine/num\"\n",
	"engine/run_test.go":                  "package engine\nimport \"ethertimes/internal/fixtures\"\n",
	"engine/num/num.go":                   "package num\n",
	"engine/testdata/stub.go":             "package stub\n",
	"asr/asr.go":                          "package asr\n",
	"updates/updates.go":                  "package updates\n",
	"internal/standin/standin.go":         "package standin\n",
	"internal/fixtures/fixtures.go":       "package fixtures\n",
	"cmd/ethertimes-release/main.go":      "package main\nimport \"ethertimes/updates\"\n",
	"cmd/ethertimes-release/main_test.go": "package main\n",
	"cmd/ethertimes-dispenser/main.go":    "package main\nimport \"ethertimes/licence/dispenser\"\n",
	"licence/dispenser/dispenser.go":      "package dispenser\n",
	"_old/ethertimes-frames/main.go":      "package main\nimport \"ethertimes/internal/standin\"\n",
	"scripts/models/main.go":              "package main\n",
	"internal/appbuild/bundle.go":         "package appbuild\nimport \"ethertimes/engine/fileio\"\n",
	"internal/appbuild/bundle_test.go":    "package appbuild\nimport \"ethertimes/internal/machotest\"\n",
	"engine/fileio/unpack.go":             "package fileio\n",
	"internal/machotest/machotest.go":     "package machotest\n",
})

// A change reaches the app by what the app's programs import, the way Go
// itself builds them, whatever the folders are called. Only Go is judged:
// every other file reaches the app, since what reads it cannot be known.
// The build never ships a test.
func TestAChangeReachesTheAppByWhatItsProgramsImport(t *testing.T) {
	t.Parallel()
	build, err := appFrom(shaped)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		file  string
		build bool
	}{
		{"cmd/ethertimes-app/main.go", true},
		{"cmd/ethertimes-app/mac_darwin.go", true},
		{"asr/asr.go", true},
		{"engine/run.go", true},
		{"engine/num/num.go", true},
		{"updates/updates.go", true},
		{"internal/appbuild/bundle.go", true},
		{"engine/fileio/unpack.go", true},
		{"internal/appbuild/bundle_test.go", false},
		{"internal/machotest/machotest.go", false},
		{"cmd/ethertimes-app/main_test.go", false},
		{"internal/standin/standin.go", false},
		{"engine/run_test.go", false},
		{"internal/fixtures/fixtures.go", false},
		{"cmd/ethertimes-release/main.go", false},
		{"cmd/ethertimes-release/main_test.go", false},
		{"cmd/ethertimes-dispenser/main.go", false},
		{"licence/dispenser/dispenser.go", false},
		{"scripts/models/main.go", false},
		{"a/package/that/is/gone.go", false},
		{"engine/testdata/stub.go", true},
		{"cmd/ethertimes-release/testdata/answer.json", true},
		{"engine/ink.c", true},
		{"scripts/build-ffmpeg.sh", true},
		{"Makefile", true},
		{"go.mod", true},
		{path.Join("frontend", "src", "App.svelte"), true},
		{".github/workflows/ci.yml", true},
		{path.Join("docs", "BUILD.md"), false},
		{"cmd/ethertimes-app/README.md", false},
		{".claude/skills/testing/SKILL.md", false},
		{".claude/settings.json", false},
	}
	for _, c := range cases {
		if got := build.reaches(c.file); got != c.build {
			t.Errorf("a change to %s reaches the build: %v, want %v", c.file, got, c.build)
		}
	}
}

// A program is found by its name, and the folder it lives in may be
// called anything. One the app does not ship, or that Go never builds, is
// not the app, whatever it is named.
func TestTheAppsProgramsAreFoundByTheirNames(t *testing.T) {
	t.Parallel()
	moved := goSource(map[string]string{
		"apps/desktop/ethertimes-app/main.go": "package main\nimport \"ethertimes/core\"\n",
		"core/core.go":                        "package core\n",
		"cmd/ethertimes-release/main.go":      "package main\n",
	})
	app, err := appFrom(moved)
	if err != nil {
		t.Fatal(err)
	}
	if !app.reaches("core/core.go") || app.reaches("cmd/ethertimes-release/main.go") {
		t.Errorf("the app moved to apps/desktop is built from %v", slices.Sorted(maps.Keys(app.dirs)))
	}

	for name, s := range map[string]source{
		"no program the app ships": goSource(map[string]string{"cmd/ethertimes-release/main.go": "package main\n"}),
		"a library named like one": goSource(map[string]string{"ethertimes-app/app.go": "package app\n"}),
		"one Go never builds":      goSource(map[string]string{"testdata/ethertimes-app/main.go": "package main\n"}),
	} {
		if _, err := appFrom(s); err == nil {
			t.Errorf("%s: the app was found", name)
		}
	}
	broken := goSource(map[string]string{"cmd/ethertimes-app/main.go": "package main\nimport (\n"})
	if _, err := appFrom(broken); err == nil {
		t.Error("a program whose imports cannot be read was taken as built from nothing")
	}
}

// A program the app's build runs through go generate, like the one that
// writes the licences the app carries, is built with it, and so is
// everything that program imports. A directive that runs anything else
// cannot be judged, and everything runs.
func TestWhatTheAppsBuildRunsIsTheApp(t *testing.T) {
	t.Parallel()
	app := "package main\n\n//go:generate go -C ../.. run ./notices/gen -built cmd/ethertimes-app/dist/licences.json\n//go:embed all:dist\nvar dist embed.FS\n"
	s := goSource(map[string]string{
		"cmd/ethertimes-app/main.go":     app,
		"notices/gen/main.go":            "package main\nimport \"ethertimes/notices/licence\"\n",
		"notices/licence/licence.go":     "package licence\n",
		"cmd/ethertimes-app/table.go":    "package main\n\n//go:generate go run ethertimes/tools/table -out table_data.go\n",
		"tools/table/main.go":            "package main\n",
		"cmd/ethertimes-release/main.go": "package main\n",
	})
	b, err := appFrom(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"notices/gen/main.go", "notices/licence/licence.go", "tools/table/main.go"} {
		if !b.reaches(f) {
			t.Errorf("the app's build runs what %s is part of, and a change to it would not reach the app", f)
		}
	}
	if b.reaches("cmd/ethertimes-release/main.go") {
		t.Error("the release tool was taken as part of the app")
	}
	for _, directive := range []string{
		"stringer -type=Kind",
		"go run golang.org/x/tools/cmd/stringer -type=Kind",
		"go -C ../.. build ./notices/gen",
		"go run -tags production ./notices/gen",
		"go",
	} {
		s := goSource(map[string]string{"cmd/ethertimes-app/main.go": "package main\n\n//go:generate " + directive + "\n"})
		if _, err := appFrom(s); err == nil {
			t.Errorf("go generate runs %q, which cannot be judged, and the app was taken as built without it", directive)
		}
	}
}

// memTrees answers from memory, one change and one commit's Go.
type memTrees struct {
	files      []string
	changedErr error
	src        source
	srcErr     error
}

func (m memTrees) changed(string, string) ([]string, error) { return m.files, m.changedErr }
func (m memTrees) source(string) (source, error)            { return m.src, m.srcErr }

// What the app is built from, worked out from this repository's own
// code, covers every package of ours that Go itself builds into the app's
// programs, for the Mac and for Linux.
//
// On the real disk: git reads this repository's own commit, and go list
// its own packages, with no network.
func TestTheAppIsBuiltFromWhatGoSaysItIs(t *testing.T) {
	t.Parallel()
	s, err := gitSource("HEAD")
	if err != nil {
		t.Fatal(err)
	}
	app, err := appFrom(s)
	if err != nil {
		t.Fatal(err)
	}
	mains := slices.Sorted(maps.Keys(app.mains))
	for _, goos := range []string{"darwin", "linux"} {
		args := []string{"list", "-e", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}"}
		for _, m := range mains {
			args = append(args, "ethertimes/"+m)
		}
		cmd := exec.Command("go", args...)
		cmd.Env = append(cmd.Environ(), "GOOS="+goos, "GOPROXY=off", "GOFLAGS=-mod=mod")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go %v: %v", args, err)
		}
		for line := range strings.Lines(string(out)) {
			own, ok := strings.CutPrefix(strings.TrimSpace(line), "ethertimes/")
			if ok && !app.dirs[own] {
				t.Errorf("Go builds %s into the app on %s, and the release tool would not see a change to it", own, goos)
			}
		}
	}
	if !slices.Equal(mains, []string{"cmd/ethertimes-app"}) {
		t.Errorf("the app's programs are %v", mains)
	}
}
