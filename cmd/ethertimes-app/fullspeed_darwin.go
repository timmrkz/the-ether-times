package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation

#import <Foundation/Foundation.h>

// workBegins tells macOS that the app does work the user asked for, which keeps
// it from App Nap, and answers with what workEnds takes. The Mac may still go to
// sleep by itself, as it may without it. NSProcessInfo takes calls from any
// thread.
static void *workBegins(void) {
	@autoreleasepool {
		id work = [[NSProcessInfo processInfo] beginActivityWithOptions:NSActivityUserInitiatedAllowingIdleSystemSleep
		                                                         reason:@"Making the brief"];
		return (void *)[work retain];
	}
}

// workEnds tells macOS that the work workBegins answered with is over.
static void workEnds(void *begun) {
	@autoreleasepool {
		id work = (id)begun;
		if (work != nil) {
			[[NSProcessInfo processInfo] endActivity:work];
			[work release];
		}
	}
}
*/
import "C"

// askFullSpeed tells macOS that the app works until end is called, see
// fullSpeed. It is nil where macOS did not take it.
func askFullSpeed() (end func()) {
	begun := C.workBegins()
	if begun == nil {
		return nil
	}
	return func() { C.workEnds(begun) }
}
