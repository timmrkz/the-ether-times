//go:build !darwin

package main

// askSounds asks nothing: only macOS has the service, see soundParts.
func askSounds() int { return -1 }
