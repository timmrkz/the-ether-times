package keys

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/afero"
)

func keysOn(files afero.Fs, env map[string]string, log *bytes.Buffer) *Keys {
	k := New(files, "/app", slog.New(slog.NewTextHandler(log, nil)))
	k.env = func(name string) string { return env[name] }
	return k
}

// put saves key as Settings would: pasted, or kept by the sign-in.
func put(k *Keys, a About, key string) error {
	if a.Connect {
		return k.Keep(a.Kind, key)
	}
	return k.Set(a.Kind, key)
}

func TestEveryKeyHasAFileOfItsOwn(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range All {
		if seen[a.File] || seen[a.Env] {
			t.Errorf("%s shares its file or variable", a.Kind)
		}
		seen[a.File], seen[a.Env] = true, true
	}
	if len(All) != 7 {
		t.Errorf("%d keys, want the five of the spec, the sign-in to X and the signer of Farcaster", len(All))
	}
}

func TestTheSavedKeyComesBeforeTheEnvironment(t *testing.T) {
	var log bytes.Buffer
	k := keysOn(afero.NewMemMapFs(), map[string]string{"EXA_API_KEY": "from-env"}, &log)
	if got, _ := k.Get(Exa); got != "from-env" {
		t.Errorf("with nothing saved the key is %q", got)
	}
	if err := k.Set(Exa, "  saved-key \n"); err != nil {
		t.Fatal(err)
	}
	if got, _ := k.Get(Exa); got != "saved-key" {
		t.Errorf("the saved key reads %q", got)
	}
	if bytes.Contains(log.Bytes(), []byte("saved-key")) || bytes.Contains(log.Bytes(), []byte("from-env")) {
		t.Errorf("the log names a key:\n%s", log.String())
	}
	if _, err := k.Get(Ghost); !errors.Is(err, ErrNoKey) {
		t.Errorf("a key never saved gave %v", err)
	}
}

func TestAKeyIsRemovedAndAMistakeNeverRemovesIt(t *testing.T) {
	k := keysOn(afero.NewMemMapFs(), nil, &bytes.Buffer{})
	if err := k.Set(X, "token"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "   ", "two words"} {
		if err := k.Set(X, bad); err == nil {
			t.Errorf("%q was taken as a key", bad)
		}
	}
	if !k.Has(X) {
		t.Fatal("a refused key removed the saved one")
	}
	if err := k.Remove(X); err != nil {
		t.Fatal(err)
	}
	if k.Has(X) {
		t.Error("the key is there after Remove")
	}
	if _, err := k.Get(X); !errors.Is(err, ErrNoKey) {
		t.Errorf("a removed key gave %v", err)
	}
}

// On the real disk: the mode of the file is what the disk keeps, and
// what another account on the Mac would meet.
func TestAKeyFileIsReadableByItsOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	k := New(afero.NewOsFs(), dir, nil)
	k.env = func(string) string { return "" }
	for _, a := range All {
		if err := put(k, a, "key-"+string(a.Kind)); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filepath.Join(dir, a.File))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %o, want 600", a.File, info.Mode().Perm())
		}
	}
}

func TestTheKeysAreSavedAndReadFromSeveralGoroutines(t *testing.T) {
	k := keysOn(afero.NewMemMapFs(), nil, &bytes.Buffer{})
	var wg sync.WaitGroup
	for _, a := range All {
		for i := range 10 {
			wg.Go(func() {
				if err := put(k, a, fmt.Sprintf("key-%d", i)); err != nil {
					t.Error(err)
				}
			})
			wg.Go(func() {
				k.Has(a.Kind)
				if _, err := k.Get(a.Kind); err != nil && !errors.Is(err, ErrNoKey) {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	for _, a := range All {
		if !k.Has(a.Kind) {
			t.Errorf("%s is not saved", a.Kind)
		}
	}
}

// The sign-in to X is kept as the app made it, never pasted, and only a
// key the app makes is kept that way, so Keep never takes a pasted key's
// checks away.
func TestTheSignInToXIsKeptNotPasted(t *testing.T) {
	var log bytes.Buffer
	k := keysOn(afero.NewMemMapFs(), nil, &log)
	signIn := `{"client_id":"abc","refresh":"r-1","access":"a-1","expires":"2026-12-18T15:02:00Z","account":"ethertimes"}`
	if err := k.Set(XPosting, "pasted"); err == nil {
		t.Error("the sign-in to X was taken pasted")
	}
	if err := k.Keep(X, "token"); err == nil {
		t.Error("a pasted key was kept without its checks")
	}
	if err := k.Keep(XPosting, signIn); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Get(XPosting); err != nil || got != signIn {
		t.Errorf("the sign-in reads %q, %v", got, err)
	}
	for _, bad := range []string{"", "two\nlines", strings.Repeat("a", 9000)} {
		if err := k.Keep(XPosting, bad); err == nil {
			t.Errorf("%.20q was kept", bad)
		}
	}
	if got, _ := k.Get(XPosting); got != signIn {
		t.Errorf("a refused sign-in changed the kept one to %q", got)
	}
	if bytes.Contains(log.Bytes(), []byte("r-1")) {
		t.Errorf("the log names the sign-in:\n%s", log.String())
	}
}
