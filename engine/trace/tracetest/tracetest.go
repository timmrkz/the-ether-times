// Package tracetest lets a test read which spans some work left, as a tree.
package tracetest

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/trace"
)

// Spans are the spans that ended on a test's context.
type Spans struct {
	mu  sync.Mutex
	all []trace.Told
}

// On is ctx with a Recorder that tells the time by now, and the spans it
// hears of.
func On(ctx context.Context, now func() time.Time) (context.Context, *Spans) {
	s := &Spans{}
	return trace.NewRecorder(now, func(e trace.Told) {
		if e.Outcome == trace.Running {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.all = append(s.all, e)
	}).On(ctx), s
}

// All are the spans that ended, in the order they were started.
func (s *Spans) All() []trace.Told {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := slices.Clone(s.all)
	slices.SortFunc(all, func(a, b trace.Told) int { return int(order(a.ID) - order(b.ID)) })
	return all
}

func order(id string) int64 {
	n, _ := strconv.ParseInt(id, 36, 64)
	return n
}

// Tree is every span on a line of its own, indented under the one it is
// part of, in the order they were started: its name, how long it took
// where it took any time, how it ended unless it is done, and its fields.
func (s *Spans) Tree() string {
	all := s.All()
	var w strings.Builder
	var under func(in, indent string)
	under = func(in, indent string) {
		for _, e := range all {
			if e.In != in {
				continue
			}
			w.WriteString(indent + e.Name)
			if e.Took > 0 {
				fmt.Fprintf(&w, " %s", e.Took)
			}
			if e.Outcome != trace.Done {
				fmt.Fprintf(&w, " %s", e.Outcome)
			}
			for _, f := range e.Fields {
				fmt.Fprintf(&w, " %s=%v", f.Key, f.Value)
			}
			w.WriteString("\n")
			under(e.ID, indent+"  ")
		}
	}
	under("", "")
	return w.String()
}
