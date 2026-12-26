package main

import (
	"context"
	"errors"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/publish"
	"ethertimes/internal/review"
)

// A test email is followed until Ghost says whether it was delivered: it
// answers a test before the inbox has said anything, and a test that never
// came looked like one that did, as the user found on 26 December 2026.

// lastTest is the last test sent and how it stands. It is kept while the app
// is open and no longer: the inbox itself says what became of an old one.
type lastTest struct {
	mu        sync.Mutex
	id, brief string
	now       review.PreviewTest
}

// of is the last test when it was one of brief, nil when it was not.
func (t *lastTest) of(brief string) *review.PreviewTest {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.id == "" || t.brief != brief {
		return nil
	}
	now := t.now
	return &now
}

// is says whether the test id is the last still.
func (t *lastTest) is(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.id == id
}

// begin takes in the test id of brief, in place of the one before.
func (t *lastTest) begin(id, brief, to string, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.id, t.brief, t.now = id, brief, review.PreviewTest{To: to, At: at, Status: publish.ArrivalUnderway}
}

// ended keeps how the test id ended, and says whether it is the last still.
func (t *lastTest) ended(id, status string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.id != id {
		return false
	}
	t.now.Status = status
	return true
}

// TestEmail sends the brief as it is now to the user's own address only,
// see store.GhostTestTo, and a brief that went out as it went, as often as
// they like. The preview says which address that was and what became of the
// test, and the log never names the address.
func (s *EtherTimes) TestEmail() (review.Preview, error) {
	if !s.ghostOn() {
		return review.Preview{}, errGhostOff
	}
	id := s.shown()
	if id == "" {
		return review.Preview{}, errors.New("there is no brief yet")
	}
	return s.sent(id, "test email", func(ctx context.Context) error {
		sent, err := s.publisher().Test(ctx, id)
		if err != nil {
			return err
		}
		s.tested.begin(sent.ID, id, sent.To, s.store.data.Now())
		go s.followTest(sent, id)
		return nil
	})
}

// testWaits are the waits before Ghost is asked again what became of a
// test. Ghost itself asks for the news of its emails about every five
// minutes, so the first are short, and an inbox that asks for an email
// again later is given over an hour.
var testWaits = func() []time.Duration {
	var waits []time.Duration
	for range 10 {
		waits = append(waits, time.Minute)
	}
	for wait := 2 * time.Minute; wait < time.Hour; wait *= 2 {
		waits = append(waits, wait)
	}
	return waits
}()

// followTest asks Ghost what became of the test sent of the brief id until
// it says so, or the next test was sent. A test that was delivered is said
// in the preview, and one that was not in a toast too, with why. It runs
// behind a recover: a fault ends the following and not the app.
func (s *EtherTimes) followTest(sent publish.SentTest, id string) {
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "brief").Str("stack", string(debug.Stack())).Msgf("following a test email stopped unexpectedly: %v", v)
		}
	}()
	again := s.again
	if again == nil {
		again = time.After
	}
	why, asked := "", false
	for _, wait := range testWaits {
		<-again(wait)
		if !s.tested.is(sent.ID) {
			return
		}
		got, err := s.publisher().Service.Tested(context.Background(), sent.ID)
		if errors.Is(err, publish.ErrGone) {
			// Removed in Ghost, by the user or for the next test, so
			// nothing more is heard of it.
			if s.tested.ended(sent.ID, publish.ArrivalUnheard) {
				s.previewChanged(id)
			}
			return
		}
		if err != nil {
			theLog.line(zerolog.WarnLevel, "brief").Err(err).Msg("what became of a test email could not be read")
			continue
		}
		asked = true
		// What an inbox says often names the address, and a toast is in
		// the log.
		why = strings.ReplaceAll(got.Why, sent.To, "that address")
		if got.Status == publish.ArrivalUnderway {
			continue
		}
		if !s.tested.ended(sent.ID, got.Status) {
			return
		}
		theLog.line(zerolog.InfoLevel, "brief").Str("test", got.Status).Msg("Ghost said what became of a test email")
		if got.Status == publish.ArrivalRefused {
			sendStoppedEvent.to(s.tell, "The test email was refused and never arrives. The answer was: "+why)
		}
		s.previewChanged(id)
		return
	}
	if s.tested.ended(sent.ID, publish.ArrivalUnheard) {
		says := "Ghost has not heard in over an hour whether the test email arrived."
		if !asked {
			says = "Ghost could not be asked in over an hour whether the test email arrived."
		}
		if why != "" {
			says += " The last answer of the inbox was: " + why
		}
		sendStoppedEvent.to(s.tell, says)
		s.previewChanged(id)
	}
}
