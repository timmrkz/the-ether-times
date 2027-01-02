package main

// fullSpeed asks macOS not to slow the app for as long as it works. An app
// nobody sees may be napped: macOS runs it on less of the Mac until it is in
// sight again, unless the app says that it does work the user asked for. This
// one never said so, and learning for the Laboratory took up to six times as
// long while other apps covered it, report of 2 January 2027, 13:49. That a nap
// was why is likely and not proven: app_fast_cpu_ms in the log tells, see
// sight.go. At rest nothing is asked, so macOS may nap it, and the Mac may
// always go to sleep.
type fullSpeed struct {
	// ask asks macOS and gives what takes that back, nil where it was not
	// taken. Nil asks nobody.
	ask func() (end func())
	// end is set while it is asked for.
	end func()
}

// while asks for it as the app begins to work and takes it back once nothing
// runs any more. It is called with how things stand each time a run begins or
// ends, one call at a time, see atWork.told.
func (f *fullSpeed) while(works bool) {
	switch {
	case works && f.end == nil && f.ask != nil:
		f.end = f.ask()
	case !works && f.end != nil:
		f.end()
		f.end = nil
	}
}
