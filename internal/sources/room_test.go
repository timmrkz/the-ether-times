package sources

import (
	"testing"
	"time"
)

// Work that can wait begins while the room lasts, and one piece of it in
// a collection with no room too, so it always gets on. Only the time
// inside Fill counts as filled.
func TestARoomLetsWorkBeginWhileItLasts(t *testing.T) {
	at := time.Date(2026, 12, 21, 16, 0, 0, 0, time.UTC)
	clock := func() time.Time { return at }
	for _, c := range []struct {
		name  string
		lasts time.Duration
		want  int
	}{
		{"no room", 0, 1},
		{"less than a piece takes", time.Second, 1},
		{"three pieces of 2 s in 5 s", 5 * time.Second, 3},
		{"the third ends as the room does", 6 * time.Second, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := NewRoom(c.lasts, clock)
			n := 0
			r.Fill(func() {
				for r.Take() {
					n++
					at = at.Add(2 * time.Second)
				}
			})
			if n != c.want {
				t.Errorf("%d pieces began, want %d", n, c.want)
			}
			at = at.Add(time.Minute)
			if got, want := r.Filled(), time.Duration(c.want)*2*time.Second; got != want {
				t.Errorf("filled %s, want %s", got, want)
			}
			if r.Left() != 0 {
				t.Errorf("%s left once it is over", r.Left())
			}
		})
	}
}

// A read that was handed no room does none of the work that can wait.
func TestNoRoomAtAllBeginsNothing(t *testing.T) {
	var r *Room
	r.Fill(func() { t.Error("work was done in no room") })
	if r.Take() || r.Left() != 0 || r.Filled() != 0 {
		t.Error("no room says it has some")
	}
}
