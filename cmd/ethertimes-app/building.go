package main

// Build on this Mac, the second way a newer build comes, picked by the
// icon of the button on Updates. Everything else works as it does for a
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
	"path/filepath"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"ethertimes/engine/tool"
	"ethertimes/updates"
	"ethertimes/updates/build"
	"ethertimes/updates/github"
)

// buildPath is the folders a build's programs are looked for in, before
// the app's own path. An app opened from Finder has only the system's
// folders on its path, and Homebrew puts Go, Node and the rest in its
// own: /opt/homebrew on Apple silicon, /usr/local on Intel and for Go's
// own installer.
var buildPath = []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/local/go/bin"}

// setUpBuilds gives the app its builder, when this build updates itself
// and the Mac has what a build needs, see canBuildHere. key is the GitHub
// token from Settings, which the open pull requests are read with, ""
// when there is none.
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
		Run:    programs{tool.Runner{Group: true}},
		Fs:     afero.NewOsFs(),
		Step:   c.stepped,
	}
	if !canBuildHere(b) {
		return
	}
	c.builder = b
	c.state.CanBuild = true
}

// programs starts a build's programs, git, make and ditto, through the
// engine's one runner, each in a group of its own, so a build that is
// stopped ends with every program make started, at Background.
type programs struct{ tool.Runner }

func (p programs) Run(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	return p.Combined(ctx, dir, env, name, args...)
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
		// The channels of the new mode, as far as they were read. One that
		// had no build when GitHub's were last read may have one by now, so
		// that is said again only once this look has read its entry.
		c.list.NoBuild = nil
		c.listLocked(s)
	})
	c.picking.Unlock()
	theLog.line(zerolog.InfoLevel, "updates").Str("mode", modeName(mode)).Msg("the way updates come was picked, and a newer build is looked for")
	if updates.Followed(c.picked(), c.own) == "" {
		return nil
	}
	if !c.loop() {
		go behind("updates", aLook, c.check)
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

// newerThanHere says whether GitHub's build rel may take the place of the
// build running, when that was made on this Mac. A build of another
// channel always may: the person picked it to be on it, and which of the
// two is newer says nothing. Tim built a pull request here, merged it and
// picked main on 22 December 2026, and was kept on the pull request's
// build until main's newest commit was built. GitHub's build of the
// commit running always may too: it is the same code, signed with the
// Developer ID, so macOS keeps the app's permissions, which a build made
// here does not. Tim switched back to Update from GitHub on 19 December
// 2026 to have it, and was told Up to date.
//
// On its own channel, a build made here is of a commit GitHub may not
// have built yet, and a build published before may be older. Which
// commit came first only git knows, so GitHub's build of another commit
// is taken only when it is of the channel's newest commit, the one
// GitHub's git server names, or with no git on this Mac any more GitHub's
// API: until then the build made here stays. Should neither answer, it
// stays too. Tim got GitHub's build of the commit before put in its
// place, which went in when he quit.
//
// A yes holds for as long as the app runs: an entry never goes back to an
// older build, see updates.Order, so every later one is newer too. Asked
// again after a push, the answer was no, and the build that was ready was
// thrown away.
func (c *updating) newerThanHere(ctx context.Context, rel *updater.Release) bool {
	c.mu.Lock()
	here, running, b, passed := c.state.Here, c.state.Commit, c.builder, c.passedHere
	c.mu.Unlock()
	if !here || rel.Channel != c.own || passed {
		return true
	}
	commit, _ := rel.Metadata["commit"].(string)
	if !sameCommit(commit, running) && !c.isNewest(ctx, b, commit) {
		return false
	}
	c.mu.Lock()
	c.passedHere = true
	c.mu.Unlock()
	return true
}

// isNewest says whether commit is the newest of this build's own channel,
// as git names it through b, nil with no git on this Mac.
func (c *updating) isNewest(ctx context.Context, b localBuilder, commit string) bool {
	// With no git to ask on this Mac any more, GitHub's API names the
	// channel's newest commit, with the token from Settings.
	newest := func(ctx context.Context, channel string) (string, error) {
		if c.github == nil {
			return "", errors.New("no GitHub to ask")
		}
		return c.github.Head(ctx, channel)
	}
	if b != nil {
		newest = b.Newest
	}
	head, err := newest(ctx, c.own)
	return err == nil && sameCommit(head, commit)
}

// checkBuild is a look in the mode build: the channel's newest commit,
// asked of GitHub's git server, built here when it is not the one
// running. The open pull requests are read first, from GitHub's API, for
// what the page lists and for the one check of trust a build here has: a
// pull request is built only when its branch is in this repository, which
// a fork's never is. Main is always this repository's. The channel list,
// which the workflows write, plays no part: on 18 December 2026 they had
// used up their calls to GitHub, no build of pull request 209 was
// published, and Tim could not build it here.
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
	// Whether a pull request is ours never changes, so one found to be is
	// built even while GitHub's API cannot be asked.
	c.mu.Lock()
	known := c.ours[channel]
	c.mu.Unlock()
	pulls, err := c.readPulls(ctx)
	switch {
	case channel == "main":
	case err != nil && !known:
		if ctx.Err() == context.Canceled {
			return
		}
		fail("Could not read the open pull requests from GitHub, so nothing was built. Try again in a few minutes.", err)
		return
	case err == nil:
		// Merged or closed, or a fork's, which is not listed: the state
		// already says it has gone.
		if p, ok := github.Find(pulls, channel); !ok || !p.Ours {
			c.drop(round)
			mine(func(s *UpdateState) { s.Checked = time.Now() })
			return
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
	failedHere, why := c.builtFailed.commit == commit, c.builtFailed.why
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
		// Whatever the look before could not do, this one could.
		mine(func(s *UpdateState) {
			s.Problem, s.Detail = "", ""
			s.Checked = time.Now()
		})
		return
	case failedHere && !hand:
		mine(func(s *UpdateState) {
			notBuilt(s, commit, why)
			s.Checked = time.Now()
		})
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
		}
		s.Problem, s.Detail = "", ""
		s.Checked = time.Now()
	})
	began := time.Now()
	built, err := c.builder.Build(ctx, channel, commit)
	if err != nil {
		if ctx.Err() == context.Canceled {
			return
		}
		why := plainUpdateError(err)
		c.mu.Lock()
		c.builtFailed.commit, c.builtFailed.why = commit, why
		c.mu.Unlock()
		theLog.line(zerolog.WarnLevel, "updates").Str("channel", channel).Str("commit", commit).Err(err).Msg("the build here failed")
		if !swap {
			c.drop(round)
		}
		mine(func(s *UpdateState) { notBuilt(s, commit, why) })
		return
	}
	var gone staged
	c.change(func(s *UpdateState) {
		if c.round != round {
			gone = built
			return
		}
		gone, c.held = c.held, built
		c.builtFailed.commit, c.builtFailed.why = "", ""
		if c.relaunching || c.leaving {
			gone = nil
		}
		s.Phase, s.Next, s.NextName, s.NextCommit, s.Step = "ready", built.Version, "", built.Commit, ""
		s.Problem, s.Detail = "", ""
	})
	unstage(gone)
	theLog.line(zerolog.InfoLevel, "updates").Str("channel", channel).Str("build", built.Version).Str("file", built.App).
		Dur("took", time.Since(began)).Msg("the build made here is ready for Relaunch")
	c.sayReady()
}

// notBuilt says in s that the build of commit made here failed, and why.
// A build that is ready still is, and the line under it says the newer
// commit did not build. Every look that finds the commit still the newest
// says it, since a look before it that could not reach GitHub said that in
// its place. Check, or Retry with nothing ready, builds it again.
func notBuilt(s *UpdateState, commit, why string) {
	again := "Check"
	if s.Phase != "ready" {
		s.Phase, s.Step = "failed", ""
		again = "Retry"
	}
	s.Problem, s.Detail = commit[:7]+" did not build. "+again+" builds it again.", why
}
