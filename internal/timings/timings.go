// Package timings reads back how long the app's work took, the lines
// cmd/ethertimes-app writes into timings.log, and works out what the
// Performance page shows of them: how each part of the app does against
// what is usual for it, the runs, the steps, what the language model's
// time went into, what the app takes of the Mac, and what stands out. See
// docs/decisions/2026-12-25-the-performance-page-reads-the-timings.md, and
// Timings in docs/LOGGING.md for the lines.
//
// It is handed the lines and gives numbers, names of steps and IDs. It
// opens no file, and knows nothing of what a source or a story is called.
//
// The lines are read once, from the oldest to the newest, and only the
// steps of the runs still going are held, so weeks of them need little
// memory. A line is written as its step ends, so a run's own line, with
// its end, is its last.
package timings

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"ethertimes/engine/trace"
)

// Cut is how a run ended that was still going as the app ended, by a quit
// or a crash. The other ends are engine/trace's.
const Cut trace.Outcome = "cut"

// The steps the page's numbers are read from, by the names their packages
// give them, see Timings in docs/LOGGING.md. Every other step is timed and
// drawn by the name on its line, and needs none here.
const (
	collecting  = "collect"
	readSources = "read the sources"
	readSource  = "read a source"
	grouping    = "group"
	judging     = "judge"
	judgeStory  = "judge a story"
	researching = "research"
	waitInLine  = "wait in line"
	findSources = "find sources"
	writing     = "write"
	polishing   = "polish"
	asking      = "ask"
	waitForSlot = "wait for a slot"
	loading     = "load the language model"
	readPrompt  = "read the prompt"
	writeAnswer = "write the answer"
	writeRest   = "write down the rest"
	opening     = "open the app"
	drawing     = "draw the window"
)

// line is one line of timings.log, with the fields the page reads.
type line struct {
	App   string        `json:"run"`
	Span  string        `json:"span"`
	In    string        `json:"in"`
	Of    string        `json:"of"`
	Build string        `json:"build"`
	Name  string        `json:"name"`
	Began time.Time     `json:"began"`
	MS    int64         `json:"ms"`
	End   trace.Outcome `json:"end"`

	Ask     string `json:"ask"`
	Fits    *bool  `json:"fits"`
	Story   string `json:"story"`
	By      string `json:"by"`
	Act     string `json:"act"`
	Source  int64  `json:"source"`
	Try     int    `json:"try"`
	Sources int    `json:"sources"`
	Found   int    `json:"found"`
	Tokens  int64  `json:"tokens"`
	Kept    int64  `json:"kept"`
	Place   int    `json:"place"`
	Behind  string `json:"behind"`
	Updated bool   `json:"updated"`
	// After says on Find sources that it was the batch after a Collect, and
	// on a wait for a slot, as a number, how many asks stood before it.
	After any `json:"after"`

	// What the app and the page in its window took of the Mac by then, 0
	// where the line does not say.
	AppMB     int64 `json:"app_mb"`
	WindowMB  int64 `json:"window_mb"`
	AppCPU    int64 `json:"app_cpu_ms"`
	WindowCPU int64 `json:"window_cpu_ms"`
	// Awake is how long the Mac was awake since it started.
	Awake int64 `json:"awake_ms"`
}

// Does is what a step did with its time, for a run's time split in three
// and for its drawing.
type Does string

const (
	// Models is the language model at work, and Waits a step that waited
	// for something. Every other step is neither.
	Models Does = "model"
	Waits  Does = "wait"
)

func does(name string) Does {
	switch {
	case name == readPrompt || name == writeAnswer || name == loading:
		return Models
	case strings.HasPrefix(name, "wait "):
		return Waits
	}
	return ""
}

func (l *line) ended() time.Time { return l.Began.Add(time.Duration(l.MS) * time.Millisecond) }

// key is the run a line belongs to, one of a kind over every start of the
// app: a span's ID is one of a kind within its start alone.
func (l *line) key() string {
	if l.In == "" {
		return l.App + "/" + l.Span
	}
	return l.App + "/" + l.Of
}

// lines hands each line of r that take lets through to give. A line that
// is no whole JSON, as a crash leaves the last one, or names no step is
// passed over. take sees the bytes, so a line nobody asked for is never
// taken apart.
func lines(r io.Reader, take func([]byte) bool, give func(line)) error {
	in := bufio.NewReaderSize(r, 64<<10)
	for {
		// A line is read where it lies in the buffer, since weeks have a
		// hundred thousand, and only one longer than that is put together.
		b, err := in.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			var rest []byte
			b = bytes.Clone(b)
			rest, err = in.ReadBytes('\n')
			b = append(b, rest...)
		}
		if len(b) > 0 && take(b) {
			var l line
			if json.Unmarshal(b, &l) == nil && l.Name != "" && l.Span != "" && !l.Began.IsZero() && l.MS >= 0 {
				give(l)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// Step is one step of a run, as the page draws it.
type Step struct {
	ID string `json:"id"`
	// In is the step it is part of, "" for the run itself.
	In   string `json:"in"`
	Name string `json:"name"`
	Does Does   `json:"does"`
	// At is when it began, in ms after its run did.
	At  int64         `json:"at"`
	MS  int64         `json:"ms"`
	End trace.Outcome `json:"end"`
	// Ask is which ask of the language model it is, Source the source it
	// read and Story the story it was for, where it says so.
	Ask    string `json:"ask"`
	Source int64  `json:"source"`
	Story  string `json:"story"`
}

// Steps are the steps of the run named key, as Run.Key has it, in the
// order they ended, from the lines of r. A run in several files is read by
// calling it with each.
func Steps(r io.Reader, key string, began time.Time) ([]Step, error) {
	app, run, _ := bytes.Cut([]byte(key), []byte("/"))
	inApp := []byte(`"run":"` + string(app) + `"`)
	own, part := []byte(`"span":"`+string(run)+`"`), []byte(`"of":"`+string(run)+`"`)
	var steps []Step
	err := lines(r, func(b []byte) bool {
		return bytes.Contains(b, inApp) && (bytes.Contains(b, part) || bytes.Contains(b, own))
	}, func(l line) {
		if l.key() != key || l.End == trace.Running {
			return
		}
		steps = append(steps, Step{ID: l.Span, In: l.In, Name: l.Name, Does: does(l.Name), At: l.Began.Sub(began).Milliseconds(), MS: l.MS,
			End: l.End, Ask: l.Ask, Source: l.Source, Story: l.Story})
	})
	return steps, err
}
