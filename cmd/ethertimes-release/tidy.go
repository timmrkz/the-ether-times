package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/updates"
)

// tidyRelease takes away what no app can reach any more, once a run of
// publish.yml has put up a build: the entry of a pull request that is not
// open any more, and every file of a build no entry points at that is
// over an hour old, see removeUnreachable. publish.yml runs it after its
// publish jobs, and only when one of them ran.
//
// It writes no channel list. The app takes its channels from GitHub's
// open pull requests and each build from its channel's entry, see
// docs/decisions/2026-12-18-the-app-asks-github.md. channels.json and its
// two copies stay on the release as they were last written, for the
// builds made before that, which read only the list and the entry of the
// channel they follow, see Source.fresher in such a build: an app of a
// pull request whose branch is older than the change still finds main
// that way.
func tidyRelease(gh gitHub, now time.Time, log io.Writer) error {
	all, err := gh.assets()
	if err != nil {
		return err
	}
	// Only when the open pull requests could be read, or a failure to read
	// them would take every entry away.
	open, err := gh.pulls()
	if err != nil {
		fmt.Fprintf(log, "the open pull requests cannot be read, so every entry stays: %v\n", err)
	}
	heads := map[string]bool{}
	for _, p := range open {
		heads[fmt.Sprintf("pr-%d", p.number)] = true
	}
	var kept []asset
	for _, a := range all {
		channel := entryChannel(a.name)
		// The entry of a pull request that is not open any more goes.
		// GitHub runs nothing for one closed while it conflicts with main,
		// so it kept its entry for good.
		if err == nil && strings.HasPrefix(channel, "pr-") && !heads[channel] {
			fmt.Fprintf(log, "taking away the entry of %s, which is not open\n", channel)
			if err := gh.remove(a); err != nil {
				return err
			}
			continue
		}
		kept = append(kept, a)
	}
	builds, err := entriesOf(gh, kept, true, log)
	if err != nil {
		return err
	}
	return removeUnreachable(gh, builds, now, log)
}

// entryChannel is the channel of a file of the release that is a
// channel's entry, channel-<channel>.json, or empty for any other file.
func entryChannel(name string) string {
	channel, ok := strings.CutPrefix(name, "channel-")
	if !ok {
		return ""
	}
	channel, ok = strings.CutSuffix(channel, ".json")
	if !ok || !updates.ValidChannel(channel) {
		return ""
	}
	return channel
}

// entriesOf is the build of every channel's entry among the files all,
// read the way the app reads one, see updates.ParseEntry, all of them
// at the same time, as the app reads them. An entry that does not read
// is left out and said in log, so its files go as no app is offered
// them. One that cannot be downloaded fails it when strict, since what it
// keeps is then not known. Not strict, it is left out too: the publish
// deletes an entry before the next takes its name, see put, so a burst of
// builds can find one missing for a moment, and basesFor loses only
// the patches against that one build, not every patch.
func entriesOf(gh gitHub, all []asset, strict bool, log io.Writer) ([]updates.Build, error) {
	var named []asset
	for _, a := range all {
		if entryChannel(a.name) != "" {
			named = append(named, a)
		}
	}
	datas, errs := make([][]byte, len(named)), make([]error, len(named))
	var wg sync.WaitGroup
	for i, a := range named {
		wg.Go(func() { datas[i], errs[i] = gh.download(a) })
	}
	wg.Wait()
	var builds []updates.Build
	for i, a := range named {
		if errs[i] != nil {
			if strict {
				return nil, errs[i]
			}
			fmt.Fprintf(log, "left out %s, which cannot be downloaded: %v\n", a.name, errs[i])
			continue
		}
		b, err := updates.ParseEntry(datas[i], entryChannel(a.name))
		if err != nil {
			fmt.Fprintf(log, "left out %s: %v\n", a.name, err)
			continue
		}
		builds = append(builds, b)
	}
	return builds, nil
}

// removeUnreachable takes away every zip no entry points at, the packed
// zip beside it, the parts of every build that is not a base, every
// piece and patch no remaining parts name, and what an upload that failed
// left, empty or under the name it went up with, see swapPrefix. builds
// are the builds of the entries. The bases are the builds a new build is patched against, see
// basesOf: the builds of the entries and the newest few that have none
// any more, whose parts and pieces pack reads to make the patches. Only
// the patches the entries' builds name stay, since no app is offered any
// other. Not at once: a publish that runs beside this may have uploaded a
// zip, parts, pieces or patches whose entry this has not seen yet, so
// only a file over an hour old goes. A piece or patch that goes all the
// same, because a publish found it there and did not upload it again,
// costs the app the piece of that one file, never the update, and the
// next publish that needs it uploads it again.
func removeUnreachable(gh gitHub, builds []updates.Build, now time.Time, log io.Writer) error {
	all, err := gh.assets()
	if err != nil {
		return err
	}
	kept, listed := map[string]bool{}, map[string]bool{}
	for _, b := range builds {
		kept[path.Base(b.URL)] = true
		kept[updates.PackedName(path.Base(b.URL))] = true
		listed[updates.PartsName(path.Base(b.URL))] = true
	}
	for _, name := range basesOf(builds, all) {
		kept[name] = true
	}
	// The pieces every kept parts file names, and the patches every listed
	// one names. A parts file that cannot be read keeps every piece and
	// patch, since nothing then says which may go.
	named, known := map[string]bool{}, true
	for _, a := range all {
		if !kept[a.name] || !strings.HasSuffix(a.name, ".parts.json") {
			continue
		}
		data, err := gh.download(a)
		var p updates.Parts
		if err == nil {
			err = json.Unmarshal(data, &p)
		}
		if err != nil {
			fmt.Fprintf(log, "reading %s failed, so every piece and patch stays: %v\n", a.name, err)
			known = false
			break
		}
		for _, part := range p.Parts {
			if part.Bytes != nil {
				continue
			}
			named[updates.PieceName(part.SHA256)] = true
			if !listed[a.name] {
				continue
			}
			for _, patch := range part.Patches {
				named[updates.PatchName(patch.From, part.SHA256)] = true
			}
		}
	}
	left, err := gh.leftovers()
	if err != nil {
		return err
	}
	for _, a := range slices.Concat(all, left) {
		build := strings.HasPrefix(a.name, "app-") &&
			(strings.HasSuffix(a.name, ".zip") || strings.HasSuffix(a.name, ".zip.zst") || strings.HasSuffix(a.name, ".parts.json"))
		piece := known && (strings.HasPrefix(a.name, "piece-") && strings.HasSuffix(a.name, ".zst") ||
			strings.HasPrefix(a.name, "patch-") && strings.HasSuffix(a.name, ".bsdiff"))
		empty := slices.Contains(left, a)
		if !(build && !kept[a.name]) && !(piece && !named[a.name]) && !strings.HasPrefix(a.name, swapPrefix) && !empty {
			continue
		}
		if now.Sub(a.created) > time.Hour {
			fmt.Fprintf(log, "removing %s\n", a.name)
			if err := gh.remove(a); err != nil {
				fmt.Fprintf(log, "removing %s failed: %v\n", a.name, err)
			}
		}
	}
	return nil
}
