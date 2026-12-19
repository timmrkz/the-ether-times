package store

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
)

// flaky is a disk in memory whose files fail to flush, and fail to be cut back
// too when stuck says so, while fail says so.
type flaky struct {
	afero.Fs
	fail, stuck bool
}

var errFlush = errors.New("the disk did not flush")

func (f *flaky) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	file, err := f.Fs.OpenFile(name, flag, perm)
	if err != nil {
		return nil, err
	}
	return &flakyFile{File: file, flushes: f}, nil
}

type flakyFile struct {
	afero.File
	flushes *flaky
}

func (f *flakyFile) Sync() error {
	if f.flushes.fail {
		return errFlush
	}
	return f.File.Sync()
}

func (f *flakyFile) Truncate(size int64) error {
	if f.flushes.stuck {
		return errFlush
	}
	return f.File.Truncate(size)
}

func flakyLog() (*Log, *flaky) {
	flushes := &flaky{Fs: afero.NewMemMapFs()}
	at := time.Date(2026, 12, 19, 14, 0, 0, 0, time.UTC)
	return &Log{files: flushes, path: "/app/" + DecisionsName, now: func() time.Time { return at }}, flushes
}

// Issue 233: a decision whose flush failed stayed in the log, and the
// next act took its number, so an Undo of that number could take back
// the wrong story.
func TestADecisionWhoseFlushFailedIsTakenAway(t *testing.T) {
	log, flushes := flakyLog()
	if _, err := log.Append(Decision{Act: ActNote, Story: "a"}); err != nil {
		t.Fatal(err)
	}
	flushes.fail = true
	if _, err := log.Append(Decision{Act: ActReject, Story: "b"}); !errors.Is(err, errFlush) {
		t.Fatalf("the failed flush gave %v", err)
	}
	flushes.fail = false
	next, err := log.Append(Decision{Act: ActAccept, Story: "c"})
	if err != nil {
		t.Fatal(err)
	}
	all, err := log.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[1].Story != "c" || next.Seq != 2 || all[1].Seq != 2 {
		t.Fatalf("the log holds %+v, want the note and then the accept as line 2", all)
	}
}

// A line the log could not take away again keeps its number, and the
// next act takes the number after it.
func TestALineThatStayedKeepsItsNumber(t *testing.T) {
	log, flushes := flakyLog()
	if _, err := log.Append(Decision{Act: ActNote, Story: "a"}); err != nil {
		t.Fatal(err)
	}
	flushes.fail, flushes.stuck = true, true
	if _, err := log.Append(Decision{Act: ActReject, Story: "b"}); err == nil {
		t.Fatal("the failed flush was taken")
	}
	flushes.fail, flushes.stuck = false, false
	next, err := log.Append(Decision{Act: ActAccept, Story: "c"})
	if err != nil {
		t.Fatal(err)
	}
	all, err := log.All()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int64]string{}
	for _, d := range all {
		if was, ok := seen[d.Seq]; ok {
			t.Fatalf("lines %q and %q share the number %d", was, d.Story, d.Seq)
		}
		seen[d.Seq] = d.Story
	}
	if next.Seq != 3 || !strings.Contains(seen[3], "c") {
		t.Fatalf("the accept is line %d, want 3, in %+v", next.Seq, all)
	}
}
