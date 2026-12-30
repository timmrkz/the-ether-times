package publish

// Handing the brief to a service with no way for an app to post. Substack
// takes posts only in its own editor, so the brief goes there by the
// clipboard: its subject and its email, each copied from the preview
// and pasted by Tim, who sends it from Substack. The app cannot send it
// twice, since it sends nothing, and it learns that the brief went out when Tim says so, from the
// service's public feed, which names the post and its page. See
// docs/decisions/2026-12-17-publishing-on-substack.md.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"ethertimes/internal/brief"
	"ethertimes/internal/store"
)

// Finder finds a post the service published since since under the
// subject subject, its page and when it went out, "" for none yet.
type Finder interface {
	Find(ctx context.Context, subject string, since time.Time) (link string, at time.Time, err error)
}

// ErrNotFound is a brief marked sent that the service's feed does not
// show: Tim may have sent it under another title, or scheduled it, so
// he is asked before it is marked sent without its page.
var ErrNotFound = errors.New("its feed shows no post of that title since the email was copied")

// ErrUnread is a feed that could not be read: Tim is asked too.
var ErrUnread = errors.New("its feed could not be read")

// ErrNotCopied is a brief marked sent before its email was copied.
var ErrNotCopied = errors.New("copy the email first, then paste it into a new post and send it there")

// Lead is how long before the email was copied a post found on the feed
// may be dated and still be the brief's, for a clock that is behind.
const Lead = 10 * time.Minute

// ForClipboard gives the brief id for a copy from the preview, whatever
// Settings publishes to: its subject, or with email its email too, and
// its Markdown for a paste that takes only text. A copy that hands the
// brief over is CopySubject or CopyEmail. Any other is the user's own, to
// paste where they like, and moves nothing, see shown. So is one that
// waited for a send, which the brief went out by meanwhile.
func (p *Publisher) ForClipboard(id string, email bool) (post Post, md string, err error) {
	hands, err := p.hands(id)
	if err != nil {
		return Post{}, "", err
	}
	if hands {
		if email {
			post, md, err = p.CopyEmail(id)
		} else {
			post, err = p.CopySubject(id)
		}
		if !errors.Is(err, ErrOut) {
			return post, md, err
		}
	}
	return p.shown(id)
}

// hands says a copy of the brief id hands it to the service: Substack is
// switched on, and the brief is the newest and not out yet.
func (p *Publisher) hands(id string) (bool, error) {
	b, err := p.Store.Brief(id)
	if err != nil {
		return false, err
	}
	var on bool
	p.Store.Read(func(d *store.Data) { on = d.On(store.PublishSubstack) })
	if !on || b.Out() {
		return false, nil
	}
	err = p.Store.Newest(id)
	if errors.Is(err, store.ErrEarlier) {
		return false, nil
	}
	return err == nil, err
}

// shown gives the brief id as the preview shows it, and its Markdown for
// a paste that takes only text: what went out, once it is out, and until
// then the brief as it is, dated as the preview is, see brief.GoesOut. It writes nothing and waits
// for no send, so the brief is copied whatever Settings publishes to.
func (p *Publisher) shown(id string) (Post, string, error) {
	b, err := p.Store.Brief(id)
	if err != nil {
		return Post{}, "", err
	}
	post, md, err := PostAt(p.Store, &b, brief.GoesOut(p.Store, &b))
	if err != nil || !b.Out() || b.Sent == nil {
		return post, md, err
	}
	post.Subject, post.HTML = b.Sent.Subject, b.Sent.HTML
	if b.Sent.Markdown != "" {
		md = b.Sent.Markdown
	}
	return post, md, nil
}

// CopySubject gives the brief id as it would go out now, for its subject
// to be put on the clipboard. It writes nothing: the email copied is
// what is kept, see CopyEmail.
func (p *Publisher) CopySubject(id string) (Post, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, post, _, _, err := p.now(id)
	if err != nil {
		return post, err
	}
	if b.Step == store.StepEmailCopied && b.Sent != nil {
		// The email copied before stays the one marked sent, and its
		// subject the one Mark sent looks for on the feed.
		post.Subject = b.Sent.Subject
	}
	return post, nil
}

// CopyEmail gives the brief id as it would go out now, and its Markdown
// for a paste that takes only text, and keeps the email as it was copied,
// which is the one marked sent, and its threads with it, as a send
// through Ghost keeps them, see Send.
func (p *Publisher) CopyEmail(id string) (Post, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, post, md, out, err := p.now(id)
	if err != nil {
		return post, md, err
	}
	sent := &store.Email{Subject: post.Subject, HTML: post.HTML, Markdown: md, Order: brief.InOrder(&b), Tags: out.Tagged()}
	p.Store.Read(func(d *store.Data) { sent.Cap = brief.CapOf(d, &b) })
	at := p.Store.Now()
	threads, err := p.threadsOf(out)
	if err != nil {
		return post, md, err
	}
	return post, md, p.step(id, func(b *store.Brief) {
		b.Step, b.SendAt, b.Sent, b.Threads = store.StepEmailCopied, at, sent, threads
	})
}

// now is the brief id, not out yet, as it would go out now, and as the
// threads are made from it.
func (p *Publisher) now(id string) (store.Brief, Post, string, brief.Brief, error) {
	b, err := p.Store.Brief(id)
	if err != nil {
		return b, Post{}, "", brief.Brief{}, err
	}
	if b.Out() {
		return b, Post{}, "", brief.Brief{}, ErrOut
	}
	post, md, out, err := postAt(p.Store, &b, p.Store.Now())
	return b, post, md, out, err
}

// MarkSent marks the brief id sent, the email copied last as what went
// out, and the stories in it as the ones the brief sent, see
// store.Brief.WentAsCopied. The post is looked for on the service's feed by its subject, and
// its page kept as the brief's link. A post the feed does not show is
// ErrNotFound, unless anyway, when the brief is marked sent without its
// page. The act is a line of the decision log, as a send through Ghost is.
func (p *Publisher) MarkSent(ctx context.Context, id string, f Finder, anyway bool) (store.Brief, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, err := p.copied(id)
	if err != nil {
		return b, err
	}
	return p.markSent(ctx, b, f, anyway)
}

// Look looks on the service's feed for the brief id, whose email was
// copied, before a collection, and says whether it is marked sent now,
// see MarkSent. With Ghost switched on too, a post found is one of two
// places the brief goes to: its page is kept, Brief.Substack, and the
// brief stays open until Ghost sent it, issue 496. Once its day is over
// the next brief begins and Ghost sends it no more, see store.Brief.Over,
// so what went out on the service alone is marked sent then.
func (p *Publisher) Look(ctx context.Context, id string, f Finder) (sent bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, err := p.copied(id)
	if err != nil {
		return false, err
	}
	var ghost bool
	p.Store.Read(func(d *store.Data) { ghost = d.On(store.PublishGhost) })
	if !ghost || b.Over(p.Store.Now()) {
		_, err := p.markSent(ctx, b, f, false)
		return err == nil, err
	}
	if b.Substack != "" {
		return false, nil
	}
	link, _, err := find(ctx, b, f)
	if err != nil {
		return false, err
	}
	return false, p.step(id, func(b *store.Brief) { b.Substack = link })
}

// copied is the brief id, whose email was copied and which is not out.
func (p *Publisher) copied(id string) (store.Brief, error) {
	b, err := p.Store.Brief(id)
	switch {
	case err != nil:
		return b, err
	case b.Out():
		return b, ErrOut
	case b.Step != store.StepEmailCopied || b.Sent == nil:
		return b, ErrNotCopied
	}
	return b, nil
}

// find is the page of the brief b on the service's feed and when it went
// out, ErrNotFound for none and ErrUnread when the feed cannot be read.
// A page found before stands for one the feed shows no more.
func find(ctx context.Context, b store.Brief, f Finder) (link string, at time.Time, err error) {
	link, at, err = f.Find(ctx, b.Sent.Subject, b.SendAt.Add(-Lead))
	switch {
	case link != "":
		return link, at, nil
	case b.Substack != "":
		return b.Substack, b.SendAt, nil
	case err != nil:
		return "", at, fmt.Errorf("%w: %w", ErrUnread, err)
	}
	return "", at, ErrNotFound
}

// markSent is MarkSent of the brief b, copied, with p.mu held.
func (p *Publisher) markSent(ctx context.Context, b store.Brief, f Finder, anyway bool) (store.Brief, error) {
	id := b.ID
	link, at, err := find(ctx, b, f)
	if err != nil && !anyway {
		return b, err
	}
	if at.IsZero() {
		at = p.Store.Now()
	}
	// The act is logged with the Markdown of the email copied, which is
	// what Tim pasted and sent, whatever changed in the brief since.
	if err := p.logged(id, b.Sent.Markdown); err != nil {
		return b, err
	}
	if err := p.step(id, func(b *store.Brief) {
		b.WentAsCopied()
		b.Step, b.SendAt, b.Link = store.StepSent, at, link
		// The page there is the brief's own now, not one beside Ghost's.
		b.Substack = ""
	}); err != nil {
		return b, err
	}
	return p.Store.Brief(id)
}

// SameTitle says two titles are one, as a feed may give back a title
// with its spaces or its case changed, or its quotes and dashes made
// typographic, the brief's own subject being {weekday}'s brief.
func SameTitle(a, b string) bool {
	return strings.EqualFold(plainTitle(a), plainTitle(b))
}

// typographic turns the quotes and dashes an editor may set back into
// the ones typed on a keyboard.
var typographic = strings.NewReplacer("\u2018", "'", "\u2019", "'", "\u201c", `"`, "\u201d", `"`, "\u2013", "-", "\u2014", "-", "\u00a0", " ")

func plainTitle(s string) string {
	return strings.Join(strings.Fields(typographic.Replace(s)), " ")
}
