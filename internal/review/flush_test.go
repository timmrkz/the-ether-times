package review

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// flushFails is a disk in memory whose decision log fails to flush
// while fail says so. Every other file flushes.
type flushFails struct {
	afero.Fs
	fail bool
}

var errFlush = errors.New("the disk did not flush")

func (f *flushFails) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	file, err := f.Fs.OpenFile(name, flag, perm)
	if err != nil || filepath.Base(name) != store.DecisionsName {
		return file, err
	}
	return &logFile{File: file, flushes: f}, nil
}

type logFile struct {
	afero.File
	flushes *flushFails
}

func (f *logFile) Sync() error {
	if f.flushes.fail {
		return errFlush
	}
	return f.File.Sync()
}

// Issue 233: an act whose line did not flush is in the brief, and its
// line in the log, so Z takes it back, not the act before it, which it
// took back when the line was left out of what Undo reaches.
func TestZTakesBackAnActWhoseLineDidNotFlush(t *testing.T) {
	t.Parallel()
	flushes := &flushFails{Fs: afero.NewMemMapFs()}
	r, brief := briefOn(t, flushes, now, store.Story{ID: "a"}, store.Story{ID: "b"})
	if err := r.Queue(brief, "a"); err != nil {
		t.Fatal(err)
	}
	flushes.fail = true
	if err := r.Queue(brief, "b"); !errors.Is(err, errFlush) {
		t.Fatalf("Queue whose line did not flush answered %v", err)
	}
	flushes.fail = false
	step, err := r.Undo(brief)
	if err != nil {
		t.Fatal(err)
	}
	if step.Story != "b" {
		t.Errorf("Z took back the act on %q, want b, the last one", step.Story)
	}
	if got := ids(today(t, r, brief).Queued); !slices.Equal(got, []string{"a"}) {
		t.Errorf("Queued holds %v after Z, want [a]", got)
	}
}
