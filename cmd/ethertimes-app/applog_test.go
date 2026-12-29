package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/engine"
	"ethertimes/engine/trace"
	"ethertimes/internal/stories"

	"github.com/rs/zerolog"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// testLog opens the app's log in a folder of the test's own and gives
// what it holds, a line each, read as JSON. A line that is not whole JSON
// fails the test.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func testLog(t *testing.T) (path string, read func() []map[string]any) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "logs", "app.log")
	// The log is one for the whole test program, so a window an earlier
	// test wired to it would hear the runs of this one, several at once.
	theLog.ran.Store(nil)
	theWork.tell(nil)
	theLog.uses.Store(nil)
	theLog.open(path)
	t.Cleanup(func() {
		theLog.close()
		theLog.ran.Store(nil)
		theWork.tell(nil)
		theLog.uses.Store(nil)
		theLog.recent.forget()
		theLog.act.Store(nil)
	})
	return path, func() []map[string]any {
		t.Helper()
		whole, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// Work that still runs may be writing its line right now, and the
		// system gives a reader the first half of it.
		whole = whole[:bytes.LastIndexByte(whole, '\n')+1]
		var lines []map[string]any
		scan := bufio.NewScanner(bytes.NewReader(whole))
		scan.Buffer(nil, 1<<20)
		for scan.Scan() {
			var line map[string]any
			if err := json.Unmarshal(scan.Bytes(), &line); err != nil {
				t.Fatalf("a line of the log is not whole JSON: %v\n%s", err, scan.Text())
			}
			lines = append(lines, line)
		}
		return lines
	}
}

// find is the first line whose message starts so, or nil.
func find(lines []map[string]any, msg string) map[string]any {
	for _, l := range lines {
		if s, _ := l["msg"].(string); strings.HasPrefix(s, msg) {
			return l
		}
	}
	return nil
}

// has says whether a line holds every field given, as the log wrote it.
func has(t *testing.T, line map[string]any, want map[string]any) {
	t.Helper()
	if line == nil {
		t.Errorf("no line for %v", want)
		return
	}
	for k, v := range want {
		if fmt.Sprint(line[k]) != fmt.Sprint(v) {
			t.Errorf("%s is %v, want %v, in %v", k, line[k], v, line)
		}
	}
}

// The window's lines reach the app's log as JSON, each under the moment
// the window said it, with its level and the run of the app, with what one call may write held to a few hundred lines.
// Several windows' calls at once keep their lines whole. A trace line is
// kept in memory, not in the file.
func TestSaidWritesTheAppLog(t *testing.T) {
	_, read := testLog(t)

	f := &EtherTimes{}
	before := time.Now().Add(-3 * time.Second).Truncate(time.Millisecond) //nolint:forbidigo // the app's log holds what the window said against the real clock
	f.Said([]SaidLine{
		{At: float64(before.UnixMilli()), Level: "error", Text: "frame queue: The app could not decode the picture."},
		{Text: "story pane: opening\n"},
		{Level: "trace", Text: "a frame"},
	})
	var lots []SaidLine
	for i := range 430 {
		lots = append(lots, SaidLine{Text: fmt.Sprintf("line %d", i)})
	}
	f.Said(lots)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() { f.Said([]SaidLine{{Text: fmt.Sprintf("at once %d %s", i, strings.Repeat("x", 3000))}}) })
	}
	wg.Wait()

	lines := read()
	err := find(lines, "frame queue:")
	has(t, err, map[string]any{"level": "error", "from": "window", "run": theLog.run})
	if at, _ := time.Parse(zerolog.TimeFieldFormat, fmt.Sprint(err["time"])); !at.Equal(before) {
		t.Errorf("the line stands at %v, want the moment the window said it, %v", err["time"], before)
	}
	has(t, find(lines, "story pane: opening"), map[string]any{"level": "debug", "msg": "story pane: opening"})
	if find(lines, "a frame") != nil {
		t.Error("a trace line was written to the file")
	}
	if !strings.Contains(string(theLog.recent.all()), `"level":"trace","time"`) || !strings.Contains(string(theLog.recent.all()), `"msg":"a frame"`) {
		t.Errorf("the trace line is not kept in memory: %s", theLog.recent.all())
	}
	has(t, find(lines, "line 399"), map[string]any{"level": "debug"})
	has(t, find(lines, "and 30 lines more"), map[string]any{"level": "warn", "more": 30})
	if find(lines, "line 400") != nil {
		t.Error("one call wrote more than 400 lines")
	}
	for i := range 8 {
		start := fmt.Sprintf("at once %d ", i)
		if l := find(lines, start); l == nil || l["msg"] != start+strings.Repeat("x", 2000-len(start))+"…" {
			t.Errorf("the long line %d is not whole and cut at 2000 characters", i)
		}
	}
}

// Wails's own lines go into the same file, from info up, since its debug
// lines are one for every request the window makes.
func TestWailsWritesTheAppLog(t *testing.T) {
	_, read := testLog(t)
	wails := theLog.slog("wails", zerolog.InfoLevel)
	wails.Debug("Asset Request:", "path", "/frames/read")
	wails.Error("the window could not be made", "error", "no display")

	lines := read()
	if find(lines, "Asset Request") != nil {
		t.Error("Wails's debug line was written")
	}
	has(t, find(lines, "the window could not be made"), map[string]any{
		"level": "error", "from": "wails", "run": theLog.run, "error": "no display",
	})
}

// A line said through slog goes the way every other line goes: the file
// it lands in tells Settings that it grew, and a trace line is kept in
// memory, not in the file. It went straight to the file before, so
// Settings did not hear of Wails's lines.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func TestALineSaidThroughSlogGoesTheWayEveryLineGoes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "app.log")
	l := &appLog{run: "slog", grew: make(chan struct{}, 1)}
	l.open(path)
	t.Cleanup(l.close)
	said := l.slog("wails", zerolog.TraceLevel)

	said.Info("the window was made")
	select {
	case <-l.grew:
	default:
		t.Error("a line said through slog did not tell Settings the log grew")
	}

	said.Log(context.Background(), slog.LevelDebug-4, "a request asked")
	if !strings.Contains(string(l.recent.all()), "a request asked") {
		t.Error("a trace line said through slog is not in the recent lines")
	}
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(file), "the window was made") || strings.Contains(string(file), "a request asked") {
		t.Errorf("the file holds\n%s\nwant the info line and not the trace line", file)
	}
}

// The log keeps to its size: past 10 MB it starts a new file and keeps
// the one before beside it, so it never fills the disk. Lines written
// from many places at once while it does stay whole.
//
// On the real disk: lumberjack starts a new file of the log on the disk.
func TestTheLogKeepsToItsSize(t *testing.T) {
	path, read := testLog(t)
	text := strings.Repeat("y", 1000)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 1500 {
				theLog.line(zerolog.DebugLevel, "app").Msg(text)
			}
		})
	}
	wg.Wait()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > appLogMB<<20 {
		t.Errorf("the log is %d bytes, more than %d MB", info.Size(), appLogMB)
	}
	older, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "app-*"))
	if len(older) == 0 {
		t.Error("no older file was kept beside the log")
	}
	read()
}

// The trace lines kept in memory are the last few thousand, oldest first,
// and lines written from many places at once stay whole.
func TestTheRecentTraceLinesAreTheLast(t *testing.T) {
	testLog(t)
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			for i := range recentMost / 2 {
				theLog.line(zerolog.TraceLevel, "files").Int("w", w).Int("i", i).Msg("pull")
			}
		})
	}
	wg.Wait()
	theLog.line(zerolog.TraceLevel, "files").Msg("the last")
	kept := strings.Split(strings.TrimSuffix(string(theLog.recent.all()), "\n"), "\n")
	if len(kept) != recentMost {
		t.Errorf("%d lines are kept, want %d", len(kept), recentMost)
	}
	for _, line := range kept {
		if !json.Valid([]byte(line)) {
			t.Fatalf("a kept line is not whole: %s", line)
		}
	}
	if !strings.Contains(kept[len(kept)-1], "the last") {
		t.Errorf("the newest line is not last: %s", kept[len(kept)-1])
	}
}

// What an engine the app makes outside a job says goes into the app's log
// under the part, at its level, a detail at debug, and its progress not at
// all. Without it, what the engines that keep the model, judge the
// stories, fetch the models and hear a dictation warned about would go
// nowhere.
func TestAnEngineOutsideAJobWritesIntoTheAppsLog(t *testing.T) {
	_, read := testLog(t)
	log := engineLog("stories")
	log.Detail("the judge's answer was read again")
	log.Warn("the model's answer was cut off, the story is judged again")
	log.Progress("judging")
	log.Error("llama-server is missing")
	lines := read()
	has(t, find(lines, "the judge's answer was read again"), map[string]any{"level": "debug", "from": "stories"})
	has(t, find(lines, "the model's answer was cut off"), map[string]any{"level": "warn", "from": "stories"})
	has(t, find(lines, "llama-server is missing"), map[string]any{"level": "error", "from": "stories"})
	if find(lines, "judging") != nil {
		t.Error("the engine's progress was written")
	}
}

// What a library or net/http says through the standard library's log
// goes into the app's log as a warning. It went to the standard error,
// which nobody reads on a Mac app opened from Finder.
//
// Not parallel: it points the process's standard log at the app's log.
// On the real disk: lumberjack writes the log and knows only the disk.
func TestTheStandardLogWritesIntoTheAppsLog(t *testing.T) {
	_, read := testLog(t)
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
		log.SetFlags(log.LstdFlags)
	})
	theLog.takeStandardLog()
	log.Printf("http: TLS handshake error from %s", "127.0.0.1")
	has(t, find(read(), "http: TLS handshake error"), map[string]any{
		"level": "warn", "from": "app", "msg": "http: TLS handshake error from 127.0.0.1",
	})
}

// A panic Wails catches goes into the app's log with its stack, and the
// app goes on. Wails' own handler ended the app.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func TestAPanicWailsCatchesIsInTheAppsLog(t *testing.T) {
	_, read := testLog(t)
	wailsPanicked(&application.PanicDetails{Error: errors.New("a window event nobody handled before"), FullStackTrace: "goroutine 1 [running]:"})
	has(t, find(read(), "stopped unexpectedly"), map[string]any{
		"level": "error", "from": "wails", "msg": "stopped unexpectedly: a window event nobody handled before", "stack": "goroutine 1 [running]:",
	})
}

// Settings, Advanced shows the app's log, its files with the older ones,
// their size and their lines, and removes them all, and nothing else in
// their folder. The next line starts a new log, which says what went.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func TestTheLogCanBeRemovedWhole(t *testing.T) {
	path, read := testLog(t)
	dir := filepath.Dir(path)
	for i := range 4 {
		theLog.line(zerolog.InfoLevel, "app").Int("i", i).Msg("a line before")
	}
	var older bytes.Buffer
	z := gzip.NewWriter(&older)
	_, _ = z.Write([]byte("{}\n{}\n{}\n"))
	_ = z.Close()
	if err := os.WriteFile(filepath.Join(dir, "app-2026-10-09T10-00-00.000.log.gz"), older.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &EtherTimes{}
	st := s.AppLog()
	if st.Path != path || st.Files != 2 || st.Lines != 4+3 || st.Bytes <= int64(older.Len()) {
		t.Fatalf("the log is %+v, want %s in 2 files with 7 lines", st, path)
	}

	// Lines keep coming while it is removed, from everywhere at once.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 200 {
				theLog.line(zerolog.DebugLevel, "app").Msg("a line while it goes")
			}
		})
	}
	after, err := s.RemoveAppLog()
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "app-2026-10-09T10-00-00.000.log.gz")); !os.IsNotExist(err) {
		t.Fatalf("the older file of the log is still there, %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "notes.txt")); err != nil || string(b) != "mine" {
		t.Fatalf("a file beside the log that is not the log's went too, %v", err)
	}
	if after.Files != 1 || after.Path != path {
		t.Fatalf("after removing, the log is %+v, want one new file", after)
	}
	lines := read()
	if find(lines, "a line before") != nil {
		t.Fatal("a line from before is still in the log")
	}
	gone := find(lines, "the app's log was removed")
	// The lines said while it went count too, so at least the seven.
	if n, _ := gone["lines"].(float64); gone == nil || gone["files"] != float64(2) || n < 7 {
		t.Fatalf("the new log says %v, want what went", gone)
	}
}

// Settings shows the last five toasts the app showed, newest first, read
// back from its log, the older files too, with when each came. A toast
// said again stands once, where it was said last. A line an older build
// wrote with a video field is read as any other. A line that only names a toast, one from elsewhere and one cut off
// are no toasts. Removing the log takes them away too.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func TestSettingsShowsTheLastToasts(t *testing.T) {
	path, _ := testLog(t)
	dir := filepath.Dir(path)
	s := &EtherTimes{}
	if st := s.AppLog(); len(st.Toasts) != 0 {
		t.Fatalf("a log with no toast shows %v", st.Toasts)
	}

	// Two toasts in the older file, from before the log turned over.
	var older bytes.Buffer
	z := gzip.NewWriter(&older)
	_, _ = z.Write([]byte(`{"level":"warn","time":"2026-11-12T09:00:00.000+01:00","run":"a","from":"window","toast":true,"msg":"one"}` + "\n" +
		`{"level":"warn","time":"2026-11-12T09:01:00.000+01:00","run":"a","from":"window","video":"talk.mp4","toast":true,"msg":"two"}` + "\n"))
	_ = z.Close()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app-2026-11-12T09-02-00.000.log.gz"), older.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(-30 * time.Second).Truncate(time.Millisecond) //nolint:forbidigo // the app's log holds what the window said against the real clock
	at := func(i int) float64 { return float64(start.Add(time.Duration(i) * time.Second).UnixMilli()) }
	s.Said([]SaidLine{
		{At: at(0), Level: "warn", Toast: true, Text: "three"},
		{At: at(1), Level: "info", Text: "toast closed: three"},
		{At: at(2), Level: "warn", Toast: true, Text: "The source could not be read."},
		{At: at(3), Level: "warn", Toast: true, Text: "four"},
		{At: at(4), Level: "warn", Text: "the window said \"toast\":true as words"},
		{At: at(5), Level: "warn", Toast: true, Text: "five"},
		{At: at(6), Level: "warn", Toast: true, Text: "four"},
	})
	theLog.line(zerolog.WarnLevel, "app").Bool("toast", true).Msg("not the window's")
	if f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0); err != nil {
		t.Fatal(err)
	} else {
		_, _ = f.WriteString(`{"level":"warn","from":"window","toast":true,"msg":"cut of` + "\n")
		_ = f.Close()
	}

	got := s.AppLog().Toasts
	want := []LoggedToast{
		{At: int64(at(6)), Text: "four"},
		{At: int64(at(5)), Text: "five"},
		{At: int64(at(2)), Text: "The source could not be read."},
		{At: int64(at(0)), Text: "three"},
		{At: time.Date(2026, 11, 12, 8, 1, 0, 0, time.UTC).UnixMilli(), Text: "two"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("Settings shows the toasts\n%v\nwant the last five, newest first\n%v", got, want)
	}

	if _, err := s.RemoveAppLog(); err != nil {
		t.Fatal(err)
	}
	if st := s.AppLog(); len(st.Toasts) != 0 {
		t.Fatalf("the log was removed, and Settings still shows %v", st.Toasts)
	}
}

// shows fails t unless Settings was sent the log with files, lines and
// the toasts texts, newest first.
func shows(t *testing.T, st LogStatus, files, lines int, texts ...string) {
	t.Helper()
	got := []string{}
	for _, t := range st.Toasts {
		got = append(got, t.Text)
	}
	if st.Files != files || st.Lines != lines || !slices.Equal(got, texts) {
		t.Fatalf("Settings shows %d files, %d lines and %v, want %d, %d and %v", st.Files, st.Lines, got, files, lines, texts)
	}
}

// toast writes a toast into the log l, the way the window says one.
func (l *appLog) toast(text string) {
	l.line(zerolog.WarnLevel, "window").Bool("toast", true).Msg(text)
}

// Settings, while it is open, is sent the log as lines are written,
// without a reload: the log as it stands when it opens, then the toasts
// that came and the lines counted, once a beat however many lines come
// in it, the same as read afresh. A log turned over is a new file of the
// same name, and is counted as one.
//
// The watch runs on its own goroutine, and may take the signal of a line
// written before Settings opened only after it opened. Either way
// Settings is sent the log as it stands once, which is what the test
// expects. A line written while Settings is closed sends nothing, see
// TestClosedSettingsIsSentNoLog.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func TestSettingsSeesTheLogAsItIsWritten(t *testing.T) {
	l := &appLog{run: "watch", grew: make(chan struct{}, 1)}
	l.open(filepath.Join(t.TempDir(), "logs", "app.log"))
	t.Cleanup(l.close)
	// Turned over by hand below, and kept plain, since packing it runs
	// on lumberjack's own goroutine.
	l.file.Compress = false
	told := make(chan LogStatus, 4)
	beat := make(chan time.Time)
	done := make(chan struct{})
	go func() {
		l.watch(func(st LogStatus) { told <- st }, func() <-chan time.Time { return beat })
		close(done)
	}()

	// Opened, Settings is sent the log as it stands.
	l.toast("before")
	l.settingsOpen(true)
	shows(t, <-told, 1, 1, "before")

	// A line in the beat after it is sent once the beat is over.
	l.toast("one")
	beat <- time.Time{}
	shows(t, <-told, 1, 2, "one", "before")

	// Two lines in one beat are one message, sent once the beat is over.
	l.line(zerolog.InfoLevel, "app").Msg("a line")
	l.toast("two")
	beat <- time.Time{}
	shows(t, <-told, 1, 4, "two", "one", "before")

	// The same as the log read afresh.
	l.counting.Lock()
	l.counted = nil
	l.counting.Unlock()
	shows(t, l.status(), 1, 4, "two", "one", "before")

	// Turned over, the old file keeps its lines under a new name, and a
	// new one starts under the old name. It grows past where the old one
	// was read, and is still read from its start.
	if err := l.file.Rotate(); err != nil {
		t.Fatal(err)
	}
	for range 6 {
		l.line(zerolog.InfoLevel, "app").Msg("a line in the new file")
	}
	l.toast("three")
	beat <- time.Time{}
	shows(t, <-told, 2, 11, "three", "two", "one", "before")

	close(l.grew)
	beat <- time.Time{}
	<-done
}

// A line written while Settings is closed sends Settings nothing, nor
// does the signal of its opening, taken once it was closed again. The
// watch is run to its end, on the signal of the line and a channel then
// closed, so nothing it could send is still to come.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func TestClosedSettingsIsSentNoLog(t *testing.T) {
	l := &appLog{run: "closed", grew: make(chan struct{}, 1)}
	l.open(filepath.Join(t.TempDir(), "logs", "app.log"))
	t.Cleanup(l.close)
	l.settingsOpen(true)
	l.settingsOpen(false)
	l.toast("while closed")
	close(l.grew)
	l.watch(func(st LogStatus) {
		t.Errorf("Settings is closed, and was sent the log with %d lines", st.Lines)
	}, func() <-chan time.Time {
		t.Fatal("Settings is closed, and the watch waited for a beat")
		return nil
	})
}

// close stops writing the log, for the tests, the way the app's process
// ending does. Nothing watches the log then either, so a walk that ends
// with Settings open leaves no watch to the walk after it.
func (l *appLog) close() {
	l.watching.Store(false)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.root.Store(nil)
	l.stepsRoot.Store(nil)
	l.timesRoot.Store(nil)
	if l.file != nil {
		_ = l.file.Close()
		_ = l.steps.Close()
		_ = l.times.Close()
		l.file, l.steps, l.times = nil, nil, nil
	}
}

// forget lets the kept lines go, for the tests.
func (r *recentLines) forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines, r.next = nil, 0
}

// The log says of every ask of the language model which it was, which
// try, how its answer ended and whether it fitted, and holds no word of
// what was asked or answered.
func TestTheLogSaysHowEachAskEnded(t *testing.T) {
	_, read := testLog(t)
	ask := stories.Fitted(stories.Ask{Name: "the notes of a page", System: "You read one page.", User: "Uniswap v5 is live"}, 2, func(answer string) (bool, error) {
		if answer != "whole" {
			return false, errors.New("it is not whole")
		}
		return true, nil
	})
	var text string
	var answer engine.Answer
	var err error
	m := asksTimed(func(context.Context, stories.Ask) (string, engine.Answer, error) { return text, answer, err })
	for _, one := range []struct {
		text   string
		answer engine.Answer
		err    error
	}{
		{"whole", engine.Answer{Finish: "stop", Took: 1500 * time.Millisecond, PromptTokens: 900, Written: 40, Kept: 700}, nil},
		{"cut", engine.Answer{Finish: "length"}, nil},
		{"", engine.Answer{}, errors.New("the local model did not answer")},
		{"", engine.Answer{Finish: "length", Written: 1200}, errors.New("the local model wrote nothing")},
	} {
		text, answer, err = one.text, one.answer, one.err
		if got, gave := m(context.Background(), ask); got != text || gave != err {
			t.Errorf("the ask gave %q, %v, want %q, %v", got, gave, text, err)
		}
	}
	// One that is timed names its span, the first here.
	text, answer, err = "", engine.Answer{}, context.Canceled
	_, _ = m(trace.NewRecorder(func() time.Time { return testNow }, func(trace.Told) {}).On(context.Background()), ask)
	lines := read()
	if len(lines) != 5 {
		t.Fatalf("%d lines, want one an ask: %v", len(lines), lines)
	}
	named := map[string]any{"from": "stories", "ask": "the notes of a page", "prompt": ask.Print(), "try": 2.0}
	for i, want := range []map[string]any{
		{"level": "info", "ended": "stop", "fits": true, "ms": 1500.0, "read": 900.0, "wrote": 40.0, "kept": 700.0},
		{"level": "warn", "ended": "length", "fits": false},
		{"level": "warn", "error": "the local model did not answer"},
		{"level": "warn", "error": "the local model wrote nothing", "ended": "length", "wrote": 1200.0},
		{"level": "info", "error": "context canceled", "span": "1"},
	} {
		has(t, lines[i], named)
		has(t, lines[i], want)
		for _, v := range lines[i] {
			if s, ok := v.(string); ok && (strings.Contains(s, "Uniswap") || strings.Contains(s, "You read") || s == "whole" || s == "cut") {
				t.Errorf("the line holds words of the ask or its answer: %v", lines[i])
			}
		}
	}
	other := ask
	if other.System = "You read one page well."; other.Print() == ask.Print() {
		t.Error("two asks told differently have one print")
	}
}
