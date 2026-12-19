package store

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/spf13/afero"
)

// flaky is a disk in memory whose files fail to flush while fail says
// so.
type flaky struct {
	afero.Fs
	fail bool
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

func flakyLog() (*Log, *flaky) {
	flushes := &flaky{Fs: afero.NewMemMapFs()}
	at := time.Date(2026, 12, 19, 14, 0, 0, 0, time.UTC)
	return &Log{files: flushes, path: "/app/" + DecisionsName, now: func() time.Time { return at }}, flushes
}

// Issue 233: a decision whose flush failed stayed in the log, and the
// next act took its number, so an Undo of that number could take back
// the wrong story. The line stays, since the act it logs is in the brief
// already, and the next act takes the number after it.
func TestADecisionWhoseFlushFailedKeepsItsNumber(t *testing.T) {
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
	var got []string
	for _, d := range all {
		got = append(got, fmt.Sprintf("%d %s", d.Seq, d.Story))
	}
	if want := []string{"1 a", "2 b", "3 c"}; !slices.Equal(got, want) || next.Seq != 3 {
		t.Fatalf("the log holds %v and the accept is %d, want %v", got, next.Seq, want)
	}
}
