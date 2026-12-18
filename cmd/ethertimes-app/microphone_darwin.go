//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AVFAudio

#import <AVFAudio/AVFAudio.h>

// micState is what macOS says of the app's use of the microphone: 0 it
// cannot say, before macOS 14, 1 not asked yet, 2 refused, 3 allowed.
static int micState(void) {
	if (@available(macOS 14.0, *)) {
		switch ([[AVAudioApplication sharedInstance] recordPermission]) {
		case AVAudioApplicationRecordPermissionUndetermined:
			return 1;
		case AVAudioApplicationRecordPermissionDenied:
			return 2;
		case AVAudioApplicationRecordPermissionGranted:
			return 3;
		}
	}
	return 0;
}

// micAsk shows macOS's own prompt and waits for the person's answer: 1
// allowed, 0 refused. The answer comes on a queue of macOS's, and this
// waits on a thread of Go's, never the main one.
static int micAsk(void) {
	if (@available(macOS 14.0, *)) {
		dispatch_semaphore_t answered = dispatch_semaphore_create(0);
		__block BOOL allowed = NO;
		[AVAudioApplication requestRecordPermissionWithCompletionHandler:^(BOOL granted) {
			allowed = granted;
			dispatch_semaphore_signal(answered);
		}];
		dispatch_semaphore_wait(answered, DISPATCH_TIME_FOREVER);
		dispatch_release(answered);
		return allowed ? 1 : 0;
	}
	return 1;
}
*/
import "C"

import "os/exec"

// micState asks macOS whether the app may use the microphone, from
// AVAudioApplication, which macOS 14 brought. On macOS 13 it cannot say,
// and Core Audio asks by itself the first time it opens, as it always did.
func micState() micPermission {
	switch C.micState() {
	case 1:
		return micUndetermined
	case 2:
		return micDenied
	case 3:
		return micGranted
	}
	return micUnknown
}

// micAsk shows macOS's prompt and says whether the person allowed it.
func micAsk() bool { return C.micAsk() == 1 }

// micSettings opens System Settings at Privacy & Security, Microphone,
// where the person turns the app on, the way macOS's own links to it do.
func micSettings() error {
	return exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone").Run()
}

// What Dictate says when the microphone is refused, see micRefused.
const (
	micRefusedSaid  = "The Ether Times may not use the microphone, as you answered. Press Dictate again to open System Settings, where you can allow it."
	micSettingsSaid = "System Settings is open at Microphone. Turn on The Ether Times there, then press Dictate again."
	micDeniedSaid   = "The Ether Times may not use the microphone. Allow it in System Settings, Privacy & Security, Microphone, then press Dictate again."
)
