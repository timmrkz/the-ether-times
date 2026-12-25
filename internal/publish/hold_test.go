package publish

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// actingGhost is a newsletter service that, while Publish makes its
// draft, lets Tim act on Today: act runs inside the call, as an act
// that came while Ghost was asked would, and keeps what it answered.
type actingGhost struct {
	shakyGhost
	act     func() error
	answers []error
}

func (k *actingGhost) Create(ctx context.Context, p Post) (string, error) {
	k.answers = append(k.answers, k.act())
	return k.oneGhost.Create(ctx, p)
}

// drop takes the story id out of the brief, as Reject and Queue do.
func drop(st *store.Store, brief, id string) func() error {
	return func() error {
		return st.UpdateOpen(brief, func(b *store.Brief) error {
			b.Order = slices.DeleteFunc(b.Order, func(o string) bool { return o == id })
			return nil
		})
	}
}

// Issue 220: an act on Today while Publish talked to Ghost changed the
// brief and not the email, so a story that went out ended out of the
// brief's order and counted as not sent, ready to go out again in the
// next brief. Now the brief takes no act from the moment Publish reads
// it, and what went out is what the brief holds.
func TestAnActDuringPublishIsRefused(t *testing.T) {
	t.Parallel()
	p, _, id := threeStories(t, &network{}, &month{})
	st := p.Store
	ghost := &actingGhost{act: drop(st, id, "fees")}
	p.Service = ghost
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	post, _, err := PostAt(st, &b, st.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send(context.Background(), id, time.Time{}, Version(post)); err != nil {
		t.Fatal(err)
	}
	if len(ghost.answers) != 1 || !errors.Is(ghost.answers[0], store.ErrSending) {
		t.Fatalf("the act during the send answered %v, want ErrSending", ghost.answers)
	}
	if ghost.sent == nil || !strings.Contains(ghost.sent.HTML, "The fees story") {
		t.Fatal("the email did not carry the fees story")
	}
	b, err = st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(b.Order, "fees") {
		t.Fatalf("the brief that went out holds %v, without the fees story it sent", b.Order)
	}
	if err := drop(st, id, "fees")(); !errors.Is(err, store.ErrOut) {
		t.Fatalf("an act after the send answered %v, want ErrOut", err)
	}
}

// A send that never reached Ghost opens the brief again, and it takes
// acts again: the hold ends with the send, whatever became of it.
func TestABriefASendLeftOpenTakesActsAgain(t *testing.T) {
	t.Parallel()
	p, _, id := threeStories(t, &network{}, &month{})
	st := p.Store
	ghost := &actingGhost{act: drop(st, id, "fees")}
	ghost.sendFails = 1
	p.Service = ghost
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	post, _, err := PostAt(st, &b, st.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send(context.Background(), id, time.Time{}, Version(post)); err == nil {
		t.Fatal("a send Ghost never got was taken")
	}
	if err := drop(st, id, "fees")(); err != nil {
		t.Fatalf("an act on the brief open again answered %v", err)
	}
	b, err = st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if b.Step != store.StepDraft || slices.Contains(b.Order, "fees") {
		t.Fatalf("the brief is at %q with %v, want a draft without the fees story", b.Step, b.Order)
	}
}
