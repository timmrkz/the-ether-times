package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/lab"
)

// What macOS itself wrote down of a start of the app, for the Laboratory, see
// slowStarts in internal/lab. macOS keeps a log of every program for some
// days, with WebKit's own lines in it: when the page counted as in sight, when
// its drawing was held and let go, when its processes started. So a start that
// is over can still be read, in the order things happened.
//
// It is the log of the whole Mac, so only lines about this app are kept: its
// own, those of the WebKit processes it names, and those of macOS that name
// the app. Of everything else in macOS stays a count. macOS writes <private>
// for what a program calls private, and addresses and folders are taken out
// here.

// macLogMost is the most lines kept of one start, and macLogLong the most
// letters of one.
const (
	macLogMost = 1500
	macLogLong = 240
)

// macLine is a line of macOS's log, as log show prints it.
type macLine struct {
	Timestamp string `json:"timestamp"`
	Path      string `json:"processImagePath"`
	PID       int    `json:"processID"`
	Subsystem string `json:"subsystem"`
	Category  string `json:"category"`
	Message   string `json:"eventMessage"`
	at        time.Time
}

const macLogTime = "2006-01-02 15:04:05.000000-0700"

func (l macLine) program() string { return path.Base(l.Path) }

// apples says a program is a part of macOS, whose name says nothing of what
// else is on the Mac.
func (l macLine) apples() bool {
	return l.program() == "kernel" || strings.HasPrefix(l.Path, "/System/") || strings.HasPrefix(l.Path, "/usr/")
}

// errNoMacLog is a Mac that keeps nothing of the time any more.
var errNoMacLog = errors.New("macOS kept nothing of this start")

// macLogWithin is the longest macOS may take to find a few seconds in its log.
const macLogWithin = 3 * time.Minute

// pastStart is what macOS wrote down of the app from from to to.
func pastStart(ctx context.Context, from, to time.Time) (lab.Past, error) {
	ctx, cancel := context.WithTimeout(ctx, macLogWithin)
	defer cancel()
	var p lab.Past
	refused, err := showMacLog(ctx, from, to, func(r io.Reader) (err error) {
		p, err = readMacLog(r, from, to)
		return err
	})
	if refused = macSaid(refused); refused != "" && len(p.Trace) == 0 {
		return p, fmt.Errorf("macOS did not show its log: %s", refused)
	}
	return p, err
}

// readMacLog reads what log show printed, a JSON list, and keeps what tells of
// the app from from to to.
func readMacLog(r io.Reader, from, to time.Time) (lab.Past, error) {
	d := json.NewDecoder(r)
	if t, err := d.Token(); err != nil || t != json.Delim('[') {
		return lab.Past{}, errNoMacLog
	}
	var lines []macLine
	for d.More() {
		var l macLine
		if err := d.Decode(&l); err != nil {
			return lab.Past{}, fmt.Errorf("macOS's log could not be read: %w", err)
		}
		at, err := time.Parse(macLogTime, l.Timestamp)
		if err != nil || at.Before(from) || at.After(to) {
			continue
		}
		l.at = at
		lines = append(lines, l)
	}
	slices.SortStableFunc(lines, func(a, b macLine) int { return a.at.Compare(b.at) })
	return macPast(lines, from), nil
}

var (
	macNumber  = regexp.MustCompile(`\d+`)
	macAddress = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://\S*`)
	macHome    = regexp.MustCompile(`/Users/[^/\s]+`)
)

const (
	macApp      = "ethertimes"
	macWebKit   = "com.apple.WebKit."
	macCompiler = "MTLCompilerService"
)

// macPast keeps the lines about the app, each with the seconds since from, and
// counts the rest of macOS's by program.
func macPast(lines []macLine, from time.Time) lab.Past {
	names := func(l macLine) bool {
		return strings.Contains(strings.ToLower(l.Message), macApp) && l.apples()
	}
	own := func(l macLine) bool { return l.program() == "ethertimes-app" }
	// A WebKit process is the app's where the app, or macOS speaking of the
	// app, gives its number. Safari's are not.
	numbers := map[int]bool{}
	for _, l := range lines {
		if own(l) || names(l) {
			for _, n := range macNumber.FindAllString(l.Message, -1) {
				if pid, err := strconv.Atoi(n); err == nil {
					numbers[pid] = true
				}
			}
		}
	}
	var p lab.Past
	count, rest := map[string]int{}, map[string]int{}
	left := 0
	for _, l := range lines {
		who := l.program()
		switch {
		case own(l):
			who = "app"
		case strings.HasPrefix(who, macWebKit) && numbers[l.PID]:
		case names(l), who == macCompiler:
		default:
			if l.apples() {
				rest[who]++
			}
			continue
		}
		count[who]++
		if len(p.Trace) == macLogMost {
			left++
			continue
		}
		p.Trace = append(p.Trace, macSaid(fmt.Sprintf("%.3f %s %s:%s %s", l.at.Sub(from).Seconds(), who, l.Subsystem, l.Category, l.Message)))
	}
	if len(p.Trace) == 0 {
		return p
	}
	p.Said = fmt.Sprintf("%d lines of the app, %d of WebKit's page, %d of WebKit's drawing", count["app"], count[macWebKit+"WebContent"], count[macWebKit+"GPU"])
	if left > 0 {
		p.Trace = append(p.Trace, fmt.Sprintf("%d lines more", left))
	}
	busiest := slices.SortedFunc(maps.Keys(rest), func(a, b string) int { return cmp.Or(rest[b]-rest[a], cmp.Compare(a, b)) })
	for _, who := range busiest[:min(len(busiest), 20)] {
		p.Trace = append(p.Trace, macSaid(fmt.Sprintf("beside it %s wrote %d lines", who, rest[who])))
	}
	return p
}

// macSaid is what a report carries of s: one line, with no address and no name of a folder of
// the user's.
func macSaid(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = macHome.ReplaceAllString(macAddress.ReplaceAllString(s, "<address>"), "/Users/<user>")
	if r := []rune(s); len(r) > macLogLong {
		s = string(r[:macLogLong])
	}
	return s
}
