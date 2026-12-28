package main

import (
	"github.com/rs/zerolog"

	"ethertimes/internal/sources"
)

// behind does work and stops a fault in it there, so it ends that work and
// not the app: a goroutine nothing recovers takes the whole app down, issue
// 630. The fault goes into the app's log under part, as what stopped, with
// its stack. Then otherwise is told the fault, behind too, so whoever waits
// for the work hears that it ended.
//
// It is what a goroutine of the app runs its work in, held by
// TestNoGoroutineTakesTheAppDown in internal/sources.
func behind(part, what string, work func(), otherwise ...func(fault any)) {
	defer func() {
		v := recover()
		if v == nil {
			return
		}
		fault := sources.Caught(v)
		theLog.line(zerolog.ErrorLevel, part).Str("stack", fault.Stack).Msgf("%s stopped unexpectedly: %v", what, fault)
		for _, tell := range otherwise {
			behind(part, what, func() { tell(fault) })
		}
	}()
	work()
}
