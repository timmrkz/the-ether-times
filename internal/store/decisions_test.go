package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/spf13/afero"
)

// yearOfLog writes a decision log of n lines, about a year of acts at
// 275 a day, each line about 400 bytes as Tim's are, a note, what was
// proposed and what changed, into the app's folder on files.
func yearOfLog(tb testing.TB, files afero.Fs, n int) {
	tb.Helper()
	buf := make([]byte, 0, n*420)
	for i := range n {
		d := Decision{Seq: int64(i + 1), Act: ActAccept, Brief: fmt.Sprintf("2026-%02d-%02d", 1+i/8000%12, 1+i/275%28), Story: fmt.Sprintf("story-%06d", i),
			Proposed: json.RawMessage(`{"score":4,"section":"protocol"}`), Before: json.RawMessage(`{"state":"","order":12}`), After: json.RawMessage(`{"state":"accept","order":3}`),
			Note: "kept for the brief, the numbers are worth a line of their own and the post from the team says why the change ships now"}
		line, err := json.Marshal(d)
		if err != nil {
			tb.Fatal(err)
		}
		buf = append(append(buf, line...), '\n')
	}
	if err := afero.WriteFile(files, "/app/"+DecisionsName, buf, 0o600); err != nil {
		tb.Fatal(err)
	}
}

// What Z costs on a log of a year, 100,000 lines, in memory: the line it
// takes back is found and an undo appended.
func BenchmarkAnUndoOnAYearOfLog(b *testing.B) {
	files := afero.NewMemMapFs()
	s, err := Open(files, "/app", stopped)
	if err != nil {
		b.Fatal(err)
	}
	yearOfLog(b, files, 100_000)
	log := s.Decisions()
	if _, err := log.All(); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := log.Undo(99_000, ""); err != nil {
			b.Fatal(err)
		}
	}
}

// What every reader of the whole log pays, an auto-queue after each
// Collect and Undo on Sources, on a log of a year.
func BenchmarkAllOfAYearOfLog(b *testing.B) {
	files := afero.NewMemMapFs()
	s, err := Open(files, "/app", stopped)
	if err != nil {
		b.Fatal(err)
	}
	yearOfLog(b, files, 100_000)
	log := s.Decisions()
	if _, err := log.All(); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := log.All(); err != nil {
			b.Fatal(err)
		}
	}
}

// reads counts the times the decision log is opened to be read.
type reads struct {
	afero.Fs
	n atomic.Int64
}

func (r *reads) Open(name string) (afero.File, error) {
	if strings.HasSuffix(name, DecisionsName) {
		r.n.Add(1)
	}
	return r.Fs.Open(name)
}

// The log is read from the disk once, issue 231: a Z, an auto-queue
// after a Collect and an Undo on Sources each read it whole before, a
// third of a second on a year of it. Every reader gets the lines as the
// disk has them, those appended since it was read and the undo too.
func TestTheLogIsReadOnce(t *testing.T) {
	files := &reads{Fs: afero.NewMemMapFs()}
	s, err := Open(files, "/app", stopped)
	if err != nil {
		t.Fatal(err)
	}
	yearOfLog(t, files.Fs, 3)
	log := s.Decisions()
	first, err := log.All()
	if err != nil || len(first) != 3 {
		t.Fatalf("read %d lines, %v, want the 3 there are", len(first), err)
	}
	if _, err := log.Append(Decision{Act: ActNote, Story: "four"}); err != nil {
		t.Fatal(err)
	}
	undo, err := log.Undo(2, "")
	if err != nil {
		t.Fatal(err)
	}
	if undo.Seq != 5 || undo.Undoes != 2 || undo.Story != "story-000001" {
		t.Errorf("the undo is %+v, want line 5 taking back line 2 on its story", undo)
	}
	if _, err := log.Redo(9, ""); err == nil {
		t.Error("a redo of a line that is not there was taken")
	}
	held, err := log.All()
	if err != nil {
		t.Fatal(err)
	}
	if got := files.n.Load(); got != 1 {
		t.Errorf("the log was read %d times, want once", got)
	}
	onFile, err := reopened(t, files, &clock{}).Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	if len(held) != 5 || len(onFile) != 5 {
		t.Fatalf("held %d lines and the file %d, want 5", len(held), len(onFile))
	}
	for i := range onFile {
		if held[i].Seq != onFile[i].Seq || held[i].Act != onFile[i].Act || held[i].Undoes != onFile[i].Undoes || held[i].Story != onFile[i].Story {
			t.Errorf("line %d is held as %+v, and in the file as %+v", i+1, held[i], onFile[i])
		}
	}
	// What All gave is the reader's to append to, and never reaches the
	// log's own lines.
	_ = append(first, Decision{Seq: 99})
	if again, _ := log.All(); len(again) != 5 || again[3].Seq != 4 {
		t.Errorf("an append to what All gave changed the log's lines: %+v", again)
	}
}

// A story the app took in and Tim took out again with Undo is his own pick
// once he takes it in, and one he did again with Redo is the app's. One he
// queued or rejected and then took in is his, unless he undid that.
func TestWhoTookAStoryIn(t *testing.T) {
	log := func(acts ...Decision) []Decision {
		for i := range acts {
			acts[i].Seq = int64(i + 1)
		}
		return acts
	}
	got := TakenByApp(log(
		Decision{Act: ActAutoTakeIn, Story: "kept"},
		Decision{Act: ActAutoTakeIn, Story: "theirs"},
		Decision{Act: ActAutoTakeIn, Story: "again"},
		Decision{Act: ActUndo, Undoes: 3},
		Decision{Act: ActUndo, Undoes: 2},
		Decision{Act: ActRedo, Undoes: 3},
		Decision{Act: ActTakeIn, Story: "theirs"},
		Decision{Act: ActBookmark, Story: "marked"},
		Decision{Act: ActAutoTakeIn, Story: "rejected first"},
		Decision{Act: ActReject, Story: "rejected first"},
		Decision{Act: ActPullIn, Story: "rejected first"},
		Decision{Act: ActAutoTakeIn, Story: "queued first"},
		Decision{Act: ActQueue, Story: "queued first"},
		Decision{Act: ActTakeIn, Story: "queued first"},
		Decision{Act: ActAutoTakeIn, Story: "left"},
		Decision{Act: ActTakeIn, Story: "left"},
		Decision{Act: ActUndo, Undoes: 16},
	))
	if fmt.Sprint(got) != "map[again:true kept:true left:true]" {
		t.Errorf("the app took in %v", got)
	}
}

// Appends, undos and reads from several goroutines at once number every
// line once, in order, as the disk has them.
func TestTheLogHeldTakesSeveralAtOnce(t *testing.T) {
	s, files, c := open(t)
	log := s.Decisions()
	first, err := log.Append(Decision{Act: ActAccept, Story: "a"})
	if err != nil {
		t.Fatal(err)
	}
	const each = 20
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range each {
				if _, err := log.Append(Decision{Act: ActNote}); err != nil {
					t.Error(err)
				}
			}
		})
		wg.Go(func() {
			for range each {
				if _, err := log.Undo(first.Seq, ""); err != nil {
					t.Error(err)
				}
			}
		})
		wg.Go(func() {
			for range each {
				all, err := log.All()
				if err != nil {
					t.Error(err)
				}
				for i, d := range all {
					if d.Seq != int64(i+1) {
						t.Errorf("line %d is numbered %d", i+1, d.Seq)
						return
					}
				}
			}
		})
	}
	wg.Wait()
	held, _ := log.All()
	onFile, err := reopened(t, files, c).Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	if len(held) != 1+8*each || len(onFile) != len(held) {
		t.Fatalf("held %d lines and the file %d, want %d", len(held), len(onFile), 1+8*each)
	}
	for i := range onFile {
		if onFile[i].Seq != int64(i+1) || held[i].Seq != onFile[i].Seq || held[i].Act != onFile[i].Act {
			t.Fatalf("line %d is held as %+v, and in the file as %+v", i+1, held[i], onFile[i])
		}
	}
}

// unflushed is a file system in memory whose flushes fail while fail is
// set, the line written all the same.
type unflushed struct {
	afero.Fs
	fail atomic.Bool
}

func (u *unflushed) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	f, err := u.Fs.OpenFile(name, flag, perm)
	if err != nil || !u.fail.Load() {
		return f, err
	}
	return syncFails{f}, nil
}

type syncFails struct{ afero.File }

func (syncFails) Sync() error { return errors.New("the drive did not answer") }

// A line whose flush failed may be in the file all the same: the lines
// held are read from the file again, so the next line takes the number
// after it, and All and Undo see it, issue 233. And a line is held apart
// from the raw fields its caller gave.
func TestTheLogHeldFollowsAFailedFlush(t *testing.T) {
	files := &unflushed{Fs: afero.NewMemMapFs()}
	s, err := Open(files, "/app", stopped)
	if err != nil {
		t.Fatal(err)
	}
	log := s.Decisions()
	before := json.RawMessage(`{"state":""}`)
	if _, err := log.Append(Decision{Act: ActAccept, Story: "a", Before: before}); err != nil {
		t.Fatal(err)
	}
	before[2] = 'X'
	files.fail.Store(true)
	if _, err := log.Append(Decision{Act: ActReject, Story: "b"}); err == nil {
		t.Fatal("a line whose flush failed was given as written")
	}
	files.fail.Store(false)
	next, err := log.Append(Decision{Act: ActNote, Story: "c"})
	if err != nil {
		t.Fatal(err)
	}
	if next.Seq != 3 {
		t.Errorf("the line after the failed flush is numbered %d, want 3", next.Seq)
	}
	undo, err := log.Undo(2, "")
	if err != nil || undo.Story != "b" {
		t.Errorf("the undo of the line whose flush failed is %+v, %v, want it found", undo, err)
	}
	all, _ := log.All()
	if len(all) != 4 || string(all[0].Before) != `{"state":""}` {
		t.Errorf("the log holds %d lines, the first's before %s, want 4 and the before as it was written", len(all), all[0].Before)
	}
}
