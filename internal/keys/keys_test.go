package keys

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/spf13/afero"
)

func keysOn(files afero.Fs, env map[string]string, log *bytes.Buffer) *Keys {
	k := New(files, "/app", slog.New(slog.NewTextHandler(log, nil)))
	k.env = func(name string) string { return env[name] }
	return k
}

func TestEveryKeyHasAFileOfItsOwn(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range All {
		if seen[a.File] || seen[a.Env] {
			t.Errorf("%s shares its file or variable", a.Kind)
		}
		seen[a.File], seen[a.Env] = true, true
	}
	if len(All) != 5 {
		t.Errorf("%d keys, want the five of the spec", len(All))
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
	if _, err := k.Get(Paragraph); !errors.Is(err, ErrNoKey) {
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
		if err := k.Set(a.Kind, "key-"+string(a.Kind)); err != nil {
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
				if err := k.Set(a.Kind, fmt.Sprintf("key-%d", i)); err != nil {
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
