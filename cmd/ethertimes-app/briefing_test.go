package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ethertimes/internal/keys"
	"ethertimes/internal/publish"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// fakeGhost stands in for Ghost in the app's tests and the walks' bridge: the
// posts it holds, what it sent and every test, in memory.
type fakeGhost struct {
	mu    sync.Mutex
	posts map[string]*fakePost
	sends int
	tests []string
	// refuse, when set, is what the next Send answers.
	refuse error
	// away is how many more calls to Send and Read find Ghost down, and
	// takes has it take a send all the same.
	away  int
	takes bool
	// going keeps the email of a send on its way until it is false, and
	// stops has Ghost stop it then.
	going, stops bool
	// arrival is what became of every test, as Ghost has heard, unread is
	// why it could not be asked, and faulty has the asking panic.
	arrival publish.Arrival
	unread  error
	faulty  bool
}

type fakePost struct {
	post   publish.Post
	status string
	at     time.Time
}

func (k *fakeGhost) Create(_ context.Context, p publish.Post) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.posts == nil {
		k.posts = map[string]*fakePost{}
	}
	id := fmt.Sprint(len(k.posts) + 1)
	k.posts[id] = &fakePost{post: p, status: publish.StatusDraft}
	return id, nil
}

func (k *fakeGhost) Update(_ context.Context, id string, p publish.Post) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	post, ok := k.posts[id]
	if !ok {
		return errors.New("no such post")
	}
	post.post = p
	return nil
}

// down is the answer of a Ghost that is down, for the calls away counts.
func (k *fakeGhost) down() error {
	if k.away == 0 {
		return nil
	}
	k.away--
	return publish.Away(errors.New("Ghost is down for the moment and answered 503"))
}

func (k *fakeGhost) Find(_ context.Context, marker string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for id, p := range k.posts {
		if p.post.Marker == marker {
			return id, nil
		}
	}
	return "", nil
}

func (k *fakeGhost) Read(_ context.Context, id string) (publish.State, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.down(); err != nil {
		return publish.State{}, err
	}
	p, ok := k.posts[id]
	if !ok {
		return publish.State{}, errors.New("no such post")
	}
	if p.status == publish.StatusSending && !k.going {
		p.status = publish.StatusCompleted
		if k.stops {
			p.status = publish.StatusAborted
		}
	}
	st := publish.State{Status: p.status, SendAt: p.at}
	if p.status != publish.StatusDraft {
		st.Link = "https://example.ghost.io/posts/" + id
	}
	return st, nil
}

func (k *fakeGhost) Send(_ context.Context, id string, _ publish.Post, at time.Time) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	down := k.down()
	if down != nil && !k.takes {
		return down
	}
	if err := k.refuse; err != nil {
		k.refuse = nil
		return err
	}
	p, ok := k.posts[id]
	if !ok {
		return errors.New("no such post")
	}
	k.sends++
	// Ghost answers a send for now before its email is handed over, which
	// it is once the brief is read again.
	p.status, p.at = publish.StatusSending, at
	if at.After(testNow.Add(time.Minute)) {
		p.status = publish.StatusScheduled
	}
	return down
}

func (k *fakeGhost) Test(_ context.Context, p publish.Post) (publish.SentTest, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.tests = append(k.tests, p.Subject)
	return publish.SentTest{ID: fmt.Sprint("test ", len(k.tests)), To: "editor@example.org"}, nil
}

func (k *fakeGhost) Tested(context.Context, string) (publish.Arrival, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.faulty {
		panic("an answer nobody thought of")
	}
	return k.arrival, k.unread
}

// publishingWith is the app after a collection, its brief drafted, with
// Ghost stood in for and every link answering.
func publishingWith(t *testing.T) (*EtherTimes, *fakeGhost) {
	t.Helper()
	s, idle, _ := todayWith(t)
	ghost := &fakeGhost{}
	s.service = ghost
	// Nobody asks again how a send stands but a test that says so.
	s.again = func(time.Duration) <-chan time.Time { return nil }
	emailing(t, s)
	s.getLink = func(context.Context, string) error { return nil }
	collected(t, s, idle)
	return s, ghost
}

// emailing switches Ghost on, as Settings has it once a site is set up.
func emailing(t *testing.T, s *EtherTimes) {
	t.Helper()
	if err := s.store.data.Update(func(d *istore.Data) error {
		return d.SetSetting(istore.PublishGhost, json.RawMessage("true"), testNow)
	}); err != nil {
		t.Fatal(err)
	}
}

// seen is the version of the brief as Preview shows it now, sent now,
// what the window passes to Publish once Send now in its box was
// pressed, or a version of nothing when there is no brief.
func seen(t *testing.T, s *EtherTimes) string {
	t.Helper()
	p, err := s.Preview()
	if err != nil {
		return "none"
	}
	return p.VersionNow
}

// A brief that changed after its box was confirmed is not sent: what goes
// out is only ever what the user saw.
func TestABriefThatChangedIsNotSent(t *testing.T) {
	s, ghost := publishingWith(t)
	saw := seen(t, s)
	if err := s.Retitle(s.newest(), "Another title"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish("", saw); !errors.Is(err, publish.ErrChanged) {
		t.Fatalf("a changed brief answered %v", err)
	}
	if ghost.sends != 0 {
		t.Fatalf("Ghost was asked to send %d times", ghost.sends)
	}
	if _, err := s.Publish("", ""); err == nil {
		t.Fatal("a publish naming no version was taken")
	}
	p, err := s.Publish("", seen(t, s))
	if err != nil {
		t.Fatal(err)
	}
	if ghost.sends != 1 || p.Title != "Another title" {
		t.Errorf("sent %d times, as %q", ghost.sends, p.Title)
	}
}

// While the app works on the brief it may still change, so nothing is
// sent, as Tim asked on 25 December 2026: during a Collect, and while a
// story of any list is researched or written, or waits its turn. A test
// goes out all the while, and once the work ended the brief does.
func TestNothingIsPublishedWhileTheAppWorks(t *testing.T) {
	s, ghost := publishingWith(t)
	collects := func(is bool) {
		s.collecting.mu.Lock()
		defer s.collecting.mu.Unlock()
		s.collecting.state.Running = is
	}
	works := map[string]func() (ended func()){
		"a Collect": func() func() { collects(true); return func() { collects(false) } },
		"research":  func() func() { _, done := s.begin(s.newest(), "queued", workAs{research: true}); return done },
		"a Write":   func() func() { _, done := s.begin(s.newest(), "queued", workAs{}); return done },
	}
	for name, begin := range works {
		ended := begin()
		if _, err := s.Publish("", seen(t, s)); !errors.Is(err, errWorking) || ghost.sends != 0 {
			t.Errorf("during %s Publish answered %v and sent %d", name, err, ghost.sends)
		}
		if _, err := s.MarkSent(true); !errors.Is(err, errWorking) {
			t.Errorf("during %s Mark sent answered %v", name, err)
		}
		if _, err := s.TestEmail(); err != nil {
			t.Errorf("during %s a test was refused: %v", name, err)
		}
		ended()
	}
	if _, err := s.Publish("", seen(t, s)); err != nil || ghost.sends != 1 {
		t.Errorf("with the work ended Publish answered %v and sent %d", err, ghost.sends)
	}
}

// The test email goes to the user's own address alone, and Publish sends the brief
// once: a second press, and a press after the app was opened again, are
// refused and send nothing. Today then shows it with its link.
func TestABriefIsPublishedOnce(t *testing.T) {
	s, ghost := publishingWith(t)
	test, err := s.TestEmail()
	if err != nil {
		t.Fatal(err)
	}
	if test.Test == nil || test.Test.To != "editor@example.org" || test.Test.Status != publish.ArrivalUnderway {
		t.Errorf("the preview says of the test %+v", test.Test)
	}
	if len(ghost.tests) != 1 || ghost.sends != 0 {
		t.Fatalf("the test email made %d tests and %d sends", len(ghost.tests), ghost.sends)
	}
	p, err := s.Publish("", seen(t, s))
	if err != nil {
		t.Fatal(err)
	}
	if p.Step != istore.StepSent || p.Link == "" {
		t.Errorf("after Publish the preview says %q at %q", p.Step, p.Link)
	}
	if _, err := s.Publish("", seen(t, s)); !errors.Is(err, publish.ErrOut) {
		t.Errorf("a second Publish answered %v", err)
	}
	// Sent, Today still shows it, and no act or word of the window
	// changes it.
	today, err := s.Today()
	if err != nil || today.Went == "" || len(today.InBrief) == 0 {
		t.Fatalf("Today after the send: went %q, %d in the brief, err %v", today.Went, len(today.InBrief), err)
	}
	one := today.InBrief[0].ID
	if _, err := s.Reject(one); !errors.Is(err, publish.ErrOut) {
		t.Errorf("Reject of a sent story answered %v", err)
	}
	if err := s.Note(today.Brief, one, "after the send"); !errors.Is(err, publish.ErrOut) {
		t.Errorf("a note on a sent story answered %v", err)
	}
	// A test of the sent brief goes to the user as it went, as often
	// as Tim likes, and to no subscriber.
	for range 2 {
		if _, err := s.TestEmail(); err != nil {
			t.Fatalf("a test of the sent brief answered %v", err)
		}
	}
	if len(ghost.tests) != 3 || ghost.tests[2] != p.Title || ghost.sends != 1 {
		t.Errorf("tests %q and %d sends, want two more tests of %q and one send", ghost.tests, ghost.sends, p.Title)
	}
	// The app opened again: a new publisher reads what the brief says.
	s.publishOnce, s.publishing = sync.Once{}, nil
	if _, err := s.Publish("", seen(t, s)); !errors.Is(err, publish.ErrOut) {
		t.Errorf("Publish after a restart answered %v", err)
	}
	if ghost.sends != 1 {
		t.Errorf("Ghost was asked to send %d times", ghost.sends)
	}
	days, err := s.Days()
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 || days[0].Step != istore.StepSent || days[0].Date == "" {
		t.Errorf("Days lists %+v", days)
	}
}

// The calendar lists the briefs at once, and a brief on its way is read
// from Ghost after: Today is told again once it went out.
func TestDaysAreReadFromGhostAfter(t *testing.T) {
	s, ghost := publishingWith(t)
	// Two reads of Ghost may both find the change: room for both.
	told := make(chan review.Today, 2)
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if name == string(todayEvent) {
			if today := data[0].(review.Today); today.Step == istore.StepSent {
				told <- today
			}
		}
		return true
	})
	if err := s.store.keys.Set(keys.Ghost, "ghost-key"); err != nil {
		t.Fatal(err)
	}
	ghost.going = true
	if p, err := s.Publish("", seen(t, s)); err != nil || p.Step != istore.StepSending {
		t.Fatalf("published %q, err %v", p.Step, err)
	}
	days, err := s.Days()
	if err != nil || len(days) != 1 || days[0].Step != istore.StepSending {
		t.Fatalf("Days %+v, err %v", days, err)
	}
	// Ghost sent it: the next look tells Today.
	ghost.mu.Lock()
	ghost.going = false
	ghost.mu.Unlock()
	if _, err := s.Days(); err != nil {
		t.Fatal(err)
	}
	if now := <-told; now.Link == "" {
		t.Errorf("Today was told %+v", now)
	}
	if ghost.sends != 1 {
		t.Errorf("Ghost sent %d times", ghost.sends)
	}
}

// Ghost answers a send before its email is out. Today says Sending, asks
// again by itself, and says Sent once Ghost has, with nothing pressed. An
// email Ghost stopped is said in a toast, once, and is not asked for again.
func TestASendIsFollowedUntilItsEmailIsOut(t *testing.T) {
	for name, stops := range map[string]bool{"the email goes out": false, "Ghost stops it": true} {
		t.Run(name, func(t *testing.T) {
			s, ghost := publishingWith(t)
			ghost.going, ghost.stops = true, stops
			waits, ticks := make(chan time.Duration), make(chan time.Time)
			s.again = func(d time.Duration) <-chan time.Time { waits <- d; return ticks }
			heard := make(chan string, 10)
			s.tell = emitterFunc(func(name string, data ...any) bool {
				switch today, _ := data[0].(review.Today); {
				case name == string(sendStoppedEvent):
					heard <- "stopped"
				case name == string(todayEvent) && today.Step == istore.StepSent:
					heard <- "sent"
				}
				return true
			})
			if p, err := s.Publish("", seen(t, s)); err != nil || p.Step != istore.StepSending {
				t.Fatalf("published %q, err %v", p.Step, err)
			}
			first := <-waits
			ticks <- testNow
			if second := <-waits; second != 2*first {
				t.Errorf("asked again after %s and then %s, want twice as long", first, second)
			}
			if len(heard) != 0 {
				t.Fatalf("the window heard %q while the email was on its way", <-heard)
			}
			ghost.mu.Lock()
			ghost.going = false
			ghost.mu.Unlock()
			ticks <- testNow
			want := "sent"
			if stops {
				want = "stopped"
			}
			if got := <-heard; got != want {
				t.Errorf("the window heard %q, want %q", got, want)
			}
			if ghost.sends != 1 {
				t.Errorf("Ghost sent %d times", ghost.sends)
			}
			// Asked again, as Today does when it is opened, a stopped email
			// is said by the preview and in no second toast.
			s.settle([]string{s.newest()})
			if p, err := s.Preview(); err != nil || p.Stopped != stops {
				t.Errorf("the preview says stopped %v, err %v, want %v", p.Stopped, err, stops)
			}
			if stops && len(heard) != 0 {
				t.Errorf("the window heard %q once more", <-heard)
			}
		})
	}
}

// A test is said to be on its way until Ghost has heard what became of it,
// since one that never came looked like one that did. The preview says it by
// itself then, and one refused is in a toast too, once, with why, and never
// with the address: a toast is in the log.
func TestATestIsFollowedUntilItsInboxAnswers(t *testing.T) {
	for name, c := range map[string]struct {
		became publish.Arrival
		toast  string
	}{
		"delivered": {publish.Arrival{Status: publish.ArrivalDelivered}, ""},
		"refused": {publish.Arrival{Status: publish.ArrivalRefused, Why: "550 editor@example.org: rejected"},
			"The test email was refused and never arrives. The answer was: 550 that address: rejected"},
	} {
		t.Run(name, func(t *testing.T) {
			s, ghost := publishingWith(t)
			ghost.arrival = publish.Arrival{Status: publish.ArrivalUnderway, Why: "451 try again later"}
			waits, ticks := make(chan time.Duration), make(chan time.Time)
			s.again = func(d time.Duration) <-chan time.Time { waits <- d; return ticks }
			toasts, previews := make(chan string, 10), make(chan review.Preview, 10)
			s.tell = emitterFunc(func(name string, data ...any) bool {
				switch name {
				case string(sendStoppedEvent):
					toasts <- data[0].(string)
				case string(previewEvent):
					previews <- data[0].(review.Preview)
				}
				return true
			})
			s.Previewing(true, 1)
			if _, err := s.TestEmail(); err != nil {
				t.Fatal(err)
			}
			<-waits
			ticks <- testNow
			// Asked again, so nothing was heard yet.
			<-waits
			if p, err := s.Preview(); err != nil || p.Test == nil || p.Test.Status != publish.ArrivalUnderway || len(toasts) != 0 {
				t.Fatalf("on its way the preview says %+v, %v, with %d toasts", p.Test, err, len(toasts))
			}
			ghost.mu.Lock()
			ghost.arrival = c.became
			ghost.mu.Unlock()
			ticks <- testNow
			for p := range previews {
				if p.Test != nil && p.Test.Status == c.became.Status {
					break
				}
			}
			// The check of the links tells the preview too, so this one may
			// come before the toast.
			if c.toast == "" {
				if len(toasts) != 0 {
					t.Errorf("a toast says %q, want none", <-toasts)
				}
			} else if got := <-toasts; got != c.toast {
				t.Errorf("the toast says %q, want %q", got, c.toast)
			}
		})
	}
}

// Nothing heard in over an hour is said, with the last answer there was,
// and the test sent after one is followed in its place.
func TestATestNothingIsHeardOfSaysSo(t *testing.T) {
	s, ghost := publishingWith(t)
	ghost.arrival = publish.Arrival{Status: publish.ArrivalUnderway, Why: "451 try again later"}
	asked := 0
	s.again = func(time.Duration) <-chan time.Time {
		asked++
		tick := make(chan time.Time, 1)
		tick <- testNow
		return tick
	}
	toasts := make(chan string, 10)
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if name == string(sendStoppedEvent) {
			toasts <- data[0].(string)
		}
		return true
	})
	s.tested.begin("test 1", s.newest(), "editor@example.org", testNow)
	s.followTest(publish.SentTest{ID: "test 0", To: "editor@example.org"}, s.newest())
	if asked != 1 || len(toasts) != 0 {
		t.Errorf("the test before was asked of %d times, with %d toasts", asked, len(toasts))
	}
	s.followTest(publish.SentTest{ID: "test 1", To: "editor@example.org"}, s.newest())
	if got := <-toasts; got != "Ghost has not heard in over an hour whether the test email arrived. The last answer of the inbox was: 451 try again later" || len(toasts) != 0 {
		t.Errorf("the toast says %q, and %d more", got, len(toasts))
	}
	stands := func(what, want string) {
		t.Helper()
		if p, err := s.Preview(); err != nil || p.Test == nil || p.Test.Status != want {
			t.Errorf("%s the preview says %+v, %v, want %q", what, p.Test, err, want)
		}
	}
	stands("with nothing heard", publish.ArrivalUnheard)

	// Ghost out of reach the whole time is not Ghost having heard nothing.
	ghost.unread = errors.New("no network")
	s.tested.begin("test 2", s.newest(), "editor@example.org", testNow)
	s.followTest(publish.SentTest{ID: "test 2", To: "editor@example.org"}, s.newest())
	if got := <-toasts; got != "Ghost could not be asked in over an hour whether the test email arrived." {
		t.Errorf("out of reach the toast says %q", got)
	}
	stands("out of reach", publish.ArrivalUnheard)

	// One removed in Ghost is not on its way any more, and no failure.
	ghost.unread = publish.ErrGone
	s.tested.begin("test 3", s.newest(), "editor@example.org", testNow)
	s.followTest(publish.SentTest{ID: "test 3", To: "editor@example.org"}, s.newest())
	stands("once removed", publish.ArrivalUnheard)

	// A fault ends the following and not the app.
	ghost.faulty = true
	s.tested.begin("test 4", s.newest(), "editor@example.org", testNow)
	s.followTest(publish.SentTest{ID: "test 4", To: "editor@example.org"}, s.newest())
	if len(toasts) != 0 {
		t.Errorf("a test removed or a fault says %q", <-toasts)
	}
}

// Ghost down for a moment is said in one toast while Publish tries again by
// itself, and the brief goes out once with nothing pressed.
func TestPublishTriesAgainWhileGhostIsDown(t *testing.T) {
	s, ghost := publishingWith(t)
	ghost.away = 2
	s.again = atOnce
	toasts := make(chan string, 10)
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if name == string(sendNewsEvent) {
			toasts <- data[0].(string)
		}
		return true
	})
	p, err := s.Publish("", seen(t, s))
	if err != nil || p.Step != istore.StepSent || ghost.sends != 1 {
		t.Fatalf("the brief is %q, err %v, sent %d times", p.Step, err, ghost.sends)
	}
	if len(toasts) != 1 {
		t.Fatalf("%d toasts, want one", len(toasts))
	}
	if got := <-toasts; !strings.Contains(got, "tries again by itself") {
		t.Errorf("the toast says %q", got)
	}
}

// atOnce is a wait that is over as it begins.
func atOnce(time.Duration) <-chan time.Time {
	over := make(chan time.Time)
	close(over)
	return over
}

// A send Ghost gave no answer to, for as long as Publish tries, is followed
// all the same: a toast says what became of it once Ghost is back, whether
// it took the brief or never got it, and the window is told.
func TestASendWithNoAnswerIsFollowed(t *testing.T) {
	for name, tt := range map[string]struct {
		takes bool
		event string
		toast string
		step  string
	}{
		"Ghost never got it": {false, string(sendStoppedEvent), "nobody got an email", istore.StepDraft},
		"Ghost took it":      {true, string(sendNewsEvent), "did take the brief after all", istore.StepSent},
	} {
		t.Run(name, func(t *testing.T) {
			s, ghost := publishingWith(t)
			ghost.away, ghost.takes = 1000, tt.takes
			toasts := make(chan string, 10)
			told := make(chan string, 10)
			ticks := make(chan time.Time)
			tries := 0
			s.again = func(d time.Duration) <-chan time.Time {
				// The waits of Publish itself are over at once, and those of
				// following it when the test says so.
				if tries++; tries <= 6 {
					return atOnce(d)
				}
				return ticks
			}
			inner := s.tell
			s.tell = emitterFunc(func(name string, data ...any) bool {
				switch name {
				case string(sendStoppedEvent), string(sendNewsEvent):
					toasts <- name + ": " + data[0].(string)
				case string(todayEvent):
					if today := data[0].(review.Today); today.Step != istore.StepSending {
						told <- today.Step
					}
				}
				return inner.Emit(name, data...)
			})
			saw := seen(t, s)
			for len(told) > 0 {
				<-told
			}
			if _, err := s.Publish("", saw); !errors.Is(err, publish.ErrAway) || !strings.Contains(err.Error(), "not known yet") {
				t.Fatalf("Publish answered %v", err)
			}
			<-toasts
			// Two minutes on, the send can land no more, and Ghost is back.
			if err := s.store.data.UpdateBrief(s.newest(), func(b *istore.Brief) error {
				b.Asked = b.Asked.Add(-2 * time.Minute)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			ghost.mu.Lock()
			ghost.away = 0
			ghost.mu.Unlock()
			ticks <- testNow
			if got := <-toasts; !strings.HasPrefix(got, tt.event+": ") || !strings.Contains(got, tt.toast) {
				t.Errorf("the toast says %q, want %q on %s", got, tt.toast, tt.event)
			}
			if step := <-told; step != tt.step {
				t.Errorf("the window was told %q, want %q", step, tt.step)
			}
			if tt.takes {
				if ghost.sends != 1 {
					t.Errorf("Ghost sent %d times", ghost.sends)
				}
				return
			}
			if p, err := s.Publish("", seen(t, s)); err != nil || p.Step != istore.StepSent || ghost.sends != 1 {
				t.Errorf("pressed again the brief is %q, err %v, sent %d times", p.Step, err, ghost.sends)
			}
		})
	}
}

// A send Ghost refused leaves the brief as it was, and Publish then sends
// it, once.
func TestAPublishGhostRefusedCanBeDoneAgain(t *testing.T) {
	s, ghost := publishingWith(t)
	ghost.refuse = errors.New("Ghost is down")
	if _, err := s.Publish("", seen(t, s)); err == nil {
		t.Fatal("a refused send said nothing")
	}
	today, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	if today.Step == istore.StepSent || today.Link != "" {
		t.Errorf("after a refused send Today says %q at %q", today.Step, today.Link)
	}
	if _, err := s.Publish("", seen(t, s)); err != nil {
		t.Fatal(err)
	}
	if ghost.sends != 1 {
		t.Errorf("Ghost sent %d times", ghost.sends)
	}
}

// A brief scheduled for later says so, and goes nowhere twice either.
// It is scheduled as the box does it, at the send time the preview
// gives with the version of that email: three hours from the clock
// crossed midnight after 21:00 and dated the email a day the preview
// never showed.
func TestABriefIsScheduled(t *testing.T) {
	s, ghost := publishingWith(t)
	looked, err := s.Preview()
	if err != nil {
		t.Fatal(err)
	}
	at := looked.SendAt.UTC().Format(time.RFC3339)
	p, err := s.Publish(at, looked.Version)
	if err != nil {
		t.Fatal(err)
	}
	if p.Step != istore.StepScheduled {
		t.Errorf("a scheduled brief says %q", p.Step)
	}
	if _, err := s.Publish("", seen(t, s)); !errors.Is(err, publish.ErrOut) {
		t.Errorf("Publish of a scheduled brief answered %v", err)
	}
	if _, err := s.Publish("tomorrow", seen(t, s)); err == nil {
		t.Error("a time that is no time was taken")
	}
	if ghost.sends != 1 {
		t.Errorf("Ghost sent %d times", ghost.sends)
	}
}

// The preview's checks run on the brief and tell the window what they
// found: a link that does not answer is said on its story.
func TestThePreviewsChecksTellTheWindow(t *testing.T) {
	s, _ := publishingWith(t)
	told := make(chan review.Preview, 16)
	inner := s.tell
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if name == string(previewEvent) {
			told <- data[0].(review.Preview)
		}
		return inner.Emit(name, data...)
	})
	s.getLink = func(context.Context, string) error { return errors.New("it answers 404 Not Found") }
	p, err := s.Preview()
	if err != nil {
		t.Fatal(err)
	}
	if p.HTML == "" || p.Stories == 0 {
		t.Fatalf("the preview is %+v", p)
	}
	for p := range told {
		for _, f := range p.Findings {
			if f.Kind == "links" && !f.Waiting {
				return
			}
		}
	}
}

// substackFeed stands in for the publication's feed: the post it shows,
// once sent.
type substackFeed struct {
	mu          sync.Mutex
	title, link string
	at          time.Time
}

func (f *substackFeed) Find(_ context.Context, subject string, since time.Time) (string, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == "" || !publish.SameTitle(f.title, subject) || f.at.Before(since) {
		return "", time.Time{}, nil
	}
	return f.link, f.at, nil
}

// With Substack switched on and Ghost off in Settings, the brief is handed
// over: the subject on the clipboard, then the email as HTML with its
// text beside it, and Mark sent asks first while the feed does not show
// the post, then marks it sent with its page once it does. Nothing goes
// through Ghost, which refuses a test or a send while it is off.
func TestABriefIsHandedToSubstack(t *testing.T) {
	s, ghost := publishingWith(t)
	if err := s.store.data.Update(func(d *istore.Data) error {
		return substackOnly(d)
	}); err != nil {
		t.Fatal(err)
	}
	var clip, rich, plain string
	s.clipboard = func(text string) bool { clip = text; return true }
	s.richClipboard = func(html, text string) bool { rich, plain = html, text; return true }
	feed := &substackFeed{}
	s.substackFeed = feed
	if _, err := s.TestEmail(); !errors.Is(err, errGhostOff) {
		t.Errorf("a test email with Ghost off answered %v", err)
	}
	if _, err := s.Publish("", seen(t, s)); !errors.Is(err, errGhostOff) {
		t.Errorf("Publish through Ghost with Ghost off answered %v", err)
	}

	p, err := s.CopySubject(s.newest())
	if err != nil {
		t.Fatal(err)
	}
	if !p.Places.Substack || p.Places.Ghost || p.Step == istore.StepEmailCopied || clip != p.TitleNow {
		t.Errorf("after Copy subject: places %+v, step %q, clipboard %q, want %q", p.Places, p.Step, clip, p.TitleNow)
	}
	p, err = s.CopyEmail(s.newest())
	if err != nil {
		t.Fatal(err)
	}
	if p.Step != istore.StepEmailCopied || rich != p.HTML || plain == "" {
		t.Errorf("after Copy email: step %q, the clipboard holds the email %v, text %v", p.Step, rich == p.HTML, plain != "")
	}
	m, err := s.MarkSent(false)
	if err != nil {
		t.Fatal(err)
	}
	if m.Missing == "" || m.Preview.Step != istore.StepEmailCopied {
		t.Errorf("a post the feed does not show was marked: %+v", m)
	}
	// Sent from Substack and Mark sent forgotten: the next collection
	// finds it on the feed and marks it sent before it adds a story.
	feed.mu.Lock()
	feed.title, feed.link, feed.at = p.Title, "https://theethertimes.substack.com/p/one", testNow
	feed.mu.Unlock()
	s.sentFromSubstack(context.Background())
	p, err = s.Preview()
	if err != nil {
		t.Fatal(err)
	}
	if p.Step != istore.StepSent || p.Link != "https://theethertimes.substack.com/p/one" {
		t.Errorf("found sent before a collection: %q %q", p.Step, p.Link)
	}
	if m, err := s.MarkSent(false); !errors.Is(err, publish.ErrOut) {
		t.Errorf("Mark sent of a brief marked sent answered %+v, %v", m, err)
	}
	rich = ""
	if p, err := s.CopyEmail(s.newest()); err != nil || p.Step != istore.StepSent || rich != p.HTML {
		t.Errorf("Copy email after the brief went left it at %q, %v, the clipboard holds the email %v", p.Step, err, rich == p.HTML)
	}
	if ghost.sends != 0 || len(ghost.posts) != 0 {
		t.Errorf("Ghost was asked for %d posts and %d sends", len(ghost.posts), ghost.sends)
	}
}

// With Substack off the subject and the email are copied all the same, as
// Tim asked on 28 December 2026, and the brief stays as it was: Ghost
// sends it after, once, and it is still copied then.
func TestTheBriefIsCopiedWithSubstackOff(t *testing.T) {
	s, ghost := publishingWith(t)
	var clip, rich, plain string
	s.clipboard = func(text string) bool { clip = text; return true }
	s.richClipboard = func(html, text string) bool { rich, plain = html, text; return true }
	id := s.newest()
	copies := func(step string) {
		t.Helper()
		clip, rich, plain = "", "", ""
		if _, err := s.CopySubject(id); err != nil {
			t.Fatal(err)
		}
		p, err := s.CopyEmail(id)
		if err != nil {
			t.Fatal(err)
		}
		if p.Brief != id || p.Step != step || clip == "" || clip != p.Title || rich == "" || rich != p.HTML || plain == "" {
			t.Errorf("copied at %q, the brief is at %q, the clipboard holds %q, the email %v, text %v", step, p.Step, clip, rich == p.HTML, plain != "")
		}
	}
	was, _ := s.store.data.Brief(id)
	copies(was.Step)
	if _, err := s.Publish("", seen(t, s)); err != nil {
		t.Fatal(err)
	}
	now, _ := s.store.data.Brief(id)
	if ghost.sends != 1 || !now.Out() {
		t.Fatalf("after a copy Ghost sent the brief %d times, and it is at %q", ghost.sends, now.Step)
	}
	copies(now.Step)

	// With the next brief on Today and Substack on, a copy that names the
	// one before is still of that one, and hands neither over.
	next, opened, err := s.store.data.BriefToCollect(now.Day().Add(36 * time.Hour))
	if err != nil || !opened || s.newest() != next.ID {
		t.Fatalf("the next day opened no brief: %v", err)
	}
	if err := s.store.data.Update(substackOnly); err != nil {
		t.Fatal(err)
	}
	copies(now.Step)
	if n, _ := s.store.data.Brief(next.ID); n.Step != next.Step {
		t.Errorf("a copy of the brief before moved the next one to %q", n.Step)
	}
}

// A brief copied for Substack whose day went by before it was marked
// sent stays behind with its stories, and is still marked sent: by the
// next collection's look at the feed, or by Mark sent with it shown on
// Today, report of 18 December 2026.
func TestABriefCopiedForSubstackIsMarkedSentAfterItsDay(t *testing.T) {
	for _, by := range []string{"collect", "mark sent"} {
		t.Run(by, func(t *testing.T) {
			s, ghost := publishingWith(t)
			if err := s.store.data.Update(func(d *istore.Data) error {
				return substackOnly(d)
			}); err != nil {
				t.Fatal(err)
			}
			s.clipboard = func(string) bool { return true }
			s.richClipboard = func(string, string) bool { return true }
			feed := &substackFeed{}
			s.substackFeed = feed
			if _, err := s.CopySubject(s.newest()); err != nil {
				t.Fatal(err)
			}
			p, err := s.CopyEmail(s.newest())
			if err != nil {
				t.Fatal(err)
			}
			copied := p.Brief
			// The next day's Collect: the feed does not show it yet.
			s.sentFromSubstack(context.Background())
			b, _ := s.store.data.Brief(copied)
			next, opened, err := s.store.data.BriefToCollect(b.Day().Add(36 * time.Hour))
			if err != nil || !opened {
				t.Fatalf("the next day opened no brief: %v", err)
			}
			for _, st := range next.Stories {
				if slices.Contains(b.Order, st.ID) {
					t.Errorf("story %s of the copied brief came into the next as unsent", st.ID)
				}
			}
			feed.mu.Lock()
			feed.title, feed.link, feed.at = p.Title, "https://theethertimes.substack.com/p/one", testNow
			feed.mu.Unlock()
			if by == "collect" {
				s.sentFromSubstack(context.Background())
			} else {
				if _, err := s.ShowBrief(copied); err != nil {
					t.Fatal(err)
				}
				if _, err := s.MarkSent(false); err != nil {
					t.Fatal(err)
				}
			}
			b, _ = s.store.data.Brief(copied)
			if b.Step != istore.StepSent || b.Link != "https://theethertimes.substack.com/p/one" {
				t.Errorf("the brief left behind is %q with %q, want sent with its page", b.Step, b.Link)
			}
			if n, _ := s.store.data.Brief(next.ID); n.Out() {
				t.Error("the next brief was marked sent")
			}
			if ghost.sends != 0 {
				t.Errorf("Ghost was asked for %d sends", ghost.sends)
			}
		})
	}
}

// With Ghost and Substack both on, a brief sent on Substack first and found
// there by the look before a Collect is still Ghost's to send, issue 496.
func TestGhostStillSendsABriefFoundOnSubstack(t *testing.T) {
	s, ghost := publishingWith(t)
	if err := s.store.data.Update(func(d *istore.Data) error {
		if err := substackOnly(d); err != nil {
			return err
		}
		return d.SetSetting(istore.PublishGhost, []byte("true"), testNow)
	}); err != nil {
		t.Fatal(err)
	}
	s.richClipboard = func(string, string) bool { return true }
	p, err := s.CopyEmail(s.newest())
	if err != nil {
		t.Fatal(err)
	}
	const page = "https://theethertimes.substack.com/p/one"
	s.substackFeed = &substackFeed{title: p.Title, link: page, at: testNow}
	s.sentFromSubstack(context.Background())
	if p, err = s.Preview(); err != nil || p.Step != istore.StepEmailCopied || p.Substack != page {
		t.Fatalf("found on Substack, the brief is at %q with %q, %v", p.Step, p.Substack, err)
	}
	if err := s.OpenBriefLink(p.Brief, false); err == nil {
		t.Error("a page of Ghost's opens before Ghost sent the brief")
	}
	if p, err = s.Publish("", p.VersionNow); err != nil {
		t.Fatal(err)
	}
	if ghost.sends != 1 || p.Substack != page {
		t.Errorf("Ghost sent the brief %d times, and its page on Substack is %q", ghost.sends, p.Substack)
	}
}

// substackOnly switches Substack on and Ghost off, at the publication's
// address.
func substackOnly(d *istore.Data) error {
	for key, value := range map[string]string{istore.PublishSubstack: "true", istore.PublishGhost: "false", istore.SubstackAddress: `"theethertimes.substack.com"`} {
		if err := d.SetSetting(key, []byte(value), testNow); err != nil {
			return err
		}
	}
	return nil
}

// Drafts the fact check did not answer for do not look like checked ones:
// the story's research log says so under the drafts of the run, for
// research and for Write alike, and that a later Write's were checked,
// issue 597.
func TestTheResearchLogSaysTheDraftsWereNotChecked(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	before := mustToday(t, s)
	id := before.LeftOut[0].ID
	var answers atomic.Bool
	good := checksWords("nothing says this", nil)
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if a.Choices != nil && !answers.Load() {
			return "", errors.New("the language model gave no answer")
		}
		return good(ctx, a)
	}
	says := func() []string {
		t.Helper()
		st, err := s.Story(id)
		if err != nil || st.Research == nil {
			t.Fatalf("no research on the story: %v", err)
		}
		run := st.Research.Runs[0]
		var out []string
		for _, step := range run.Steps {
			if step.What == istore.StepCheck {
				out = append(out, fmt.Sprintf("failed %v found %v over the drafts %v", step.Failed, step.Found, step.At.After(run.Drafted)))
			}
		}
		return out
	}
	if _, err := s.Research(id); err != nil {
		t.Fatal(err)
	}
	if got := says(); !slices.Equal(got, []string{"failed true found false over the drafts false"}) {
		t.Errorf("after research the log says %q", got)
	}
	answers.Store(true)
	if _, err := s.Redraft(id, ""); err != nil {
		t.Fatal(err)
	}
	if got := says(); len(got) != 2 || !strings.HasPrefix(got[0], "failed false found true") {
		t.Errorf("after a Write whose drafts were checked the log says %q", got)
	}
}
