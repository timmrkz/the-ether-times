package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ethertimes/internal/browser"
	istore "ethertimes/internal/store"
)

// A link goes to the profile whose path was pasted into Settings, and is
// stopped before the browser when the settings name one the app does not
// know, so the test starts none on a Mac.
func TestALinkGoesToTheProfileInSettings(t *testing.T) {
	s := &EtherTimes{store: memoryStore()}
	if err := s.openWeb("https://x.com/example"); err == nil || !strings.Contains(err.Error(), "no app to open it from") {
		t.Errorf("with no profile the link did not go to the Mac: %v", err)
	}
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.LinksOpen = istore.Where{App: "Safari", Folder: "Default"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.openWeb("https://x.com/example"); err == nil || !strings.Contains(err.Error(), `"Default" of Safari`) {
		t.Errorf("the link did not go to the profile in Settings: %v", err)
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
