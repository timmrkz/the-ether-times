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
