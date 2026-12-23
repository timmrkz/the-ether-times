// Package browser opens a link in one profile of a Chromium browser on
// the Mac, the profile chosen in Settings, so every link the app opens
// lands in the same browser profile, logged in where the user is. A login
// lives in the profile's cookies, so naming the profile is enough, and
// the browser picks one of its windows or opens one.
//
// Ported from Speaker Trail's internal/browser, where it opens LinkedIn
// profiles, see open-in-profile.md in its docs for why and how it was
// tested. What differs: the browsers' Local State is read through an
// afero.Fs, so a test stays off the disk, and starting the browser is in
// open_darwin.go, the one file only a Mac builds.
package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/afero"
)

// Apps are the browsers whose profiles the app can name, and the folder
// under ~/Library/Application Support each keeps its Local State in.
var Apps = []struct{ App, Folder string }{
	{"Google Chrome", "Google/Chrome"},
	{"Brave Browser", "BraveSoftware/Brave-Browser"},
	{"Microsoft Edge", "Microsoft Edge"},
	{"Vivaldi", "Vivaldi"},
	{"Chromium", "Chromium"},
}

// Profile is one profile of a browser: the folder the browser knows it
// by, which never changes, and the name given to it, which may.
type Profile struct {
	Folder string `json:"folder"`
	Name   string `json:"name"`
}

func folderOf(app string) (string, bool) {
	for _, a := range Apps {
		if a.App == app {
			return a.Folder, true
		}
	}
	return "", false
}

// ErrNoBrowser says the browser has no Local State, so it is not on this
// Mac or was never started.
var ErrNoBrowser = errors.New("this browser has no profiles on this Mac")

// ErrRefused says the Mac keeps the app from reading the browser's Local
// State. From macOS 27 on it refuses every app the folders of the
// browsers until the user allows it under Files & Folders in System
// Settings, and shows no question when it does.
var ErrRefused = errors.New("macOS keeps the app from reading the profiles of this browser")

// Profiles reads the profiles of app from its Local State under support,
// which is ~/Library/Application Support on a Mac, sorted by name. Only
// the names of the profiles are read, nothing else of the browser's.
func Profiles(fsys afero.Fs, support, app string) ([]Profile, error) {
	folder, ok := folderOf(app)
	if !ok {
		return nil, fmt.Errorf("%s is not a browser the app can open links in", app)
	}
	raw, err := afero.ReadFile(fsys, filepath.Join(support, folder, "Local State"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoBrowser
	}
	if errors.Is(err, fs.ErrPermission) {
		return nil, ErrRefused
	}
	if err != nil {
		return nil, err
	}
	return parseLocalState(raw, app)
}

// parseLocalState reads the profiles out of a browser's Local State,
// which another program wrote, so it is untrusted. A folder name goes
// to the browser as an argument, so one that could name a path
// elsewhere, or carries a control character, is left out.
func parseLocalState(raw []byte, app string) ([]Profile, error) {
	var state struct {
		Profile struct {
			InfoCache map[string]struct {
				Name string `json:"name"`
			} `json:"info_cache"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, fmt.Errorf("the Local State of %s cannot be read: %w", app, err)
	}
	out := make([]Profile, 0, len(state.Profile.InfoCache))
	for dir, p := range state.Profile.InfoCache {
		if !plainFolder(dir) {
			continue
		}
		name := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, p.Name)
		if name == "" {
			name = dir
		}
		out = append(out, Profile{Folder: dir, Name: name})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Folder < out[j].Folder
	})
	return out, nil
}

// plainFolder is a profile folder the way Chrome names them, Default or
// Profile 1: one name, no path, no control character, not starting
// with a dash.
func plainFolder(dir string) bool {
	if dir == "" || dir == "." || dir == ".." || strings.HasPrefix(dir, "-") || strings.ContainsAny(dir, `/\`) || !utf8.ValidString(dir) {
		return false
	}
	return !strings.ContainsFunc(dir, unicode.IsControl)
}

// Browser is one browser on this Mac with its profiles.
type Browser struct {
	App      string    `json:"app"`
	Profiles []Profile `json:"profiles"`
}

// Found lists every browser of Apps with a profile on this Mac, read
// anew each time, so a profile made since shows. Refused are those the
// Mac kept the app from reading, see ErrRefused, which it allows one by
// one: each may be there with profiles all the same.
func Found(fsys afero.Fs, support string) (found []Browser, refused []string) {
	found, refused = []Browser{}, []string{}
	for _, b := range Apps {
		ps, err := Profiles(fsys, support, b.App)
		if errors.Is(err, ErrRefused) {
			refused = append(refused, b.App)
		}
		if err != nil || len(ps) == 0 {
			continue
		}
		found = append(found, Browser{App: b.App, Profiles: ps})
	}
	return found, refused
}

// Named is the profile folder of app in found, and whether it is there.
func Named(found []Browser, app, folder string) (Profile, bool) {
	for _, b := range found {
		for _, p := range b.Profiles {
			if b.App == app && p.Folder == folder {
				return p, true
			}
		}
	}
	return Profile{}, false
}

// CheckLink passes only an https link without spaces. A link is
// untrusted, it came from a source, and one that started with -- would
// reach the browser as a switch on its command line.
func CheckLink(link string) error {
	if link == "" || strings.ContainsAny(link, " \t\r\n") || strings.HasPrefix(link, "-") {
		return errors.New("the link is not one the app opens")
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return errors.New("the app only opens https links")
	}
	return nil
}

// openable says why link cannot open in the profile folder of app, nil
// when it can. It reads nothing of the browser's: the folder was read
// from it when it was chosen, and the Mac may refuse a second look, see
// ErrRefused. So a profile removed in the browser since is not noticed
// here, and Chrome then makes it anew, empty.
func openable(app, folder, link string) error {
	if err := CheckLink(link); err != nil {
		return err
	}
	if _, ok := folderOf(app); !ok {
		return fmt.Errorf("%s is not a browser the app can open links in", app)
	}
	if !plainFolder(folder) {
		return fmt.Errorf("%q is not a profile of %s", folder, app)
	}
	return nil
}

// Command is what open is run with: a second copy of the browser, -n,
// that hands the link to the running one in the named profile and quits.
// -g leaves the browser behind the app.
func Command(app, folder, link string, background bool) []string {
	args := []string{"-n"}
	if background {
		args = append(args, "-g")
	}
	return append(args, "-a", app, "--args", "--profile-directory="+folder, link)
}

// Support is ~/Library/Application Support, where the browsers keep
// their Local State on a Mac.
func Support() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Application Support")
}
