//go:build !darwin

package main

// useOf is not asked away from macOS, where nobody reads it.
func useOf(int) processUse { return processUse{cpu: -1, memory: -1} }
