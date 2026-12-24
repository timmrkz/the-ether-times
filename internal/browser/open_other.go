//go:build !darwin

package browser

import (
	"context"
	"errors"

	"github.com/spf13/afero"
)

// Open opens a link in a browser profile only on a Mac.
func Open(ctx context.Context, fsys afero.Fs, support, app, folder, link string) error {
	if err := openable(fsys, support, app, folder, link); err != nil {
		return err
	}
	return errors.New("only the Mac app opens links in a browser profile")
}
