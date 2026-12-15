//go:build !darwin

package main

// ownMemory is not asked away from macOS, where nobody reads it.
func ownMemory() int64 { return -1 }
