package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AVFAudio

#import <AVFAudio/AVFAudio.h>

// soundUnits asks macOS which audio units it has, the parts that change or play
// sound, and waits for the answer. It loads none of them, opens no device and
// reads no microphone. It answers with how many there are, which says that
// macOS answered. WebKit asks for decoders, which this list of Apple's never
// holds. The call that has them is in AudioToolbox, which the app does not
// link, see linked in cmd/ethertimes-release/inputs.go.
static int soundUnits(void) {
	@autoreleasepool {
		@try {
			AudioComponentDescription every = {0};
			return (int)[[[AVAudioUnitComponentManager sharedAudioUnitComponentManager] componentsMatchingDescription:every] count];
		} @catch (NSException *exception) {
			return -1;
		}
	}
}
*/
import "C"

// askSounds waits for macOS to name its audio units, see soundParts.
func askSounds() int { return int(C.soundUnits()) }
