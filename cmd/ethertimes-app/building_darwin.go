package main

import (
	"context"
	"os/exec"
	"time"

	"ethertimes/updates/build"
)

// canBuildHere says whether this Mac has what a build needs: Xcode's
// command line tools, which git and make are stubs for without them, and
// Go and Node on the builder's path. A customer's Mac has none of them, and
// its Updates page offers no build here. The programs are looked for
// first, a few file tests, so a Mac without them starts no program on
// the way to the window, and only a Mac with them asks xcode-select.
func canBuildHere(b *build.Builder) bool {
	if b.Tools() != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "/usr/bin/xcode-select", "-p").Run() == nil
}
