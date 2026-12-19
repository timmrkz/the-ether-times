package github

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"testing"
)

// Pull request 211 as GitHub answered it on 18 December 2026, merged,
// cut to the fields read.
//
//go:embed testdata/pull-merged.json
var pullMerged []byte

func TestWhatBecameOfAPullRequest(t *testing.T) {
	t.Parallel()
	g := newFakeGitHub(t, map[string][]byte{
		"pulls/240": pullOpen,
		"pulls/211": pullMerged,
		"pulls/212": bytes.Replace(bytes.Replace(pullOpen, []byte(`"clean"`), []byte(`"dirty"`), 1), []byte("240"), []byte("212"), 1),
		"pulls/213": bytes.Replace(bytes.Replace(pullMerged, []byte(`"2026-12-18T13:26:45Z"`), []byte("null"), 1), []byte("211"), []byte("213"), 1),
		"pulls/214": bytes.Replace(bytes.Replace(pullOpen, []byte(`"clean"`), []byte(`"unknown"`), 1), []byte("240"), []byte("214"), 1),
	})
	c := g.client("a-token")
	for _, w := range []struct {
		number int
		want   State
		ended  string
	}{
		{240, State{Open: true}, ""},
		{211, State{Merged: true}, "merged"},
		{212, State{Open: true, Conflict: true}, ""},
		{213, State{}, "closed"},
		// GitHub has not worked it out yet after a push.
		{214, State{Open: true, Unknown: true}, ""},
	} {
		got, err := c.State(context.Background(), w.number)
		if err != nil {
			t.Fatalf("%d: %v", w.number, err)
		}
		if got != w.want || got.Ended() != w.ended {
			t.Errorf("%d: %+v, ended %q", w.number, got, got.Ended())
		}
	}
	if _, err := c.State(context.Background(), 999); err == nil {
		t.Error("a pull request GitHub has not was read")
	}
	if _, err := g.client("").State(context.Background(), 240); !errors.Is(err, ErrNoKey) {
		t.Errorf("a pull request asked with no key: %v", err)
	}
}

// An answer about another pull request than the one asked, or in a state
// no pull request has, is an error and never taken as merged or closed.
func TestAnAnswerAboutAnotherPullRequestIsNotTaken(t *testing.T) {
	t.Parallel()
	if _, err := ParseState(pullOpen, 241); err == nil {
		t.Error("240's answer read as 241's")
	}
	if _, err := ParseState(bytes.Replace(pullOpen, []byte(`"open"`), []byte(`"gone"`), 1), 240); err == nil {
		t.Error("a state no pull request has was read")
	}
}

func FuzzParseState(f *testing.F) {
	f.Add(pullOpen, 240)
	f.Add(pullMerged, 211)
	f.Fuzz(func(t *testing.T, data []byte, number int) {
		s, err := ParseState(data, number)
		if err != nil {
			return
		}
		if s.Open && s.Merged || !s.Open && (s.Conflict || s.Unknown) || s.Conflict && s.Unknown {
			t.Fatalf("read %+v", s)
		}
	})
}
