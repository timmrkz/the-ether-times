package sources

import (
	"encoding/json"
	"time"
)

// Cursor is where the next read of a list carries on, for a kind whose
// answer is a list of things, each with the moment it was made: a
// forum's topics, a repository's releases, an account's casts. It holds
// the list's validators, so an unchanged list costs nothing, and when the
// newest thing it gave was made, so a list that changed gives only what
// is newer.
type Cursor struct {
	Validators
	After time.Time `json:"after,omitzero"`
}

// ParseCursor reads a cursor written by Cursor.String. An empty or
// unreadable one is no cursor, which reads the list from the window.
func ParseCursor(s string) Cursor {
	c := Cursor{Validators: ParseValidators(s)}
	var raw struct {
		After time.Time `json:"after"`
	}
	if s != "" && json.Unmarshal([]byte(s), &raw) == nil {
		c.After = raw.After
	}
	return c
}

// String writes the cursor as a source keeps it.
func (c Cursor) String() string {
	if c == (Cursor{}) {
		return ""
	}
	b, _ := json.Marshal(c)
	return string(b)
}

// From is the moment a read of the list starts from: the cursor's, or
// since, the start of the window, when that is later.
func (c Cursor) From(since time.Time) time.Time {
	if c.After.After(since) {
		return c.After
	}
	return since
}

// Past moves the cursor past at, when at is newer.
func (c *Cursor) Past(at time.Time) {
	if at.After(c.After) {
		c.After = at
	}
}

// Upto is the cursor never past now, for a list whose dates are guessed,
// like a search's: one result dated next year moved it there, and every
// read after asked only for what is newer than that, so it found nothing
// until then. A cursor already past now reads from the window again.
func (c Cursor) Upto(now time.Time) Cursor {
	if c.After.After(now) {
		c.After = time.Time{}
	}
	return c
}

// PastBy moves the cursor past at, when at is newer and not after now:
// a date ahead of the read is a guess, and the cursor stays on the
// newest date that can be true, see Upto.
func (c *Cursor) PastBy(at, now time.Time) {
	if !at.After(now) {
		c.Past(at)
	}
}
