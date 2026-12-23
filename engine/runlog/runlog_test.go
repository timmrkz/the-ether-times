package runlog

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"testing"
)

type recorder struct {
	mu     sync.Mutex
	events []Event
}

func (r *recorder) sink(ev Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
}

func (r *recorder) kinds() []string {
	out := make([]string, len(r.events))
	for i, ev := range r.events {
		out[i] = string(ev.Kind)
	}
	return out
}

func TestEventsFollowTheLog(t *testing.T) {
	var out bytes.Buffer
	log := New(&out, true, false)
	rec := &recorder{}
	log.SetSink(rec.sink)

	log.Info("hello %d", 1)
	log.Warn("careful")
	log.Detail("hidden in the terminal")
	err := log.Step("fetching the model", func() error {
		log.ProgressOf("fetching", 0.5, 12)
		log.Detail("a line in between keeps the progress open")
		log.ClearProgress()
		log.ClearProgress()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = log.Step("loading", func() error { return errors.New("no model") })

	want := "info warn detail step-start progress detail idle step-done step-start step-failed"
	if got := strings.Join(rec.kinds(), " "); got != want {
		t.Fatalf("kinds\n got %s\nwant %s", got, want)
	}
	if rec.events[0].Text != "hello 1" {
		t.Errorf("text %q", rec.events[0].Text)
	}
	if strings.Contains(rec.events[1].Text, "\033") {
		t.Errorf("warn text carries colour codes: %q", rec.events[1].Text)
	}
	if strings.Contains(out.String(), "hidden") {
		t.Errorf("detail reached the terminal without --verbose")
	}
	progress := rec.events[4]
	if progress.Stage != "fetching the model" || progress.Fraction != 0.5 ||
		progress.Remaining != 12 {
		t.Errorf("progress event %+v", progress)
	}
	if rec.events[0].Stage != "" || rec.events[0].Fraction != Unknown {
		t.Errorf("event outside a step %+v", rec.events[0])
	}
	if failed := rec.events[9]; failed.Text != "no model" || failed.Stage != "loading" {
		t.Errorf("failed step %+v", failed)
	}
}

func TestProgressIsClamped(t *testing.T) {
	log := New(&bytes.Buffer{}, false, false)
	rec := &recorder{}
	log.SetSink(rec.sink)
	log.ProgressOf("fetching", 1.7, Unknown)
	log.ProgressOf("fetching", Unknown, Unknown)
	if rec.events[0].Fraction != 1 || rec.events[0].Remaining != Unknown {
		t.Errorf("clamped %+v", rec.events[0])
	}
	if rec.events[1].Fraction != Unknown {
		t.Errorf("unknown %+v", rec.events[1])
	}
}

// A step that ends takes the progress inside it away, before it says that
// it is done.
func TestAStepThatEndsEndsItsProgress(t *testing.T) {
	log := New(&bytes.Buffer{}, false, false)
	rec := &recorder{}
	log.SetSink(rec.sink)
	_ = log.Step("fetching", func() error {
		log.ProgressOf("fetching", 0.5, 1)
		return nil
	})
	if got, want := strings.Join(rec.kinds(), " "), "step-start progress idle step-done"; got != want {
		t.Errorf("kinds\n got %s\nwant %s", got, want)
	}
}
