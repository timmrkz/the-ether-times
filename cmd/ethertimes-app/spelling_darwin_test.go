package main

import "testing"

// Words typed in the app are checked on a Mac where nobody chose otherwise,
// and never changed by themselves. "halfed" went into a headline with no
// line under it.
func TestTheMacChecksTypedWordsAndChangesNone(t *testing.T) {
	t.Parallel()
	if got, want := spellingChecked(), (spellingRaw{checks: true, spelling: true, grammar: true}); got != want {
		t.Errorf("the Mac answers %+v, want %+v", got, want)
	}
}
