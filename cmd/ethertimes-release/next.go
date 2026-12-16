package main

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A channel to publish for: main, or an open pull request and its branch.
type channelOf struct {
	name, branch string
	// number is the pull request's, 0 for main.
	number int
}

// waitingBuild is a channel's newest finished build that is not up yet.
type waitingBuild struct {
	channel channelOf
	run     buildRun
	// refused is a build whose publish failed before and said so on its
	// commit. It is tried again only when asked, after every other.
	refused bool
}

// publishNext looks at every channel, main and each open pull request, and
// says which build to publish now: the newest finished build of a channel
// that is not up yet. It does not matter which build's start or end ran
// it, or how many runs GitHub dropped or cancelled before it, since each
// run looks at all of them. One build is published a run, so the steps
// that hold a key stay apart from the one that reads the build, and more
// says whether another waits, for the run to start publish.yml once more
// when it has put this one up. A build whose publish failed, and said so
// on its commit, is left alone: a refusal fails the same way every time,
// and trying it on every run would cost each run a minute and a red
// mark. It is tried again, after every other, when publish.yml is
// started by hand with retry, or by the channel's next push. See
// docs/decisions/2026-12-14-how-a-build-reaches-the-app.md.
func publishNext(gh gitHub, retry bool, log io.Writer) (plan, error) {
	var p plan
	if !hasKey() {
		p.notice = "No update key yet, so nothing is published. See docs/UPDATES.md, The keys."
		p.set("run", "false")
		return p, nil
	}
	waiting, err := waitingBuilds(gh, retry, log)
	if err != nil {
		return p, err
	}
	for i, w := range waiting {
		next, err := publishPlan(gh, w.run.id, w.channel.branch, w.run.commit)
		if err != nil {
			// Said on its commit, so it waits behind the rest from now on.
			fmt.Fprintf(log, "%s: %s is not published: %v\n", w.channel.name, w.run.commit, err)
			if err := notPublished(gh, w.run.commit, []byte(err.Error()), ""); err != nil {
				fmt.Fprintf(log, "saying so on %s failed: %v\n", w.run.commit, err)
			}
			continue
		}
		if !next.runs() {
			fmt.Fprintf(log, "%s: %s\n", w.channel.name, next.notice)
			continue
		}
		next.set("from", w.run.id)
		next.set("sha", w.run.commit)
		// When the run that built it was made, which a run made again
		// keeps, signed as the build's order, see updates.Order.
		next.set("made", w.run.created.UTC().Format(time.RFC3339))
		more := slices.ContainsFunc(waiting[i+1:], func(o waitingBuild) bool { return !o.refused })
		next.set("more", strconv.FormatBool(more))
		return next, nil
	}
	p.notice = "Every channel's newest finished build is up, so there is nothing to publish."
	p.set("run", "false")
	return p, nil
}

// runs says whether a plan says to publish.
func (p plan) runs() bool {
	return slices.Contains(p.outputs, [2]string{"run", "true"})
}

// waitingBuilds are the channels' newest finished builds that are not up
// yet, main first, then the pull requests by number, and, with retry,
// those whose publish failed before at the end.
func waitingBuilds(gh gitHub, retry bool, log io.Writer) ([]waitingBuild, error) {
	open, err := gh.pulls()
	if err != nil {
		return nil, err
	}
	// A branch's builds are of the pull request pullOf finds for it, the
	// first GitHub lists. A second pull request of the same branch has no
	// build of its own, and taking it as one would publish the first's
	// build again on every run.
	var channels []channelOf
	seen := map[string]bool{"main": true}
	for _, p := range open {
		if seen[p.branch] {
			fmt.Fprintf(log, "pr-%d: its branch %s is another pull request's, whose builds it is\n", p.number, p.branch)
			continue
		}
		seen[p.branch] = true
		channels = append(channels, channelOf{name: fmt.Sprintf("pr-%d", p.number), branch: p.branch, number: p.number})
	}
	channels = append(channels, channelOf{name: "main", branch: "main"})
	slices.SortFunc(channels, func(a, b channelOf) int { return cmp.Compare(a.number, b.number) })
	built, err := builtCommits(gh)
	if err != nil {
		return nil, err
	}
	var waiting []waitingBuild
	for _, c := range channels {
		r, ok, err := gh.finished(c.branch)
		if err != nil {
			return nil, fmt.Errorf("the builds of %s cannot be read: %w", c.branch, err)
		}
		if !ok {
			continue
		}
		from := built[c.name]
		if from != "" && strings.HasPrefix(r.commit, from) {
			continue
		}
		// A build that is up already of a newer commit stays: one of an
		// older commit, run again, never takes its place.
		if from != "" {
			if status, err := gh.compare(r.commit, from); err == nil && status == "ahead" {
				fmt.Fprintf(log, "%s: %s is up already, which is newer than %s\n", c.name, from, r.commit)
				continue
			}
		}
		state, err := gh.ready(r.commit)
		if err != nil {
			fmt.Fprintf(log, "%s: what became of the publish of %s cannot be read: %v\n", c.name, r.commit, err)
		}
		if state == "failure" && !retry {
			fmt.Fprintf(log, "%s: the publish of %s failed before, see its Ready to update to. Start publish.yml by hand with retry to try it again\n", c.name, r.commit)
			continue
		}
		fmt.Fprintf(log, "%s: the build of %s, run %s, is not up yet\n", c.name, r.commit, r.id)
		waiting = append(waiting, waitingBuild{channel: c, run: r, refused: state == "failure"})
	}
	slices.SortStableFunc(waiting, func(a, b waitingBuild) int {
		switch {
		case a.refused == b.refused:
			return 0
		case a.refused:
			return 1
		default:
			return -1
		}
	})
	return waiting, nil
}

// builtCommits are the commits each channel's build was made from, as
// their entries in the release say.
func builtCommits(gh gitHub) (map[string]string, error) {
	all, err := gh.assets()
	if err != nil {
		return nil, err
	}
	built := map[string]string{}
	for _, a := range all {
		channel, ok := strings.CutPrefix(a.name, "channel-")
		if !ok || !strings.HasSuffix(channel, ".json") {
			continue
		}
		commit, err := entryCommit(gh, a)
		if err != nil {
			return nil, err
		}
		built[strings.TrimSuffix(channel, ".json")] = commit
	}
	return built, nil
}
