//go:build !darwin

package browser

import (
	"context"
	"errors"
)

// Open opens a link in a browser profile only on a Mac.
func Open(_ context.Context, app, folder, link string) error {
	if err := openable(app, folder, link); err != nil {
		return err
	}
	return errors.New("only the Mac app opens links in a browser profile")
}

// Allow opens System Settings only on a Mac, the one system that keeps
// the app from a browser's profiles.
func Allow(context.Context) error {
	return errors.New("only the Mac app opens System Settings")
}
