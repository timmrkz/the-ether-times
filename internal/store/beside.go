package store

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/spf13/afero"
)

// Beside is a copy of the app's data in memory as it stood in the brief id: the
// settings, the decision log and the briefs up to that one, which is not sent in it and
// not over. The Laboratory tries a way of working on it, so a trial writes nothing the
// user has, see internal/lab. No key is in it.
func (s *Store) Beside(id string) (*Store, error) {
	files := afero.NewMemMapFs()
	for _, name := range []string{FileName, DecisionsName} {
		if err := s.copyTo(files, name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	ids, err := s.Briefs()
	if err != nil {
		return nil, err
	}
	for _, b := range ids {
		if b > id {
			continue
		}
		if err := s.copyTo(files, filepath.Join(BriefsDir, b)); err != nil {
			return nil, err
		}
	}
	to, err := Open(files, s.dir, s.now)
	if err != nil {
		return nil, err
	}
	return to, to.UpdateBrief(id, func(b *Brief) error {
		b.Step, b.Link, b.Sent = "", "", nil
		return nil
	})
}

// copyTo copies name of the app's folder, a file or a folder with all in it, to files.
func (s *Store) copyTo(files afero.Fs, name string) error {
	return afero.Walk(s.files, filepath.Join(s.dir, name), func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return files.MkdirAll(path, 0o700)
		}
		if !info.Mode().IsRegular() {
			return nil // a link leads out of the folder
		}
		body, err := afero.ReadFile(s.files, path)
		if err != nil {
			return err
		}
		return afero.WriteFile(files, path, body, 0o600)
	})
}
