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

// MemoryName is the file in the app's folder that holds what the app learns in
// the Laboratory, see internal/memory, which alone reads what is in it: the
// pairs of stories the user answered, what the app had guessed of each, and
// what the language model linked each story to. What they said is in
// Data.Judged too, the rest nowhere else, so it is written
// with a flush. It holds no words, so it is kept.
const MemoryName = "memory.json"

// LearnedName is the file in the app's folder that says what the language model
// learned from the briefs that went out and LearnedDir the folder with the layers
// it learned, see internal/learning, which alone reads them. Neither holds a word
// of anybody's, so both are kept.
const (
	LearnedName = "learned.json"
	LearnedDir  = "learned"
)

// Learned is that file as it is on disk, nil where there is none.
func (s *Store) Learned() ([]byte, error) { return s.tried(LearnedName) }

// KeepLearned writes that file.
func (s *Store) KeepLearned(body []byte) error {
	return s.keepTried(LearnedName, body, fileio.WriteAtomic)
}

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

// MemoryDamagedFile is that file set aside, see SetMemoryAside.
const MemoryDamagedFile = "memory.damaged.json"

// SetMemoryAside keeps a damaged file beside the one begun anew, since what the
// app had guessed is nowhere else.
func (s *Store) SetMemoryAside() error {
	s.lab.Lock()
	err := s.files.Rename(filepath.Join(s.dir, MemoryName), filepath.Join(s.dir, MemoryDamagedFile))
	s.lab.Unlock()
	if err != nil {
		return err
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	if s.damaged != nil {
		s.damaged(Damage{File: MemoryName})
	}
	return nil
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
