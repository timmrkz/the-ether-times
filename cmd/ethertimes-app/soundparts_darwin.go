package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AVFAudio

#import <AVFAudio/AVFAudio.h>

// soundPartsNamed asks macOS which audio parts it has, of every kind, and waits
// for the answer. It loads none of them, opens no device and reads no
// microphone. It answers with how many there are. Asked for decoders alone,
// the kind WebKit wants to know about, macOS named none here, so nobody could
// tell an answer from no answer.
static int soundPartsNamed(void) {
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

// askSounds waits for macOS to name its audio parts, see soundParts.
func askSounds() int { return int(C.soundPartsNamed()) }
