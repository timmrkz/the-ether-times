package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// A file that is damaged costs what was in it and nothing else, issue
// 560. One brief cut short once ended every Collect, the preview and
// Publish, and one wrong byte in the decision log every act on Today.
//
// A brief that is no JSON any more is set aside whole, as DamagedFile
// beside where it was, and from then on it is no brief: Briefs does not
// list it, and what reads several briefs passes over it, see ErrDamaged.
// What the counts read of it is still counted, from the index in its
// folder, so an email's number is never given twice, see briefIndex.
// A line of the decision log that cannot be read is passed over, and
// stays where it is, since nothing rewrites a line of the log.
//
// Only damage is set aside. A brief of a newer build, or one this build
// cannot make sense of, is refused and left alone, and so is one the disk
// did not give. See
// docs/decisions/2026-12-24-a-damaged-file-is-set-aside.md.

// DamagedFile is the file of a brief that was set aside, in the brief's
// folder. Forget empties it once the brief is as old as the words it takes
// out of the others, and the empty file still says there was a brief.
const DamagedFile = "brief.damaged.json"

// ErrDamaged is a brief that was set aside.
var ErrDamaged = errors.New("is damaged and was set aside, and the app goes on without it")

// Damage is what was found damaged: the brief set aside, or how many
// lines of the decision log are passed over, and the number of the first.
type Damage struct {
	Brief string
	Lines int
	First int
}

// HearDamage has heard told of everything found damaged from now on, once
// each while the app runs: a brief as it is set aside, and the decision log
// as it is read. It is called under a lock of the store, so it asks nothing
// of it.
func (s *Store) HearDamage(heard func(Damage)) {
	s.briefs.Lock()
	s.damaged = heard
	s.briefs.Unlock()
	s.log.mu.Lock()
	s.log.damaged = heard
	s.log.mu.Unlock()
}

// setAside sets the file of the brief id aside, with the briefs lock held,
// and gives the error to answer with. One that cannot be moved is left, and
// cause is why it cannot be read.
func (s *Store) setAside(id, path string, cause error) error {
	if err := s.files.Rename(path, filepath.Join(filepath.Dir(path), DamagedFile)); err != nil {
		return fmt.Errorf("%s cannot be read: %w", path, cause)
	}
	if x := s.index[id]; x == nil {
		s.holdIndex(s.asideIndex(id))
	} else {
		// What this run knew of it is newer than the file, and kept there
		// for the next. One that cannot be written costs the counts what
		// changed since the file was.
		last := *x
		last.Damaged = true
		s.holdIndex(&last)
		if raw, err := json.Marshal(indexFile{Way: indexWay, Index: &last}); err == nil {
			_ = fileio.WriteUnflushed(s.files, filepath.Join(filepath.Dir(path), IndexFile), raw)
		}
	}
	if s.damaged != nil {
		s.damaged(Damage{Brief: id})
	}
	return errDamaged(id)
}

func errDamaged(id string) error { return fmt.Errorf("the brief of %s %w", id, ErrDamaged) }

// isAside says whether the brief id was set aside, and how large its file
// is, with the briefs lock held.
func (s *Store) isAside(id string) (size int64, ok bool, err error) {
	info, err := s.files.Stat(filepath.Join(s.dir, BriefsDir, id, DamagedFile))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return info.Size(), true, nil
}

// asideIndex is what the counts read of the brief id that was set aside:
// the last index it had, whatever build wrote it and however the brief went
// on since, or only its day when it had none.
func (s *Store) asideIndex(id string) *briefIndex {
	x := &briefIndex{}
	if f, ok := s.indexFileOf(filepath.Join(s.dir, BriefsDir, id, IndexFile)); ok {
		x = f.Index
	} else if day, err := time.ParseInLocation(time.DateOnly, id[:len(time.DateOnly)], Berlin); err == nil {
		x.To = day
	}
	x.ID, x.Damaged = id, true
	return x
}

// EveryBrief is Briefs with those that were set aside, for Report a Problem,
// which carries their files too, see BriefBytes.
func (s *Store) EveryBrief() ([]string, error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.everyBrief()
}

// forgetAside empties the file of the brief id that was set aside, and takes
// its pages away: the words in it are other people's, see Forget.
func (s *Store) forgetAside(id string) error {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	path := filepath.Join(s.dir, BriefsDir, id, DamagedFile)
	return errors.Join(afero.WriteFile(s.files, path, nil, 0o600), s.removePages(id))
}
