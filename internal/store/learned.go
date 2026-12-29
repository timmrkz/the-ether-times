package store

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// LearnedName is the file in the app's folder that says what the language model
// learned from the briefs that went out, and LearnedDir the folder with the layers
// it learned, see internal/learning, which alone reads them. The file holds no word
// of anybody's, so it is kept. One goroutine at a time writes it. LessonsName is the
// file in that folder with the lessons waiting, which hold pages, so Forget takes
// them once they are old.
const (
	LearnedName = "learned.json"
	LearnedDir  = "learned"
	LessonsName = "asked.json"
)

// Learned is that file as it is on disk, nil where there is none.
func (s *Store) Learned() ([]byte, error) {
	body, err := afero.ReadFile(s.files, filepath.Join(s.dir, LearnedName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return body, err
}

// KeepLearned writes that file.
func (s *Store) KeepLearned(body []byte) error {
	return fileio.WriteAtomic(s.files, filepath.Join(s.dir, LearnedName), body)
}

// forgetLessons takes the lessons away once they were written before before.
func (s *Store) forgetLessons(before time.Time) error {
	path := filepath.Join(s.dir, LearnedDir, LessonsName)
	info, err := s.files.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !info.ModTime().Before(before) {
		return err
	}
	return s.files.Remove(path)
}
