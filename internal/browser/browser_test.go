package browser

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/spf13/afero"
)

// support is ~/Library/Application Support with Chrome's Local State in
// memory, three profiles, one with no name of its own.
func support(t *testing.T, chrome string) afero.Fs {
	t.Helper()
	fsys := afero.NewMemMapFs()
	if chrome != "" {
		if err := afero.WriteFile(fsys, "/support/Google/Chrome/Local State", []byte(chrome), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return fsys
}

// refusing is a disk on which the Mac refuses the Local State of every
// browser, as macOS 27 does, and answers as it does.
type refusing struct{ afero.Fs }

func (refusing) Open(name string) (afero.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: syscall.EPERM}
}

func TestARefusedBrowserIsNoMissingOne(t *testing.T) {
	refused := refusing{support(t, localState)}
	if _, err := Profiles(refused, "/support", "Google Chrome"); !errors.Is(err, ErrRefused) {
		t.Fatalf("got %v, want ErrRefused", err)
	}
	if found, no := Found(refused, "/support"); len(found) != 0 || len(no) != len(Apps) {
		t.Errorf("found %+v, refused %v, want none and every browser refused", found, no)
	}
}

// The profile was read from the browser when it was chosen, so a link
// opens in it with no second look, and only what could reach the browser
// as something else than a profile and a link is stopped.
func TestWhatALinkOpensIn(t *testing.T) {
	for _, c := range []struct{ name, app, folder, link, want string }{
		{"a profile", "Google Chrome", "Profile 1", "https://x.com/example", ""},
		{"a path for a folder", "Google Chrome", "../Evil", "https://x.com/example", "not a profile"},
		{"a browser it cannot name", "Safari", "Default", "https://x.com/example", "not a browser"},
		{"an unsafe link", "Google Chrome", "Profile 1", "--remote-debugging-port=1", "not one the app opens"},
	} {
		err := openable(c.app, c.folder, c.link)
		if (err == nil) != (c.want == "") || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

const localState = `{"profile":{"info_cache":{"Default":{"name":"Privat"},"Profile 1":{"name":"Arbeit"},"Profile 3":{}}}}`

func TestProfilesReadsLocalState(t *testing.T) {
	got, err := Profiles(support(t, localState), "/support", "Google Chrome")
	if err != nil {
		t.Fatal(err)
	}
	want := []Profile{{"Profile 1", "Arbeit"}, {"Default", "Privat"}, {"Profile 3", "Profile 3"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	found, refused := Found(support(t, localState), "/support")
	if len(refused) != 0 || len(found) != 1 || found[0].App != "Google Chrome" {
		t.Errorf("found %+v", found)
	}
	if p, there := Named(found, "Google Chrome", "Profile 1"); !there || p.Name != "Arbeit" {
		t.Errorf("Profile 1 is %+v, there %v", p, there)
	}
	if p, there := Named(found, "Google Chrome", "Profile 9"); there {
		t.Errorf("a profile that is not there is %+v", p)
	}
}

func TestProfilesWithoutTheBrowser(t *testing.T) {
	if _, err := Profiles(support(t, localState), "/support", "Vivaldi"); !errors.Is(err, ErrNoBrowser) {
		t.Fatalf("got %v, want ErrNoBrowser", err)
	}
	if _, err := Profiles(support(t, localState), "/support", "Safari"); err == nil {
		t.Fatal("Safari has no profiles the app can name, want an error")
	}
}

func TestProfilesOfABrokenOrEmptyFile(t *testing.T) {
	if _, err := Profiles(support(t, "{"), "/support", "Google Chrome"); err == nil {
		t.Fatal("a broken Local State, want an error")
	}
	got, err := Profiles(support(t, "{}"), "/support", "Google Chrome")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v, want no profiles and no error", got, err)
	}
}

func TestCheckLink(t *testing.T) {
	for _, c := range []struct {
		link string
		ok   bool
	}{
		{"https://x.com/example_client", true},
		{"https://github.com/ethereum/pm/issues?q=x", true},
		{"--remote-debugging-port=1", false},
		{"-n", false},
		{"http://x.com/example", false},
		{"javascript:alert(1)", false},
		{"file:///etc/passwd", false},
		{"https://x.com/a b", false},
		{"https://user:pw@x.com/x", false},
		{"https:///x", false},
		{"", false},
	} {
		if err := CheckLink(c.link); (err == nil) != c.ok {
			t.Errorf("CheckLink(%q) = %v, want ok %v", c.link, err, c.ok)
		}
	}
}

func TestCommand(t *testing.T) {
	link := "https://x.com/example"
	got := Command("Google Chrome", "Profile 1", link, false)
	want := []string{"-n", "-a", "Google Chrome", "--args", "--profile-directory=Profile 1", link}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	got = Command("Brave Browser", "Default", link, true)
	want = []string{"-n", "-g", "-a", "Brave Browser", "--args", "--profile-directory=Default", link}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestOpenRefusesBeforeStartingAnything(t *testing.T) {
	if err := Open(context.Background(), "Google Chrome", "Profile 1", "--remote-debugging-port=1"); err == nil {
		t.Fatal("an unsafe link, want an error")
	}
}

func TestAFolderThatCouldNameAPathIsLeftOut(t *testing.T) {
	got, err := parseLocalState([]byte(`{"profile":{"info_cache":{"../Evil":{"name":"a"},"-x":{"name":"b"},"a/b":{"name":"c"},"Pro\nfile":{"name":"d"},"Profile 2":{"name":"W\u0007ork"}}}}`), "Google Chrome")
	if err != nil {
		t.Fatal(err)
	}
	if want := []Profile{{"Profile 2", "Work"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// FuzzLocalState holds a browser's Local State, written by another
// program, to profiles whose folders are plain names.
func FuzzLocalState(f *testing.F) {
	f.Add([]byte(localState))
	f.Add([]byte(`{"profile":{"info_cache":{"../x":{}}}}`))
	f.Add([]byte(`{"profile":null}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		ps, err := parseLocalState(raw, "Google Chrome")
		if err != nil {
			return
		}
		for _, p := range ps {
			if !plainFolder(p.Folder) || p.Name == "" {
				t.Fatalf("profile %q", p)
			}
		}
	})
}
