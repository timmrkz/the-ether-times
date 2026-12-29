// Package training runs the programs that teach the language model of the app on the
// user's Mac: evening.py after a brief, see internal/learning, and learn.py for a
// test of the Laboratory, with which it goes. The programs are in Python, since MLX, Apple's way to
// train on its own chips, is, and llama-server cannot train. They are written
// into a folder of their own beside a Python environment made there once, whose
// packages are pinned by their hashes. It is made only where a Python is already
// on the Mac, and needs no other one.
package training

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/afero"

	"ethertimes/engine/tool"
)

//go:embed *.py requirements.txt
var files embed.FS

// pythons are where a Python may be, Homebrew's first, as in
// scripts/build-tools.sh. An app opened from the Finder has no shell's PATH.
var pythons = []string{"/opt/homebrew/bin/python3", "/usr/local/bin/python3", "python3"}

// newEnough fails for a Python the pinned packages are not made for.
const newEnough = "import sys; sys.exit(not (3, 12) <= sys.version_info[:2] <= (3, 14))"

// works fails where a package is gone.
const works = "import mlx.core, numpy"

// Trainer runs the programs.
type Trainer struct {
	Fs afero.Fs
	// Dir is the folder they and their environment are in.
	Dir string
	// Run starts a program in a folder and gives how it ended.
	Run func(ctx context.Context, dir, name string, args ...string) tool.Result
}

// Do runs program, one of this folder, on the file of the language model, and
// gives what it printed.
func (t Trainer) Do(ctx context.Context, program, model string, args ...string) ([]byte, error) {
	python, err := t.ready(ctx)
	if err != nil {
		return nil, err
	}
	// Without the user's own Python settings and packages.
	r := t.Run(ctx, t.Dir, python, append([]string{"-s", "-E", filepath.Join(t.Dir, program), model}, args...)...)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if r.Code != 0 {
		return nil, fmt.Errorf("the training stopped: %s", last(r.Stderr))
	}
	return []byte(r.Stdout), nil
}

// Ready has everything Do needs in place, which is fetched from the internet the
// first time.
func (t Trainer) Ready(ctx context.Context) error {
	_, err := t.ready(ctx)
	return err
}

// ready writes the programs and makes their environment, unless the one there
// was made of the same packages.
func (t Trainer) ready(ctx context.Context) (string, error) {
	if err := t.write(); err != nil {
		return "", err
	}
	pins, err := files.ReadFile("requirements.txt")
	if err != nil {
		return "", err
	}
	env, built := filepath.Join(t.Dir, "python"), filepath.Join(t.Dir, "built")
	python := filepath.Join(env, "bin", "python")
	// It is started once before it is relied on, since it goes with the Python it
	// was made from, which Homebrew takes away with an update.
	if had, err := afero.ReadFile(t.Fs, built); err == nil && string(had) == string(pins) && t.Run(ctx, "", python, "-s", "-E", "-c", works).Code == 0 {
		return python, nil
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	from := ""
	for _, p := range pythons {
		if t.Run(ctx, "", p, "-c", newEnough).Code == 0 {
			from = p
			break
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if from == "" {
		return "", errors.New("the training needs Python 3.12 to 3.14, which Homebrew brings")
	}
	if err := t.Fs.RemoveAll(env); err != nil {
		return "", err
	}
	for _, step := range [][]string{
		{from, "-m", "venv", env},
		// Only these files, without what they ask for beside them.
		{python, "-m", "pip", "install", "--quiet", "--disable-pip-version-check", "--no-deps", "--require-hashes", "--only-binary=:all:", "-r", filepath.Join(t.Dir, "requirements.txt")},
	} {
		if r := t.Run(ctx, t.Dir, step[0], step[1:]...); ctx.Err() != nil {
			return "", ctx.Err()
		} else if r.Code != 0 {
			return "", fmt.Errorf("the training's Python could not be made: %s", last(r.Stderr))
		}
	}
	return python, afero.WriteFile(t.Fs, built, pins, 0o600)
}

// write puts the programs into Dir as this build has them.
func (t Trainer) write() error {
	if err := t.Fs.MkdirAll(t.Dir, 0o700); err != nil {
		return err
	}
	all, err := files.ReadDir(".")
	if err != nil {
		return err
	}
	for _, f := range all {
		body, err := files.ReadFile(f.Name())
		if err != nil {
			return err
		}
		if err := afero.WriteFile(t.Fs, filepath.Join(t.Dir, f.Name()), body, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// last is the last line a program said, which is why it stopped.
func last(said string) string {
	said = strings.TrimSpace(said)
	if said == "" {
		return "it did not say why"
	}
	return said[strings.LastIndexByte(said, '\n')+1:]
}
