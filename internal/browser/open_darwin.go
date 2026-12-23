package browser

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// Open opens link in the profile folder of app, once openable has
// checked them.
func Open(ctx context.Context, app, folder, link string) error {
	if err := openable(app, folder, link); err != nil {
		return err
	}
	// Never through a shell, and open by its full path, not whatever
	// PATH finds first: every argument goes to open as it is.
	if out, err := exec.CommandContext(ctx, "/usr/bin/open", Command(app, folder, link, false)...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s did not open: %s", app, strings.TrimSpace(string(out)))
	}
	return nil
}

// Allow opens System Settings at Privacy & Security, Files & Folders,
// where the person lets the app read a browser's profiles, see
// ErrRefused. macOS has no question the app could ask instead. Apple
// writes this address down nowhere. On a macOS that does not know it,
// System Settings opens all the same, on another page.
func Allow(ctx context.Context) error {
	const page = "x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension?Privacy_FilesAndFolders"
	if out, err := exec.CommandContext(ctx, "/usr/bin/open", page).CombinedOutput(); err != nil {
		return fmt.Errorf("System Settings did not open: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
