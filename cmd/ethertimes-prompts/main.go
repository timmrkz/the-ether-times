// Command ethertimes-prompts tests the prompts on the stories the user
// already decided about, this checkout against main, see internal/prompts.
// It runs when the user asks for it, and it is no part of the app.
//
//	make prompts PROMPT=judge FROM="a report.zip" KEEP=a-folder
//	make prompts
//
// The second reads the app's own folder, on the user's Mac. It only reads, and
// writes nothing but the answers it keeps to use again. The app has to be
// quit there: two copies of the language model do not fit in 32 GB.
package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"ethertimes/engine"
	"ethertimes/engine/runlog"
	"ethertimes/internal/prompts"

	"github.com/spf13/afero"
)

// options is what the command was asked.
type options struct {
	prompt, from, base, url, model, server, keep, texts string
	stories, skip, times                                int
	show                                                bool
	// set and out are how one checkout asks the other's: the stories in the
	// file set are asked, the answers written to the file out, and nothing
	// is compared.
	set, out string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	// The last two are a Terminal window closed, which would leave a
	// llama-server and a checkout behind.
	defer stop()
	var o options
	flag.StringVar(&o.prompt, "prompt", "", "the prompt to test, judge, write or plan, all when empty")
	flag.StringVar(&o.from, "from", "", "the app's folder, or a report of a problem, a zip or its folder, the app's folder on this machine when empty")
	flag.StringVar(&o.base, "base", "origin/main", "the version to compare with, empty for none")
	flag.IntVar(&o.stories, "stories", 0, "about how many stories to ask about, 60 for the judge, 12 for Write and 20 for the plan when 0")
	flag.IntVar(&o.skip, "skip", 0, "leave out the newest days a test of this many stories asks about, to try a version on others than it was chosen on")
	flag.IntVar(&o.times, "times", 0, "how often to ask about each, once when 0")
	flag.BoolVar(&o.show, "show", false, "show each story with every answer too, for your own screen only")
	flag.StringVar(&o.url, "url", "", "a llama-server that runs already, in place of one started here")
	flag.StringVar(&o.model, "model", "", "the language model's file, the one picked in Settings when empty")
	flag.StringVar(&o.server, "server", "", "the llama-server to start, the one make put in bin when empty")
	flag.StringVar(&o.keep, "keep", "", "the folder answers are kept in to be used again, one beside the app's caches when empty")
	flag.StringVar(&o.texts, "texts", "", "a file of new words of items by their IDs, in JSON, each with a title and a text, for a change to what goes into a prompt: this checkout is asked with them, the base with those the items have")
	flag.StringVar(&o.set, "set", "", "")
	flag.StringVar(&o.out, "out", "", "")
	flag.Parse()
	if err := run(ctx, os.Stdout, o); err != nil {
		fmt.Fprintln(os.Stderr, "prompts:", err)
		os.Exit(1)
	}
}

// defaults is how many stories a prompt is asked about, and how often each.
// The judge's one answer holds how likely every score was. Write's test is as
// large as a cloud session gets through in about two hours a version: more
// stories say more than the same ones asked again.
var defaults = map[string]struct{ stories, times int }{
	prompts.Judge: {60, 1},
	prompts.Write: {12, 1},
	prompts.Plan:  {20, 1},
}

func run(ctx context.Context, w io.Writer, o options) error {
	folder, err := open(&o)
	if err != nil {
		return err
	}
	if o.set != "" {
		var set prompts.Set
		if err := read(o.set, &set); err != nil {
			return err
		}
		if _, ok := defaults[set.Prompt]; !ok {
			// The newer version tests a prompt this one does not yet.
			return write(o.out, nil)
		}
		answers, err := ask(ctx, o, folder, set, "before")
		if err != nil {
			return err
		}
		return write(o.out, answers)
	}
	if o.texts != "" {
		var texts map[string]prompts.Reworded
		if err := read(o.texts, &texts); err != nil {
			return err
		}
		if err := folder.Reword(texts); err != nil {
			return err
		}
	}
	names := []string{prompts.Judge, prompts.Write, prompts.Plan}
	if o.prompt != "" {
		if _, ok := defaults[o.prompt]; !ok {
			return fmt.Errorf("there is no prompt %q to test, only judge, write and plan", o.prompt)
		}
		names = []string{o.prompt}
	}
	fmt.Fprintf(w, "Read %s\n", folder.Says())
	if folder.Bare && o.prompt != prompts.Write {
		fmt.Fprintln(w, "This report does not say what Settings says to the language model, so the questions are made of what the app comes with, not of your editorial brief and house style.")
	}
	if o.prompt != prompts.Write {
		fmt.Fprint(w, folder.Judged())
	}
	for _, name := range names {
		err := test(ctx, w, o, folder, name)
		if o.prompt == "" && errors.Is(err, prompts.ErrNoTest) {
			// Asked for every prompt, the report still tests those it can.
			fmt.Fprintf(w, "\n%s is left out: %v\n", name, err)
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// test runs one prompt in both versions and prints how they compare.
func test(ctx context.Context, w io.Writer, o options, folder *prompts.Folder, name string) error {
	if o.stories == 0 {
		o.stories = defaults[name].stories
	}
	if o.times == 0 {
		o.times = defaults[name].times
	}
	set, err := folder.Pick(name, o.stories, o.skip)
	if err != nil {
		return err
	}
	before, against, err := base(ctx, o, set)
	if err != nil {
		return err
	}
	after, err := ask(ctx, o, folder, set, "after")
	if err != nil {
		return err
	}
	rows := prompts.Compare(set, before, after)
	fmt.Fprintf(w, "\n%s, %d stories from %d days, each asked %s%s\n\n", name, len(set.Stories), set.Days(), map[bool]string{true: "once", false: strconv.Itoa(o.times) + " times"}[o.times == 1], against)
	fmt.Fprint(w, prompts.Table(rows))
	fmt.Fprintln(w, "\n"+prompts.Verdict(rows, before, after))
	if o.show {
		fmt.Fprint(w, prompts.Show(set, before, after))
	}
	return nil
}

// open reads the folder o names and settles what else both versions have to
// be asked with alike.
func open(o *options) (*prompts.Folder, error) {
	if o.from == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		o.from = filepath.Join(dir, "The Ether Times")
	}
	var err error
	if o.from, err = filepath.Abs(o.from); err != nil {
		return nil, err
	}
	if o.keep != "" {
		if o.keep, err = filepath.Abs(o.keep); err != nil {
			return nil, err
		}
	}
	var files fs.FS
	// The project's files name a report by an id with no .zip, so a file is
	// taken for one whatever it is called.
	if info, err := os.Stat(o.from); err != nil {
		return nil, err
	} else if !info.IsDir() {
		z, err := zip.OpenReader(o.from)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", o.from, err)
		}
		defer z.Close()
		files = z
	} else {
		// A root, so no link in the folder leads out of it.
		root, err := os.OpenRoot(o.from)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		files = root.FS()
	}
	folder, err := prompts.Read(files)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", o.from, err)
	}
	if o.url != "" {
		return folder, nil
	}
	if o.model == "" {
		if o.model = folder.Model; strings.HasPrefix(o.model, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			o.model = filepath.Join(home, o.model[2:])
		}
		// A report made on another machine names a model of that one.
		if _, err := os.Stat(o.model); err != nil {
			if o.model, err = engine.DefaultLocalModel(); err != nil {
				return nil, err
			}
		}
	}
	if o.server == "" {
		o.server = filepath.Join("bin", "llama-server")
	}
	if o.server, err = filepath.Abs(o.server); err != nil {
		return nil, err
	}
	return folder, nil
}

// ask asks this checkout's questions about the set.
func ask(ctx context.Context, o options, folder *prompts.Folder, set prompts.Set, which string) ([]prompts.Answer, error) {
	files := afero.NewOsFs()
	machine := engine.NewMachine(files)
	machine.UseSystem()
	defer machine.CloseModels()
	if known, ok := engine.LanguageModelByName(filepath.Base(o.model)); ok && known.FitsIn(engine.MachineMemory()) != engine.FitsWell {
		// A cloud session, whose memory holds the model once at most.
		machine.ReadInPlace()
	}
	eng := engine.NewEngine(runlog.New(io.Discard, false, false), machine)
	opts := engine.Options{LLMURL: o.url, LLMServer: o.server, LLMModel: o.model}
	r := &prompts.Runner{
		Folder: folder, Slots: 1, Files: files,
		Ask: func(ctx context.Context, q engine.Question) (engine.Answer, error) { return eng.Ask(ctx, opts, q) },
		Told: func(done, of int) {
			fmt.Fprintf(os.Stderr, "\r%s, %s: %d of %d", set.Prompt, which, done, of)
			if done == of {
				fmt.Fprintln(os.Stderr)
			}
		},
	}
	// An answer is kept only for a model this can tell from another, which
	// it cannot of a server it did not start.
	if o.url == "" {
		machine.StopLeftoverServer()
		version, err := exec.CommandContext(ctx, o.server, "--version").CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("%s does not say its version: %w", o.server, err)
		}
		if err := keep(r, o, string(version)); err != nil {
			return nil, err
		}
		r.Slots = machine.Slots(o.model)
	}
	return r.Run(ctx, set, max(o.times, 1))
}

// keep has r keep its answers, as those of the model o names and of the
// llama-server that says it is version. Its file is no measure: the same
// version built in another folder is of another size.
func keep(r *prompts.Runner, o options, version string) error {
	info, err := os.Stat(o.model)
	if err != nil {
		return err
	}
	r.Model = fmt.Sprintf("%s %d %s", filepath.Base(o.model), info.Size(), version)
	if r.Kept = o.keep; r.Kept == "" {
		caches, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		r.Kept = filepath.Join(caches, "The Ether Times", "prompts")
	}
	return r.Forget(time.Now())
}

// base is the answers of the version this checkout began from, asked by its
// own code in a checkout of its own, and what to call it. None when it is not
// asked for, or has no test of the prompts yet.
func base(ctx context.Context, o options, set prompts.Set) ([]prompts.Answer, string, error) {
	if o.base == "" {
		return nil, "", nil
	}
	commit, err := git(ctx, "merge-base", "HEAD", o.base)
	if err != nil {
		return nil, "", err
	}
	if _, err := git(ctx, "cat-file", "-e", commit+":cmd/ethertimes-prompts/main.go"); err != nil {
		return nil, ". The version before, " + commit[:7] + ", cannot be tested, it has no test of the prompts yet", nil
	}
	tmp, err := os.MkdirTemp("", "ethertimes-prompts-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(tmp)
	tree, in, out := filepath.Join(tmp, "source"), filepath.Join(tmp, "set.json"), filepath.Join(tmp, "answers.json")
	if err := write(in, set); err != nil {
		return nil, "", err
	}
	if _, err := git(ctx, "worktree", "add", "--detach", tree, commit); err != nil {
		return nil, "", err
	}
	// Also once ctx ended, or git keeps the name of a folder that is gone.
	defer func() { _, _ = git(context.WithoutCancel(ctx), "worktree", "remove", "--force", tree) }()
	// Built and then started, since go run passes no interrupt on, and the
	// program has its llama-server to stop.
	program := filepath.Join(tmp, "ethertimes-prompts")
	build := exec.CommandContext(ctx, "go", "build", "-o", program, "./cmd/ethertimes-prompts")
	build.Dir, build.Stdout, build.Stderr = tree, os.Stderr, os.Stderr
	if err := build.Run(); err != nil {
		return nil, "", fmt.Errorf("the version before, %s, could not be built: %w", commit[:7], err)
	}
	// These flags, the set and the answers are what one version hands
	// another, so none of them is ever renamed or given another meaning.
	cmd := exec.CommandContext(ctx, program, "-set", in, "-out", out,
		"-from", o.from, "-times", strconv.Itoa(o.times), "-url", o.url, "-model", o.model, "-server", o.server, "-keep", o.keep)
	cmd.Dir, cmd.Stdout, cmd.Stderr = tree, os.Stderr, os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	if err := cmd.Run(); err != nil {
		return nil, "", fmt.Errorf("the version before, %s, could not be tested: %w", commit[:7], err)
	}
	var answers []prompts.Answer
	if err := read(out, &answers); err != nil {
		return nil, "", err
	}
	if answers == nil {
		return nil, ". The version before, " + commit[:7] + ", has no test of this prompt yet", nil
	}
	return answers, ". Before is " + commit[:7] + ", after is this checkout", nil
}

func git(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", args...).Output()
	if failed := (*exec.ExitError)(nil); errors.As(err, &failed) {
		return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(failed.Stderr)))
	}
	return strings.TrimSpace(string(out)), err
}

func read(path string, into any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

func write(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}
