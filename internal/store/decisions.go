package store

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/spf13/afero"
)

// DecisionsName is the decision log in the app's folder.
const DecisionsName = "decisions.jsonl"

// The acts the log holds, see the spec's Notes, dictation and the
// decision log. Undo is the one act that takes another back, by its
// number, without changing the line it takes back. A pull in takes in a
// story the judge did not propose, and its Proposed says the score it
// went against.
const (
	ActAccept   = "accept"
	ActReject   = "reject"
	ActMove     = "move"
	ActHandEdit = "hand_edit"
	ActRedraft  = "redraft"
	// ActPolish puts a polish of a card's words in their place, see
	// stories.Polish. It has no note: the polish reads none.
	ActPolish    = "polish"
	ActVariant   = "variant"
	ActNote      = "note"
	ActPullIn    = "pull_in"
	ActAddLink   = "add_link"
	ActSource    = "source"
	ActPublish   = "publish"
	ActUndo      = "undo"
	ActRedo      = "redo"
	ActDismissed = "dismissed"
	ActPaused    = "paused"
	// ActQueue puts a story in Queued, to wait there and come along
	// into the next brief, where a build from before Queued wrote
	// "undecide" for the Undecided it replaced. ActReopen takes back what
	// was decided of it, a Done, a Reject or a Queue pressed again,
	// ActMain chooses the item its headline links to, and ActTakeIn
	// takes a story into the brief, not done, as a drop on Brief's tab
	// and A do.
	ActTakeIn = "take_in"
	ActQueue  = "queue"
	ActReopen = "reopen"
	ActMain   = "main"
	// ActUndecide is a story put in Undecided by a build from before
	// Queued, which Undo still takes back.
	ActUndecide = "undecide"
	// ActSearch is an act on a search of Find sources on Searches, its
	// Before and After the search, and ActExcluded on a site the searches
	// leave out, its Before and After the site, see searches.go.
	ActSearch   = "search"
	ActExcluded = "excluded"
	// ActTag is an act on a tag on Tags, its Before and After the tag,
	// nothing for one added or taken out, see tags.go of the app.
	ActTag = "tag"
	// ActAddStory adds a story of Tim's own, see Story.Own, and
	// ActRemoveStory takes one away, to no list, StateRemoved.
	ActAddStory    = "add_story"
	ActRemoveStory = "remove_story"
	// ActSplit takes one item out of a story into a story of its own,
	// which the line names, see Story.Apart, in the list it was let go of
	// over, and with it the drafts told from it, see review.Split.
	ActSplit = "split"
	// ActMerge puts one story into the story the line names, see
	// review.Merge.
	ActMerge = "merge"
	// ActConnect says two stories of different days are one running story,
	// and ActDisconnect takes one out of the running story it was in,
	// whether the app or the user had put it there, see review.Connect. Its
	// Before and After hold what the user had said and says of each pair, by
	// the IDs, and its After how the app saw the two.
	ActConnect    = "connect"
	ActDisconnect = "disconnect"
	// ActGuide is a press on Memory, how near one thing comes to another, see
	// Press, which is its After. The line names no story, since the user did
	// nothing with the story itself. Undo on Today passes over it: the page has
	// its own.
	ActGuide = "guide"
	// ActResearch is research Tim asked for on a story, with Research,
	// kept on it as Story.Research. Research of a story taken into the
	// brief has no line: the act that took it in is his. It holds no
	// note and no round: the drafts written
	// from what it found are an ActRedraft of their own. Undo passes
	// over it: undoing those drafts sets what research found aside.
	ActResearch = "research"
	// ActFixLink gives the main source of a story the link Tim typed in
	// place of the one it was collected with, see review.FixLink.
	ActFixLink = "fix_link"
	// ActAutoQueue is a data story, a story that can wait or a hack the
	// brief had no room for the app put
	// in Queued by itself after a Collect, see review.AutoQueue. It is the app's act, not
	// Tim's, so what measures his decisions leaves it out, and Z takes
	// it back like an act of his.
	ActAutoQueue = "auto_queue"
	// ActAutoUnqueue takes a story that waited three days in Queued
	// without going out back to Rejected, as Tim asked on 18 December
	// 2026, see review.AutoQueue. It is the app's act too, and Z takes
	// it back.
	ActAutoUnqueue = "auto_unqueue"
	// ActAutoTakeIn is a story the app took into the brief by itself
	// after a Collect, one of the judge's best, up to the least stories
	// Settings asks for, as Tim chose on 19 December 2026, see
	// review.AutoQueue. It is the app's act too, and Z takes it back.
	ActAutoTakeIn = "auto_take_in"
	// ActAutoReject is a story the app moved to Rejected by itself, since
	// the pages research read say its news happened days before, as Tim
	// asked on 25 December 2026, see review.RejectOld. It is the app's act
	// too, and Z takes it back.
	ActAutoReject = "auto_reject"
	// ActAutoRedraft is new drafts the app wrote of a story that moved on
	// after its research, see review.CaughtUp. It is the app's act too, and
	// Z brings the drafts before back.
	ActAutoRedraft = "auto_redraft"
	// ActBookmark is a story the app took into the brief in a Collect
	// since Tim bookmarked a post of it on X, as he asked on 22 December
	// 2026, see review.TakeBookmarked. The app makes the act and Z takes it
	// back, but the pick is Tim's, so what learns from his decisions
	// reads it as one, unlike the app's picks above.
	ActBookmark = "bookmark"
	// ActWork is Research or Write pressed on a story, which stays in its
	// list: it marks the story worked on, Story.Began, and puts it under
	// the stories done, see review.Work, which Z
	// takes back.
	ActWork = "work"
)

// Decision is one line of the log: one act of Tim's, with their note and
// what the app proposed at that moment, or the app's own after a
// Collect, ActAutoQueue, ActAutoUnqueue, ActAutoTakeIn and ActBookmark, or
// after research, ActAutoReject and ActAutoRedraft.
type Decision struct {
	// Seq numbers the lines from 1, in the order they were written.
	Seq   int64     `json:"seq"`
	At    time.Time `json:"at"`
	Act   string    `json:"act"`
	Brief string    `json:"brief,omitempty"`
	Story string    `json:"story,omitempty"`
	// Source is the source an act on a source is about.
	Source int64 `json:"source,omitempty"`
	// Proposed is what the app proposed, Before and After what changed.
	Proposed json.RawMessage `json:"proposed,omitempty"`
	Before   json.RawMessage `json:"before,omitempty"`
	After    json.RawMessage `json:"after,omitempty"`
	Note     string          `json:"note,omitempty"`
	// Undoes is the line an undo or a redo is about.
	Undoes int64 `json:"undoes,omitempty"`
}

// Log is the decision log, a file that is only ever appended to. A line
// is never changed or removed: an undo is a line of its own.
type Log struct {
	files afero.Fs
	path  string
	now   func() time.Time
	// mu keeps one writer at a time and guards lines, every line of the
	// log, oldest first, read from the file the first time it is needed
	// and again after a write that failed, and then added to by Append,
	// so no Z, Collect or Undo on Sources reads the whole file again. A
	// year of acts, about 100,000 lines, is about 31 MB held, where each
	// read of it made 170 MB of garbage and took a third of a second,
	// issue 231. loaded says lines was read.
	mu     sync.Mutex
	lines  []Decision
	loaded bool
	// next is the number of the next line. A line that could not be read
	// took its number too.
	next int64
	// told hears every line once it is on the disk, see Tell.
	told func(Decision)
	// damaged hears of the lines passed over, see HearDamage, once while
	// the app runs, which said says it was.
	damaged func(Damage)
	said    bool
}

// Tell has told hear every line written from now on, in the order of
// their numbers, once each is on the disk: the app's log notes them
// there. It is called with the log locked, so told asks nothing of it.
func (l *Log) Tell(told func(Decision)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.told = told
}

// errSeq is a decision handed in with a number of its own.
var errSeq = errors.New("a decision is numbered by the log")

// Append writes d as the next line, numbered and timed by the log, and
// gives it as written. The line is on the disk when it returns.
func (l *Log) Append(d Decision) (Decision, error) {
	if d.Seq != 0 {
		return Decision{}, errSeq
	}
	if d.Act == "" {
		return Decision{}, errors.New("a decision needs its act")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.append(d)
}

// append is Append with the lock held.
func (l *Log) append(d Decision) (Decision, error) {
	if err := l.load(); err != nil {
		return Decision{}, err
	}
	d.Seq = l.next
	if d.At.IsZero() {
		d.At = l.now()
	}
	line, err := json.Marshal(d)
	if err != nil {
		return Decision{}, err
	}
	if err := l.mend(); err != nil {
		return Decision{}, err
	}
	f, err := l.files.OpenFile(l.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return Decision{}, err
	}
	_, err = f.Write(append(line, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		// The line may be on the disk though its flush failed, and the
		// act it logs is in the brief already, as Review writes the brief
		// first, so it stays. The lines are read from the file again
		// before the next is numbered or read, which never takes its
		// number twice, issue 233.
		l.lines, l.loaded = nil, false
		return Decision{}, err
	}
	// The line is held apart from what the caller gave, so nothing the
	// caller does to its raw fields later reaches the log's lines.
	d.Proposed, d.Before, d.After = bytes.Clone(d.Proposed), bytes.Clone(d.Before), bytes.Clone(d.After)
	l.lines, l.next = append(l.lines, d), d.Seq+1
	if l.told != nil {
		l.told(d)
	}
	return d, nil
}

// mend takes away the end of a line a crash or a failed write cut short,
// so the next line starts on a line of its own. Appended to, the piece
// would have joined the next line into one nobody can read, and every
// read after it would have failed. The piece was never a decision: the
// Append that wrote it did not return it.
func (l *Log) mend() error {
	f, err := l.files.OpenFile(l.path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return err
	}
	last := make([]byte, 1)
	if _, err := f.ReadAt(last, info.Size()-1); err != nil {
		return err
	}
	if last[0] == '\n' {
		return nil
	}
	raw, err := afero.ReadFile(l.files, l.path)
	if err != nil {
		return err
	}
	if err := f.Truncate(int64(bytes.LastIndexByte(raw, '\n') + 1)); err != nil {
		return err
	}
	return f.Sync()
}

// Undo appends a line that takes back the line seq, with a note of why if
// Tim gave one. The line it takes back stays as it was, so the log keeps
// what Tim did first.
func (l *Log) Undo(seq int64, note string) (Decision, error) {
	return l.step(ActUndo, seq, note)
}

// Redo appends a line that does the line seq again after an undo.
func (l *Log) Redo(seq int64, note string) (Decision, error) {
	return l.step(ActRedo, seq, note)
}

func (l *Log) step(act string, seq int64, note string) (Decision, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.load(); err != nil {
		return Decision{}, err
	}
	// The lines are numbered in the order they were written, so the line
	// is found by halves, the first of that number as before.
	i, ok := slices.BinarySearchFunc(l.lines, seq, func(d Decision, seq int64) int { return cmp.Compare(d.Seq, seq) })
	if !ok {
		return Decision{}, fmt.Errorf("there is no decision %d to %s", seq, act)
	}
	d := l.lines[i]
	// The line names what the line it is about was about, so whoever
	// reads the acts on one brief, one story or one source finds its
	// undo among them.
	return l.append(Decision{Act: act, Undoes: seq, Note: note, Brief: d.Brief, Story: d.Story, Source: d.Source})
}

// load reads the lines of the log, under the lock, the first time and
// again after a write that failed.
func (l *Log) load() error {
	if l.loaded {
		return nil
	}
	all, next, bad, err := l.read()
	if err != nil {
		return err
	}
	l.lines, l.next, l.loaded = all, next, true
	if bad.Lines > 0 && l.damaged != nil && !l.said {
		l.said = true
		l.damaged(bad)
	}
	return nil
}

// Named is every story of brief a line of the log names: every story
// Tim acted on, see Brief.Touched.
func (l *Log) Named(brief string) (map[string]bool, error) {
	all, err := l.All()
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, d := range all {
		if d.Brief == brief && d.Story != "" {
			out[d.Story] = true
		}
	}
	return out, nil
}

// All is every line of the log, oldest first. The lines are the log's
// own, shared with every reader and never changed, so they are only
// read: a line is never written to, and an append to what All gave
// starts a copy of its own.
func (l *Log) All() ([]Decision, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.load(); err != nil {
		return nil, err
	}
	return l.lines[:len(l.lines):len(l.lines)], nil
}

// TakenByApp is the stories the lines of a log say the app took into a brief
// by itself, ActAutoTakeIn, but for those Tim took back with Undo and those
// he took in himself too, before or after: he queued or rejected the app's
// pick and took it in again. A bookmark is a pick of his. A story keeps its
// ID from one brief to the next, so the lines name it across briefs.
func TakenByApp(all []Decision) map[string]bool {
	app, his, undone := map[int64]string{}, map[int64]string{}, map[int64]bool{}
	for _, d := range all {
		switch d.Act {
		case ActAutoTakeIn:
			app[d.Seq] = d.Story
		case ActTakeIn, ActPullIn, ActBookmark:
			his[d.Seq] = d.Story
		case ActUndo, ActRedo:
			undone[d.Undoes] = d.Act == ActUndo
		}
	}
	out := map[string]bool{}
	for seq, story := range app {
		if !undone[seq] {
			out[story] = true
		}
	}
	for seq, story := range his {
		if !undone[seq] {
			delete(out, story)
		}
	}
	return out
}

// WorkedOn is the stories the lines of a log say the user worked on, more than
// which list each is in: split or merged, a post chosen or a link put right,
// connected or taken out, a note, words, a draft or research. An act taken back
// counts too, since Redo does it again on the posts the story had. A story keeps
// its ID from one brief to the next, so the lines name it across briefs.
func WorkedOn(all []Decision) map[string]bool {
	out := map[string]bool{}
	for _, d := range all {
		switch d.Act {
		case ActSplit, ActMerge, ActMain, ActFixLink, ActConnect, ActDisconnect, ActNote, ActHandEdit, ActRedraft, ActPolish, ActVariant, ActResearch:
			out[d.Story] = true
		}
	}
	return out
}

// Bytes is the file of the log as it is on the disk, read under the lock
// a line is written under, so no line is half there, and nothing before
// the first act. A report of a problem carries it, and a log this build
// cannot read is carried too, since it may be the fault.
func (l *Log) Bytes() ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	raw, err := afero.ReadFile(l.files, l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}

// read reads the log, and gives the number of its next line. A last line
// cut short by a crash in the middle of a write is left out, since nothing
// after it was written. A line that cannot be read is passed over and stays
// in the file, since nothing rewrites a line: its act is lost to Undo and to
// what learns from the log, and every other act is there, see damaged.go.
func (l *Log) read() (out []Decision, next int64, bad Damage, err error) {
	raw, err := afero.ReadFile(l.files, l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 1, bad, nil
	}
	if err != nil {
		return nil, 0, bad, err
	}
	next = 1
	n := 0
	for line := range bytes.Lines(raw) {
		n++
		text := bytes.TrimSpace(line)
		if len(text) == 0 {
			continue
		}
		var d Decision
		if err := json.Unmarshal(text, &d); err != nil {
			if !bytes.HasSuffix(line, []byte("\n")) {
				break
			}
			if bad.Lines++; bad.Lines == 1 {
				bad.First = n
			}
			next++
			continue
		}
		out, next = append(out, d), d.Seq+1
	}
	return out, next, bad, nil
}
