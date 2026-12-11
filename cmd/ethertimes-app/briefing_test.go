package main

import (
	"context"
	"errors"
	"fmt"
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
	if p.status == publish.StatusScheduled && !k.going && !p.at.After(time.Now().Add(time.Minute)) {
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
	s.Collect()
	if end := ended(t, s, idle); end.Last == nil || end.Last.Error != "" {
		t.Fatalf("ended %+v", end.Last)
	}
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
	if err := s.Retitle("Another title"); err != nil {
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
// refused and send nothing. The Briefs page then lists it with its link.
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
	if err := s.Note(one, "after the send"); !errors.Is(err, publish.ErrOut) {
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
	past, err := s.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	if len(past) != 1 || past[0].Link == "" || len(past[0].Headlines) == 0 {
		t.Errorf("Briefs lists %+v", past)
	}
}

// The Briefs page lists the briefs at once, and a brief on its way is read
// from Kit after: the page is told the list again once it went out.
func TestBriefsAreReadFromKitAfter(t *testing.T) {
	s, kit := publishingWith(t)
	// Two reads of Kit may both find the change: room for both.
	told := make(chan []review.Past, 2)
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if name == string(briefsEvent) {
			told <- data[0].([]review.Past)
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
	past, err := s.Briefs()
	if err != nil || len(past) != 1 || past[0].Step != istore.StepSending {
		t.Fatalf("Briefs %+v, err %v", past, err)
	}
	// Kit sent it: the next look tells the page.
	kit.mu.Lock()
	kit.going = false
	kit.mu.Unlock()
	if _, err := s.Briefs(); err != nil {
		t.Fatal(err)
	}
	if now := <-told; len(now) != 1 || now[0].Step != istore.StepSent || now[0].Link == "" {
		t.Errorf("the page was told %+v", now)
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
