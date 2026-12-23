package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/spf13/afero"

	"ethertimes/internal/browser"
	istore "ethertimes/internal/store"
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

// refusingDisk is a disk that refuses what macOS 27 refuses every app: to
// open a file of a browser's, or of the one whose folder only names.
type refusingDisk struct {
	afero.Fs
	only string
}

func (d refusingDisk) Open(name string) (afero.File, error) {
	if !strings.Contains(name, d.only) {
		return d.Fs.Open(name)
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: syscall.EPERM}
}

// With the Mac keeping the app from the browsers' profiles, the one chosen
// before stays chosen, and Settings is told why it cannot be shown.
func TestTheProfileChosenStaysWhenTheMacRefusesTheBrowsers(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), browsers: chromeWith(t, `"Default":{"name":"Personal"},"Profile 1":{"name":"Work"}`)}
	if _, err := s.SetLinksOpen("Google Chrome", "Profile 1"); err != nil {
		t.Fatal(err)
	}
	s.browsers.fs = refusingDisk{Fs: s.browsers.fs}
	if w := s.LinksOpen(); w.App != "Google Chrome" || w.Folder != "Profile 1" || w.Known || !w.Refused {
		t.Fatalf("with the browsers refused, links open in %+v", w)
	}
}

// The Mac allows the browsers one by one. A profile gone from a browser
// that is read is said to be gone, whatever is refused beside it, and with
// none chosen the one profile read may not be the only one there is.
func TestOneBrowserRefusedSaysNothingOfAnother(t *testing.T) {
	chrome := chromeWith(t, `"Default":{"name":"Personal"}`)
	chrome.fs = refusingDisk{Fs: chrome.fs, only: "Brave-Browser"}
	s := &EtherTimes{store: memoryStore(), browsers: chrome}
	if w := s.LinksOpen(); w.Folder != "" || !w.Refused || len(w.Browsers) != 1 {
		t.Fatalf("with none chosen and Brave refused, links open in %+v", w)
	}
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.LinksOpen = istore.Where{App: "Google Chrome", Folder: "Profile 1"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if w := s.LinksOpen(); w.Folder != "Profile 1" || w.Known || w.Refused {
		t.Fatalf("with the profile gone from Chrome and Brave refused, links open in %+v", w)
	}
}

// Every link the app opens goes through openWeb, so each one opens in the
// profile chosen in Settings: no other Go code hands a link to the Mac.
// links.test.ts holds the same for the interface.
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
}

// Nothing the app opens goes over http: a link on http is opened on
// https, in the profile, and the log keeps only its site.
func TestEveryLinkOpensOverHTTPS(t *testing.T) {
	for in, want := range map[string]string{
		"http://old.example/blog":      "https://old.example/blog",
		"HTTP://Old.example/a?b=c":     "https://Old.example/a?b=c",
		"https://x.com/VitalikButerin": "https://x.com/VitalikButerin",
		"ftp://old.example/file":       "ftp://old.example/file",
	} {
		if got := secure(in); got != want {
			t.Errorf("secure(%q) = %q, want %q", in, got, want)
		}
		if strings.HasPrefix(want, "https://") {
			if err := browser.CheckLink(secure(in)); err != nil {
				t.Errorf("%s does not reach the profile: %v", in, err)
			}
		}
	}
	if err := browser.CheckLink("http://old.example/blog"); err == nil {
		t.Error("an http link reaches the browser as it is")
	}
	s := &EtherTimes{store: memoryStore()}
	for _, bad := range []string{"ftp://old.example/file", "mailto:me@example.org", "file:///etc/passwd"} {
		if err := s.openWeb(bad); err == nil || !strings.Contains(err.Error(), "https") {
			t.Errorf("%s was opened: %v", bad, err)
		}
	}
	if got := siteOfLink("https://x.com/VitalikButerin/status/1"); got != "x.com" {
		t.Errorf("the log keeps %q of a link, want its site alone", got)
	}
}
