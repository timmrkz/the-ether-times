package main

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/brief"
	"ethertimes/internal/keys"
	"ethertimes/internal/publish"
	"ethertimes/internal/publish/kit"
	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The brief: the drafts of each story and Tim's acts on them, the
// preview with its checks, publishing through Kit and the Briefs page,
// see internal/stories, internal/review, internal/brief and
// internal/publish. Each binding asks the package and passes its answer
// on, as today.go does.

// PickDraft puts the draft n of a story into the brief, -1 for Tim's own
// wording.
func (s *EtherTimes) PickDraft(id string, n int) (review.Today, error) {
	return s.acted(s.review.Pick(s.current(), id, n))
}

// NextDraft puts the next draft of a story into the brief, as V does.
func (s *EtherTimes) NextDraft(id string) (review.Today, error) {
	return s.acted(s.review.Next(s.current(), id))
}

// EditDraft keeps Tim's own wording of a story as it is typed.
func (s *EtherTimes) EditDraft(id, headline, blurb string) error {
	return s.review.Edit(s.current(), id, headline, blurb)
}

// EditDone logs what was typed into a story, or into the brief's title
// and opening line for "", once the field is left, and tells the window
// Today, which has an act more to undo.
func (s *EtherTimes) EditDone(id string) error {
	if err := s.review.EditDone(s.current(), id); err != nil {
		return err
	}
	s.storiesChanged()
	return nil
}

// Redraft asks the model for a new round of drafts of a story, as Tim
// asked with asked, and shows it, his act, which Z takes back. It takes
// the model's time, and the button says so meanwhile.
func (s *EtherTimes) Redraft(id, asked string) (review.Today, error) {
	brief := s.current()
	if brief == "" {
		return review.Today{}, errors.New("there is no brief yet")
	}
	theLog.line(zerolog.InfoLevel, "today").Msg("a redraft starts")
	round, err := s.editor().Redraft(context.Background(), brief, id, asked)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "today").Err(err).Msg("the redraft failed")
		if errors.Is(err, stories.ErrNoFit) {
			return review.Today{}, errors.New("the language model's drafts did not keep to the rules twice. Try Redraft again")
		}
		return review.Today{}, err
	}
	return s.acted(s.review.Redrafted(brief, id, round, asked))
}

// Retitle keeps the brief's title, the email's subject, as Tim types
// it, "" for the brief's own.
func (s *EtherTimes) Retitle(title string) error {
	return s.review.Retitle(s.current(), title)
}

// afterAct drafts what an act took into the brief, by running the work
// after a collection again without the collection: what is grouped,
// judged and simulated already asks nothing, and a story with no drafts
// gets them. Only a brief with a story still to draft does, read from
// Today as the act left it, so an act that drafts nothing reads nothing
// more and does not show the work running on Collect, and each story is
// asked for once, see collecting.draftsFor.
func (s *EtherTimes) afterAct(t review.Today) {
	var todo []string
	for _, row := range t.InBrief {
		if !row.Drafted {
			todo = append(todo, row.ID)
		}
	}
	if len(todo) > 0 {
		s.collecting.draftsFor(t.Brief, todo)
	}
}

// Preview is the brief as Preview shows it, the email itself, and starts
// the checks that ask the model and the web on what changed since they
// last ran. Each finding tells the window the preview again.
func (s *EtherTimes) Preview() (review.Preview, error) {
	id := s.current()
	if id == "" {
		return review.Preview{}, errors.New("there is no brief yet")
	}
	p, err := s.review.Preview(id)
	if err != nil {
		return p, err
	}
	s.checking.run(s, id)
	return p, nil
}

// OpenLink opens a link Tim clicked in the preview's email in the
// browser, the preview staying as it is, when the email links to it,
// see review.EmailLink.
func (s *EtherTimes) OpenLink(link string) error {
	u, err := s.review.EmailLink(s.current(), link)
	if err != nil {
		return err
	}
	if s.app == nil {
		return errors.New("there is no app to open it from")
	}
	return s.app.Browser.OpenURL(u)
}

// checking runs the checks of one brief at a time, behind a recover.
type checking struct {
	mu      sync.Mutex
	running bool
	again   bool
}

func (c *checking) run(s *EtherTimes, id string) {
	c.mu.Lock()
	if c.running {
		c.again = true
		c.mu.Unlock()
		return
	}
	c.running = true
	c.mu.Unlock()
	go func() {
		defer func() {
			if v := recover(); v != nil {
				theLog.line(zerolog.ErrorLevel, "brief").Str("stack", string(debug.Stack())).Msgf("the checks stopped unexpectedly: %v", v)
			}
			c.mu.Lock()
			c.running = false
			again := c.again
			c.again = false
			c.mu.Unlock()
			if again {
				c.run(s, id)
			}
		}()
		s.check(id)
	}()
}

// check runs the checks of the brief id that ask the model and the web.
func (s *EtherTimes) check(id string) {
	b, err := s.store.data.Brief(id)
	if err != nil {
		return
	}
	is, err := brief.IssueOf(s.store.data, &b)
	if err != nil {
		return
	}
	c := &brief.Checker{Store: s.store.data, Model: s.editor().Model, Get: brief.LinkWorks}
	if s.getLink != nil {
		c.Get = s.getLink
	}
	err = c.Run(context.Background(), id, is, func() { s.previewChanged(id) })
	if err != nil {
		theLog.line(zerolog.WarnLevel, "brief").Err(err).Msg("the checks could not run")
	}
}

// previewChanged tells the window the preview of the brief id as it is.
func (s *EtherTimes) previewChanged(id string) {
	if p, err := s.review.Preview(id); err == nil {
		previewEvent.to(s.tell, p)
	}
}

// publisher is the publisher of the app, through Kit with its key.
func (s *EtherTimes) publisher() *publish.Publisher {
	s.publishOnce.Do(func() {
		if s.service == nil {
			s.service = &kit.Kit{Client: sources.Client(), Key: func() (string, error) { return s.store.keys.Get(keys.Kit) },
				TestTag: func() string {
					var tag string
					s.store.data.Read(func(d *istore.Data) { tag = d.Text("kit_test_tag") })
					return tag
				}}
		}
		s.publishing = &publish.Publisher{Store: s.store.data, Service: s.service}
	})
	return s.publishing
}

// sent is how a publishing act ended: the preview after it, or why it
// failed, behind a recover, since it reaches out to the web.
func (s *EtherTimes) sent(id, what string, fn func(ctx context.Context) error) (p review.Preview, err error) {
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "brief").Str("stack", string(debug.Stack())).Msgf("%s stopped unexpectedly: %v", what, v)
			err = fmt.Errorf("%s stopped unexpectedly: %v", what, v)
		}
	}()
	theLog.line(zerolog.InfoLevel, "brief").Str("act", what).Msg("publishing")
	if err := fn(context.Background()); err != nil {
		theLog.line(zerolog.WarnLevel, "brief").Str("act", what).Err(err).Msg("publishing failed")
		s.storiesChanged()
		return review.Preview{}, err
	}
	s.storiesChanged()
	return s.review.Preview(id)
}

// TestEmail sends the brief as it is now to the test tag in Kit only.
func (s *EtherTimes) TestEmail() (review.Preview, error) {
	id := s.current()
	if id == "" {
		return review.Preview{}, errors.New("there is no brief yet")
	}
	return s.sent(id, "test email", func(ctx context.Context) error { return s.publisher().Test(ctx, id) })
}

// Publish sends the brief to every subscriber at at, a time in RFC 3339,
// or now for "". It cannot be taken back, so the window asks first, and
// sends only the brief its box showed, version, the preview's Version:
// one that changed since is refused. It is never sent twice, see
// internal/publish.
func (s *EtherTimes) Publish(at, version string) (review.Preview, error) {
	if version == "" {
		return review.Preview{}, errors.New("publish names no brief that was looked at")
	}
	id := s.current()
	if id == "" {
		if t, err := s.review.Today(""); err == nil && t.Went != "" {
			return review.Preview{}, publish.ErrOut
		}
		return review.Preview{}, errors.New("there is no brief yet")
	}
	var when time.Time
	if at != "" {
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return review.Preview{}, fmt.Errorf("%q is no time to send at", at)
		}
		when = t
	}
	return s.sent(id, "publish", func(ctx context.Context) error {
		_, err := s.publisher().Send(ctx, id, when, version)
		return err
	})
}

// Briefs is every brief there is, the newest first, as the Briefs page
// lists them, at once. A brief still on its way is read from Kit after,
// and the page is told the list again when one of them changed, so the
// page never waits on Kit.
func (s *EtherTimes) Briefs() ([]review.Past, error) {
	past, err := s.review.Past()
	if err != nil {
		return nil, err
	}
	var ways []string
	for _, p := range past {
		if p.Step == istore.StepSending || p.Step == istore.StepScheduled {
			ways = append(ways, p.ID)
		}
	}
	if len(ways) > 0 && s.store.keys.Has(keys.Kit) {
		go s.settle(ways)
	}
	return past, nil
}

// settle reads how the briefs ids stand in Kit, behind a recover, and
// tells the Briefs page and Today when one changed.
func (s *EtherTimes) settle(ids []string) {
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "brief").Str("stack", string(debug.Stack())).Msgf("reading Kit stopped unexpectedly: %v", v)
		}
	}()
	changed := false
	for _, id := range ids {
		was, _ := s.store.data.Brief(id)
		now, err := s.publisher().Settle(context.Background(), id)
		if err != nil {
			theLog.line(zerolog.WarnLevel, "brief").Err(err).Msg("how a brief stands in Kit could not be read")
			continue
		}
		changed = changed || now.Step != was.Step || now.Link != was.Link
	}
	if !changed {
		return
	}
	s.storiesChanged()
	if past, err := s.review.Past(); err == nil {
		briefsEvent.to(s.tell, past)
	}
}

// BriefNote keeps the note on a brief as a whole as it is typed.
func (s *EtherTimes) BriefNote(id, text string) error { return s.review.Note(id, "", text) }

// BriefNoteDone logs the note on a brief once the field is left.
func (s *EtherTimes) BriefNoteDone(id string) error { return s.review.NoteDone(id, "") }

// OpenBriefLink opens a brief that went out on the web, read from the
// brief, never taken from the window.
func (s *EtherTimes) OpenBriefLink(id string) error {
	b, err := s.store.data.Brief(id)
	if err != nil {
		return err
	}
	if b.Link == "" {
		return errors.New("the brief is not on the web yet")
	}
	if s.app == nil {
		return errors.New("there is no app to open it from")
	}
	return s.app.Browser.OpenURL(b.Link)
}
