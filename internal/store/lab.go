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

// MemoryName is the file in the app's folder that holds what the app remembers
// of the stories it told, see internal/memory, which alone reads what is in it.
// What the user said of two stories is not in it but in Data.Connected, so the
// file can be made again, and it is written as the one above is.
const MemoryName = "memory.json"

// Lab is the file as it is on disk, nil where there is none.
func (s *Store) Lab() ([]byte, error) { return s.tried(LabName) }

// Memory is that file as it is on disk, nil where there is none.
func (s *Store) Memory() ([]byte, error) { return s.tried(MemoryName) }

// KeepLab writes the file.
func (s *Store) KeepLab(body []byte) error { return s.keepTried(LabName, body) }

// KeepMemory writes that file.
func (s *Store) KeepMemory(body []byte) error { return s.keepTried(MemoryName, body) }

func (s *Store) tried(name string) ([]byte, error) {
	s.lab.Lock()
	defer s.lab.Unlock()
	body, err := afero.ReadFile(s.files, filepath.Join(s.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return body, err
}

func (s *Store) keepTried(name string, body []byte) error {
	s.lab.Lock()
	defer s.lab.Unlock()
	return fileio.WriteUnflushed(s.files, filepath.Join(s.dir, name), body)
}

// forgetTried takes the file name away once it was written before before,
// since it quotes the pages it read.
func (s *Store) forgetTried(name string, before time.Time) error {
	s.lab.Lock()
	defer s.lab.Unlock()
	path := filepath.Join(s.dir, name)
	info, err := s.files.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !info.ModTime().Before(before) {
		return err
	}
	return s.files.Remove(path)
}
