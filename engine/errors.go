package engine

import (
	"errors"
	"strconv"
	"strings"

	"ethertimes/engine/runes"
)

// RenderError is a failure the person can act on, as opposed to a bug.
// Said is one already in the words a person reads, with what to do.
// Kept under Frame Fairy's name, where a render was the work most of
// its failures came from.
type RenderError struct {
	Msg  string
	Said bool
	// CommandLine is Msg as a command line would say it, where the way on
	// differs. Empty, both say Msg.
	CommandLine string
}

func (e *RenderError) Error() string { return e.Msg }

// twoWays is a failure whose way on is the settings in the app, app, and
// a command or a flag on the command line, commandLine. said is as for
// RenderError.
func twoWays(said bool, app, commandLine string) error {
	return &RenderError{Msg: app, Said: said, CommandLine: commandLine}
}

// ForCommandLine is err the way a command line says it: a failure with
// a way on of its own there says that one, in place of the app's.
func ForCommandLine(err error) string {
	said := err.Error()
	var r *RenderError
	if errors.As(err, &r) && r.CommandLine != "" {
		return strings.Replace(said, r.Msg, r.CommandLine, 1)
	}
	return said
}

func renderErr(format string, a ...any) error {
	return &RenderError{Msg: runes.Format(format, a...)}
}

// ErrCancelled is returned when work was stopped through its context.
var ErrCancelled = errors.New("cancelled")

func itoa(n int) string { return strconv.Itoa(n) }
