//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <objc/message.h>

struct refreshOut {
	// What came of it: 0 no web view in the window, 1 WebKit has no such
	// setting, 2 the cap was lifted.
	int done;
	// The most frames a second the window's screen can show.
	long most;
};

// webViewIn finds the web view of the app's window, for both of WebKit's
// own settings in this file.
static WKWebView *webViewIn(NSView *view) {
	if ([view isKindOfClass:[WKWebView class]]) {
		return (WKWebView *)view;
	}
	for (NSView *sub in [view subviews]) {
		WKWebView *found = webViewIn(sub);
		if (found != nil) {
			return found;
		}
	}
	return nil;
}

// refreshFree lets the page of the app's window update as often as the
// screen refreshes, where WebKit holds every page to about 60 times a
// second unless told otherwise. The setting is "Prefer Page Rendering
// Updates near 60fps" in Safari's feature flags, a feature of WebKit's
// own, reached through WKPreferences' _features and _setEnabled:
// forFeature:, which Safari's settings use.
//
// WebKit reads the setting when the page's screen changes, so the window
// is then said to have changed screen, the way macOS says it when the
// window is dragged to another. It is said a turn of the main loop later,
// once the setting has gone to the page. Everything else that listens for
// a change of screen hears it too, on every load of the page, with the
// screen as it was: Wails sends WindowDidChangeScreen, and watchChrome in
// chrome.go measures the title bar again, which changes nothing.
//
// _features and _setEnabled:forFeature: are WebKit's own, not Apple's
// public API. Where a WebKit has them no more, the hold stays and the log
// says so, see refreshSaid. Packaging should know they are here.
static struct refreshOut refreshFree(void *nsWindow) {
	struct refreshOut out = {0, 0};
	NSWindow *window = (NSWindow *)nsWindow;
	if (window == nil) {
		return out;
	}
	out.most = (long)[[window screen] maximumFramesPerSecond];
	WKWebView *view = webViewIn([window contentView]);
	if (view == nil) {
		return out;
	}
	out.done = 1;
	WKPreferences *prefs = [[view configuration] preferences];
	SEL list = NSSelectorFromString(@"_features");
	SEL set = NSSelectorFromString(@"_setEnabled:forFeature:");
	if (![WKPreferences respondsToSelector:list] || ![prefs respondsToSelector:set]) {
		return out;
	}
	NSArray *features = ((NSArray * (*)(id, SEL))objc_msgSend)([WKPreferences class], list);
	for (id feature in features) {
		if (![[feature valueForKey:@"key"] isEqual:@"PreferPageRenderingUpdatesNear60FPSEnabled"]) {
			continue;
		}
		((void (*)(id, SEL, BOOL, id))objc_msgSend)(prefs, set, NO, feature);
		dispatch_async(dispatch_get_main_queue(), ^{
			[[NSNotificationCenter defaultCenter] postNotificationName:NSWindowDidChangeScreenNotification object:window];
		});
		out.done = 2;
		return out;
	}
	return out;
}

// drawingKeep tells the web view of the app's window not to count the
// window as hidden when other windows cover it, see keepDrawing in
// sight.go. The setting is _windowOcclusionDetectionEnabled, a property of
// WKWebView in WebKit's own header, WKWebViewPrivate.h, not Apple's public
// API. WebKit then asks only whether the window is on screen at all, so a
// minimised or hidden app is still a hidden page, and one on another Space
// is not.
//
// It answers 0 with no web view in the window, 1 where WebKit has no such
// setting, and 2 once it is set.
static int drawingKeep(void *nsWindow) {
	NSWindow *window = (NSWindow *)nsWindow;
	if (window == nil) {
		return 0;
	}
	WKWebView *view = webViewIn([window contentView]);
	if (view == nil) {
		return 0;
	}
	SEL set = NSSelectorFromString(@"_setWindowOcclusionDetectionEnabled:");
	if (![view respondsToSelector:set]) {
		return 1;
	}
	((void (*)(id, SEL, BOOL))objc_msgSend)(view, set, NO);
	return 2;
}

// backgroundOff tells the web view of a window to paint no background of
// its own. WebKit draws the page a frame or more after the window has
// changed size, and until then the web view showed its own white where
// the page was not drawn yet: a white strip under the app, coming and
// going while the window was resized. Without it the
// window's own colour shows there, which is the app's dark. The key is
// drawsBackground, a property WebKit has had since WebKit1 but not
// Apple's public API, the same Wails sets for a transparent window.
//
// It answers 0 with no web view in the window, 1 where WebKit has no such
// key, and 2 once it is set.
static int backgroundOff(void *nsWindow) {
	NSWindow *window = (NSWindow *)nsWindow;
	if (window == nil) {
		return 0;
	}
	WKWebView *view = webViewIn([window contentView]);
	if (view == nil) {
		return 0;
	}
	@try {
		[view setValue:@NO forKey:@"drawsBackground"];
	} @catch (NSException *exception) {
		return 1;
	}
	return 2;
}

// WebKit's own processes for the app's window: the web process that runs
// the page and lays it out, and the GPU process that draws it. 0 where
// WebKit does not say which process it is.
struct webOut {
	int web;
	int gpu;
};

static int webProcess(WKWebView *view, NSString *name) {
	SEL get = NSSelectorFromString(name);
	if (![view respondsToSelector:get]) {
		return 0;
	}
	return (int)((pid_t (*)(id, SEL))objc_msgSend)(view, get);
}

// webProcesses asks for both. _webProcessIdentifier and
// _gpuProcessIdentifier are WebKit's own, like the settings above.
static struct webOut webProcesses(void *nsWindow) {
	struct webOut out = {0, 0};
	NSWindow *window = (NSWindow *)nsWindow;
	if (window == nil) {
		return out;
	}
	WKWebView *view = webViewIn([window contentView]);
	if (view == nil) {
		return out;
	}
	out.web = webProcess(view, @"_webProcessIdentifier");
	out.gpu = webProcess(view, @"_gpuProcessIdentifier");
	return out;
}

// veilOver keeps the window out of sight while WebKit draws its page the
// first time, see opening.go: wholly transparent, and no click lands on it.
// A window that is not up at all is a hidden page to WebKit, which is given
// no frame, so the window does come up. macOS counts a transparent window
// as covered, and drawingKeep has WebKit draw that all the same.
//
// It answers 1 where the window is in sight already, and 0 once it is
// veiled.
static int veilOver(void *nsWindow) {
	NSWindow *window = (NSWindow *)nsWindow;
	if ([window isVisible]) {
		return 1;
	}
	[window setAlphaValue:0];
	[window setIgnoresMouseEvents:YES];
	return 0;
}

// veilOff brings it into sight, and leaves one that was not veiled as it
// is. It answers 1 where the window is whole then, and takes clicks.
static int veilOff(void *nsWindow) {
	NSWindow *window = (NSWindow *)nsWindow;
	if (window == nil) {
		return 0;
	}
	if ([window alphaValue] == 0) {
		[window setIgnoresMouseEvents:NO];
		[window setAlphaValue:1];
	}
	return [window alphaValue] == 1 && ![window ignoresMouseEvents];
}

struct presentOut {
	// 0 no web view in the window, 1 WebKit has no such way, 2 it was not
	// drawn in time, 3 it was.
	int done;
	// How long the main thread took to get to the question, in ms, -1 when
	// it did not.
	double main;
};

// nextPresented waits on the calling thread, never the main one, until the
// page of the window has been drawn once more, or for ms at most, see
// opening.go. The main thread asks WebKit and goes on. The ask is
// _doAfterNextPresentationUpdate:, in WKWebViewPrivate.h, WebKit's own like
// the settings above, which calls back once the page as it is now has
// been drawn.
static struct presentOut nextPresented(void *nsWindow, long long ms) {
	SEL after = NSSelectorFromString(@"_doAfterNextPresentationUpdate:");
	if (![WKWebView instancesRespondToSelector:after]) {
		return (struct presentOut){1, -1};
	}
	if (nsWindow == NULL) {
		return (struct presentOut){0, -1};
	}
	__block struct presentOut out = {0, -1};
	dispatch_semaphore_t asked = dispatch_semaphore_create(0);
	dispatch_semaphore_t drawn = dispatch_semaphore_create(0);
	dispatch_time_t until = dispatch_time(DISPATCH_TIME_NOW, ms * NSEC_PER_MSEC);
	CFAbsoluteTime from = CFAbsoluteTimeGetCurrent();
	dispatch_async(dispatch_get_main_queue(), ^{
		out.main = (CFAbsoluteTimeGetCurrent() - from) * 1000;
		WKWebView *view = nil;
		// The window may have closed since, so it is looked for among those
		// that are open.
		for (NSWindow *window in [NSApp windows]) {
			if ((void *)window == nsWindow) {
				view = webViewIn([window contentView]);
			}
		}
		if (view != nil) {
			out.done = 2;
			((void (*)(id, SEL, void (^)(void)))objc_msgSend)(view, after, ^{
				dispatch_semaphore_signal(drawn);
			});
		}
		dispatch_semaphore_signal(asked);
	});
	struct presentOut answer = {2, -1};
	if (dispatch_semaphore_wait(asked, until) == 0) {
		answer = out;
		if (answer.done == 2 && dispatch_semaphore_wait(drawn, until) == 0) {
			answer.done = 3;
		}
	}
	dispatch_release(asked);
	dispatch_release(drawn);
	return answer;
}
*/
import "C"

import (
	"time"
	"unsafe"
)

// refreshFree lets the app's window update at the screen's own rate. It
// must be called on the main thread, which is what the caller sees to.
func refreshFree(window unsafe.Pointer) refreshRaw {
	if window == nil {
		return refreshRaw{}
	}
	out := C.refreshFree(window)
	return refreshRaw{done: int(out.done), most: int(out.most)}
}

// drawingKeep keeps the page of the app's window drawn while it is
// covered. It must be called on the main thread, which is what the caller
// sees to.
func drawingKeep(window unsafe.Pointer) int {
	if window == nil {
		return drawingNoWebView
	}
	return int(C.drawingKeep(window))
}

// backgroundOff takes the web view's own white from behind the page of a
// window. It must be called on the main thread, which is what the caller
// sees to.
func backgroundOff(window unsafe.Pointer) int {
	if window == nil {
		return backgroundNoWebView
	}
	return int(C.backgroundOff(window))
}

// veil keeps the window out of sight until unveil, where its page is drawn
// all the same. Both must be called on the main thread, which is what the
// caller sees to.
func veil(window unsafe.Pointer) int {
	switch drawingKeep(window) {
	case drawingNoWebView:
		return veilNoWebView
	case drawingNoSetting:
		return veilNotKept
	}
	if C.veilOver(window) != 0 {
		return veilTooLate
	}
	return veilOn
}

// unveil brings the window into sight, and says whether it is there whole.
func unveil(window unsafe.Pointer) bool { return C.veilOff(window) != 0 }

// webProcesses is WebKit's processes for the window, the one that runs its
// page and the one that draws it, 0 where it does not say. It must be
// called on the main thread, which is what the caller sees to.
func webProcesses(window unsafe.Pointer) (web, gpu int) {
	if window == nil {
		return 0, 0
	}
	out := C.webProcesses(window)
	return int(out.web), int(out.gpu)
}

// nextPresented waits until the page of the window has been drawn once
// more. It must not be called on the main thread, which has to answer it.
func nextPresented(window unsafe.Pointer, within time.Duration) presented {
	out := C.nextPresented(window, C.longlong(within.Milliseconds()))
	return presented{done: int(out.done), main: time.Duration(float64(out.main) * float64(time.Millisecond))}
}
