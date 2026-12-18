//go:build !darwin

package main

import "errors"

// micState cannot say on Windows and Linux, which let any app use the
// microphone or ask in a way of their own, see microphone_darwin.go.
func micState() micPermission { return micUnknown }

// micAsk is never needed where micState cannot say.
func micAsk() bool { return true }

// micSettings opens nothing: micState never says the microphone was
// refused here.
func micSettings() error { return errors.New("no settings to open") }

// What Dictate says when the microphone is refused, see micRefused.
const (
	micRefusedSaid  = "The Ether Times may not use the microphone, as you answered. Allow it in the system's settings, then press Dictate again."
	micSettingsSaid = micRefusedSaid
	micDeniedSaid   = micRefusedSaid
)
