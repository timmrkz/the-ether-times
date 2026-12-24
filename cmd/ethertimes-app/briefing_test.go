package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/keys"
	"ethertimes/internal/publish"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
)

// fakeKit stands in for Kit in the app's tests and the walks' bridge: the
// posts it holds, what it sent and every test, in memory.
type fakeKit struct {
	mu    sync.Mutex
	posts map[string]*fakePost
	sends int
	tests []string
	// refuse, when set, is what the next Send answers.
	refuse error
	// going keeps a send on its way: Read says it is scheduled for now
	// until going is false.
	going bool
}

type fakePost struct {
	post   publish.Post
	status string
	at     time.Time
}

func (k *fakeKit) Create(_ context.Context, p publish.Post) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.posts == nil {
		k.posts = map[string]*fakePost{}
	}
	id := fmt.Sprint(len(k.posts) + 1)
	k.posts[id] = &fakePost{post: p, status: publish.StatusDraft}
	return id, nil
}

func (k *fakeKit) Update(_ context.Context, id string, p publish.Post) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	post, ok := k.posts[id]
	if !ok {
		return errors.New("no such post")
	}
	post.post = p
	return nil
}

func (k *fakeKit) Find(_ context.Context, marker string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for id, p := range k.posts {
		if p.post.Marker == marker && p.status == publish.StatusDraft {
			return id, nil
		}
	}
	return "", nil
}

func (k *fakeKit) Read(_ context.Context, id string) (publish.State, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	p, ok := k.posts[id]
	if !ok {
		return publish.State{}, errors.New("no such post")
	}
	if p.status == publish.StatusScheduled && !k.going && !p.at.After(testNow.Add(time.Minute)) {
		p.status = publish.StatusCompleted
	}
	st := publish.State{Status: p.status, SendAt: p.at}
	if p.status != publish.StatusDraft {
		st.Link = "https://example.kit.com/posts/" + id
	}
	return st, nil
}

func (k *fakeKit) Send(_ context.Context, id string, _ publish.Post, at time.Time) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.refuse; err != nil {
		k.refuse = nil
		return err
	}
	p, ok := k.posts[id]
	if !ok {
		return errors.New("no such post")
	}
	k.sends++
	// Kit schedules a send for now too, and has sent it once the brief
	// is read again.
	p.status, p.at = publish.StatusScheduled, at
	return nil
}

func (k *fakeKit) Test(_ context.Context, p publish.Post) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.tests = append(k.tests, p.Subject)
	return nil
}

// publishingWith is the app after a collection, its brief drafted, with
// Kit stood in for and every link answering.
func publishingWith(t *testing.T) (*EtherTimes, *fakeKit) {
	t.Helper()
	s, idle, _ := todayWith(t)
	kit := &fakeKit{}
	s.service = kit
	s.getLink = func(context.Context, string) error { return nil }
	collected(t, s, idle)
	return s, kit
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
	s, kit := publishingWith(t)
	saw := seen(t, s)
	if err := s.Retitle(s.newest(), "Another title"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish("", saw); !errors.Is(err, publish.ErrChanged) {
		t.Fatalf("a changed brief answered %v", err)
	}
	if kit.sends != 0 {
		t.Fatalf("Kit was asked to send %d times", kit.sends)
	}
	if _, err := s.Publish("", ""); err == nil {
		t.Fatal("a publish naming no version was taken")
	}
	p, err := s.Publish("", seen(t, s))
	if err != nil {
		t.Fatal(err)
	}
	if kit.sends != 1 || p.Title != "Another title" {
		t.Errorf("sent %d times, as %q", kit.sends, p.Title)
	}
}

// The test email goes to the test tag alone, and Publish sends the brief
// once: a second press, and a press after the app was opened again, are
// refused and send nothing. Today then shows it with its link.
func TestABriefIsPublishedOnce(t *testing.T) {
	s, kit := publishingWith(t)
	if _, err := s.TestEmail(); err != nil {
		t.Fatal(err)
	}
	if len(kit.tests) != 1 || kit.sends != 0 {
		t.Fatalf("the test email made %d tests and %d sends", len(kit.tests), kit.sends)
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
	// A test of the sent brief goes to the test tag as it went, as often
	// as Tim likes, and to no subscriber.
	for range 2 {
		if _, err := s.TestEmail(); err != nil {
			t.Fatalf("a test of the sent brief answered %v", err)
		}
	}
	if len(kit.tests) != 3 || kit.tests[2] != "Test: "+p.Title || kit.sends != 1 {
		t.Errorf("tests %q and %d sends, want two more tests of %q and one send", kit.tests, kit.sends, p.Title)
	}
	// The app opened again: a new publisher reads what the brief says.
	s.publishOnce, s.publishing = sync.Once{}, nil
	if _, err := s.Publish("", seen(t, s)); !errors.Is(err, publish.ErrOut) {
		t.Errorf("Publish after a restart answered %v", err)
	}
	if kit.sends != 1 {
		t.Errorf("Kit was asked to send %d times", kit.sends)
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
// from Kit after: Today is told again once it went out.
func TestDaysAreReadFromKitAfter(t *testing.T) {
	s, kit := publishingWith(t)
	// Two reads of Kit may both find the change: room for both.
	told := make(chan review.Today, 2)
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if name == string(todayEvent) {
			if today := data[0].(review.Today); today.Step == istore.StepSent {
				told <- today
			}
		}
		return true
	})
	if err := s.store.keys.Set(keys.Kit, "kit-key"); err != nil {
		t.Fatal(err)
	}
	kit.going = true
	if p, err := s.Publish("", seen(t, s)); err != nil || p.Step != istore.StepSending {
		t.Fatalf("published %q, err %v", p.Step, err)
	}
	days, err := s.Days()
	if err != nil || len(days) != 1 || days[0].Step != istore.StepSending {
		t.Fatalf("Days %+v, err %v", days, err)
	}
	// Kit sent it: the next look tells Today.
	kit.mu.Lock()
	kit.going = false
	kit.mu.Unlock()
	if _, err := s.Days(); err != nil {
		t.Fatal(err)
	}
	if now := <-told; now.Link == "" {
		t.Errorf("Today was told %+v", now)
	}
	if kit.sends != 1 {
		t.Errorf("Kit sent %d times", kit.sends)
	}
}

// A send Kit refused leaves the brief as it was, and Publish then sends
// it, once.
func TestAPublishKitRefusedCanBeDoneAgain(t *testing.T) {
	s, kit := publishingWith(t)
	kit.refuse = errors.New("Kit is down")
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
	if kit.sends != 1 {
		t.Errorf("Kit sent %d times", kit.sends)
	}
}

// A brief scheduled for later says so, and goes nowhere twice either.
// It is scheduled as the box does it, at the send time the preview
// gives with the version of that email: three hours from the clock
// crossed midnight after 21:00 and dated the email a day the preview
// never showed.
func TestABriefIsScheduled(t *testing.T) {
	s, kit := publishingWith(t)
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
	if kit.sends != 1 {
		t.Errorf("Kit sent %d times", kit.sends)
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

// With Substack switched on and Kit off in Settings, the brief is handed
// over: the subject on the clipboard, then the email as HTML with its
// text beside it, and Mark sent asks first while the feed does not show
// the post, then marks it sent with its page once it does. Nothing goes
// through Kit, which refuses a test or a send while it is off.
func TestABriefIsHandedToSubstack(t *testing.T) {
	s, kit := publishingWith(t)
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
	if _, err := s.TestEmail(); !errors.Is(err, errKitOff) {
		t.Errorf("a test email with Kit off answered %v", err)
	}
	if _, err := s.Publish("", seen(t, s)); !errors.Is(err, errKitOff) {
		t.Errorf("Publish through Kit with Kit off answered %v", err)
	}

	p, err := s.CopySubject()
	if err != nil {
		t.Fatal(err)
	}
	if !p.Places.Substack || p.Places.Kit || p.Step == istore.StepEmailCopied || clip != p.TitleNow {
		t.Errorf("after Copy subject: places %+v, step %q, clipboard %q, want %q", p.Places, p.Step, clip, p.TitleNow)
	}
	p, err = s.CopyEmail()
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
	if _, err := s.CopyEmail(); !errors.Is(err, publish.ErrOut) {
		t.Errorf("Copy email after the brief went answered %v", err)
	}
	if kit.sends != 0 || len(kit.posts) != 0 {
		t.Errorf("Kit was asked for %d posts and %d sends", len(kit.posts), kit.sends)
	}
}

// A brief copied for Substack whose day went by before it was marked
// sent stays behind with its stories, and is still marked sent: by the
// next collection's look at the feed, or by Mark sent with it shown on
// Today, report of 18 December 2026.
func TestABriefCopiedForSubstackIsMarkedSentAfterItsDay(t *testing.T) {
	for _, by := range []string{"collect", "mark sent"} {
		t.Run(by, func(t *testing.T) {
			s, kit := publishingWith(t)
			if err := s.store.data.Update(func(d *istore.Data) error {
				return substackOnly(d)
			}); err != nil {
				t.Fatal(err)
			}
			s.clipboard = func(string) bool { return true }
			s.richClipboard = func(string, string) bool { return true }
			feed := &substackFeed{}
			s.substackFeed = feed
			if _, err := s.CopySubject(); err != nil {
				t.Fatal(err)
			}
			p, err := s.CopyEmail()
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
			if kit.sends != 0 {
				t.Errorf("Kit was asked for %d sends", kit.sends)
			}
		})
	}
}

// With Kit and Substack both on, a brief sent on Substack first and found
// there by the look before a Collect is still Kit's to send, issue 496.
func TestKitStillSendsABriefFoundOnSubstack(t *testing.T) {
	s, kit := publishingWith(t)
	if err := s.store.data.Update(func(d *istore.Data) error {
		if err := substackOnly(d); err != nil {
			return err
		}
		return d.SetSetting(istore.PublishKit, []byte("true"), testNow)
	}); err != nil {
		t.Fatal(err)
	}
	s.richClipboard = func(string, string) bool { return true }
	p, err := s.CopyEmail()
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
		t.Error("a page of Kit's opens before Kit sent the brief")
	}
	if p, err = s.Publish("", p.VersionNow); err != nil {
		t.Fatal(err)
	}
	if kit.sends != 1 || p.Substack != page {
		t.Errorf("Kit sent the brief %d times, and its page on Substack is %q", kit.sends, p.Substack)
	}
}

// substackOnly switches Substack on and Kit off, at the publication's
// address.
func substackOnly(d *istore.Data) error {
	for key, value := range map[string]string{istore.PublishSubstack: "true", istore.PublishKit: "false", istore.SubstackAddress: `"theethertimes.substack.com"`} {
		if err := d.SetSetting(key, []byte(value), testNow); err != nil {
			return err
		}
	}
	return nil
}
