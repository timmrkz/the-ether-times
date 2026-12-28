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
// What the user said of two stories is not in it but in Data.Judged. How a pair
// was read is what their answers are held against and cannot be made again, so
// it is written with a flush. It outlives 60 days without the sentences of
// other people, which memory.Forget takes out.
const MemoryName = "memory.json"

// Lab is the file as it is on disk, nil where there is none.
func (s *Store) Lab() ([]byte, error) { return s.tried(LabName) }

// Memory is that file as it is on disk, nil where there is none.
func (s *Store) Memory() ([]byte, error) { return s.tried(MemoryName) }

// KeepLab writes the file.
func (s *Store) KeepLab(body []byte) error { return s.keepTried(LabName, body, fileio.WriteUnflushed) }

// KeepMemory writes that file.
func (s *Store) KeepMemory(body []byte) error {
	return s.keepTried(MemoryName, body, fileio.WriteAtomic)
}

func (s *Store) tried(name string) ([]byte, error) {
	s.lab.Lock()
	defer s.lab.Unlock()
	body, err := afero.ReadFile(s.files, filepath.Join(s.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return body, err
}

func (s *Store) keepTried(name string, body []byte, write func(afero.Fs, string, []byte) error) error {
	s.lab.Lock()
	defer s.lab.Unlock()
	return write(s.files, filepath.Join(s.dir, name), body)
}

// forgetTried takes the file of the tests away once it was written before
// before, since it quotes the pages it read.
func (s *Store) forgetTried(before time.Time) error {
	s.lab.Lock()
	defer s.lab.Unlock()
	path := filepath.Join(s.dir, LabName)
	info, err := s.files.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !info.ModTime().Before(before) {
		return err
	}
	return s.files.Remove(path)
}
