package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// The Mac's fuzzing saves its cache once a night, and every push to main
// saves seven more. After a day of pushes the night's cache is still
// there, with those of the two nights before and no older one, and so is
// every cache whose key names what it holds, since only the caches a newer
// one took the place of go. The keys are those the repository had on 28
// December 2026.
func TestADayOfPushesLeavesTheNightsCache(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{}
	at := now
	save := func(key string) {
		at = at.Add(time.Minute)
		gh.cached = append(gh.cached, cache{id: int64(len(gh.cached) + 1), key: key, size: 100_000_000, created: at})
	}
	const sum = "b4aa4f14567a27404de0a37604f5eb68a3cf40df189fd8d287a6364858f1276b"
	for _, night := range []string{"51770023898", "51930660997"} {
		save("fuzz-v2-macOS-nightly-" + night)
	}
	stay := []string{
		"fuzz-v2-macOS-nightly-52093030212", "fuzz-v2-macOS-nightly-52254410231", "fuzz-v2-macOS-nightly-52284138840",
		"go-v2-macos-macOS-" + commitOf(900),
		"gomod-Linux-" + sum, "gomod-macOS-" + sum, "node-cache-Linux-x64-npm-" + sum,
		"llama-macOS-arm64-562317099-2797606116", "llama-macOS-arm64-562317099-2797606117",
		"llama-macOS-arm64-562317099-2797606118", "llama-macOS-arm64-562317099-2797606119",
		"go-toolchain-macOS-X64-1.27.5", "speech-macOS-arm64-v2.0.4",
	}
	for _, key := range stay {
		save(key)
	}
	kinds := []string{"go-v2-build-Linux-", "go-v4-linux-Linux-0-", "go-v4-linux-Linux-1-", "fuzz-v3-Linux-", "go-v2-app-macOS-X64-"}
	for push := range 13 {
		for _, kind := range kinds {
			save(kind + commitOf(push))
		}
	}
	for _, kind := range kinds {
		for push := 10; push < 13; push++ {
			stay = append(stay, kind+commitOf(push))
		}
	}
	// GitHub's order is not relied on.
	slices.Reverse(gh.cached)

	if err := tidyCaches(gh, io.Discard); err != nil {
		t.Fatal(err)
	}

	var left []string
	for _, c := range gh.cached {
		left = append(left, c.key)
	}
	slices.Sort(left)
	slices.Sort(stay)
	if !slices.Equal(left, stay) {
		t.Errorf("left\n  %s\nwant\n  %s", strings.Join(left, "\n  "), strings.Join(stay, "\n  "))
	}
}

// commitOf is a commit's whole name, another for each n.
func commitOf(n int) string { return fmt.Sprintf("%040x", n) }

// A cache that is gone already is no failure. One GitHub refuses to take
// away fails the job, after every other was tried.
func TestACacheThatCannotBeTakenAwayFailsTheJobAtTheEnd(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		says error
		want string
	}{
		{"gone already", fmt.Errorf("DELETE: %w", errNotFound), ""},
		{"refused", errDown, "fuzz-v3-Linux-" + commitOf(1)},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			gh := &fakeGitHub{stuck: map[string]error{"fuzz-v3-Linux-" + commitOf(1): c.says}}
			for push := range 5 {
				gh.cached = append(gh.cached, cache{id: int64(push + 1), key: "fuzz-v3-Linux-" + commitOf(push), created: now.Add(time.Duration(push) * time.Minute)})
			}
			err := tidyCaches(gh, io.Discard)
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("said %v, want it to name %q", err, c.want)
			}
			if slices.ContainsFunc(gh.cached, func(k cache) bool { return k.key == "fuzz-v3-Linux-"+commitOf(0) }) {
				t.Error("the oldest cache, tried after the one that failed, is still there")
			}
		})
	}
}
