//go:build !darwin

package main

// askFullSpeed asks nobody away from macOS, where no app is napped.
func askFullSpeed() (end func()) { return func() {} }
