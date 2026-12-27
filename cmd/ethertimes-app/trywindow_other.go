//go:build !darwin

package main

// graphicsCompiler is not asked away from macOS, where nobody reads it.
func graphicsCompiler() compilerUse { return compilerUse{n: -1} }

// sample is not taken there either.
func sample(int, string) {}
