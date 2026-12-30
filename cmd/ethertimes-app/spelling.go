package main

import "github.com/rs/zerolog"

// spellingRaw is what the system checks of the words typed in the app.
type spellingRaw struct {
	// checks is whether the system asks at all, see spelling_other.go.
	checks bool
	// spelling and grammar put a line under what looks wrong as it is
	// typed. corrects changes a word by itself.
	spelling, grammar, corrects bool
}

// checkSpelling has the system put a line under a misspelled word and a
// wrong sentence as they are typed, the way Safari does. The fields asked
// for it from the start, spellcheck="true", and WebKit still showed
// nothing: it checks only in an app whose settings say so, and no setting
// says no. It is called before the first window, since WebKit reads the
// settings once.
//
// Which fields are checked is the page's to say, by the spellcheck of each.
func checkSpelling() {
	raw := spellingChecked()
	if !raw.checks {
		return
	}
	theLog.line(zerolog.InfoLevel, "window").Bool("spelling", raw.spelling).Bool("grammar", raw.grammar).Bool("corrects", raw.corrects).
		Msg("what the system checks of the words typed")
}
