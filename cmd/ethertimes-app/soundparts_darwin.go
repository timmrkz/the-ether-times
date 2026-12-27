package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AVFAudio

#import <AVFAudio/AVFAudio.h>

// soundDecoders asks macOS which decoders of sound it has, and waits for the
// answer, which comes from AudioComponentRegistrar. It loads none of them,
// opens no device and reads no microphone. It answers with how many there are.
static int soundDecoders(void) {
	@autoreleasepool {
		@try {
			// kAudioDecoderComponentType, the kind WebKit asks for.
			AudioComponentDescription kind = {0};
			kind.componentType = 'adec';
			return (int)[[[AVAudioUnitComponentManager sharedAudioUnitComponentManager] componentsMatchingDescription:kind] count];
		} @catch (NSException *exception) {
			return -1;
		}
	}
}
*/
import "C"

// askSounds waits for macOS to name its decoders of sound, see soundParts.
func askSounds() int { return int(C.soundDecoders()) }
