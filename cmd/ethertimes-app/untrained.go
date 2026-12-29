package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"
)

// clearTraining takes away what the builds of 29 December 2026 that trained the
// language model on the user's briefs left on the Mac: the layers, the lessons, which
// hold the texts of pages, and the programs in caches. Nothing reads any of it, and
// Forget doesn't know it. See docs/decisions/2026-12-29-the-writer-is-not-trained.md.
func clearTraining(files afero.Fs, dir, caches string) {
	left := []string{filepath.Join(dir, "learned.json"), filepath.Join(dir, "learned")}
	if caches != "" {
		left = append(left, filepath.Join(caches, "The Ether Times", "training"))
	}
	var errs []error
	gone := 0
	for _, path := range left {
		if there, err := afero.Exists(files, path); err != nil || !there {
			errs = append(errs, err)
			continue
		}
		err := files.RemoveAll(path)
		errs = append(errs, err)
		if err == nil {
			gone++
		}
	}
	if err := errors.Join(errs...); err != nil {
		theLog.line(zerolog.WarnLevel, "app").Err(err).Msg("what a training of the language model left could not be removed")
	}
	if gone > 0 {
		theLog.line(zerolog.InfoLevel, "app").Int("removed", gone).Msg("removed what a training of the language model left")
	}
}

// cachesDir is the folder of the Mac's caches, "" where there is none.
func cachesDir() string {
	caches, _ := os.UserCacheDir()
	return caches
}
