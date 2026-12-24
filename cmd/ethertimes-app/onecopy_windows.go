package main

import "os"

// The app is made for the Mac for now, so on Windows nothing is locked.
func lockFile(*os.File) error { return nil }
