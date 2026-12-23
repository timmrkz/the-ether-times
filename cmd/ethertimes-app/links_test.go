package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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

// choicesOf is what the list in Settings offers as it opens.
func choicesOf(t *testing.T, s *EtherTimes) LinksChoices {
	t.Helper()
	c, err := s.LinksChoices()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLinksOpenInTheProfileChosenAndOnlyOneThatIsThere(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), browsers: chromeWith(t, `"Default":{"name":"Personal"},"Profile 1":{"name":"Work"}`)}

	if c := choicesOf(t, s); c.Where != (istore.Where{}) || c.Gone || len(c.Browsers) != 1 || len(c.Browsers[0].Profiles) != 2 {
		t.Fatalf("with two profiles and none chosen, the list offers %+v", c)
	}
	if _, err := s.SetLinksOpen("Google Chrome", "Profile 9"); err == nil {
		t.Fatal("a profile that is not there was chosen")
	}
	if _, err := s.SetLinksOpen("Safari", "Default"); err == nil {
		t.Fatal("a browser the app cannot name was chosen")
	}
	work := istore.Where{App: "Google Chrome", Folder: "Profile 1", Name: "Work"}
	if w, err := s.SetLinksOpen("Google Chrome", "Profile 1"); err != nil || w != work || s.LinksOpen() != work {
		t.Fatalf("after choosing Work, links open in %+v, kept as %+v: %v", w, s.LinksOpen(), err)
	}

	// The profile is renamed in Chrome: the list says its new name, and
	// so does Settings from then on.
	s.browsers = chromeWith(t, `"Profile 1":{"name":"Office"}`)
	work.Name = "Office"
	if c := choicesOf(t, s); c.Where != work || c.Gone || s.LinksOpen() != work {
		t.Fatalf("with the profile renamed, the list offers %+v and %+v is kept", c, s.LinksOpen())
	}

	// It is removed in Chrome: the choice stays, and the list says it is gone.
	s.browsers = chromeWith(t, `"Default":{"name":"Personal"}`)
	if c := choicesOf(t, s); c.Where != work || !c.Gone {
		t.Fatalf("with the chosen profile gone, the list offers %+v", c)
	}
}

// busyDisk does one thing the first time a file is opened.
type busyDisk struct {
	afero.Fs
	first func()
}

func (d *busyDisk) Open(name string) (afero.File, error) {
	if do := d.first; do != nil {
		d.first = nil
		do()
	}
	return d.Fs.Open(name)
}

// The new name of a renamed profile is not kept over another profile
// picked while the browsers are read.
func TestAProfilePickedDuringTheReadStays(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), browsers: chromeWith(t, `"Default":{"name":"Personal"},"Profile 1":{"name":"Work"}`)}
	if _, err := s.SetLinksOpen("Google Chrome", "Profile 1"); err != nil {
		t.Fatal(err)
	}
	renamed := chromeWith(t, `"Default":{"name":"Personal"},"Profile 1":{"name":"Office"}`)
	var picked istore.Where
	renamed.fs = &busyDisk{Fs: renamed.fs, first: func() {
		var err error
		if picked, err = s.SetLinksOpen("Google Chrome", "Default"); err != nil {
			t.Error(err)
		}
	}}
	s.browsers = renamed
	choicesOf(t, s)
	if picked.Name != "Personal" || s.LinksOpen() != picked {
		t.Fatalf("Personal was picked during the read, and links open in %+v", s.LinksOpen())
	}
}

// refusingDisk is a disk that refuses what macOS 27 refuses every app: to
// open a file of a browser's, or of the one whose folder only names. It
// counts what it was asked for.
type refusingDisk struct {
	afero.Fs
	only  string
	asked int
}

func (d *refusingDisk) Open(name string) (afero.File, error) {
	d.asked++
	if !strings.Contains(name, d.only) {
		return d.Fs.Open(name)
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: syscall.EPERM}
}

// On 23 December 2026 the user's Mac went to macOS 27, which refuses every
// app the browsers' folders, and they asked why the app looks there at
// all. Only changing where links open needs it: a link opened and Settings
// opened ask the disk for nothing of a browser's.
func TestTheBrowsersAreReadOnlyAsTheListOpens(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), browsers: chromeWith(t, `"Profile 1":{"name":"Work"}`)}
	work, err := s.SetLinksOpen("Google Chrome", "Profile 1")
	if err != nil {
		t.Fatal(err)
	}
	refuses := &refusingDisk{Fs: s.browsers.fs}
	s.browsers.fs = refuses

	if w := s.LinksOpen(); w != work {
		t.Errorf("Settings opens on %+v, want %+v", w, work)
	}
	// A link goes the whole way to the browser, one the app cannot name,
	// so the test starts none on a Mac.
	choose := func(w istore.Where) {
		if err := s.store.data.Update(func(d *istore.Data) error { d.LinksOpen = w; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	choose(istore.Where{App: "Safari", Folder: "Default"})
	if err := s.openWeb("https://x.com/example"); err == nil || !strings.Contains(err.Error(), "not a browser") {
		t.Errorf("the link did not get as far as the browser: %v", err)
	}
	choose(work)
	if refuses.asked != 0 {
		t.Errorf("the disk was asked %d times before the list was opened", refuses.asked)
	}

	// The list opened is refused, and says so of the browser, never that
	// the profile is gone.
	if c := choicesOf(t, s); c.Where != work || c.Gone || !slices.Contains(c.Refused, "Google Chrome") || refuses.asked == 0 {
		t.Errorf("with the browsers refused, the list offers %+v after %d looks", c, refuses.asked)
	}
	if _, err := s.SetLinksOpen("Google Chrome", "Profile 1"); !errors.Is(err, browser.ErrRefused) {
		t.Errorf("a profile that cannot be read was chosen: %v", err)
	}
}

// The Mac allows the browsers one by one. A profile gone from a browser
// that is read is said to be gone, whatever is refused beside it.
func TestOneBrowserRefusedSaysNothingOfAnother(t *testing.T) {
	chrome := chromeWith(t, `"Default":{"name":"Personal"}`)
	chrome.fs = &refusingDisk{Fs: chrome.fs, only: "Brave-Browser"}
	s := &EtherTimes{store: memoryStore(), browsers: chrome}
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.LinksOpen = istore.Where{App: "Google Chrome", Folder: "Profile 1"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if c := choicesOf(t, s); !c.Gone || !slices.Equal(c.Refused, []string{"Brave Browser"}) || len(c.Browsers) != 1 {
		t.Fatalf("with the profile gone from Chrome and Brave refused, the list offers %+v", c)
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
