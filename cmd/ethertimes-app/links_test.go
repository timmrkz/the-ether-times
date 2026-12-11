package main

import (
	"testing"

	"github.com/spf13/afero"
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
