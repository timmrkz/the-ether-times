package engine

import (
	"errors"
	"strconv"

	"ethertimes/engine/runes"
)

// RenderError is a failure the person can act on, as opposed to a bug.
// Said is one already in the words a person reads, with what to do.
// Kept under Frame Fairy's name, where a render was the work most of
// its failures came from.
type RenderError struct {
	Msg  string
	Said bool
}

func (e *RenderError) Error() string { return e.Msg }

// inTheApp is a failure said whole in the words a person reads, with the
// way on in the app.
func inTheApp(said string) error { return &RenderError{Msg: said, Said: true} }

func renderErr(format string, a ...any) error {
	return &RenderError{Msg: runes.Format(format, a...)}
}

// ErrCancelled is returned when work was stopped through its context.
var ErrCancelled = errors.New("cancelled")

func itoa(n int) string { return strconv.Itoa(n) }
