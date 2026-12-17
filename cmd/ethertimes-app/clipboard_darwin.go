//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>
#include <stdlib.h>

// richPut puts html and text on the general pasteboard as one item, so
// a page pasted into, like Substack's editor, takes the HTML, and a
// field that takes only text takes the text.
static bool richPut(const char *html, const char *text) {
	@autoreleasepool {
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		[pb clearContents];
		NSString *h = [NSString stringWithUTF8String:html];
		NSString *t = [NSString stringWithUTF8String:text];
		if (h == nil || t == nil) {
			return false;
		}
		[pb declareTypes:@[NSPasteboardTypeHTML, NSPasteboardTypeString] owner:nil];
		return [pb setString:h forType:NSPasteboardTypeHTML] && [pb setString:t forType:NSPasteboardTypeString];
	}
}
*/
import "C"

import "unsafe"

// setRichClipboard puts html on the Mac's clipboard with text beside it,
// see copyRich. Wails' clipboard takes text only.
func setRichClipboard(html, text string, _ func(string) bool) bool {
	h, t := C.CString(html), C.CString(text)
	defer C.free(unsafe.Pointer(h))
	defer C.free(unsafe.Pointer(t))
	return bool(C.richPut(h, t))
}
