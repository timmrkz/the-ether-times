package publish

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"ethertimes/internal/brief"
	"ethertimes/internal/store"
)

// Network is a social network the brief is told on as a thread, post by
// post: X in internal/publish/x and Farcaster in
// internal/publish/farcaster. A network says what each post costs, and
// the thread holds that from the network's monthly budget before the
// call: on X every post costs money, on Farcaster none does.
type Network interface {
	// Name is the network as Brief.Threads and the budgets name it,
	// store.PaidX for X, and Title as people do, X.
	Name() string
	Title() string
	// Fits says whether text is one post as it is, and Fit cuts text to
	// one post: short, as every post may be, or long, as the account may
	// post when the network takes it, X Premium's or any account's long
	// cast on Farcaster. A long post refused is posted again short.
	Fits(text string, long bool) bool
	Fit(text string, long bool) string
	// Takes says why the network refuses text whatever its length, nil
	// when it takes it: X a second cashtag. The app never changes the
	// words for it, as the user asked on 21 December 2026. It publishes
	// nothing until they did, see threadsOf.
	Takes(text string) error
	// Cost is what posting text costs, and FindCost the most looking a
	// post up costs, in millionths of a dollar.
	Cost(text string) int64
	FindCost() int64
	// Post posts text, as a reply to replyTo when it is not empty, and
	// gives its ID. It cannot be taken back. ErrDuplicate is a post the
	// network refused as saying what the account said a moment ago, and
	// ErrTooLong one it refused as longer than the account may post. An
	// error that is not ErrNotOut leaves open whether the post is out.
	Post(ctx context.Context, text, replyTo string) (string, error)
	// Find gives the ID of the account's own post of text, the reply to
	// replyTo when it is not empty, or "" for none. It looks among the
	// account's latest posts, and all says it saw every one that could be
	// the post, so one not found is not out.
	Find(ctx context.Context, text, replyTo string) (id string, all bool, err error)
}

// Budget is a paid API's month, as collect.Budgets holds it for the
// whole app: Hold sets aside up to most for one call, and Spend counts
// what it cost and gives back the rest.
type Budget interface {
	Hold(most int64) int64
	Spend(held, spent int64)
}

// ErrDuplicate is a post a network refused as saying the same as one the
// account made a moment ago: most likely this very post, made by a call
// whose answer was lost.
var ErrDuplicate = errors.New("the network already has a post that says the same")

// ErrTooLong is a post a network refused as longer than the account may
// post, one that does not pay for long posts.
var ErrTooLong = errors.New("the post is longer than the account may post")

// ErrNotDue is a thread asked to post before its brief is out: never
// before the newsletter service took the send, or PostOnly published it
// with no email, and never before the time it goes.
var ErrNotDue = errors.New("the brief's thread is posted once its email went out")

// Shareable says why the threads of the brief id may not be posted now,
// nil when they may: its email out, or sent now and on its way, see
// store.Brief.Due, and its publish line in the decision log, which the
// newsletter service taking the send writes, or Mark sent, or PostOnly
// with no email. Share, and the app before it starts one, ask it, so
// the rule is one.
func (p *Publisher) Shareable(id string) error {
	b, err := p.Store.Brief(id)
	if err != nil {
		return err
	}
	if !b.Due(p.Store.Now()) {
		return ErrNotDue
	}
	took, err := p.published(id)
	if err != nil {
		return err
	}
	if !took {
		return fmt.Errorf("%w, and the newsletter service has not taken the email yet", ErrNotDue)
	}
	return nil
}

// ErrNoNetwork is a brief to post on social networks alone with none
// set up and switched on.
var ErrNoNetwork = errors.New("no social network is switched on and set up under Publish to in Settings")

// PostOnly publishes the brief id on the social networks alone, with no
// email, as the user chose on 19 December 2026: a brief is made every
// day, and each place switched on gets it by its own rules, whether an
// email goes out or not. want is the Version of the brief the user
// agreed to, "" for any, as in Send. The brief is marked sent now, its
// email kept as it would have gone, and its threads frozen as they are,
// and the act is a line of the decision log as a send is, so Share may
// post them. It posts nothing itself.
func (p *Publisher) PostOnly(id, want string) (store.Brief, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	release, err := p.Store.Hold(id)
	if err != nil {
		return store.Brief{}, err
	}
	defer release()
	b, err := p.Store.Brief(id)
	if err != nil {
		return b, err
	}
	if b.Out() {
		return b, ErrOut
	}
	now := p.Store.Now()
	post, md, out, err := postAt(p.Store, &b, now)
	if err != nil {
		return b, err
	}
	if want != "" && Version(post) != want {
		return b, ErrChanged
	}
	threads, err := p.threadsOf(out)
	if err != nil {
		return b, err
	}
	if len(threads) == 0 {
		return b, ErrNoNetwork
	}
	sent := &store.Email{Subject: post.Subject, HTML: post.HTML, NoEmail: true, Tags: out.Tagged()}
	p.Store.Read(func(d *store.Data) { sent.Cap = brief.CapOf(d, &b) })
	// Logged first: a step that fails after it is taken again by the
	// next press, and the log is never written twice, see logged.
	if err := p.logged(id, md); err != nil {
		return b, err
	}
	if err := p.step(id, func(b *store.Brief) {
		b.Step, b.SendAt, b.Sent, b.Threads = store.StepSent, now, sent, threads
	}); err != nil {
		return b, err
	}
	return p.Store.Brief(id)
}

// spent is a thread n's budget for the month has no room for.
func spent(n Network) error {
	return fmt.Errorf("this month's budget for %s is spent, so the rest of the thread was not posted. Raise it in Settings", n.Title())
}

// threadsOf is the brief out as a thread on each network the app is
// signed in to, every post fitted to it: long, as the user's account
// pays for, X Premium since 19 December 2026, and short beside it, for
// when the network refuses the long one. A post a network does not take,
// see Network.Takes, is an error, before anything goes out.
func (p *Publisher) threadsOf(out brief.Brief) ([]store.Thread, error) {
	if p.Networks == nil {
		return nil, nil
	}
	var threads []store.Thread
	for _, n := range p.Networks() {
		long := brief.Thread(out, n.Name(), func(text string) bool { return n.Fits(text, true) })
		short := brief.Thread(out, n.Name(), func(text string) bool { return n.Fits(text, false) })
		if len(long) == 0 || len(short) != len(long) {
			continue
		}
		t := store.Thread{Network: n.Name()}
		for j, text := range long {
			if err := n.Takes(text); err != nil {
				return nil, err
			}
			post := store.ThreadPost{Text: n.Fit(text, true)}
			if cut := n.Fit(short[j], false); cut != post.Text {
				post.Short = cut
			}
			t.Posts = append(t.Posts, post)
		}
		threads = append(threads, t)
	}
	return threads, nil
}

// Share posts the threads of the brief id, once the newsletter service
// took its send, or PostOnly published it with no email: never before,
// and never in place of an email, whose step it never touches. A thread is posted a post at a time, each a
// reply to the one before. A post is marked asked before its call and
// gets its ID after, and one asked for with no ID is looked for before
// it is posted again, so a Share cut off and run again goes on where it
// stopped and posts nothing twice. Why a thread stopped is kept in it,
// and the next Share tries again. It gives the brief as it is then.
func (p *Publisher) Share(ctx context.Context, id string) (store.Brief, error) {
	p.sharing.Lock()
	defer p.sharing.Unlock()
	if err := p.Shareable(id); err != nil {
		b, _ := p.Store.Brief(id)
		if errors.Is(err, ErrNotDue) {
			return b, nil
		}
		return b, err
	}
	b, err := p.Store.Brief(id)
	if err != nil {
		return b, err
	}
	var errs []error
	for i, t := range b.Threads {
		if t.Posted() {
			continue
		}
		n := p.network(t.Network)
		if n == nil {
			// Signed out since Publish: said on the thread, kept for
			// when it is signed in again.
			errs = append(errs, p.failed(id, i, notOn(t.Network)))
			continue
		}
		if err := p.thread(ctx, id, i, n); err != nil {
			errs = append(errs, p.failed(id, i, err))
		}
	}
	b, err = p.Store.Brief(id)
	if err != nil {
		return b, err
	}
	return b, errors.Join(errs...)
}

// network is the network named name that the app is signed in to now.
func (p *Publisher) network(name string) Network {
	if p.Networks == nil {
		return nil
	}
	for _, n := range p.Networks() {
		if n.Name() == name {
			return n
		}
	}
	return nil
}

// notOn is a thread whose network the app is signed out of, or that is
// switched off.
func notOn(network string) error {
	return fmt.Errorf("the app is not signed in to %s, or it is switched off. Set it up under Publish to in Settings, then press Post the rest", store.NetworkTitle(network))
}

// ErrPosting is a post reworded while a thread is posting.
var ErrPosting = errors.New("the brief is being posted, so its words can't be changed now")

// Reword gives the post the thread of the brief id on network stopped at
// the words text, so a post the network refused goes out in the user's
// own words by the next Share, as they asked on 21 December 2026. Empty
// words are those it was last asked for with again. It posts nothing. The
// words are kept as typed, and never cut to a shorter post, see thread.
// Those n would refuse are said on the thread, as why it stopped is.
// Posts that are out, and those after the next, stay.
func (p *Publisher) Reword(id, network, text string) error {
	if !p.sharing.TryLock() {
		return ErrPosting
	}
	defer p.sharing.Unlock()
	n := p.network(network)
	if n == nil {
		return notOn(network)
	}
	return p.Store.UpdateBrief(id, func(b *store.Brief) error {
		for i := range b.Threads {
			t := &b.Threads[i]
			j := t.Stopped()
			if t.Network != network || j < 0 {
				continue
			}
			post := &t.Posts[j]
			if post.Was == "" {
				post.Was = post.Text
			}
			post.Text, t.Failed = strings.TrimSpace(text), ""
			if post.Text == "" {
				post.Text = post.Was
			}
			if err := refuses(n, post.Text); err != nil {
				t.Failed = err.Error()
			}
			return nil
		}
		return fmt.Errorf("the brief has no post on %s that stopped", store.NetworkTitle(network))
	})
}

// reworded says post has words of the user's own since it was last asked
// for, see Reword.
func reworded(post store.ThreadPost) bool { return post.Was != "" && post.Was != post.Text }

// refuses says why n takes no post of text, nil when it does, known
// before a call that costs money.
func refuses(n Network, text string) error {
	if err := n.Takes(text); err != nil {
		return err
	}
	if !n.Fits(text, true) {
		return fmt.Errorf("the post is longer than %s takes", n.Title())
	}
	return nil
}

// failed keeps why the thread i of the brief id stopped, and gives err.
func (p *Publisher) failed(id string, i int, err error) error {
	_ = p.step(id, func(b *store.Brief) {
		if i < len(b.Threads) {
			b.Threads[i].Failed = err.Error()
		}
	})
	return err
}

// thread posts what is left of the thread i of the brief id on n. Once
// n refuses a post as too long, it and the posts after it are posted
// short, each Short written over its Text first, so the thread keeps
// what was posted. Words the user gave the post it stopped at have no
// Short: the app never cuts theirs, so refused as too long they stop
// the thread. Nor do they go out while the post may be out in the words
// before, its answer lost and too many newer posts to look past: the
// network refuses the same words twice, and no others.
func (p *Publisher) thread(ctx context.Context, id string, i int, n Network) error {
	b, err := p.Store.Brief(id)
	if err != nil {
		return err
	}
	posts := b.Threads[i].Posts
	replyTo, short := "", false
	for j, post := range posts {
		if post.ID != "" {
			replyTo = post.ID
			continue
		}
		got := ""
		if post.Asked {
			// Asked for before, and its answer never came back: it may
			// be there, in the words it was asked for with.
			var all bool
			if got, all, err = p.find(ctx, n, cmp.Or(post.Was, post.Text), replyTo); err != nil {
				return err
			}
			post.Unanswered = post.Unanswered && !all
			switch {
			case got != "" && post.Was != "":
				post.Text, post.Short = post.Was, ""
			case got == "" && post.Unanswered && reworded(post):
				return fmt.Errorf("%s never answered when the post was asked for, so it may be out in the words before, though it is not among the latest posts. Empty its words to post those, which %s refuses if they are out", n.Title(), n.Title())
			}
		}
		if reworded(post) {
			post.Short = ""
		}
		if got == "" {
			if err := refuses(n, post.Text); err != nil {
				return err
			}
		}
		for got == "" {
			if short && post.Short != "" {
				post.Text, post.Short, post.Was = post.Short, "", ""
				if err := p.step(id, func(b *store.Brief) { b.Threads[i].Posts[j] = post }); err != nil {
					return err
				}
			}
			got, err = p.post(ctx, id, i, j, n, post, replyTo)
			if errors.Is(err, ErrTooLong) && !short && post.Short != "" {
				short = true
				continue
			}
			if err != nil {
				return err
			}
		}
		if err := p.step(id, func(b *store.Brief) {
			post.ID, post.Asked, post.Was, post.Unanswered = got, true, "", false
			b.Threads[i].Posts[j] = post
			b.Threads[i].Failed = ""
		}); err != nil {
			return err
		}
		if p.Posted != nil {
			p.Posted(id)
		}
		replyTo = got
	}
	return nil
}

// post posts the post j of the thread i of the brief id on n, marked
// asked and unanswered first, with its cost held from the month before
// the call and spent once it has an ID. One surely not out is as
// unanswered as it was before the call.
func (p *Publisher) post(ctx context.Context, id string, i, j int, n Network, post store.ThreadPost, replyTo string) (string, error) {
	text := post.Text
	budget := p.budget(n)
	cost := n.Cost(text)
	held := budget.Hold(cost)
	paid := int64(0)
	// What was held goes back to the month whatever happens, a panic in
	// the call too, which the app's recover catches with the month held.
	defer func() { budget.Spend(held, paid) }()
	if held < cost {
		return "", spent(n)
	}
	asked := post
	asked.Asked, asked.Was, asked.Unanswered = true, "", true
	if err := p.step(id, func(b *store.Brief) { b.Threads[i].Posts[j] = asked }); err != nil {
		return "", err
	}
	got, err := n.Post(ctx, text, replyTo)
	if !post.Unanswered && (errors.Is(err, ErrNotOut) || errors.Is(err, ErrTooLong) || errors.Is(err, ErrDuplicate)) {
		if err := p.step(id, func(b *store.Brief) { b.Threads[i].Posts[j].Unanswered = false }); err != nil {
			return "", err
		}
	}
	if errors.Is(err, ErrDuplicate) {
		// Most likely this very post, whose answer was lost.
		got, _, err = p.find(ctx, n, text, replyTo)
		if err == nil && got == "" {
			err = fmt.Errorf("%s refused a post as said already, and it is not among the account's latest posts", n.Title())
		}
	}
	if err != nil {
		return "", err
	}
	paid = cost
	return got, nil
}

// find looks for the post text on n, its cost held from the month first
// and spent whether it found the post or not, since the look up is paid
// either way. It spends the most a look up costs, never less.
func (p *Publisher) find(ctx context.Context, n Network, text, replyTo string) (id string, all bool, err error) {
	budget := p.budget(n)
	cost := n.FindCost()
	held := budget.Hold(cost)
	paid := int64(0)
	defer func() { budget.Spend(held, paid) }()
	if held < cost {
		return "", false, spent(n)
	}
	paid = cost
	return n.Find(ctx, text, replyTo)
}

// budget is n's month, or none at all, which has room for nothing.
func (p *Publisher) budget(n Network) Budget {
	if p.Budgets == nil {
		return noBudget{}
	}
	return p.Budgets(n.Name())
}

// noBudget is a month with no room.
type noBudget struct{}

func (noBudget) Hold(int64) int64   { return 0 }
func (noBudget) Spend(int64, int64) {}
