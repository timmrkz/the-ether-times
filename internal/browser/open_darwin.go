package browser

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/afero"
)

// Open opens link in the profile folder of app, once openable has
// checked both.
func Open(ctx context.Context, fsys afero.Fs, support, app, folder, link string) error {
	if err := openable(fsys, support, app, folder, link); err != nil {
		return err
	}
	// Never through a shell, and open by its full path, not whatever
	// PATH finds first: every argument goes to open as it is.
	if out, err := exec.CommandContext(ctx, "/usr/bin/open", Command(app, folder, link, false)...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s did not open: %s", app, strings.TrimSpace(string(out)))
	}
	return nil
}
