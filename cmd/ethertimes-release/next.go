package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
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
	// again says its publish failed before and is tried again, with
	// retry, so its commit still carries the failure.
	again bool
}

// publishWaiting looks at every channel, main and each open pull request,
// and names those whose newest finished build is not up yet, for
// publish.yml to publish each of them at the same time, in a job of its
// own. It does not matter which build's end ran it, or how many runs
// GitHub dropped before it, since each run looks at all of them. It
// reads and writes nothing else, so the job it runs in holds no key and no
// token that can write. A build whose publish failed, and said so on its
// commit, is left out: a refusal fails the same way every time, and
// trying it on every run would cost each run a minute and a red mark. It
// is tried again when publish.yml is started by hand with retry, or by
// the channel's next push. See
// docs/decisions/2026-12-14-how-a-build-reaches-the-app.md.
func publishWaiting(gh gitHub, retry bool, log io.Writer) (plan, error) {
	var p plan
	waiting, err := waitingBuilds(gh, retry, "", log)
	if err != nil {
		return p, err
	}
	names := []string{}
	for _, w := range waiting {
		names = append(names, w.channel.name)
	}
	list, _ := json.Marshal(names)
	p.set("channels", string(list))
	if len(names) == 0 {
		p.notice = "Every channel's newest finished build is up, so there is nothing to publish."
	}
	return p, nil
}

// publishNext says which build of one channel to publish now: its newest
// finished build, when that is not up yet. publish.yml runs it in each
// channel's own job, once that job holds the channel's queue, so it reads
// again what publishWaiting read before: a job of an earlier run may have
// put the build up in the meantime, or a newer build of the channel may
// have finished, and the job then publishes that one. One build is
// published a job, so the steps that hold a key stay apart from the one
// that reads the build.
func publishNext(gh gitHub, channel string, retry bool, log io.Writer) (plan, error) {
	var p plan
	if !hasKey() {
		p.notice = "No update key yet, so nothing is published. See docs/UPDATES.md, The keys."
		p.set("run", "false")
		return p, nil
	}
	if channel == "" {
		return p, errors.New("say which channel with -channel")
	}
	waiting, err := waitingBuilds(gh, retry, channel, log)
	if err != nil {
		return p, err
	}
	for _, w := range waiting {
		next, err := publishPlan(gh, w.run.id, w.channel.branch, w.run.commit)
		if err != nil {
			// Said on its commit, so it is left alone from now on.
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
		if w.again {
			// The commit still says its publish failed, and every list
			// written while this one runs would say so, issue #42. It
			// says Being published until the publish ends, well or not,
			// and again tells the steps after this one to say which.
			if err := gh.setReady(w.run.commit, "pending", "Being published again", ""); err != nil {
				fmt.Fprintf(log, "saying on %s that it is published again failed: %v\n", w.run.commit, err)
			}
			next.set("again", "true")
		}
		next.set("from", w.run.id)
		next.set("sha", w.run.commit)
		// When the run that built it was made, which a run made again
		// keeps, signed as the build's order, see updates.Order.
		next.set("made", w.run.created.UTC().Format(time.RFC3339))
		return next, nil
	}
	p.notice = channel + "'s newest finished build is up, or it has none, so there is nothing to publish."
	p.set("run", "false")
	return p, nil
}

// runs says whether a plan says to publish.
func (p plan) runs() bool {
	return slices.Contains(p.outputs, [2]string{"run", "true"})
}

// waitingBuilds are the channels' newest finished builds that are not up
// yet, main first, then the pull requests by number, with retry those
// whose publish failed before too. With only, it reads that
// channel alone.
func waitingBuilds(gh gitHub, retry bool, only string, log io.Writer) ([]waitingBuild, error) {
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
	if only != "" {
		channels = slices.DeleteFunc(channels, func(c channelOf) bool { return c.name != only })
	}
	built, err := builtCommits(gh, only)
	if err != nil {
		return nil, err
	}
	var waiting []waitingBuild
	for _, c := range channels {
		r, ok, err := gh.finished(c.branch, built[c.name])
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
		waiting = append(waiting, waitingBuild{channel: c, run: r, again: state == "failure"})
	}
	return waiting, nil
}

// builtCommits are the commits each channel's build was made from, as
// their entries in the release say, or only one channel's, which reads
// one entry and not every one.
func builtCommits(gh gitHub, only string) (map[string]string, error) {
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
		if only != "" && channel != only+".json" {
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
