// Package timings reads back how long the app's work took, the lines
// cmd/ethertimes-app writes into timings.log, and works out what the
// Performance page shows of them: how each part of the app does against
// what is usual for it, the runs with what their time went into, what the
// language model's time went into, and what the app takes of the Mac. See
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
	collecting    = "collect"
	readSources   = "read the sources"
	readSource    = "read a source"
	grouping      = "group"
	judging       = "judge"
	judgeStory    = "judge a story"
	researching   = "research"
	waitInLine    = "wait in line"
	takeTurn      = "a turn"
	notePage      = "note a page"
	findSources   = "find sources"
	writing       = "write"
	polishing     = "polish"
	asking        = "ask"
	waitForSlot   = "wait for a slot"
	waitForLoad   = "wait for the language model to load"
	loading       = "load the language model"
	loadingSpeech = "load the speech model"
	readPrompt    = "read the prompt"
	writeAnswer   = "write the answer"
	dictating     = "dictate"
	writeRest     = "write down the rest"
	opening       = "open the app"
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
	// After says on Find that it was the batch after a Collect, and
	// on a wait for a slot, as a number, how many asks stood before it.
	After any `json:"after"`

	// What the memory of words did, see memorymodel.go.
	Texts    int    `json:"texts"`
	TextsOut int    `json:"texts_out"`
	OfTexts  int    `json:"of_texts"`
	Words    int64  `json:"words"`
	Knows    int    `json:"knows"`
	As       string `json:"as"`
	Bytes    int64  `json:"bytes"`
	Bubbles  int    `json:"bubbles"`
	Stories  int    `json:"stories"`
	Pages    int    `json:"pages"`
	// Wanted is how many drafts were asked for.
	Wanted int `json:"wanted"`

	// What the app and the page in its window took of the Mac by then, 0
	// where the line does not say.
	AppMB     int64 `json:"app_mb"`
	WindowMB  int64 `json:"window_mb"`
	AppCPU    int64 `json:"app_cpu_ms"`
	WindowCPU int64 `json:"window_cpu_ms"`
	// Awake is how long the Mac was awake since it started.
	Awake int64 `json:"awake_ms"`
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

// lines hands each line of r to give. A line that is no whole JSON, as a
// crash leaves the last one, or names no step is passed over.
func lines(r io.Reader, give func(line)) error {
	return someLines(r, func([]byte) bool { return true }, give)
}

// someLines is lines of those that wants says are wanted, before they are
// decoded, which is what takes the time.
func someLines(r io.Reader, wants func([]byte) bool, give func(line)) error {
	in := bufio.NewReaderSize(r, 64<<10)
	// One line, read into again and again, since each is handed on as a copy.
	var l line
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
		if len(b) > 0 && wants(b) {
			l = line{}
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
