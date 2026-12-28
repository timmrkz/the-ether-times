package publish

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/brief"
	"ethertimes/internal/store"
)

// oneGhost stands in for the newsletter service: one draft, and the post
// that was sent.
type oneGhost struct {
	post  Post
	sent  *Post
	at    time.Time
	tests []Post
}

func (k *oneGhost) Create(_ context.Context, p Post) (string, error) { k.post = p; return "1", nil }
func (k *oneGhost) Update(_ context.Context, _ string, p Post) error { k.post = p; return nil }
func (k *oneGhost) Find(context.Context, string) (string, error)     { return "", nil }
func (k *oneGhost) Read(context.Context, string) (State, error) {
	if k.sent != nil {
		return State{Status: StatusCompleted, SendAt: k.at, Link: "https://example.org/1"}, nil
	}
	return State{Status: StatusDraft}, nil
}

func (k *oneGhost) Send(_ context.Context, _ string, p Post, at time.Time) error {
	k.sent, k.at = &p, at
	return nil
}
func (k *oneGhost) Test(_ context.Context, p Post) (SentTest, error) {
	k.tests = append(k.tests, p)
	return SentTest{}, nil
}
func (k *oneGhost) Tested(context.Context, string) (Arrival, error) { return Arrival{}, nil }

// pastSendTime is a brief in a store whose clock stands on Wednesday 9
// December 2026 at 17:00 in Berlin, its collection ended after the send
// time, so by Settings it goes out the next day.
func pastSendTime(t *testing.T) (*store.Store, store.Brief, time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 9, 17, 0, 0, 0, store.Berlin)
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Window.To = now.Add(-5 * time.Minute)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b, err = st.Brief(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	return st, b, now
}

// A test is the very email Send now sends, dated today, never the send
// day by Settings, and once the brief went out it is the email as it
// went, also for a brief sent before the email was kept with it. Only
// the service marks it as a test. Tim's test read 14 December on the
// 11th, 11 December 2026.
func TestATestIsTheEmailSendNowSends(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	today, _, err := PostAt(st, &b, now)
	if err != nil {
		t.Fatal(err)
	}
	ghost := &oneGhost{}
	p := &Publisher{Store: st, Service: ghost}
	ctx := context.Background()
	if _, err := p.Test(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(today)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Test(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	// A brief sent before the app kept the email it sent.
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { b.Sent = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Test(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if len(ghost.tests) != 3 {
		t.Fatalf("%d tests went, want 3", len(ghost.tests))
	}
	for i, got := range ghost.tests {
		if got.Subject != ghost.sent.Subject || got.HTML != ghost.sent.HTML {
			t.Errorf("test %d is %q, want the email sent now, %q, with its HTML", i+1, got.Subject, ghost.sent.Subject)
		}
	}
}

// A brief whose last collection ran past the send time goes out on the
// next day by Settings, and is dated so. Sent now, it goes out today
// and says today in its subject, and only the email dated today is
// what Send now holds to.
func TestABriefSentNowIsDatedToday(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	later, _, err := PostOf(st, &b)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(later.Subject, "10 December") {
		t.Fatalf("by Settings the brief says %q, %q, want 10 December", later.Subject, later.HTML)
	}
	today, _, err := PostAt(st, &b, now)
	if err != nil {
		t.Fatal(err)
	}

	ghost := &oneGhost{}
	p := &Publisher{Store: st, Service: ghost}
	if _, err := p.Send(context.Background(), b.ID, time.Time{}, Version(later)); err != ErrChanged {
		t.Fatalf("Send now of the email dated tomorrow answered %v, want ErrChanged", err)
	}
	if ghost.sent != nil {
		t.Fatal("an email dated tomorrow was sent now")
	}
	if _, err := p.Send(context.Background(), b.ID, time.Time{}, Version(today)); err != nil {
		t.Fatal(err)
	}
	if ghost.sent == nil || !strings.Contains(ghost.sent.Subject, "9 December") {
		t.Fatalf("sent now %+v, want 9 December", ghost.sent)
	}
	if strings.Contains(ghost.sent.Subject, "10 December") || !ghost.at.Equal(now) {
		t.Errorf("sent at %v with %q", ghost.at, ghost.sent.HTML)
	}
	// The brief keeps the email as it went, so Today shows it as sent.
	if b, _ = st.Brief(b.ID); b.Sent == nil || b.Sent.Subject != ghost.sent.Subject || b.Sent.HTML != ghost.sent.HTML {
		t.Errorf("the brief kept %+v of what went out", b.Sent)
	}
}

// lateGhost is oneGhost down for the first call that makes a draft.
type lateGhost struct {
	oneGhost
	asked bool
}

func (k *lateGhost) Create(ctx context.Context, p Post) (string, error) {
	if !k.asked {
		k.asked = true
		return "", Away(errors.New("503"))
	}
	return k.oneGhost.Create(ctx, p)
}

// Publish pressed just before midnight and tried again after it sends the
// email the user agreed to, dated the day it was pressed.
func TestASendTriedAgainPastMidnightKeepsItsDay(t *testing.T) {
	t.Parallel()
	clock := time.Date(2026, 12, 9, 23, 59, 59, 0, store.Berlin)
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return clock })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.OpenBrief(clock)
	if err != nil {
		t.Fatal(err)
	}
	post, _, err := PostAt(st, &b, clock)
	if err != nil {
		t.Fatal(err)
	}
	ghost := &lateGhost{}
	p := &Publisher{Store: st, Service: ghost, After: func(d time.Duration) <-chan time.Time {
		clock = clock.Add(d)
		over := make(chan time.Time)
		close(over)
		return over
	}}
	if _, err := p.Send(t.Context(), b.ID, time.Time{}, Version(post)); err != nil || ghost.sent == nil {
		t.Fatalf("sent %v, err %v", ghost.sent != nil, err)
	}
	if !strings.Contains(ghost.sent.Subject, "9 December") {
		t.Errorf("sent as %q, want 9 December", ghost.sent.Subject)
	}
}

// refusing is oneGhost whose making of a draft fails with why.
type refusing struct {
	oneGhost
	why error
}

func (k *refusing) Create(context.Context, Post) (string, error) { return "", k.why }

// Whatever stops a send, Publish says whether anybody got the brief, and to
// press it again only where that helps.
func TestAFailedPublishSaysWhoGotTheBrief(t *testing.T) {
	t.Parallel()
	const nobody = ". This Publish sent nothing, so nobody got an email from it"
	for name, tt := range map[string]struct {
		why  error
		want string
	}{
		"down":              {Away(errors.New("Ghost answered 503")), "Ghost answered 503" + nobody + ". Press Publish again in a few minutes"},
		"the Mac offline":   {NotOut(errors.New("Ghost could not be reached")), "Ghost could not be reached" + nobody},
		"any other failure": {errors.New("Ghost answered 500"), "Ghost answered 500" + nobody},
		"sent by hand":      {ErrPublished, ErrPublished.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, b, _ := pastSendTime(t)
			p := &Publisher{Store: st, Service: &refusing{why: tt.why}}
			if _, err := p.Send(t.Context(), b.ID, time.Time{}, ""); !errors.Is(err, tt.why) || err.Error() != tt.want {
				t.Errorf("Publish says %q, want %q", err, tt.want)
			}
		})
	}
}

// capTo sets Reading time, at most, in Settings.
func capTo(t *testing.T, st *store.Store, seconds string, at time.Time) {
	t.Helper()
	if err := st.Update(func(d *store.Data) error {
		return d.SetSetting(brief.SecondsSetting, json.RawMessage(seconds), at)
	}); err != nil {
		t.Fatal(err)
	}
}

// Publish keeps the reading time cap the brief went out under, and a
// test email keeps none, since nobody but Tim reads it. Settings changed
// later do not change the cap of the brief that went out, as Tim asked on
// 12 December 2026.
func TestPublishKeepsTheCapItWentOutUnder(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	capTo(t, st, "120", now)
	ghost := &oneGhost{}
	p := &Publisher{Store: st, Service: ghost}
	ctx := context.Background()
	if _, err := p.Test(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if b, _ = st.Brief(b.ID); b.Sent != nil {
		t.Fatalf("a test kept %+v as what went out", b.Sent)
	}
	today, _, err := PostAt(st, &b, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(today)); err != nil {
		t.Fatal(err)
	}
	capTo(t, st, "240", now.Add(time.Hour))
	if b, _ = st.Brief(b.ID); b.Sent == nil || b.Sent.Cap != 120 {
		t.Fatalf("the brief kept %+v of what went out, want the cap 120", b.Sent)
	}
	is, err := brief.IssueOf(st, &b)
	if err != nil || is.Cap != 120 {
		t.Errorf("the brief that went out says the cap %d, %v, want 120", is.Cap, err)
	}
}

// shakyGhost stands in for a newsletter service whose answers can be lost:
// a send that fails, and reads that fail, before it answers again. It
// holds one broadcast, a draft until a send arrives, and status says how
// it stands when it is not a draft.
type shakyGhost struct {
	oneGhost
	sendFails int
	readFails int
	status    string
	sends     int
}

func (k *shakyGhost) Send(ctx context.Context, id string, p Post, at time.Time) error {
	if k.sendFails > 0 {
		k.sendFails--
		return errors.New("Ghost could not be reached")
	}
	k.sends++
	return k.oneGhost.Send(ctx, id, p, at)
}

func (k *shakyGhost) Read(ctx context.Context, id string) (State, error) {
	if k.readFails > 0 {
		k.readFails--
		return State{}, errors.New("Ghost could not be reached")
	}
	if k.status != "" {
		return State{Status: k.status, SendAt: k.at}, nil
	}
	return k.oneGhost.Read(ctx, id)
}

// published counts the publish lines of the brief id in the decision log.
func published(t *testing.T, st *store.Store, id string) int {
	t.Helper()
	all, err := st.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range all {
		if d.Act == store.ActPublish && d.Brief == id {
			n++
		}
	}
	return n
}

// A send that never reached the service, and whose state could not be
// read either, leaves the brief sending. The next look at the service
// finds the draft still there, opens the brief again, and Publish sends
// it, once. Before, the brief said Sending for good: Publish refused a
// brief that is out, and nothing asked again.
func TestASendThatNeverArrivedOpensTheBriefAgain(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	post, _, err := PostAt(st, &b, now)
	if err != nil {
		t.Fatal(err)
	}
	ghost := &shakyGhost{sendFails: 1, readFails: 1}
	p := &Publisher{Store: st, Service: ghost}
	ctx := context.Background()
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); err == nil {
		t.Fatal("a send that never arrived said nothing")
	}
	if b, _ = st.Brief(b.ID); b.Step != store.StepSending || !b.Asked.Equal(now) {
		t.Fatalf("after a send whose answer was lost the brief is %q, asked at %s, want sending", b.Step, b.Asked)
	}
	// Two minutes on, it can land no more.
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { b.Asked = now.Add(-lateMost); return nil }); err != nil {
		t.Fatal(err)
	}
	b, err = p.Settle(ctx, b.ID)
	if !errors.Is(err, ErrNeverArrived) {
		t.Fatalf("a send that never arrived is said as %v", err)
	}
	if b.Step != store.StepDraft || b.Out() || b.Sent != nil || !b.SendAt.IsZero() {
		t.Fatalf("a brief Ghost still has as a draft is %q, out %v, want open again", b.Step, b.Out())
	}
	if n := published(t, st, b.ID); n != 0 {
		t.Fatalf("a brief nobody got is logged as published %d times", n)
	}
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); err != nil {
		t.Fatal(err)
	}
	if ghost.sends != 1 || published(t, st, b.ID) != 1 {
		t.Errorf("Ghost sent %d times, %d publish lines, want 1 and 1", ghost.sends, published(t, st, b.ID))
	}
}

// A send Ghost took whose status still says draft, as an answer that lags
// may, never opens the brief again, so it is never sent twice. Ghost holds
// the send time from the send on, and the decision log the publish line.
func TestASendGhostTookIsNeverOpenedAgain(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	post, _, err := PostAt(st, &b, now)
	if err != nil {
		t.Fatal(err)
	}
	ghost := &shakyGhost{status: StatusDraft}
	p := &Publisher{Store: st, Service: ghost}
	ctx := context.Background()
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); err != nil {
		t.Fatal(err)
	}
	if b, err = p.Settle(ctx, b.ID); err != nil || !b.Out() {
		t.Fatalf("a send Ghost took left the brief %q, out %v, %v", b.Step, b.Out(), err)
	}
	// The answer to the send was lost, and Ghost still says draft, with
	// the send time it took: Publish pressed again sends nothing.
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { b.Step = store.StepSending; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); err != nil {
		t.Fatal(err)
	}
	if ghost.sends != 1 || published(t, st, b.ID) != 1 {
		t.Errorf("Ghost sent %d times, %d publish lines, want 1 and 1", ghost.sends, published(t, st, b.ID))
	}
}

// A send the service stopped is never logged as published and never
// opened again: some readers may have it. Settle and Publish pressed
// again both say why, and the brief says so until the service sends it
// after all.
func TestASendTheServiceStoppedIsNotPublished(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	post, _, err := PostAt(st, &b, now)
	if err != nil {
		t.Fatal(err)
	}
	ghost := &shakyGhost{sendFails: 1, readFails: 1}
	p := &Publisher{Store: st, Service: ghost}
	ctx := context.Background()
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); err == nil {
		t.Fatal("a send that never arrived said nothing")
	}
	ghost.status = StatusAborted
	b, err = p.Settle(ctx, b.ID)
	if !errors.Is(err, ErrAborted) || !b.Out() {
		t.Fatalf("a stopped send answered %v and left the brief %q, want ErrAborted and out", err, b.Step)
	}
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); !errors.Is(err, ErrAborted) {
		t.Fatalf("Publish of a stopped send answered %v, want ErrAborted", err)
	}
	if n := published(t, st, b.ID); n != 0 || ghost.sends != 0 {
		t.Errorf("a stopped send is logged as published %d times, sent %d times", n, ghost.sends)
	}
	if b, _ := st.Brief(b.ID); !b.Stopped {
		t.Error("the brief does not say its email was stopped")
	}
	ghost.status = StatusCompleted
	if b, err := p.Settle(ctx, b.ID); err != nil || b.Stopped || b.Step != store.StepSent {
		t.Errorf("sent after all, the brief is %q, stopped %v, err %v", b.Step, b.Stopped, err)
	}
}

// The email of a brief set for a time, stopped as it was to go out, is
// said on the brief, which waits for no time any more.
func TestAScheduledSendTheServiceStopped(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	ghost := &shakyGhost{status: StatusScheduled}
	p := &Publisher{Store: st, Service: ghost}
	if b, err := p.Send(t.Context(), b.ID, now.Add(time.Hour), ""); err != nil || b.Step != store.StepScheduled {
		t.Fatalf("set for a time the brief is %q, err %v", b.Step, err)
	}
	ghost.status = StatusAborted
	if b, err := p.Settle(t.Context(), b.ID); !errors.Is(err, ErrAborted) || !b.Stopped || b.Step != store.StepSending || !b.Out() {
		t.Errorf("stopped, the brief is %q, stopped %v, err %v", b.Step, b.Stopped, err)
	}
}
