package store

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// LabFilesName is the folder in the app's folder that holds what the Laboratory's
// tests keep beside LabName, the pages one opened, since that is written whole after
// every case and shown in the window. It goes when that goes.
const LabFilesName = "laboratory"

func (s *Store) labFilePath(name string) (string, error) {
	return fileio.SafeChildIn(s.files, filepath.Join(s.dir, LabFilesName), name+".json")
}

// KeepLabFile writes the file name of a test over an older one.
func (s *Store) KeepLabFile(name string, body []byte) error {
	path, err := s.labFilePath(name)
	if err != nil {
		return err
	}
	s.lab.Lock()
	defer s.lab.Unlock()
	if err := s.files.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return fileio.WriteUnflushed(s.files, path, body)
}

// LabFile is the file name of a test as it is on disk, nil where there is none.
func (s *Store) LabFile(name string) ([]byte, error) {
	path, err := s.labFilePath(name)
	if err != nil {
		return nil, err
	}
	s.lab.Lock()
	defer s.lab.Unlock()
	body, err := afero.ReadFile(s.files, path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return body, err
}

// LabFiles are the names of those written since since, for a report, whatever tests the
// build has: one made after an update still holds what the build before found.
func (s *Store) LabFiles(since time.Time) ([]string, error) {
	s.lab.Lock()
	defer s.lab.Unlock()
	all, err := afero.ReadDir(s.files, filepath.Join(s.dir, LabFilesName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var out []string
	for _, f := range all {
		if name, ok := strings.CutSuffix(f.Name(), ".json"); ok && !f.IsDir() && !f.ModTime().Before(since) {
			out = append(out, name)
		}
	}
	return out, err
}
