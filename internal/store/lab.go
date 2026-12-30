package store

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// LabName is the file in the app's folder that holds what came of the tests of
// the Laboratory, the last run and a few before it, see internal/lab, which
// alone reads what is in it. A run can be made again, so it is written without a flush.
const LabName = "laboratory.json"

func (s *Store) labPath() string { return filepath.Join(s.dir, LabName) }

// MemoryName is the file of the links between stories that the Laboratory made
// on 29 December 2026, before they were choices, see store.Choice. It holds no
// words and is only read, see internal/memory.
const MemoryName = "memory.json"

// Memory is that file as it is on disk, nil where there is none.
func (s *Store) Memory() ([]byte, error) {
	body, err := afero.ReadFile(s.files, filepath.Join(s.dir, MemoryName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return body, err
}

// Lab is the file as it is on disk, nil where there is none.
func (s *Store) Lab() ([]byte, error) {
	s.lab.Lock()
	defer s.lab.Unlock()
	body, err := afero.ReadFile(s.files, s.labPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return body, err
}

// KeepLab writes the file.
func (s *Store) KeepLab(body []byte) error {
	s.lab.Lock()
	defer s.lab.Unlock()
	return fileio.WriteUnflushed(s.files, s.labPath(), body)
}

// forgetLab takes the file away once it was written before before, and each file of a
// test, since they are other people's words. Those go by their own age: a run stopped
// in its first case leaves them alone.
func (s *Store) forgetLab(before time.Time) error {
	s.lab.Lock()
	defer s.lab.Unlock()
	paths := []string{s.labPath()}
	dir := filepath.Join(s.dir, LabFilesName)
	all, err := afero.ReadDir(s.files, dir)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	errs := []error{err}
	for _, f := range all {
		paths = append(paths, filepath.Join(dir, f.Name()))
	}
	for _, path := range paths {
		info, err := s.files.Stat(path)
		if err == nil && info.ModTime().Before(before) {
			err = s.files.Remove(path)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
