//go:build !darwin

package main

import "ethertimes/updates/build"

// canBuildHere is false off a Mac, where the app does not update itself.
func canBuildHere(*build.Builder) bool { return false }
