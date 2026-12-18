//go:build !darwin

package main

// micState cannot say on Windows and Linux, which let any app use the
// microphone or ask in a way of their own, see microphone_darwin.go.
func micState() micPermission { return micUnknown }

// micAsk is never needed where micState cannot say.
func micAsk() bool { return true }

// micDeniedSaid is what Dictate says when the app may not use the
// microphone.
const micDeniedSaid = "The Ether Times may not use the microphone. Allow it in the system's settings, then press Dictate again."
