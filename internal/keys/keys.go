// Package keys keeps the API keys of the app, each in a file of its
// own in the app's folder that only Tim's account can read: X, Exa,
// Neynar, GitHub and Ghost, the signer that casts on Farcaster, and the
// sign-in to X, which the app makes when Tim connects X
// rather than one he pastes. Ported from Speaker Trail's
// internal/keys, which keeps its one Exa key this way. Not in the
// keychain: every build macOS did not know yet asked for the keychain
// password to read it (Tim, 26 November 2026). The new app has no keys in
// the keychain to move out of it, so Speaker Trail's move is left out.
//
// A key in the environment stands in while no key is saved, which is
// how a terminal or a test hands one over. The log says where a key came
// from, never the key.
package keys

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// Kind names one of the keys.
type Kind string

// The keys, the five of the spec's Differences and the sign-in to
// X, named.
const (
	X      Kind = "x"
	Exa    Kind = "exa"
	Neynar Kind = "neynar"
	GitHub Kind = "github"
	Ghost  Kind = "ghost"
	// XPosting is the sign-in to X, which posts in an account's name and
	// reads the posts it bookmarked, see internal/publish/x.
	XPosting Kind = "x-posting"
	// FarcasterSigner is the UUID of the signer Neynar keeps for the
	// Farcaster account the brief is cast from. With the Neynar key it
	// casts in the account's name, so it is kept as a key is.
	FarcasterSigner Kind = "farcaster-signer"
)

// About is what the app knows of one key: its file, the variable that
// stands in for it, its name in Settings and where to make one.
type About struct {
	Kind  Kind   `json:"kind"`
	Title string `json:"title"`
	// File is the key's file in the app's folder.
	File string `json:"-"`
	// Env is the variable of the environment that stands in for it.
	Env string `json:"-"`
	// Where says where the key is made.
	Where string `json:"where"`
	// Connect is a key the app makes by signing in, from what Where
	// names, kept with Keep. It is never pasted whole.
	Connect bool `json:"connect"`
}

// All is every key, in the order Settings shows them.
var All = []About{
	{X, "X Bearer token", "x-key", "X_BEARER_TOKEN", "console.x.com, under your app's keys and tokens", false},
	{Exa, "Exa API key", "exa-key", "EXA_API_KEY", "dashboard.exa.ai, under API keys", false},
	{Neynar, "Neynar API key", "neynar-key", "NEYNAR_API_KEY", "dev.neynar.com, under your app", false},
	{GitHub, "GitHub token", "github-key", "ETHERTIMES_GITHUB_TOKEN", "github.com, Settings, Developer settings, a fine-grained token with read access to public repositories only", false},
	{Ghost, "Ghost staff access token", "ghost-key", "GHOST_STAFF_ACCESS_TOKEN", "your site's Ghost Admin, your own profile, at its foot. Not the key of an integration, which sends no test email", false},
	{FarcasterSigner, "Farcaster signer", "farcaster-signer", "FARCASTER_SIGNER_UUID", "dev.neynar.com, your app, Agents and bots, the signer UUID of the account the brief is cast from", false},
	{XPosting, "X account", "x-posting", "X_SIGN_IN", "console.x.com, your app's OAuth 2.0 Client ID under keys and tokens, with Read and write and the callback http://127.0.0.1:47817/x", true},
}

// about finds a key by its kind.
func about(k Kind) (About, bool) {
	for _, a := range All {
		if a.Kind == k {
			return a, true
		}
	}
	return About{}, false
}

// ErrNoKey is a key that is not saved.
var ErrNoKey = errors.New("no key is saved")

// ErrUnreadable is a key whose file could not be read.
var ErrUnreadable = errors.New("the key's file could not be read. Save the key again in Settings")

// Keys are the keys in the app's folder.
type Keys struct {
	files afero.Fs
	dir   string
	env   func(string) string
	// mu keeps one writer at a time, and cached what each file held as
	// last read or written.
	mu     sync.Mutex
	cached map[Kind]string
	log    *slog.Logger
}

// New is the keys in dir, the app's folder on files, with what happens
// to them written to log.
func New(files afero.Fs, dir string, log *slog.Logger) *Keys {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Keys{files: files, dir: dir, env: os.Getenv, cached: map[Kind]string{}, log: log}
}

// path is the file of the key k.
func (k *Keys) path(a About) string { return filepath.Join(k.dir, a.File) }

// Has says whether a key is there, saved or in the environment, without
// reading it.
func (k *Keys) Has(kind Kind) bool {
	a, ok := about(kind)
	if !ok {
		return false
	}
	if k.env(a.Env) != "" {
		return true
	}
	info, err := k.files.Stat(k.path(a))
	return err == nil && info.Size() > 0
}

// Get gives the key: the saved one, or the environment's while none is
// saved.
func (k *Keys) Get(kind Kind) (string, error) {
	a, ok := about(kind)
	if !ok {
		return "", fmt.Errorf("there is no key %q", kind)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if key, ok := k.cached[kind]; ok && key != "" {
		return key, nil
	}
	raw, err := afero.ReadFile(k.files, k.path(a))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		k.log.Error("a key's file could not be read", "key", string(kind), "error", err)
		return "", ErrUnreadable
	}
	if key := strings.TrimSpace(string(raw)); key != "" {
		k.cached[kind] = key
		return key, nil
	}
	if key := strings.TrimSpace(k.env(a.Env)); key != "" {
		k.log.Info("a key is taken from the environment", "key", string(kind), "variable", a.Env)
		return key, nil
	}
	return "", ErrNoKey
}

// Set saves a key. An empty one, or one with spaces in it, is refused,
// so a mistake never removes the key. Remove does that.
func (k *Keys) Set(kind Kind, key string) error {
	a, ok := about(kind)
	if !ok {
		return fmt.Errorf("there is no key %q", kind)
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("paste the key from %s", a.Where)
	}
	if a.Connect {
		return fmt.Errorf("the %s is made by connecting, not pasted", a.Title)
	}
	if strings.ContainsAny(key, " \t\r\n") || len(key) > 400 {
		return fmt.Errorf("that does not look like the %s. Copy it from %s", a.Title, a.Where)
	}
	return k.save(a, key)
}

// keptMost is the most a key the app makes may hold.
const keptMost = 8 << 10

// Keep saves what the app made for a key it makes by signing in, whole,
// as the sign-in's own code wrote it. Only such a key is kept this way.
func (k *Keys) Keep(kind Kind, value string) error {
	a, ok := about(kind)
	if !ok || !a.Connect {
		return fmt.Errorf("there is no key %q the app makes", kind)
	}
	value = strings.TrimSpace(value)
	if value == "" || len(value) > keptMost || strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("the %s could not be kept", a.Title)
	}
	return k.save(a, value)
}

// Remove deletes the saved key, leaving its file empty.
func (k *Keys) Remove(kind Kind) error {
	a, ok := about(kind)
	if !ok {
		return fmt.Errorf("there is no key %q", kind)
	}
	return k.save(a, "")
}

// save writes the key, or an empty file for none, to a new file only its
// owner can read, which then takes the old one's place.
func (k *Keys) save(a About, key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	body := key
	if body != "" {
		body += "\n"
	}
	err := k.files.MkdirAll(k.dir, 0o700)
	if err == nil {
		err = fileio.WriteAtomic(k.files, k.path(a), []byte(body))
	}
	if err == nil {
		// A temporary file is made only its owner's already, and this
		// says so for every system and every afero.Fs.
		err = k.files.Chmod(k.path(a), 0o600)
	}
	if err != nil {
		k.log.Error("a key could not be saved", "key", string(a.Kind), "error", err)
		return fmt.Errorf("the %s could not be saved. Try again", a.Title)
	}
	k.cached[a.Kind] = key
	k.log.Info("a key was saved in its file", "key", string(a.Kind), "removed", key == "")
	return nil
}
