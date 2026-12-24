package main

import "os"

// Only the Mac app updates itself for now, so on Windows no bundle is
// moved and the lock is always free.
func lockFile(*os.File, bool, bool) error { return nil }

func unlockFile(*os.File) error { return nil }
