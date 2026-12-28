package store

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/spf13/afero"
)

// A file that is damaged costs what was in it and nothing else, issue
// 560. One brief cut short once ended every Collect, the preview and
// Publish, and one wrong byte in the decision log every act on Today.
//
// A brief that cannot be read is no brief from then on: Briefs does not
// list it, and what reads several briefs passes over it, see ErrDamaged.
// What the counts read of it is still counted, from the index in its
// folder, which is written as a brief goes out, so an email's number is
// never given twice, see briefIndex. One that is no JSON any more is set
// aside, as DamagedFile beside where it was. One that is JSON but does not
// fit, as with a wrong character in a time, stays where it is, since another
// build may read it. A line of the decision log that cannot be read is
// passed over, and stays where it is, since nothing rewrites a line of the
// log.
//
// Only damage is passed over. A brief of a newer build is refused, and so
// is one the disk did not give, which may be whole. See
// docs/decisions/2026-12-24-a-damaged-file-is-set-aside.md.

// DamagedFile is the file of a brief that was set aside, in the brief's
// folder. Forget empties it once the brief is as old as the words it takes
// out of the others, and the empty file still says there was a brief.
const DamagedFile = "brief.damaged.json"

// ErrDamaged is a brief that is passed over.
var ErrDamaged = errors.New("is damaged, and the app goes on without it")

// Damage is what was found damaged: the brief passed over, or how many
// lines of the decision log are passed over, and the number of the first, or
// the File that was set aside, see SetMemoryAside.
type Damage struct {
	Brief string
	File  string
	Lines int
	First int
}

// HearDamage has heard told of everything found damaged from now on, once
// each: a brief as it is first passed over, and the decision log as it is
// read, at each start. It is called under a lock of the store, so it asks nothing
// of it.
func (s *Store) HearDamage(heard func(Damage)) {
	s.briefs.Lock()
	s.damaged = heard
	s.briefs.Unlock()
	s.log.mu.Lock()
	s.log.damaged = heard
	s.log.mu.Unlock()
}

// passOver marks the brief id as damaged, with the briefs lock held, and
// gives the error to answer with. aside sets its file aside too. One that
// cannot be moved stays, and is passed over all the same.
func (s *Store) passOver(id, path string, aside bool) error {
	at := filepath.Join(filepath.Dir(path), IndexFile)
	info, err := s.files.Stat(path)
	if err != nil {
		return err
	}
	x := s.index[id]
	if x == nil {
		x = s.readIndex(at, info.Size(), info.ModTime().UnixNano())
	}
	known := x != nil && x.Damaged
	switch {
	case x == nil:
		x = s.asideIndex(id)
	case !known:
		// What this run knew of it is newer than the file.
		last := *x
		x = &last
	}
	x.ID, x.Damaged = id, true
	s.holdIndex(x)
	if known {
		return errDamaged(id)
	}
	s.putIndex(at, info, x)
	if aside {
		_ = s.files.Rename(path, filepath.Join(filepath.Dir(path), DamagedFile))
	}
	if s.damaged != nil {
		s.damaged(Damage{Brief: id})
	}
	return errDamaged(id)
}

func errDamaged(id string) error { return fmt.Errorf("the brief of %s %w", id, ErrDamaged) }

// isAside says whether the brief id was set aside, with the briefs lock held.
func (s *Store) isAside(id string) (bool, error) {
	return afero.Exists(s.files, filepath.Join(s.dir, BriefsDir, id, DamagedFile))
}

// holdsWords says whether a file of the damaged brief id holds anything
// still, see forgetDamaged, with the briefs lock held.
func (s *Store) holdsWords(id string) bool {
	for _, name := range []string{BriefFile, DamagedFile} {
		if info, err := s.files.Stat(filepath.Join(s.dir, BriefsDir, id, name)); err == nil && info.Size() > 0 {
			return true
		}
	}
	return false
}

// asideIndex is what the counts read of the damaged brief id:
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

// EveryBrief is Briefs with the damaged ones, for Report a Problem,
// which carries their files too, see BriefBytes.
func (s *Store) EveryBrief() ([]string, error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.everyBrief()
}

// forgetDamaged leaves the damaged brief id an empty DamagedFile, and takes
// its pages away: the words in it are other people's, see Forget.
func (s *Store) forgetDamaged(id string) error {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	dir := filepath.Join(s.dir, BriefsDir, id)
	if err := afero.WriteFile(s.files, filepath.Join(dir, DamagedFile), nil, 0o600); err != nil {
		return err
	}
	if err := s.files.Remove(filepath.Join(dir, BriefFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.removePages(id)
}
