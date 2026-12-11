package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/afero"

	"ethertimes/internal/browser"
)

// chromeWith is ~/Library/Application Support in memory with Chrome's
// Local State holding these profiles, folder to name.
func chromeWith(t *testing.T, profiles string) *browserFiles {
	t.Helper()
	fsys := afero.NewMemMapFs()
	state := `{"profile":{"info_cache":{` + profiles + `}}}`
	if err := afero.WriteFile(fsys, "/support/Google/Chrome/Local State", []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	return &browserFiles{fs: fsys, support: "/support"}
}

func TestLinksOpenInTheProfileChosenAndOnlyOneThatIsThere(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), browsers: chromeWith(t, `"Default":{"name":"Personal"},"Profile 1":{"name":"Work"}`)}

	if w := s.LinksOpen(); w.Folder != "" || w.Known || len(w.Browsers) != 1 || len(w.Browsers[0].Profiles) != 2 {
		t.Fatalf("with two profiles and none chosen, links open in %+v", w)
	}
	if _, err := s.SetLinksOpen("Google Chrome", "Profile 9"); err == nil {
		t.Fatal("a profile that is not there was chosen")
	}
	if _, err := s.SetLinksOpen("Safari", "Default"); err == nil {
		t.Fatal("a browser the app cannot name was chosen")
	}
	w, err := s.SetLinksOpen("Google Chrome", "Profile 1")
	if err != nil {
		t.Fatal(err)
	}
	if w.App != "Google Chrome" || w.Folder != "Profile 1" || !w.Known {
		t.Fatalf("after choosing Work, links open in %+v", w)
	}

	// The profile is removed in Chrome: the choice stays, and says it is gone.
	s.browsers = chromeWith(t, `"Default":{"name":"Personal"}`)
	if w := s.LinksOpen(); w.Folder != "Profile 1" || w.Known {
		t.Fatalf("with the chosen profile gone, links open in %+v", w)
	}
}

func TestTheOnlyProfileIsUsedWithoutChoosing(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), browsers: chromeWith(t, `"Default":{"name":"Personal"}`)}
	if w := s.LinksOpen(); w.App != "Google Chrome" || w.Folder != "Default" || !w.Known {
		t.Fatalf("with one profile, links open in %+v", w)
	}
	// Without a browser, links open where the Mac opens them.
	s.browsers = &browserFiles{fs: afero.NewMemMapFs(), support: "/support"}
	if w := s.LinksOpen(); w.Folder != "" || w.Known || len(w.Browsers) != 0 {
		t.Fatalf("with no browser, links open in %+v", w)
	}
}

// Every link the app opens goes through openWeb, so each one opens in the
// profile chosen in Settings: no other Go code hands a link to the Mac,
// and the interface neither links out by itself nor opens a window, but
// asks the Go side, OpenSource, OpenItem or OpenLink.
//
// On the real disk: what this reads is the app's own source.
func TestEveryLinkOpensThroughTheProfileChosen(t *testing.T) {
	gos, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range gos {
		if path == "links.go" || strings.HasSuffix(path, "_test.go") {
			continue
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), "Browser.OpenURL(") {
			t.Errorf("%s opens a link itself, not through openWeb", path)
		}
	}
	anchor := regexp.MustCompile(`<a\s[^>]*href`)
	err = filepath.WalkDir("../../frontend/src", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(path, ".test.") || !(strings.HasSuffix(path, ".svelte") || strings.HasSuffix(path, ".ts")) {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if anchor.Match(body) || strings.Contains(string(body), "window.open(") || strings.Contains(string(body), "Browser.OpenURL") {
			t.Errorf("%s opens a link by itself, not through the Go side", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A link that is no https one, like an old feed's page on http, opens in
// the profile too, and the log says which way each link went.
func TestAnHTTPLinkOpensInTheProfileToo(t *testing.T) {
	if err := browser.CheckLink("http://old.example/blog"); err != nil {
		t.Errorf("an http link does not go to the profile: %v", err)
	}
	if got := siteOfLink("https://x.com/VitalikButerin/status/1"); got != "x.com" {
		t.Errorf("the log keeps %q of a link, want its site alone", got)
	}
}
