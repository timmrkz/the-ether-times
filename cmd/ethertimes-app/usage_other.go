//go:build !darwin

package main

import "time"

// useOf is not asked away from macOS, where nobody reads it.
func useOf(int) processUse { return processUse{cpu: -1, memory: -1} }

// fastCPU is not asked there either.
func fastCPU() float64 { return -1 }

// awake is not asked there either.
func awake() int64 { return -1 }

// programStarted is not asked there either.
func programStarted() time.Time { return time.Time{} }

// memoryBack is not asked there either.
func memoryBack() broughtBack { return noUse().back }

// memoryPressure is not asked there either.
func memoryPressure() int { return -1 }
