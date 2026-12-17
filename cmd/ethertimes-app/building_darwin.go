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
// its Updates page offers no build here.
func canBuildHere(b *build.Builder) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "/usr/bin/xcode-select", "-p").Run(); err != nil {
		return false
	}
	return b.Tools() == nil
}
