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

// oneKit stands in for the newsletter service: one draft, and the post
// that was sent.
type oneKit struct {
	post  Post
	sent  *Post
	at    time.Time
	tests []Post
}

func (k *oneKit) Create(_ context.Context, p Post) (string, error) { k.post = p; return "1", nil }
func (k *oneKit) Update(_ context.Context, _ string, p Post) error { k.post = p; return nil }
func (k *oneKit) Find(context.Context, string) (string, error)     { return "", nil }
func (k *oneKit) Read(context.Context, string) (State, error) {
	if k.sent != nil {
		return State{Status: StatusCompleted, SendAt: k.at, Link: "https://example.org/1"}, nil
	}
	return State{Status: StatusDraft}, nil
}

func (k *oneKit) Send(_ context.Context, _ string, p Post, at time.Time) error {
	k.sent, k.at = &p, at
	return nil
}
func (k *oneKit) Test(_ context.Context, p Post) error { k.tests = append(k.tests, p); return nil }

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
// the subject says it is a test. Tim's test read 14 December on the
// 11th, 11 December 2026.
func TestATestIsTheEmailSendNowSends(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	today, _, err := PostAt(st, &b, now)
	if err != nil {
		t.Fatal(err)
	}
	kit := &oneKit{}
	p := &Publisher{Store: st, Service: kit}
	ctx := context.Background()
	if err := p.Test(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(today)); err != nil {
		t.Fatal(err)
	}
	if err := p.Test(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	// A brief sent before the app kept the email it sent.
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { b.Sent = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := p.Test(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if len(kit.tests) != 3 {
		t.Fatalf("%d tests went, want 3", len(kit.tests))
	}
	for i, got := range kit.tests {
		if got.Subject != "Test: "+kit.sent.Subject || got.HTML != kit.sent.HTML {
			t.Errorf("test %d is %q, want the email sent now, %q, with its HTML", i+1, got.Subject, kit.sent.Subject)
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

	kit := &oneKit{}
	p := &Publisher{Store: st, Service: kit}
	if _, err := p.Send(context.Background(), b.ID, time.Time{}, Version(later)); err != ErrChanged {
		t.Fatalf("Send now of the email dated tomorrow answered %v, want ErrChanged", err)
	}
	if kit.sent != nil {
		t.Fatal("an email dated tomorrow was sent now")
	}
	if _, err := p.Send(context.Background(), b.ID, time.Time{}, Version(today)); err != nil {
		t.Fatal(err)
	}
	if kit.sent == nil || !strings.Contains(kit.sent.Subject, "9 December") {
		t.Fatalf("sent now %+v, want 9 December", kit.sent)
	}
	if strings.Contains(kit.sent.Subject, "10 December") || !kit.at.Equal(now) {
		t.Errorf("sent at %v with %q", kit.at, kit.sent.HTML)
	}
	// The brief keeps the email as it went, so Today shows it as sent.
	if b, _ = st.Brief(b.ID); b.Sent == nil || b.Sent.Subject != kit.sent.Subject || b.Sent.HTML != kit.sent.HTML {
		t.Errorf("the brief kept %+v of what went out", b.Sent)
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
	kit := &oneKit{}
	p := &Publisher{Store: st, Service: kit}
	ctx := context.Background()
	if err := p.Test(ctx, b.ID); err != nil {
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

// shakyKit stands in for a newsletter service whose answers can be lost:
// a send that fails, and reads that fail, before it answers again. It
// holds one broadcast, a draft until a send arrives, and status says how
// it stands when it is not a draft.
type shakyKit struct {
	oneKit
	sendFails int
	readFails int
	status    string
	sends     int
}

func (k *shakyKit) Send(ctx context.Context, id string, p Post, at time.Time) error {
	if k.sendFails > 0 {
		k.sendFails--
		return errors.New("Kit could not be reached")
	}
	k.sends++
	return k.oneKit.Send(ctx, id, p, at)
}

func (k *shakyKit) Read(ctx context.Context, id string) (State, error) {
	if k.readFails > 0 {
		k.readFails--
		return State{}, errors.New("Kit could not be reached")
	}
	if k.status != "" {
		return State{Status: k.status, SendAt: k.at}, nil
	}
	return k.oneKit.Read(ctx, id)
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
	kit := &shakyKit{sendFails: 1, readFails: 1}
	p := &Publisher{Store: st, Service: kit}
	ctx := context.Background()
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); err == nil {
		t.Fatal("a send that never arrived said nothing")
	}
	if b, _ = st.Brief(b.ID); b.Step != store.StepSending {
		t.Fatalf("after a send whose answer was lost the brief is %q, want sending", b.Step)
	}
	b, err = p.Settle(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if b.Step != store.StepDraft || b.Out() || b.Sent != nil || !b.SendAt.IsZero() {
		t.Fatalf("a brief Kit still has as a draft is %q, out %v, want open again", b.Step, b.Out())
	}
	if n := published(t, st, b.ID); n != 0 {
		t.Fatalf("a brief nobody got is logged as published %d times", n)
	}
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); err != nil {
		t.Fatal(err)
	}
	if kit.sends != 1 || published(t, st, b.ID) != 1 {
		t.Errorf("Kit sent %d times, %d publish lines, want 1 and 1", kit.sends, published(t, st, b.ID))
	}
}

// A send Kit took whose status still says draft, as an answer that lags
// may, never opens the brief again, so it is never sent twice. Kit holds
// the send time from the send on, and the decision log the publish line.
func TestASendKitTookIsNeverOpenedAgain(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	post, _, err := PostAt(st, &b, now)
	if err != nil {
		t.Fatal(err)
	}
	kit := &shakyKit{status: StatusDraft}
	p := &Publisher{Store: st, Service: kit}
	ctx := context.Background()
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); err != nil {
		t.Fatal(err)
	}
	if b, err = p.Settle(ctx, b.ID); err != nil || !b.Out() {
		t.Fatalf("a send Kit took left the brief %q, out %v, %v", b.Step, b.Out(), err)
	}
	// The answer to the send was lost, and Kit still says draft, with
	// the send time it took: Publish pressed again sends nothing.
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { b.Step = store.StepSending; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); err != nil {
		t.Fatal(err)
	}
	if kit.sends != 1 || published(t, st, b.ID) != 1 {
		t.Errorf("Kit sent %d times, %d publish lines, want 1 and 1", kit.sends, published(t, st, b.ID))
	}
}

// A send the service stopped is never logged as published and never
// opened again: some readers may have it. Settle and Publish pressed
// again both say why.
func TestASendTheServiceStoppedIsNotPublished(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	post, _, err := PostAt(st, &b, now)
	if err != nil {
		t.Fatal(err)
	}
	kit := &shakyKit{sendFails: 1, readFails: 1}
	p := &Publisher{Store: st, Service: kit}
	ctx := context.Background()
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); err == nil {
		t.Fatal("a send that never arrived said nothing")
	}
	kit.status = StatusAborted
	b, err = p.Settle(ctx, b.ID)
	if !errors.Is(err, ErrAborted) || !b.Out() {
		t.Fatalf("a stopped send answered %v and left the brief %q, want ErrAborted and out", err, b.Step)
	}
	if _, err := p.Send(ctx, b.ID, time.Time{}, Version(post)); !errors.Is(err, ErrAborted) {
		t.Fatalf("Publish of a stopped send answered %v, want ErrAborted", err)
	}
	if n := published(t, st, b.ID); n != 0 || kit.sends != 0 {
		t.Errorf("a stopped send is logged as published %d times, sent %d times", n, kit.sends)
	}
}
