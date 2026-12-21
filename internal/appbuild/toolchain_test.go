package appbuild

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// fakeMachine is a computer on goos with the programs in path on its
// search path, each answering output with what answers holds for its
// arguments, and the files in files.
func fakeMachine(goos string, path []string, answers map[string]string, files ...string) machine {
	return machine{
		goos:      goos,
		goVersion: "go1.27.1",
		has: func(name string) string {
			if slices.Contains(path, name) {
				return "/usr/bin/" + name
			}
			return ""
		},
		output: func(name string, args ...string) (string, error) {
			answer, ok := answers[name+" "+strings.Join(args, " ")]
			if !ok {
				return "", errors.New("exit status 1")
			}
			return answer, nil
		},
		exists: func(p string) bool { return slices.Contains(files, p) },
		runs:   func(p string) bool { return slices.Contains(files, p) },
		glob: func(pattern string) []string {
			var m []string
			for _, f := range files {
				if strings.HasSuffix(pattern, "*.gguf") && strings.HasPrefix(f, strings.TrimSuffix(pattern, "*.gguf")) && strings.HasSuffix(f, ".gguf") {
					m = append(m, f)
				}
			}
			return m
		},
		env:  func(string) string { return "" },
		read: func(string) (string, error) { return "", errors.New("no such file") },
		home: "/home/t",
	}
}

// What a Mac answers when it has everything a build needs.
var macAnswers = map[string]string{"go env CC": "clang"}

// A build stops before it starts, with how to fix it, on a machine that
// misses any one thing a build needs, and goes ahead in silence on one
// that has them all.
func TestABuildNeedsEverythingItNeeds(t *testing.T) {
	t.Parallel()
	linux := map[string]string{"go env CC": "gcc", "pkg-config --exists gtk4 webkitgtk-6.0": ""}
	for _, c := range []struct {
		name string
		m    machine
		// fix is what is said for what is missing, empty when nothing is.
		fix string
	}{
		{"a Mac with everything", fakeMachine("darwin", []string{"clang", "npm"}, macAnswers), ""},
		{"a Mac without a C compiler", fakeMachine("darwin", []string{"npm"}, macAnswers), "xcode-select --install"},
		{"a Mac without Node.js", fakeMachine("darwin", []string{"clang"}, macAnswers), "brew install node"},
		{"a Go that names no compiler looks for cc", fakeMachine("darwin", []string{"cc", "npm"}, nil), ""},
		{"Linux with everything", fakeMachine("linux", []string{"gcc", "npm", "patchelf"}, linux), ""},
		{"Linux without GTK", fakeMachine("linux", []string{"gcc", "npm", "patchelf"}, macAnswers), "libwebkitgtk-6.0-dev"},
		{"Linux without patchelf", fakeMachine("linux", []string{"gcc", "npm"}, linux), "sudo apt install patchelf"},
		{"Windows without Node.js", fakeMachine("windows", []string{"gcc"}, linux), "winget install OpenJS.NodeJS.LTS"},
	} {
		var out strings.Builder
		err := toolchainCommand(nil, c.m, &out)
		if c.fix == "" {
			if err != nil || out.Len() != 0 {
				t.Errorf("%s: want silence before a build, got %v and %q", c.name, err, out.String())
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: the build went ahead, said %q", c.name, out.String())
		}
		if !strings.Contains(out.String(), "missing") || !strings.Contains(out.String(), c.fix) {
			t.Errorf("%s: want %q said for what is missing, got %q", c.name, c.fix, out.String())
		}
		if strings.Contains(out.String(), "  ok ") {
			t.Errorf("%s: before a build only what is missing is said, got %q", c.name, out.String())
		}
	}
}

// After a build, what running needs is said, ours before the search
// path, and it never stops make, since the app fetches what it needs.
func TestRunningSaysWhatTheAppWillFetch(t *testing.T) {
	t.Parallel()
	models := "/home/t/.ethertimes/models"
	ours := map[string]string{"go env CC": "clang"}
	everything := fakeMachine("darwin", []string{"clang", "npm"}, ours,
		"bin/llama-server", models+"/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8/tokens.txt", models+"/gemma.gguf")
	var out strings.Builder
	if err := toolchainCommand([]string{"-running"}, everything, &out); err != nil || out.Len() != 0 {
		t.Errorf("a machine with everything: want silence, got %v and %q", err, out.String())
	}
	out.Reset()
	if err := toolchainCommand([]string{"-all"}, everything, &out); err != nil {
		t.Errorf("make check failed on a machine with everything: %v", err)
	}
	for _, want := range []string{"ok       Go 1.27.1", "ok       llama-server (ours, from make)", "Everything is in place."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("want %q in %q", want, out.String())
		}
	}

	// Nothing beside the programs.
	bare := fakeMachine("darwin", []string{"clang", "npm"}, map[string]string{"go env CC": "clang"})
	out.Reset()
	if err := toolchainCommand([]string{"-running"}, bare, &out); err != nil {
		t.Errorf("what running misses stopped make: %v", err)
	}
	for _, want := range []string{
		"missing  llama-server, which runs a local model",
		"missing  speech model",
		"missing  a language model in " + models,
		"The app fetches what it needs on its first run.",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("want %q in %q", want, out.String())
		}
	}
	out.Reset()
	if err := toolchainCommand([]string{"-all"}, bare, &out); err == nil || strings.Contains(out.String(), "Everything is in place.") {
		t.Errorf("make check on a bare machine said %v and %q, want what is missing", err, out.String())
	}
}

// On Windows our llama-server ends in .exe, and is still ours.
func TestOursAreFoundOnWindowsByTheirNames(t *testing.T) {
	t.Parallel()
	m := fakeMachine("windows", nil, nil, "bin/llama-server.exe")
	m.exe = ".exe"
	var out strings.Builder
	// The building half misses everything on this machine, which is not
	// what this is about.
	_ = toolchainCommand([]string{"-all"}, m, &out)
	for _, want := range []string{"ok       llama-server (ours, from make)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("want %q in %q", want, out.String())
		}
	}
}

// The interface is built only with the Node major the CI image pins,
// the one CI and the builds to update to are made with, so a Mac with
// another builds nothing and says how to get the right one.
func TestTheInterfaceIsBuiltWithTheNodeItIsTestedWith(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, node string
		pinned     bool
		// said is what the check says, empty when it goes ahead in silence.
		said string
	}{
		{"the same major", "v26.17.2", true, ""},
		{"the same release", "v26.15.0", true, ""},
		{"an older major", "v22.23.5", true, "missing  Node.js 26, for the app's interface, as the CI image pins, not 22.23.5\n           brew upgrade node, until node --version says v26\n"},
		{"a newer major", "v27.0.0", true, "not 27.0.0"},
		{"no Node", "", true, "missing  Node.js 26, for the app's interface\n"},
		{"no pin", "v26.15.0", false, "missing  docker/ci/Dockerfile, whose FROM node: line"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			answers := map[string]string{}
			if c.node != "" {
				answers["node --version"] = c.node
			}
			m := fakeMachine("darwin", []string{"node", "npm"}, answers)
			if c.pinned {
				m.read = func(p string) (string, error) {
					if p != "docker/ci/Dockerfile" {
						return "", errors.New("no such file")
					}
					return "FROM golang:1.27.5-bookworm@sha256:d4 AS go\n\nFROM node:26.15.0-bookworm-slim@sha256:4a AS node", nil
				}
			}
			var out strings.Builder
			err := toolchainCommand([]string{"-interface"}, m, &out)
			if (err == nil) != (c.said == "") {
				t.Errorf("the check ended with %v, and said\n%s", err, out.String())
			}
			if !strings.Contains(out.String(), c.said) || (c.said == "" && out.String() != "") {
				t.Errorf("the check said\n%s\nwant it to hold\n%s", out.String(), c.said)
			}
		})
	}
}
