// Package publish sends the brief out through the newsletter service,
// see the spec's Publishing: a draft in the service kept equal to the
// brief, a test email, and the send, now or at a set time, which cannot
// be taken back, so it is never made twice. Before each call the step it
// makes is written into the brief, Brief.Step, and after a failure the
// service is asked how the brief stands before anything is tried again.
// It is the one writer of a brief's post, step, link and send time, and
// of its threads, the brief told post by post on a social network once
// its email went out, see Share.
// Its draft in the service is made once and found again when an answer
// was lost, and what is sent or scheduled is the very version the user
// confirmed, asked for once and read back rather than asked again. See
// docs/decisions/2026-12-11-the-brief-and-publishing.md.
//
// The service is behind Service, so a switch of service is one package,
// Ghost in internal/publish/ghost, which took Kit's place. A brief sent
// through Kit keeps Kit's ID of it, which Ghost has no post for, so it
// is never read from Ghost or sent there.
package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"ethertimes/internal/brief"
	"ethertimes/internal/store"
)

// Post is the brief as the service takes it.
type Post struct {
	Subject string
	HTML    string
	// Marker names the brief in the service, so a draft whose making
	// was cut off is found again rather than made twice. Ghost makes the
	// address of the brief's page of it.
	Marker string
}

// The states of a post in the service, as State.Status says them.
const (
	StatusDraft     = "draft"
	StatusScheduled = "scheduled"
	StatusSending   = "sending"
	StatusCompleted = "completed"
	StatusAborted   = "aborted"
)

// State is how a post stands in the service.
type State struct {
	Status string
	// Link is the post on the web, empty while it is not public.
	Link   string
	SendAt time.Time
}

// Service is the newsletter service the brief goes out through.
type Service interface {
	// Create makes a draft of p and gives its ID.
	Create(ctx context.Context, p Post) (string, error)
	// Update makes the draft id equal to p. ErrGone when the service has
	// no post id any more.
	Update(ctx context.Context, id string, p Post) error
	// Find gives the ID of the post marked marker, whatever became of it
	// since, "" for none.
	Find(ctx context.Context, marker string) (string, error)
	// Read says how the post id stands. ErrGone when the service has no
	// post id, as one another service made.
	Read(ctx context.Context, id string) (State, error)
	// Send sends the post id to every subscriber at at, public on the
	// web from then on. It cannot be taken back. The post holds at from
	// then on, which Read gives as SendAt, whatever its status says.
	// ErrGone when the service has no post id any more, and sent nothing.
	Send(ctx context.Context, id string, p Post, at time.Time) error
	// Test sends p to the test address only, the way Send does, and marks
	// its subject as a test's.
	Test(ctx context.Context, p Post) (SentTest, error)
	// Tested says what became of the test id, as far as the service has
	// heard by now. ErrGone when it has none any more, as once the next
	// test was sent.
	Tested(ctx context.Context, id string) (Arrival, error)
}

// SentTest is a test email the service took: the post it went as and the address it
// went to.
type SentTest struct{ ID, To string }

// Arrival is what became of a test.
type Arrival struct {
	Status string
	// Why is what the inbox or the service said against it: why it was
	// refused, or, underway, why it was not taken yet, "" for nothing.
	Why string
}

const (
	// ArrivalUnderway is a test nothing was heard of yet, or one the inbox
	// asked to be sent again later, which the service does by itself.
	ArrivalUnderway = "underway"
	// ArrivalDelivered is a test the inbox's server took. Whether it lies
	// with the spam, nobody is told.
	ArrivalDelivered = "delivered"
	// ArrivalRefused is a test that never arrives.
	ArrivalRefused = "refused"
	// ArrivalUnheard is a test nothing more will be heard of, so nobody
	// knows whether it arrived.
	ArrivalUnheard = "unheard"
)

// ErrOut is a brief that is out already, or on its way.
var ErrOut = store.ErrOut

// ErrAborted is a post the service stopped.
var ErrAborted = errors.New("the newsletter service stopped sending this brief. Look at it there before you send it again")

// ErrNeverArrived is a send the service never got: the brief is open again,
// and nobody has it.
var ErrNeverArrived = errors.New("the newsletter service never got this brief, so it did not go out")

// ErrPublished is a post the service published or scheduled with no ask of
// the app's, as one sent by hand there.
var ErrPublished = errors.New("the newsletter service has this brief published or scheduled already. Look at it there")

// ErrGone is a post the service has no more, as one deleted there by
// hand.
var ErrGone = errors.New("the newsletter service no longer has the draft of this brief")

// Publisher sends briefs through Service, one call at a time, so two
// presses of Publish at once still send once.
type Publisher struct {
	Store   *store.Store
	Service Service
	// Networks are the social networks the app is signed in to now, the
	// brief told on each as a thread once its email went out, or once
	// PostOnly published it with no email, see Share, and Budgets each
	// one's month, by its name. nil for none.
	Networks func() []Network
	Budgets  func(api string) Budget
	// Posted hears that a post of the brief id's thread got its ID, so
	// the window counts the posts as they go. nil for no one.
	Posted func(id string)
	// After is the wait before a send the service gave no answer to is
	// tried again, see Send, nil for no second try. Trying hears why each
	// try failed that is made again, and how many failed so far, nil for
	// no one.
	After  func(time.Duration) <-chan time.Time
	Trying func(failed int, why error)
	mu     sync.Mutex
	// sharing makes one Share at a time, apart from mu, so a thread
	// posting never holds a send or a look at the service.
	sharing sync.Mutex
}

// PostOf is the brief id as the service takes it: its title as the
// subject, its email and its opening line, and its marker, dated the day
// it goes out by Settings, or when it was sent or scheduled.
func PostOf(st *store.Store, b *store.Brief) (Post, string, error) {
	return PostAt(st, b, time.Time{})
}

// PostAt is PostOf for the brief sent at at, dated that day.
func PostAt(st *store.Store, b *store.Brief, at time.Time) (Post, string, error) {
	post, md, _, err := postAt(st, b, at)
	return post, md, err
}

// postAt is PostAt with the brief as it goes out, which the threads are
// made from.
func postAt(st *store.Store, b *store.Brief, at time.Time) (Post, string, brief.Brief, error) {
	is, err := brief.IssueAt(st, b, at)
	if err != nil {
		return Post{}, "", brief.Brief{}, err
	}
	out := brief.Of(b, is)
	md := brief.Markdown(out)
	return Post{Subject: out.Title, HTML: brief.Email(out), Marker: Marker(b.ID)}, md, out, nil
}

// Marker names the brief id in the service.
func Marker(id string) string { return "Brief " + id }

// step writes how far publishing got, before the call it names.
func (p *Publisher) step(id string, fn func(b *store.Brief)) error {
	return p.Store.UpdateBrief(id, func(b *store.Brief) error { fn(b); return nil })
}

// Draft makes the service's draft of the brief id equal to the brief,
// making it the first time, and gives the brief as it is then. A draft
// whose making was cut off is looked for before one is made again.
func (p *Publisher) Draft(ctx context.Context, id string) (store.Brief, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, err := p.Store.Brief(id)
	if err != nil {
		return b, err
	}
	post, _, err := PostOf(p.Store, &b)
	if err != nil {
		return b, err
	}
	return p.draft(ctx, id, post)
}

// draft makes the service's draft of the brief id equal to post. A draft
// the service has no more is forgotten and made again, issue 562: a
// brief that is not out was sent by nobody, so its draft is the app's to
// make as often as it takes.
func (p *Publisher) draft(ctx context.Context, id string, post Post) (store.Brief, error) {
	b, err := p.Store.Brief(id)
	if err != nil {
		return b, err
	}
	if b.Out() {
		return b, ErrOut
	}
	// The brief is told where its draft stands before anything rests on it.
	stands := func(at, step string) error {
		if err := p.step(id, func(b *store.Brief) { b.Post, b.Step = at, step }); err != nil {
			return err
		}
		b.Post, b.Step = at, step
		return nil
	}
	if b.Post != "" {
		err := p.Service.Update(ctx, b.Post, post)
		if !errors.Is(err, ErrGone) {
			return b, err
		}
		if err := stands("", store.StepCreating); err != nil {
			return b, err
		}
	}
	if b.Step == store.StepCreating || b.Copied != nil {
		// A brief whose copy was put back after a refusal no longer says
		// that a draft was being made, so it is looked for too.
		found, err := p.Service.Find(ctx, post.Marker)
		if err != nil {
			return b, err
		}
		// Taken also when it is the very post the service just said it had
		// no more: it may have gone out by now, and a second one beside it
		// would reach every reader twice.
		if found != "" {
			if err := stands(found, store.StepDraft); err != nil {
				return b, err
			}
			return b, p.Service.Update(ctx, b.Post, post)
		}
	}
	if err := stands("", store.StepCreating); err != nil {
		return b, err
	}
	made, err := p.Service.Create(ctx, post)
	if err != nil {
		return b, err
	}
	return b, stands(made, store.StepDraft)
}

// ErrChanged is a brief that changed since the user last looked at it,
// so what would go out is not what they agreed to send.
var ErrChanged = errors.New("the brief changed since you looked at it, as the work after a collection went on. Look at it again in Preview, then publish")

// Version names what a post says, so a send can hold to the brief the
// user saw: the same subject, opening line and email give the same
// version.
func Version(p Post) string { return brief.Version(p.Subject, p.HTML) }

// sendWaits are the waits before a send is tried again while the service is
// away, a minute and a half in all, and patience is how long one is tried
// again at the most, as a call that is never answered takes its time too:
// the brief takes no act meanwhile. Ghost asks itself again for two and a
// half minutes when it is being worked on. lateMost is how long a send with
// no answer may still land in the service, longer than any call runs.
var sendWaits = []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second, 30 * time.Second}

const (
	patience = 2 * time.Minute
	lateMost = 2 * time.Minute
)

// Send sends the brief id to every subscriber at at, now when at is zero
// or past, see send. While the service is away, ErrAway, it does by itself
// what a second press of Publish would, after each of sendWaits: every try
// goes by the step the brief is at, so it first finds out what became of
// the one before, and nothing is made or sent twice. An error says whether
// the brief went out. Others may ask the service between two tries, while
// the brief itself stays held.
func (p *Publisher) Send(ctx context.Context, id string, at time.Time, want string) (store.Brief, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// No act reaches the brief from here until the send is known to be
	// out or open again, so the version checked in send is what goes out,
	// whatever the calls to the service cost in time. Issue 220.
	release, err := p.Store.Hold(id)
	if err != nil {
		return store.Brief{}, err
	}
	defer release()
	// The email is dated the day it goes out: a brief sent now after a
	// collection past the send time carries today, not the next day, and
	// one tried again past midnight still the day it was pressed.
	now := p.Store.Now()
	if at.Before(now) {
		at = now
	}
	// Read from the wall clock, as Round leaves it: the other one Go keeps
	// stands still while the Mac sleeps, and a send of last night is not
	// made in the morning.
	last := now.Round(0).Add(patience)
	for failed := 1; ; failed++ {
		b, err := p.send(ctx, id, at, want)
		if failed > 1 && errors.Is(err, ErrOut) {
			// A look at the service while this waited, see Settle, found
			// out that the try before had gone through.
			return b, nil
		}
		if !errors.Is(err, ErrAway) || p.After == nil || failed > len(sendWaits) {
			return b, p.became(id, err)
		}
		wait := sendWaits[failed-1]
		if p.Store.Now().Round(0).Add(wait).After(last) {
			return b, p.became(id, err)
		}
		if p.Trying != nil {
			p.Trying(failed, err)
		}
		if !p.waited(ctx, wait) || p.Store.Now().Round(0).After(last) {
			return b, p.became(id, err)
		}
	}
}

// waited lets others ask the service for wait, and says whether ctx still
// holds after it.
func (p *Publisher) waited(ctx context.Context, wait time.Duration) bool {
	p.mu.Unlock()
	defer p.mu.Lock()
	select {
	case <-p.After(wait):
		return true
	case <-ctx.Done():
		return false
	}
}

// became is err, why the send of the brief id failed, with what became of
// the brief where its own words leave open whether the readers got it.
func (p *Publisher) became(id string, err error) error {
	for _, says := range []error{nil, ErrOut, ErrChanged, ErrAborted, ErrPublished} {
		if errors.Is(err, says) {
			return err
		}
	}
	b, rerr := p.Store.Brief(id)
	if rerr != nil {
		return err
	}
	if b.Step == store.StepSending {
		return fmt.Errorf("%w. Whether the brief went out is not known yet. The app goes on asking and says so here, and it never sends the brief twice", err)
	}
	if errors.Is(err, ErrAway) {
		return fmt.Errorf("%w. This Publish sent nothing, so nobody got an email from it. Press Publish again in a few minutes", err)
	}
	return fmt.Errorf("%w. This Publish sent nothing, so nobody got an email from it", err)
}

// send is one try of Send: it makes the draft equal to the brief and sends
// it. want is the Version of the brief the user agreed to send, "" for any:
// a brief that changed since is not sent, and the draft and the send carry
// the very post that was checked, as the brief takes no act while it is
// sent, see store.Hold. Before the call the brief says it is sending, and a
// brief that says so is first read from the service, so a send that went
// through and whose answer was lost is never made again. The act is a line
// of the decision log, with the Markdown that went out.
func (p *Publisher) send(ctx context.Context, id string, at time.Time, want string) (store.Brief, error) {
	b, err := p.Store.Brief(id)
	if err != nil {
		return b, err
	}
	// late is an ask before this one that may still land.
	now := p.Store.Now()
	late := mayLand(b, now)
	day := at
	if b.Step == store.StepSending {
		// A send asked for before carries the day it was asked for.
		day = b.SendAt
	}
	post, md, out, err := postAt(p.Store, &b, day)
	if err != nil {
		return b, err
	}
	// The threads as they are now, so what is posted once the email went
	// out is what Tim saw when he pressed Publish, and before the service
	// is asked for anything, since a post a network does not take stops
	// the send. A send asked for again keeps the threads of the first ask.
	var threads []store.Thread
	// landed is a send asked for before whose answer was lost, and which
	// the service took after it was asked how the brief stands.
	landed := false
	if !b.Out() && b.Step != store.StepSending {
		if threads, err = p.threadsOf(out); err != nil {
			return b, err
		}
	}
	switch b.Step {
	case store.StepScheduled, store.StepSent:
		return b, ErrOut
	case store.StepSending:
		// A send asked for before: how it stands decides.
		state, err := p.Service.Read(ctx, b.Post)
		if err != nil {
			return b, err
		}
		if state.Status == StatusAborted {
			return p.stopped(id, state)
		}
		sent, err := p.published(id)
		if err != nil {
			return b, err
		}
		if state.Status == StatusDraft && (sent || !neverSent(state)) {
			// The service took the send, and only its status has not
			// caught up: the next look says, see Settle.
			return b, nil
		}
		if state.Status != StatusDraft {
			if err := p.logged(id, md); err != nil {
				return b, err
			}
			return p.settled(id, state)
		}
		// The service has it as a draft still: the send never arrived,
		// and is asked for once more below.
		if want != "" && Version(post) != want {
			return b, ErrChanged
		}
	default:
		if want != "" && Version(post) != want {
			return b, ErrChanged
		}
		if b.Step == store.StepEmailCopied {
			if err := p.step(id, func(b *store.Brief) {
				b.Copied = &store.Copied{At: b.SendAt, Email: b.Sent, Threads: b.Threads}
			}); err != nil {
				return b, err
			}
		}
		if b, err = p.draft(ctx, id, post); err != nil {
			if landed = p.landed(ctx, b); !landed {
				if b.Copied != nil {
					_, _ = p.reopened(id)
				}
				return b, err
			}
		}
	}
	// The email as it goes, kept with the brief, so Today shows what went
	// out and not what today's Settings would make of it, the cap of its
	// reading time too.
	sent := &store.Email{Subject: post.Subject, HTML: post.HTML, Tags: out.Tagged()}
	p.Store.Read(func(d *store.Data) { sent.Cap = brief.CapOf(d, &b) })
	if err := p.step(id, func(b *store.Brief) {
		if b.Step != store.StepSending {
			b.Threads = threads
		}
		b.Step, b.SendAt, b.Sent, b.Asked = store.StepSending, at, sent, now
	}); err != nil {
		return b, err
	}
	if landed {
		err = nil
	} else {
		err = p.Service.Send(ctx, b.Post, post, at)
	}
	if err != nil {
		// A send for a draft the service has no more sent nothing, and the
		// next Publish finds it gone too and makes another, see draft.
		if errors.Is(err, ErrGone) {
			_, _ = p.reopened(id)
			return b, err
		}
		// When the service says the brief is out, only the answer was lost,
		// and the send is done. When it says it has a draft still, a send it
		// refused did not arrive, and the brief is open again. One it gave
		// no answer to may still land after this look, so the brief goes on
		// saying it is sending, and the next try or Settle finds out.
		late = late || errors.Is(err, ErrAway) && !errors.Is(err, ErrNotOut)
		state, rerr := p.Service.Read(ctx, b.Post)
		if rerr != nil || !onItsWay(state) {
			if !late && (rerr == nil && neverSent(state) || rerr != nil && errors.Is(err, ErrNotOut)) {
				_, _ = p.reopened(id)
			}
			return b, err
		}
	}
	if err := p.logged(id, md); err != nil {
		return b, err
	}
	state, err := p.Service.Read(ctx, b.Post)
	if err != nil {
		// Sent, and only how it stands is not known: the next look
		// says, see Settle.
		return p.Store.Brief(id)
	}
	return p.settled(id, state)
}

// landed says the service sent the draft of b, or is about to, though b
// was opened again: it took a send only after it was asked how b stands,
// see Send. Such a brief is out, and a second send would reach every
// reader twice.
func (p *Publisher) landed(ctx context.Context, b store.Brief) bool {
	if b.Post == "" {
		return false
	}
	state, err := p.Service.Read(ctx, b.Post)
	return err == nil && onItsWay(state)
}

// onItsWay says the service sent the post, or is about to.
func onItsWay(state State) bool {
	return state.Status == StatusScheduled || state.Status == StatusSending || state.Status == StatusCompleted
}

// logged writes the publish act of the brief id with the Markdown that
// went out, once, and that its send is no longer without an answer: a send
// whose answer was lost and that is found sent later is logged then.
func (p *Publisher) logged(id, md string) error {
	sent, err := p.published(id)
	if err != nil {
		return err
	}
	if !sent {
		after, err := json.Marshal(md)
		if err != nil {
			return err
		}
		if _, err := p.Store.Decisions().Append(store.Decision{Act: store.ActPublish, Brief: id, After: after}); err != nil {
			return err
		}
	}
	return p.step(id, func(b *store.Brief) { b.Asked = time.Time{} })
}

// mayLand says whether the service may still take a send of b it gave no
// answer to, at now: what stands before it may give up on a call the
// service goes on with, so a draft found meanwhile proves nothing.
func mayLand(b store.Brief, now time.Time) bool {
	return b.Step == store.StepSending && now.Round(0).Sub(b.Asked.Round(0)) < lateMost
}

// neverSent says the service has the post as a draft with no send
// time, so no send reached it: a send sets the time in the same call,
// see Service.Send. A draft that holds a send time took the send, and
// only its status has not caught up.
func neverSent(state State) bool {
	return state.Status == StatusDraft && state.SendAt.IsZero()
}

// reopened opens the brief id again after a send that never reached the
// service, so Publish asks first again and sends it. One whose email was
// copied for Substack before is where it was then, with that email: it
// may be out there, so the look at the feed and Mark sent still find it.
func (p *Publisher) reopened(id string) (store.Brief, error) {
	if err := p.step(id, func(b *store.Brief) {
		b.Asked = time.Time{}
		if c := b.Copied; c != nil {
			b.Step, b.SendAt, b.Sent, b.Threads, b.Copied = store.StepEmailCopied, c.At, c.Email, c.Threads, nil
			return
		}
		b.Step, b.SendAt, b.Sent, b.Threads = store.StepDraft, time.Time{}, nil, nil
	}); err != nil {
		return store.Brief{}, err
	}
	return p.Store.Brief(id)
}

// published says whether the decision log holds the publish act of the
// brief id: the service took its send.
func (p *Publisher) published(id string) (bool, error) {
	all, err := p.Store.Decisions().All()
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(all, func(d store.Decision) bool { return d.Act == store.ActPublish && d.Brief == id }), nil
}

// stopped writes into the brief id that the service stopped its email,
// with ErrAborted: some may have got it, so it is never logged as
// published here, and never sent again. A set time is over with it.
func (p *Publisher) stopped(id string, state State) (store.Brief, error) {
	if err := p.step(id, func(b *store.Brief) {
		b.Stopped, b.Step = true, store.StepSending
		if state.Link != "" {
			b.Link = state.Link
		}
	}); err != nil {
		return store.Brief{}, err
	}
	b, err := p.Store.Brief(id)
	if err != nil {
		return b, err
	}
	return b, ErrAborted
}

// settled writes how the post stands in the service into the brief.
func (p *Publisher) settled(id string, state State) (store.Brief, error) {
	if state.Status == StatusAborted {
		return p.stopped(id, state)
	}
	err := p.step(id, func(b *store.Brief) {
		// The service took the send, so nothing puts the copy back, and
		// one it had stopped goes on.
		b.Copied, b.Stopped = nil, false
		switch state.Status {
		case StatusScheduled:
			// A send for now is scheduled for now in the service until
			// it goes: it is on its way, not waiting for a time.
			b.Step = store.StepScheduled
			if !state.SendAt.After(p.Store.Now().Add(time.Minute)) {
				b.Step = store.StepSending
			}
		case StatusSending:
			// Its email may still fail, so it is not sent yet.
			b.Step = store.StepSending
		case StatusCompleted:
			b.Step = store.StepSent
		}
		if !state.SendAt.IsZero() {
			b.SendAt = state.SendAt
		}
		if state.Link != "" {
			b.Link = state.Link
		}
	})
	if err != nil {
		return store.Brief{}, err
	}
	return p.Store.Brief(id)
}

// Settle reads how a brief that is sending or scheduled stands, and
// writes it, once it went out its link. ErrNeverArrived for a send the
// service never got, which opens the brief again.
func (p *Publisher) Settle(ctx context.Context, id string) (store.Brief, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, err := p.Store.Brief(id)
	if err != nil || b.Post == "" || (b.Step != store.StepSending && b.Step != store.StepScheduled && b.Link == "") {
		return b, err
	}
	state, err := p.Service.Read(ctx, b.Post)
	if err != nil {
		return b, err
	}
	if state.Status == StatusAborted {
		return p.stopped(id, state)
	}
	if state.Status == StatusDraft {
		sent, err := p.published(id)
		if err != nil || sent || !neverSent(state) || b.Step != store.StepSending || mayLand(b, p.Store.Now()) {
			return b, err
		}
		// Sending was asked for longer ago than a send can take, and the
		// service has the post as a draft with no send time, and no publish
		// line says it took the send: the ask never arrived. Nobody got it,
		// so the brief is open again, and Publish can ask first and send it.
		// Left as it was, it said Sending for good: Publish refuses a brief
		// that is out, and so does every act on it.
		if b, err = p.reopened(id); err != nil {
			return b, err
		}
		return b, ErrNeverArrived
	}
	if b.Step == store.StepSending {
		// A send whose answer was lost is found sent here: its act is
		// written now, once.
		_, md, err := PostOf(p.Store, &b)
		if err != nil {
			return b, err
		}
		if err := p.logged(id, md); err != nil {
			return b, err
		}
	}
	return p.settled(id, state)
}

// Test sends the brief id to the test address only, as a post of its
// own, so the draft stays as it is. It is the very email Send now would
// send, dated today, and a brief that went out is the email as it went:
// only where it goes differs, as Tim asked on 11 December 2026, when a
// test dated by the send day read 14 December on the 11th, and what the
// service writes before its subject to mark it a test. The address the
// test went to is the service's to choose.
func (p *Publisher) Test(ctx context.Context, id string) (SentTest, error) {
	b, err := p.Store.Brief(id)
	if err != nil {
		return SentTest{}, err
	}
	day := p.Store.Now()
	if b.Out() {
		// Not out without a day it went: a brief sent before the email
		// was kept is made again for that day.
		day = b.SendAt
	}
	post, _, err := PostAt(p.Store, &b, day)
	if err != nil {
		return SentTest{}, err
	}
	if b.Out() && b.Sent != nil {
		// A brief that went out is tested as it went, so Tim can see
		// again what his readers got, as often as he likes, and they
		// never get it twice, as he picked on 11 December 2026.
		post.Subject, post.HTML = b.Sent.Subject, b.Sent.HTML
	}
	sent, err := p.Service.Test(ctx, post)
	if err != nil {
		return SentTest{}, fmt.Errorf("the test email could not be sent: %w", err)
	}
	return sent, nil
}
