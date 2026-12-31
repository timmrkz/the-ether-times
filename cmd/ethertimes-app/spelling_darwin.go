//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

struct spellingOut {
	bool spelling;
	bool grammar;
	bool corrects;
};

// spellingRegister gives WebKit's settings for typed words the values they
// have until the user chooses, and answers with what holds now.
//
// They are registered, never written: a registered value is not saved, and
// one the user chose in the menu a right click on a field opens counts more,
// since WebKit saves that one. Check Grammar With Spelling is kept that way.
//
// Check Spelling While Typing is not: it holds until the app closes, and is
// forgotten here. Settings has that switch, store.CheckSpelling, and would
// say on over fields that show no line. The page turns the check off by the
// spellcheck of each field, so nothing here depends on the switch.
//
// Correct Spelling Automatically is registered as off. Without a value of
// its own WebKit takes the Mac's, which is on, and it corrects only while it
// checks spelling, so checking alone would have had it change words the
// user typed, the name of a protocol first.
//
// The names are in TextCheckerMac.mm in WebKit, not Apple's public API. A
// WebKit without them shows no lines, as before.
static struct spellingOut spellingRegister(void) {
	@autoreleasepool {
		NSUserDefaults *settings = [NSUserDefaults standardUserDefaults];
		NSString *spelling = @"WebContinuousSpellCheckingEnabled";
		NSString *grammar = @"WebGrammarCheckingEnabled";
		NSString *corrects = @"WebAutomaticSpellingCorrectionEnabled";
		[settings removeObjectForKey:spelling];
		[settings registerDefaults:@{spelling : @YES, grammar : @YES, corrects : @NO}];
		struct spellingOut out;
		out.spelling = [settings boolForKey:spelling];
		out.grammar = [settings boolForKey:grammar];
		// With no value WebKit takes the Mac's, so none is no no.
		out.corrects = [settings objectForKey:corrects] == nil || [settings boolForKey:corrects];
		return out;
	}
}
*/
import "C"

// spellingChecked turns the checks on where the user has not chosen, and
// says what holds.
func spellingChecked() spellingRaw {
	out := C.spellingRegister()
	return spellingRaw{checks: true, spelling: bool(out.spelling), grammar: bool(out.grammar), corrects: bool(out.corrects)}
}
