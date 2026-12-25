package store

import "bytes"

// Work on a story, its research and its drafting, runs for minutes, and
// the brief it began in may go out meanwhile, or a collection open the
// next one. The story does not stop there: one the brief did not send is
// still in Queued or Rejected, and one in Queued goes with the next brief,
// see carryQueued. So the work follows its story, and what it found lands
// where the story is, issue 494. See
// docs/decisions/2026-12-23-work-follows-its-story.md.

// carried is where the stories queued in a brief went as the next one
// started: into brief, by ID. It is kept only in memory, as the work it
// is for is: none outlives the app.
type carried struct {
	brief   string
	stories map[string]bool
}

// Home is the brief that holds story now, for work on it that began in
// brief: brief itself, or the one a queued story was carried into since.
// A story that was not carried stays where it was.
func (s *Store) Home(brief, story string) string {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.home(brief, story)
}

// home is Home with the lock held.
func (s *Store) home(brief, story string) string {
	for s.carried[brief].stories[story] {
		brief = s.carried[brief].brief
	}
	return brief
}

// UpdateWork is UpdateOpen for what work on story writes, begun in brief:
// it changes the brief that holds the story now, see Home, which fn finds
// in its ID. A brief that went out, or that Publish sends now, takes it
// for a story it does not send, the email being made without that story,
// and refuses it for one it does, with ErrOut or ErrSending.
func (s *Store) UpdateWork(brief, story string, fn func(b *Brief) error) error {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	on := s.home(brief, story)
	return s.updateBrief(on, func(b *Brief) error {
		if err := s.newest(on); err != nil {
			return err
		}
		return s.keeping(b, fn)
	})
}

// keeping changes b by fn, and refuses a change to what goes out once b
// went out, or while Publish sends it. Called with the lock held.
func (s *Store) keeping(b *Brief, fn func(b *Brief) error) error {
	if err := s.free(b.ID); err != nil {
		return b.keepingSent(fn, err)
	}
	if b.Out() {
		return b.keepingSent(fn, ErrOut)
	}
	return fn(b)
}

// keepingSent changes b by fn, and refuses with refused a change to
// anything of it that goes out, see sentPart.
func (b *Brief) keepingSent(fn func(b *Brief) error, refused error) error {
	was, err := b.sentPart()
	if err != nil {
		return err
	}
	if err := fn(b); err != nil {
		return err
	}
	now, err := b.sentPart()
	if err != nil {
		return err
	}
	if !bytes.Equal(was, now) {
		return refused
	}
	return nil
}
