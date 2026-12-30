package store

import (
	"cmp"
	"errors"
	"slices"
)

// Resume is research to start by itself later. It is one a Relaunch ended,
// running or waiting its turn, or one that waited for the setup, see Waited,
// which the app starts again as it comes back, as Tim asked on 21
// December 2026, issue 392: the 11:31 Relaunch that day cut one research
// and dropped six that waited, and nothing started them again. Opening
// the app starts nothing else, see MarkResume and TakeResumes.
type Resume struct {
	// Taken is the research of a story taken into the brief, which Undo
	// of the taking in ends, and ByApp the app's own after a Collect,
	// which waits behind Tim's.
	Taken bool `json:"taken,omitempty"`
	ByApp bool `json:"by_app,omitempty"`
	// Waited is research that never began, of a story taken in while
	// something the app needs was missing, over a restart too. It starts only
	// if the story is still in the brief with no drafts.
	Waited bool `json:"waited,omitempty"`
	// Nth is where it was begun among the others, so they are researched in
	// the order Tim picked them after a Relaunch too, 0 for one marked by a
	// build that kept none. One that waited stands behind those marked before.
	Nth int `json:"nth,omitempty"`
}

// MarkResume marks the stories of brief whose research a Relaunch ends,
// in one write. A story no longer in it is left out, and so is one the
// brief sent or is sending now, whose research has nowhere to land. One
// in Queued keeps its mark, and takes it into the next brief.
func (s *Store) MarkResume(brief string, marks map[string]Resume) error {
	if len(marks) == 0 {
		return nil
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.updateBrief(brief, func(b *Brief) error {
		if err := s.newest(brief); err != nil {
			return err
		}
		goes := b.Out() || s.free(brief) != nil
		return s.keeping(b, func(b *Brief) error {
			last := 0
			for _, st := range b.Stories {
				if st.Resume != nil {
					last = max(last, st.Resume.Nth)
				}
			}
			for i := range b.Stories {
				id := b.Stories[i].ID
				if m, ok := marks[id]; ok && !(goes && slices.Contains(b.Order, id)) {
					if m.Waited {
						m.Nth += last
					}
					b.Stories[i].Resume = &m
				}
			}
			return nil
		})
	})
}

// TakeResumes gives the stories of brief whose research a Relaunch
// ended, in the order it was begun, and takes their marks off, in one write,
// so they are started again once. A brief with none is not written:
// every start of the app asks.
func (s *Store) TakeResumes(brief string) ([]string, []Resume, error) {
	b, err := s.Brief(brief)
	if err != nil {
		return nil, nil, err
	}
	if !slices.ContainsFunc(b.Stories, func(st Story) bool { return st.Resume != nil && !b.sent(st.ID) }) {
		return nil, nil, nil
	}
	var ids []string
	marked := map[string]Resume{}
	err = s.UpdateUnsent(brief, func(b *Brief) error {
		for i := range b.Stories {
			if m := b.Stories[i].Resume; m != nil && !b.sent(b.Stories[i].ID) {
				ids, marked[b.Stories[i].ID] = append(ids, b.Stories[i].ID), *m
				b.Stories[i].Resume = nil
			}
		}
		if len(ids) == 0 {
			return errNoResume
		}
		return nil
	})
	if errors.Is(err, errNoResume) {
		err = nil
	}
	slices.SortStableFunc(ids, func(a, b string) int { return cmp.Compare(marked[a].Nth, marked[b].Nth) })
	var marks []Resume
	for _, id := range ids {
		marks = append(marks, marked[id])
	}
	return ids, marks, err
}

// sent says b went out with story id in it.
func (b *Brief) sent(id string) bool { return b.Out() && slices.Contains(b.Order, id) }

// errNoResume is a brief with no research to start again, left as it is.
var errNoResume = errors.New("no research to start again")
