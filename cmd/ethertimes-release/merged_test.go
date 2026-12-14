package main

import (
	"io"
	"strings"
	"testing"
)

// conflicts.yml builds each open pull request into main merged with main,
// and only those: one into another branch merges there.
func TestEveryOpenPullRequestIntoMainIsBuiltMergedWithMain(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{{number: 7, base: "main"}, {number: 8, base: "other"}, {number: 9, base: "main"}}}
	p, err := mainPulls(gh)
	if err != nil {
		t.Fatal(err)
	}
	if got := outputs(p)["pulls"]; got != "[7,9]" {
		t.Errorf("pulls=%s, want [7,9]", got)
	}
	if p, _ := mainPulls(&fakeGitHub{}); outputs(p)["pulls"] != "[]" {
		t.Errorf("with none open, pulls=%s, want [], which the workflow reads as nothing to build", outputs(p)["pulls"])
	}
}

// A pull request whose merge with main did not build is told once for
// each pair of commits, and one that conflicts in its text is left to
// tellConflicts, which names its files. Two that passed CI alone broke
// main together on 14 December (issue 78).
func TestAPullRequestWhoseMergeDoesNotBuildIsTold(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{
		open: []pull{
			{number: 70, head: "h70", base: "main"},
			{number: 71, head: "h71", base: "main"},
			{number: 72, head: "h72", base: "main"},
			{number: 73, head: "h73", base: "main"},
		},
		jobs: map[int64][]job{9: {
			{name: "merged with main (#70)", url: "https://job/70"},
			{name: "merged with main (#72)", url: "https://job/72"},
			{name: "merged with main (#73)", url: "https://job/73"},
			{name: "merged with main (#74)", url: "https://job/74"},
			{name: "pulls", url: "https://job/pulls"},
		}},
		said: map[int]string{73: "earlier\n" + unbuiltMark("h73", "m")},
	}
	g := &fakeCheckout{base: "m", conflicts: map[string][]string{"h72": {"go.mod"}}}
	if err := tellUnbuilt(gh, g, 9, "https://run/9", io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := told(gh, 70); len(got) != 1 || !strings.Contains(got[0], "https://job/70") || !strings.Contains(got[0], unbuiltMark("h70", "m")) {
		t.Errorf("#70, whose merge did not build, was told %q", got)
	}
	for _, n := range []int{71, 72, 73, 74} {
		if got := told(gh, n); len(got) > 0 {
			t.Errorf("#%d was told %q: it built, conflicts, was told already or is not open", n, got)
		}
	}
	// Told again only when either side moves.
	gh.said[70] = told(gh, 70)[0]
	gh.did = nil
	if err := tellUnbuilt(gh, g, 9, "https://run/9", io.Discard); err != nil {
		t.Fatal(err)
	}
	if len(gh.did) > 0 {
		t.Errorf("the same two commits were told again: %v", gh.did)
	}
	g.base = "m2"
	if err := tellUnbuilt(gh, g, 9, "https://run/9", io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := told(gh, 70); len(got) != 1 || !strings.Contains(got[0], unbuiltMark("h70", "m2")) {
		t.Errorf("after main moved, #70 was told %q", got)
	}
}

// The job name conflicts.yml gives each build is the one unbuilt reads.
func TestTheMergedJobNameReadsBack(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"merged with main (#86)":  "86",
		"merged with main (#)":    "",
		"merged with main (#8) x": "",
		"pulls":                   "",
	} {
		got := ""
		if m := mergedJob.FindStringSubmatch(name); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("%q read as %q, want %q", name, got, want)
		}
	}
}
