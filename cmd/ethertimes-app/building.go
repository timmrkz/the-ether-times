package main

// Build on this Mac, the second way a newer build comes, picked by the
// arrow of the button on Updates. Everything else works as it does for a
// build from GitHub: the app looks every minute and on Check, gets the
// channel's newest commit by itself, holds it ready and offers Relaunch.
// Only the getting differs, a build made here in place of a download, by
// updates/build. See docs/UPDATES.md, Built on this Mac, and
// docs/decisions/2026-12-17-a-build-made-on-the-mac.md.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"

	"ethertimes/updates"
	"ethertimes/updates/build"
)

// buildPath is the folders a build's programs are looked for in, before
// the app's own path. An app opened from Finder has only the system's
// folders on its path, and Homebrew puts Go, Node and the rest in its
// own: /opt/homebrew on Apple silicon, /usr/local on Intel and for Go's
// own installer.
var buildPath = []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/local/go/bin"}

// setUpBuilds gives the app its builder, when this build updates itself
// and the Mac has what a build needs, see canBuildHere.
func (c *updating) setUpBuilds(exe string) {
	// A mode kept from before, on a Mac that has since lost a tool, is
	// GitHub's until the tool is back.
	defer func() {
		if c.builder == nil {
			c.state.Mode = ""
		}
	}()
	if c.u == nil {
		return
	}
	caches, err := os.UserCacheDir()
	if err != nil {
		return
	}
	env := append(os.Environ(), "PATH="+strings.Join(append(buildPath, os.Getenv("PATH")), string(os.PathListSeparator)))
	b := &build.Builder{
		Repo:   updates.Repository,
		Dir:    filepath.Join(caches, "The Ether Times", "source"),
		Beside: stagingFolder(exe),
		Env:    env,
		Run:    programs{},
		Fs:     afero.NewOsFs(),
		Step:   c.stepped,
	}
	if !canBuildHere(b) {
		return
	}
	c.builder = b
	c.state.CanBuild = true
}

// programs starts a build's programs, git, make and ditto, and gives
// what they wrote.
type programs struct{}

func (programs) Run(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = dir, env
	return cmd.CombinedOutput()
}

// mode is how a newer build comes now.
func (c *updating) mode() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state.Mode
}

// stepped says which step a build is at, on the page.
func (c *updating) stepped(step string) {
	c.change(func(s *UpdateState) {
		if s.Phase == "building" {
			s.Step = step
		}
	})
}

// SetMode picks how a newer build comes, "" from GitHub or "build" made
// here, keeps the pick and looks at once the new way. A click shows at
// once, as a pick of a channel does: the page says Checking before the
// look has begun.
func (c *updating) SetMode(mode string) error {
	if mode != "" && mode != "build" {
		return fmt.Errorf("%q is no way to update", mode)
	}
	if c.u == nil {
		return errors.New(c.state.Off)
	}
	if mode == "build" && c.builder == nil {
		return errors.New("this Mac cannot build the app: it needs Xcode's command line tools, Go and Node")
	}
	c.picking.Lock()
	if c.saveMode != nil {
		if err := c.saveMode(mode); err != nil {
			c.picking.Unlock()
			return err
		}
	}
	c.mu.Lock()
	c.round++
	c.byHand = true
	if c.stop != nil {
		c.stop()
	}
	c.mu.Unlock()
	c.change(func(s *UpdateState) {
		s.Mode = mode
		if s.Phase != "gone" {
			s.Phase = "checking"
		}
		s.Problem, s.Detail, s.Step = "", "", ""
		s.Next, s.NextName, s.NextCommit, s.Written, s.Total = "", "", "", 0, 0
	})
	c.picking.Unlock()
	theLog.line(zerolog.InfoLevel, "updates").Str("mode", modeName(mode)).Msg("the way updates come was picked, and a newer build is looked for")
	if updates.Followed(c.picked(), c.own) == "" {
		return nil
	}
	if !c.loop() {
		go c.check()
	}
	return nil
}

func modeName(mode string) string {
	if mode == "build" {
		return "built on this Mac"
	}
	return "from GitHub"
}

// sameCommit says whether two commits are one, either shortened.
func sameCommit(a, b string) bool {
	n := min(len(a), len(b))
	return n >= 7 && a[:n] == b[:n]
}

// checkBuild is a look in the mode build: the channel's newest commit,
// asked of GitHub's git server, built here when it is not the one
// running. The channel list is read first, for what the page lists and
// for the one check of trust a build here has: a pull request is built
// only when the list names it with a claim signed by the update key,
// which builds of this repository's own branches get and a fork's never
// do. Main is always this repository's.
func (c *updating) checkBuild(ctx context.Context, round int, hand bool, mine func(func(*UpdateState))) {
	channel := updates.Followed(c.picked(), c.own)
	fail := func(problem string, err error) {
		theLog.line(zerolog.WarnLevel, "updates").Str("channel", channel).Err(err).Msg("the build here could not be made")
		mine(func(s *UpdateState) {
			if s.Phase != "ready" {
				s.Phase = "failed"
			}
			s.Problem, s.Detail, s.Step = problem, plainUpdateError(err), ""
			s.Checked = time.Now()
		})
	}
	list, err := c.src.Fetch(ctx)
	switch {
	case err != nil && channel != "main":
		if ctx.Err() == context.Canceled {
			return
		}
		fail("Could not read the list of pull requests, so nothing was built. Try again in a few minutes.", err)
		return
	case err == nil:
		b, ok := list.Follow(c.picked(), c.own)
		if !ok {
			// Merged or closed, which the state already says.
			c.drop(round)
			mine(func(s *UpdateState) { s.Checked = time.Now() })
			return
		}
		if channel != "main" {
			installed, _ := b.AsStored()
			if err := updates.VerifyClaim(c.src.Key, installed); err != nil {
				fail("This pull request is not one of this repository's own, so it is not built here.", err)
				return
			}
		}
	}
	commit, err := c.builder.Newest(ctx, channel)
	if err != nil {
		if ctx.Err() == context.Canceled {
			return
		}
		fail("Could not reach GitHub. Check your internet connection.", err)
		return
	}
	c.mu.Lock()
	running := c.state.Commit
	mineNow := c.round == round
	have := mineNow && c.state.Phase == "ready" && sameCommit(c.state.NextCommit, commit)
	swap := mineNow && c.state.Phase == "ready"
	failedHere := c.builtFailed == commit
	c.mu.Unlock()
	switch {
	case sameCommit(running, commit):
		c.drop(round)
		mine(func(s *UpdateState) {
			s.Phase, s.Next, s.NextName, s.NextCommit, s.Written, s.Total, s.Step = "current", "", "", "", 0, 0, ""
			s.Problem, s.Detail = "", ""
			s.Checked = time.Now()
		})
		return
	case have:
		mine(func(s *UpdateState) { s.Checked = time.Now() })
		return
	case failedHere && !hand:
		// Said once, when it failed, and left as it stands until Check.
		mine(func(s *UpdateState) { s.Checked = time.Now() })
		return
	}
	// A build of this commit that went in and did not start is not made
	// again by itself, the way a download of it is not taken again.
	if !hand && c.failed != nil && strings.HasSuffix(c.failed(), updates.VersionOf("", channel, commit)) {
		c.drop(round)
		mine(func(s *UpdateState) {
			s.Phase, s.Next, s.NextName, s.NextCommit, s.Step = "unstarted", c.failed(), "", commit, ""
			s.Checked = time.Now()
		})
		return
	}
	theLog.line(zerolog.InfoLevel, "updates").Str("channel", channel).Str("commit", commit).Msg("the channel's newest commit is built here")
	mine(func(s *UpdateState) {
		if !swap {
			s.Phase, s.Next, s.NextName, s.NextCommit, s.Step = "building", "", "", commit, build.StepFetch
			s.Written, s.Total = 0, 0
			s.Problem, s.Detail = "", ""
		}
		s.Checked = time.Now()
	})
	began := time.Now()
	built, err := c.builder.Build(ctx, channel, commit)
	if err != nil {
		if ctx.Err() == context.Canceled {
			return
		}
		c.mu.Lock()
		c.builtFailed = commit
		c.mu.Unlock()
		theLog.line(zerolog.WarnLevel, "updates").Str("channel", channel).Str("commit", commit).Err(err).Msg("the build here failed")
		// A build that is ready still is. Check tries again.
		if swap {
			return
		}
		c.drop(round)
		mine(func(s *UpdateState) {
			s.Phase, s.Step = "failed", ""
			s.Problem, s.Detail = commit[:7]+" did not build. Retry builds it again.", plainUpdateError(err)
		})
		return
	}
	var gone staged
	c.change(func(s *UpdateState) {
		if c.round != round {
			gone = built
			return
		}
		gone, c.held = c.held, built
		c.builtFailed = ""
		if c.relaunching || c.leaving {
			gone = nil
		}
		s.Phase, s.Next, s.NextName, s.NextCommit, s.Step = "ready", built.Version, "", built.Commit, ""
		s.Problem, s.Detail = "", ""
	})
	unstage(gone)
	theLog.line(zerolog.InfoLevel, "updates").Str("channel", channel).Str("build", built.Version).Str("file", built.App).
		Dur("took", time.Since(began)).Msg("the build made here is ready for Relaunch")
}
