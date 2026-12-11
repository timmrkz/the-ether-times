package browser

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/afero"
)

// Open opens link in the profile folder of app. It checks the link, and
// that the folder is still one of the browser's profiles, because Chrome
// makes a new, logged out profile for a folder it does not know.
func Open(ctx context.Context, fsys afero.Fs, support, app, folder, link string) error {
	if err := CheckLink(link); err != nil {
		return err
	}
	profiles, err := Profiles(fsys, support, app)
	if err != nil {
		return err
	}
	known := false
	for _, p := range profiles {
		known = known || p.Folder == folder
	}
	if !known {
		return fmt.Errorf("%s has no profile %q any more. Choose another in Settings", app, folder)
	}
	// Never through a shell, and open by its full path, not whatever
	// PATH finds first: every argument goes to open as it is.
	if out, err := exec.CommandContext(ctx, "/usr/bin/open", Command(app, folder, link, false)...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s did not open: %s", app, strings.TrimSpace(string(out)))
	}
	return nil
}
