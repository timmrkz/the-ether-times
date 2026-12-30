package timings

import (
	"fmt"
	"io"
	"maps"
	"strings"
	"testing"
	"time"
)

// Only runs that were done say what is usual, without what they waited in
// line, and none of the start that runs now, which counts its own.
func TestWhatIsUsualIsReadFromTheRuns(t *testing.T) {
	t.Parallel()
	run := func(app, span, name, end string, ms int) string {
		return fmt.Sprintf(`{"run":%q,"span":%q,"build":"1","name":%q,"began":"2026-12-30T21:00:00Z","ms":%d,"end":%q}`+"\n", app, span, name, ms, end)
	}
	step := func(app, of, name string, ms int) string {
		return fmt.Sprintf(`{"run":%q,"span":"s","in":%q,"of":%q,"name":%q,"began":"2026-12-30T21:00:00Z","ms":%d,"end":"done"}`+"\n", app, of, of, name, ms)
	}
	files := []string{
		run("a", "1", "research", "running", 0) + step("a", "1", "wait in line", 50_000) + step("a", "1", "judge", 9000),
		run("a", "1", "research", "done", 90_000) + // 40 s of work, the wait in the file before.
			run("a", "2", "research", "failed", 1000) + run("a", "3", "research", "stopped", 1000) +
			run("b", "1", "research", "done", 60_000) + run("b", "2", "find sources", "done", 87_000) +
			run("now", "1", "research", "done", 1000) + "{half a li",
	}
	u, err := ReadUsual("now", func(read func(io.Reader) error) error {
		for _, f := range files {
			if err := read(strings.NewReader(f)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := u.Millis(), map[string]int64{"research": 50_000, "find sources": 87_000}; !maps.Equal(got, want) {
		t.Errorf("usual is %v, want %v", got, want)
	}
}

// Only the last runs count, so a model that got faster is soon what is usual,
// those heard later after those read.
func TestOnlyTheLastRunsSayWhatIsUsual(t *testing.T) {
	t.Parallel()
	var before, later Usual
	for range usualRuns {
		before.Took("collect", time.Hour)
	}
	for range usualRuns/2 + 1 {
		later.Took("collect", time.Minute)
	}
	before.Then(later)
	if got := before.Millis()["collect"]; got != 60_000 {
		t.Errorf("after 11 Collects of a minute one is said to take %d ms, want 60000", got)
	}
	if got := len(before.took["collect"]); got != usualRuns {
		t.Errorf("%d Collects are kept, want %d", got, usualRuns)
	}
}
