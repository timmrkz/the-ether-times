package training

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/afero"

	"ethertimes/engine/tool"
)

// ran stands in for the programs: it notes each and answers as told.
type ran struct {
	said   []string
	answer func(line string) tool.Result
}

func (r *ran) run(_ context.Context, _, name string, args ...string) tool.Result {
	line := strings.Join(append([]string{name}, args...), " ")
	r.said = append(r.said, line)
	return r.answer(line)
}

// The Python is made once, from the first one that is new enough, and made
// again only for other packages. The programs are written anew each time.
func TestThePythonOfATrainingIsMadeOnce(t *testing.T) {
	t.Parallel()
	fs := afero.NewMemMapFs()
	r := &ran{answer: func(line string) tool.Result {
		switch {
		case strings.HasPrefix(line, "/opt/homebrew/bin/python3 -c"):
			return tool.Result{Code: 1}
		case strings.Contains(line, "learn.py"):
			return tool.Result{Stdout: "{}"}
		}
		return tool.Result{}
	}}
	tr := Trainer{Fs: fs, Dir: "/t", Run: r.run}
	for range 2 {
		if out, err := tr.Do(t.Context(), "learn.py", "/m.gguf", "/t/course"); err != nil || string(out) != "{}" {
			t.Fatalf("the training gave %q, %v", out, err)
		}
	}
	work := "/t/python/bin/python -s -E /t/learn.py /m.gguf /t/course"
	if len(r.said) != 7 || r.said[2] != "/usr/local/bin/python3 -m venv /t/python" || r.said[4] != work || r.said[6] != work {
		t.Errorf("the programs run were %q", r.said)
	}
	if !strings.Contains(r.said[3], "--require-hashes") || !strings.Contains(r.said[3], "--only-binary=:all:") || !strings.Contains(r.said[3], "--no-deps") {
		t.Errorf("the packages were installed by %q", r.said[3])
	}
	// Homebrew took away the Python it was made from.
	starts := r.answer
	r.answer = func(line string) tool.Result {
		if strings.Contains(line, "import mlx") {
			return tool.Result{Code: 127}
		}
		return starts(line)
	}
	r.said = nil
	if _, err := tr.Do(t.Context(), "learn.py", "/m.gguf", "/t/course"); err != nil || !slices.Contains(r.said, "/usr/local/bin/python3 -m venv /t/python") {
		t.Errorf("with its Python gone the programs run were %q, %v", r.said, err)
	}
	r.answer = starts
	if err := afero.WriteFile(fs, "/t/built", []byte("numpy==1.0"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.said = nil
	if _, err := tr.Do(t.Context(), "learn.py", "/m.gguf", "/t/course"); err != nil || !slices.Contains(r.said, "/usr/local/bin/python3 -m venv /t/python") {
		t.Errorf("for other packages the programs run were %q, %v", r.said, err)
	}
}

// What went wrong is said by the program's own last line, and a Python that was
// not made whole is made again.
func TestATrainingThatGoesWrongSaysWhy(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ fails, says, want string }{
		{"-c", "", "the training needs Python 3.12 to 3.14, which Homebrew brings"},
		{"pip install", "Looking\nERROR: no network\n", "the training's Python could not be made: ERROR: no network"},
		{"learn.py", "", "the training stopped: it did not say why"},
	} {
		fs := afero.NewMemMapFs()
		r := &ran{answer: func(line string) tool.Result {
			if strings.Contains(line, c.fails) {
				return tool.Result{Code: 1, Stderr: c.says}
			}
			return tool.Result{}
		}}
		_, err := Trainer{Fs: fs, Dir: "/t", Run: r.run}.Do(t.Context(), "learn.py", "/m.gguf")
		if err == nil || err.Error() != c.want {
			t.Errorf("with %q failing it says %v, want %s", c.fails, err, c.want)
		}
		if made, _ := afero.Exists(fs, "/t/built"); made != (c.fails == "learn.py") {
			t.Errorf("with %q failing the Python counts as made: %v", c.fails, made)
		}
	}
}

// Every package is held to one version and to its files' hashes.
func TestThePackagesOfATrainingArePinned(t *testing.T) {
	t.Parallel()
	pins, err := files.ReadFile("requirements.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"mlx", "mlx-metal", "mlx-lm", "numpy"} {
		if !strings.Contains(string(pins), "\n"+name+"==") {
			t.Errorf("%s is not pinned", name)
		}
	}
	if n := strings.Count(string(pins), "--hash=sha256:"); n < 10 {
		t.Errorf("only %d files are pinned", n)
	}
}

// Only the words to learn from count in a lesson, every other letter comes back as it
// was, and no page can write a sign of the model's own.
//
// On the real disk: the programs are Python, which is run on them.
func TestOnlyTheWordsToLearnFromCount(t *testing.T) {
	t.Parallel()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("there is no Python here")
	}
	if out, err := exec.CommandContext(t.Context(), python, "-B", "testdata/cut_test.py", ".").CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
