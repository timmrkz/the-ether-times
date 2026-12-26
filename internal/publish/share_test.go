package publish

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// network stands in for X: it keeps every post it took, refuses a post
// that says what one before said, finds a reply by the post it answers,
// whatever its words, as X's look up does, and loses the answer of a post
// named in lose, as a dropped connection loses it. A post named in fail is
// refused outright. A post is 280 letters, 2000 long, and with
// shortOnly a post over 280 is refused as too long, counted in tooLong.
type network struct {
	mu        sync.Mutex
	posts     []netPost
	lose      map[string]bool
	fail      map[string]bool
	finds     int
	shortOnly bool
	tooLong   int
	// buried is a look up that finds nothing: newer posts came over the
	// one looked for.
	buried bool
	// banned is a word a post may not hold.
	banned string
}

var errBanned = errors.New("not that word")

type netPost struct{ id, text, replyTo string }

func (n *network) Name() string          { return store.PaidX }
func (n *network) Title() string         { return "X" }
func (n *network) Fits(text string) bool { return len(text) <= netMost(true) }
func (n *network) Fit(text string, long bool) string {
	return text[:min(len(text), netMost(long))]
}
func (n *network) Takes(text string) error {
	if n.banned != "" && strings.Contains(text, n.banned) {
		return errBanned
	}
	return nil
}
func (n *network) Cost(text string) int64 { return 15_000 }
func (n *network) FindCost() int64        { return 60_000 }

// netMost is the most letters of a post on network, long or not.
func netMost(long bool) int {
	if long {
		return 2000
	}
	return 280
}
func (n *network) said() []netPost {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]netPost(nil), n.posts...)
}
func (n *network) Post(_ context.Context, text, replyTo string) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.fail[text] {
		delete(n.fail, text)
		return "", NotOut(errors.New("X could not be reached"))
	}
	if n.shortOnly && len(text) > 280 {
		n.tooLong++
		return "", fmt.Errorf("X says: too long: %w", ErrTooLong)
	}
	for _, p := range n.posts {
		if p.text == text {
			return "", ErrDuplicate
		}
	}
	id := fmt.Sprint(100 + len(n.posts))
	n.posts = append(n.posts, netPost{id, text, replyTo})
	if n.lose[text] {
		delete(n.lose, text)
		return "", errors.New("the connection to X was cut")
	}
	return id, nil
}

func (n *network) Find(_ context.Context, text, replyTo string) (string, bool, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.finds++
	if n.buried {
		return "", false, nil
	}
	for _, p := range n.posts {
		if p.replyTo == replyTo && (replyTo != "" || p.text == text) {
			return p.id, true, nil
		}
	}
	return "", true, nil
}

// month is a budget with room for room, counting what was spent.
type month struct {
	mu          sync.Mutex
	room, spent int64
}

func (m *month) Hold(most int64) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	take := min(most, m.room)
	m.room -= take
	return take
}

func (m *month) Spend(held, spent int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.room += held - spent
	m.spent += spent
}

// fourStories is a brief of four stories, past its send time, sent
// through a Publisher signed in to n with the month m.
func fourStories(t *testing.T, n *network, m *month) (*Publisher, *oneGhost, string) {
	t.Helper()
	st, b, _ := pastSendTime(t)
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		for _, id := range []string{"blobs", "fork", "fees", "bridge"} {
			b.Stories = append(b.Stories, store.Story{ID: id, Headline: id,
				Drafts: []store.Draft{{Headline: "The " + id + " story", Blurb: "What happened to the " + id + "."}}})
			b.Order = append(b.Order, id)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ghost := &oneGhost{}
	p := &Publisher{Store: st, Service: ghost, Networks: func() []Network { return []Network{n} },
		Budgets: func(api string) Budget {
			if api != store.PaidX {
				t.Errorf("the thread spent from %s's month", api)
			}
			return m
		}}
	return p, ghost, b.ID
}

// send sends the brief id now, as the box showed it.
func send(t *testing.T, p *Publisher, id string) store.Brief {
	t.Helper()
	b, err := p.Store.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	post, _, err := PostAt(p.Store, &b, p.Store.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, err = p.Send(context.Background(), id, time.Time{}, Version(post))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Publish keeps the brief's thread as it was when Publish was pressed,
// and Share posts it once Ghost took the send: the brief's first story,
// then a reply for each other story, each to the one before, every post
// paid from X's month. Share run again posts nothing more.
func TestTheThreadIsPostedOnceTheEmailWentOut(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, ghost, id := fourStories(t, n, m)
	b := send(t, p, id)
	if ghost.sent == nil || len(b.Threads) != 1 || len(b.Threads[0].Posts) != 4 {
		t.Fatalf("sent %v, the brief keeps the threads %+v", ghost.sent != nil, b.Threads)
	}
	if first := b.Threads[0].Posts[0].Text; first != "The blobs story\n\nWhat happened to the blobs." {
		t.Errorf("the first post says %q", first)
	}
	if len(n.said()) != 0 {
		t.Fatal("Send posted on X itself")
	}
	b, err := p.Share(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	said := n.said()
	if len(said) != 4 || said[0].replyTo != "" || said[1].text != "The fork story\n\nWhat happened to the fork." {
		t.Fatalf("X took %+v", said)
	}
	for i := 1; i < len(said); i++ {
		if said[i].replyTo != said[i-1].id {
			t.Errorf("post %d answers %s, want %s", i, said[i].replyTo, said[i-1].id)
		}
	}
	if !b.Threads[0].Posted() || b.Threads[0].Failed != "" || m.spent != 4*15_000 {
		t.Errorf("the brief keeps %+v, the month spent %d", b.Threads, m.spent)
	}
	if b.Step != store.StepSent {
		t.Errorf("posting changed the email's step to %s", b.Step)
	}
	if _, err := p.Share(context.Background(), id); err != nil || len(n.said()) != 4 {
		t.Errorf("Share again gave %v and X holds %d posts", err, len(n.said()))
	}
}

// A post whose answer was lost stops the thread, and the next Share
// looks for it before it posts it again, and goes on from it. A post X
// refused stops the thread and says why on it, and the next Share goes
// on from there. A post X refused as said already is found rather than
// taken for a failure.
func TestAThreadCutOffGoesOnAndPostsNothingTwice(t *testing.T) {
	t.Parallel()
	n, m := &network{lose: map[string]bool{}, fail: map[string]bool{}}, &month{room: 1_000_000}
	p, _, id := fourStories(t, n, m)
	b := send(t, p, id)
	posts := b.Threads[0].Posts
	n.lose[posts[1].Text] = true
	n.fail[posts[2].Text] = true
	b, err := p.Share(context.Background(), id)
	if err == nil || !strings.Contains(b.Threads[0].Failed, "cut") {
		t.Fatalf("a lost answer gave %v, the thread says %q", err, b.Threads[0].Failed)
	}
	if got := b.Threads[0].Posts; got[1].ID != "" || !got[1].Asked || got[2].Asked {
		t.Fatalf("after a lost answer the thread keeps %+v", got)
	}
	// The lost post is found, not posted again, and the next is refused.
	b, err = p.Share(context.Background(), id)
	if err == nil || !strings.Contains(b.Threads[0].Failed, "could not be reached") || b.Threads[0].Posts[1].ID == "" || n.finds != 1 {
		t.Fatalf("gave %v, the thread keeps %+v after %d look ups", err, b.Threads[0], n.finds)
	}
	if _, err := p.Share(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	said := n.said()
	// The refused post was asked for too, so it is looked for first:
	// a refusal reads the same as an answer lost on its way.
	if len(said) != 4 || n.finds != 2 {
		t.Fatalf("X holds %d posts after %d look ups, want 4 after 2: %+v", len(said), n.finds, said)
	}
	b, _ = p.Store.Brief(id)
	if !b.Threads[0].Posted() || said[2].replyTo != said[1].id || said[3].replyTo != said[2].id || b.Threads[0].Failed != "" {
		t.Errorf("the thread keeps %+v, X holds %+v", b.Threads[0], said)
	}

	// Asked for with its answer lost, and refused as said already when
	// the look up did not see it yet.
	n2, m2 := &network{}, &month{room: 1_000_000}
	p2, _, id2 := fourStories(t, n2, m2)
	first := send(t, p2, id2).Threads[0].Posts[0].Text
	n2.posts = append(n2.posts, netPost{"99", first, ""})
	if b, err := p2.Share(context.Background(), id2); err != nil || b.Threads[0].Posts[0].ID != "99" || len(n2.said()) != 4 {
		t.Errorf("a post said already gave %v, the first post is %+v, X holds %d", err, b.Threads[0].Posts[0], len(n2.said()))
	}
}

// A post the user added by hand, as a reply to the post before, after the
// network refused the app's, is found by Post the rest, whatever its words,
// and not posted a second time.
func TestAPostAddedByHandIsNotPostedAgain(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, _, id := fourStories(t, n, m)
	posts := send(t, p, id).Threads[0].Posts
	n.fail = map[string]bool{posts[3].Text: true}
	if _, err := p.Share(context.Background(), id); err == nil {
		t.Fatal("the last post was not refused")
	}
	n.posts = append(n.posts, netPost{"99", "The bridge story, in my words", n.said()[2].id})
	b, err := p.Share(context.Background(), id)
	if err != nil || !b.Threads[0].Posted() || b.Threads[0].Posts[3].ID != "99" || len(n.said()) != 4 {
		t.Errorf("Post the rest gave %v, X holds %+v, the thread keeps %+v", err, n.said(), b.Threads[0])
	}
}

// The post a thread stopped at goes out in the words the user gave it,
// as a reply to the one before, once, and the posts out before it and
// those after stay. A post whose answer was lost is looked for in the
// words it was asked for with, so rewording never posts it twice, and
// words the network would refuse are refused before a call that costs
// money. Issue 419.
func TestAPostAThreadStoppedAtIsReworded(t *testing.T) {
	t.Parallel()
	n, m := &network{lose: map[string]bool{}, fail: map[string]bool{}}, &month{room: 1_000_000}
	p, _, id := fourStories(t, n, m)
	posts := send(t, p, id).Threads[0].Posts
	reword := func(text string) store.Thread {
		t.Helper()
		if err := p.Reword(id, store.PaidX, text); err != nil {
			t.Fatal(err)
		}
		b, err := p.Store.Brief(id)
		if err != nil {
			t.Fatal(err)
		}
		return b.Threads[0]
	}
	if err := p.Reword(id, store.PaidX, "Not yet"); err == nil {
		t.Error("a post of a thread that never stopped was reworded")
	}
	n.fail[posts[2].Text] = true
	if _, err := p.Share(context.Background(), id); err == nil {
		t.Fatal("the third post was not refused")
	}

	// Words the network would refuse are kept, and say why.
	n.banned = "$ARB"
	if th := reword("Fees in $ARB"); th.Posts[2].Text != "Fees in $ARB" || th.Failed != errBanned.Error() || th.Stopped() != 2 {
		t.Errorf("words not taken left the thread %+v", th)
	}
	spent := m.spent
	if _, err := p.Share(context.Background(), id); !errors.Is(err, errBanned) || len(n.said()) != 2 || m.spent != spent+60_000 {
		t.Errorf("words not taken gave %v, X holds %d posts, spent %d more than the look up", err, len(n.said()), m.spent-spent-60_000)
	}
	if th := reword(strings.Repeat("a", 2001)); !strings.Contains(th.Failed, "longer than X takes") {
		t.Errorf("a post too long says %q", th.Failed)
	}
	// Emptied, the brief's own words are back.
	if th := reword(" \n"); th.Posts[2].Text != posts[2].Text || th.Failed != "" || th.Stopped() != 2 {
		t.Errorf("emptied, the thread keeps %+v", th)
	}
	th := reword("  Fees, in my words ")
	if th.Posts[2].Text != "Fees, in my words" || th.Posts[1] != (store.ThreadPost{Text: posts[1].Text, Asked: true, ID: "101"}) || th.Posts[3] != posts[3] {
		t.Errorf("reworded, the thread keeps %+v", th.Posts)
	}
	b, err := p.Share(context.Background(), id)
	said := n.said()
	if err != nil || !b.Threads[0].Posted() || len(said) != 4 || said[2].text != "Fees, in my words" || said[2].replyTo != said[1].id || said[3].text != posts[3].Text {
		t.Fatalf("gave %v, X holds %+v", err, said)
	}
	if err := p.Reword(id, store.PaidX, "Too late"); err == nil {
		t.Error("a post that is out was reworded")
	}

	// The first post, which only its words find again: out, with its
	// answer lost, it stays as it went, and nothing goes twice.
	n2 := &network{lose: map[string]bool{}}
	p2, _, id2 := fourStories(t, n2, &month{room: 1_000_000})
	first := send(t, p2, id2).Threads[0].Posts[0].Text
	n2.lose[first] = true
	if _, err := p2.Share(context.Background(), id2); err == nil {
		t.Fatal("the first post's answer was not lost")
	}
	for _, words := range []string{"One", "Two"} {
		if err := p2.Reword(id2, store.PaidX, words); err != nil {
			t.Fatal(err)
		}
	}
	b, err = p2.Share(context.Background(), id2)
	if err != nil || len(n2.said()) != 4 || b.Threads[0].Posts[0] != (store.ThreadPost{Text: first, Asked: true, ID: "100"}) {
		t.Errorf("a lost post reworded gave %v, the thread keeps %+v, X holds %+v", err, b.Threads[0].Posts[0], n2.said())
	}
}

// A post whose answer was lost, and that is not among the account's
// latest posts, may still be out: it goes out in no other words, and in
// its own ones the network refuses it as said already. So nothing goes
// out twice, and once the post is found the thread goes on after it.
func TestAPostThatMayBeOutGoesOutInNoOtherWords(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	n := &network{lose: map[string]bool{}, fail: map[string]bool{}, buried: true}
	p, _, id := fourStories(t, n, &month{room: 2_000_000})
	first := send(t, p, id).Threads[0].Posts[0].Text
	reword := func(text string) {
		t.Helper()
		if err := p.Reword(id, store.PaidX, text); err != nil {
			t.Fatal(err)
		}
	}
	n.lose[first] = true
	if _, err := p.Share(ctx, id); err == nil {
		t.Fatal("the first post's answer was not lost")
	}
	stops := func(when, says string) {
		t.Helper()
		if _, err := p.Share(ctx, id); err == nil || !strings.Contains(err.Error(), says) || len(n.said()) != 1 {
			t.Errorf("%s gave %v, X holds %+v", when, err, n.said())
		}
	}
	reword("Mine")
	stops("reworded", "may be out in the words before")
	// A no to the same words, for another reason, says nothing of the
	// post asked for first.
	reword("")
	n.fail[first] = true
	stops("refused as it was asked for again", "could not be reached")
	reword("Mine")
	stops("reworded again", "may be out in the words before")
	reword("")
	stops("in its own words", "refused a post as said already")
	n.buried = false
	reword("Mine")
	if b, err := p.Share(ctx, id); err != nil || len(n.said()) != 4 || b.Threads[0].Posts[0] != (store.ThreadPost{Text: first, Asked: true, ID: "100"}) {
		t.Errorf("found, it gave %v, the thread keeps %+v, X holds %+v", err, b.Threads[0].Posts, n.said())
	}
}

// A post is looked for in the words it was last asked for with, however
// often it was reworded: refused in the brief's words, lost in the next
// and reworded again, it stays as it went out.
func TestAPostIsLookedForInTheWordsItWasLastAskedForWith(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	n := &network{lose: map[string]bool{"One": true}, fail: map[string]bool{}}
	p, _, id := fourStories(t, n, &month{room: 2_000_000})
	n.fail[send(t, p, id).Threads[0].Posts[0].Text] = true
	for _, words := range []string{"One", "Two"} {
		if _, err := p.Share(ctx, id); err == nil {
			t.Fatalf("the thread did not stop before %q", words)
		}
		if err := p.Reword(id, store.PaidX, words); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := p.Share(ctx, id); err != nil || len(n.said()) != 4 || n.said()[0].text != "One" || b.Threads[0].Posts[0].Text != "One" {
		t.Errorf("gave %v, X holds %+v", err, n.said())
	}
}

// The app never cuts the user's own words: longer than the account may
// post, the thread stops and says so, and the brief's shorter post never
// goes out in their place. Emptied before they were asked for, the
// brief's words are back, the shorter ones with them.
func TestWordsOfTheUsersOwnAreNeverCut(t *testing.T) {
	t.Parallel()
	for _, last := range []string{"Shorter", ""} {
		n := &network{shortOnly: true, fail: map[string]bool{}}
		p, _, id := fourStories(t, n, &month{room: 2_000_000})
		longBlurbs(t, p, id, 2)
		posts := send(t, p, id).Threads[0].Posts
		at := slices.IndexFunc(posts, func(post store.ThreadPost) bool { return post.Short != "" })
		share := func() error {
			_, err := p.Share(context.Background(), id)
			return err
		}
		reword := func(text string) {
			t.Helper()
			if err := p.Reword(id, store.PaidX, text); err != nil {
				t.Fatal(err)
			}
		}
		n.fail[posts[at].Text] = true
		if share() == nil {
			t.Fatal("the long post was not refused")
		}
		reword(strings.Repeat("b", 300))
		want := posts[at].Short
		if last != "" {
			want = last
			if err := share(); !errors.Is(err, ErrTooLong) || len(n.said()) != at {
				t.Errorf("300 letters gave %v, X holds %+v", err, n.said())
			}
		}
		reword(last)
		if err := share(); err != nil || len(n.said()) != 4 || n.said()[at].text != want {
			t.Errorf("reworded %q gave %v, X holds %+v, want %q", last, err, n.said(), want)
		}
	}
}

// caster is network under Farcaster's name.
type caster struct{ *network }

func (caster) Name() string  { return store.NetworkFarcaster }
func (caster) Title() string { return "Farcaster" }

// With the threads of two networks stopped, words typed for one go to
// that one alone.
func TestWordsGoToTheNetworkTheyWereTypedFor(t *testing.T) {
	t.Parallel()
	x, casts := &network{fail: map[string]bool{}}, caster{&network{fail: map[string]bool{}}}
	p, _, id := fourStories(t, x, nil)
	p.Networks = func() []Network { return []Network{x, casts} }
	p.Budgets = func(string) Budget { return &month{room: 1_000_000} }
	threads := send(t, p, id).Threads
	x.fail[threads[0].Posts[0].Text], casts.fail[threads[1].Posts[0].Text] = true, true
	if _, err := p.Share(context.Background(), id); err == nil {
		t.Fatal("no thread stopped")
	}
	if err := p.Reword(id, store.NetworkFarcaster, "For Farcaster"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Share(context.Background(), id); err != nil || x.said()[0].text != threads[0].Posts[0].Text || casts.said()[0].text != "For Farcaster" {
		t.Errorf("gave %v, X holds %+v, Farcaster %+v", err, x.said(), casts.said())
	}
}

// Rewording waits for no thread: while one is posting it is refused, and
// signed out it says where to sign in.
func TestAPostIsNotRewordedWhileAThreadIsPosting(t *testing.T) {
	t.Parallel()
	n := &network{}
	p, _, id := fourStories(t, n, &month{room: 0})
	send(t, p, id)
	if _, err := p.Share(context.Background(), id); err == nil {
		t.Fatal("a month with no room posted")
	}
	p.sharing.Lock()
	if err := p.Reword(id, store.PaidX, "Mine"); !errors.Is(err, ErrPosting) {
		t.Errorf("while a thread posts, rewording gave %v", err)
	}
	p.sharing.Unlock()
	if err := p.Reword(id, store.PaidX, "Mine"); err != nil {
		t.Errorf("a post the budget stopped is not reworded: %v", err)
	}
	p.Networks = nil
	if err := p.Reword(id, store.PaidX, "Mine"); err == nil || !strings.Contains(err.Error(), "not signed in to X") {
		t.Errorf("signed out, rewording gave %v", err)
	}
}

// A brief with a post the network does not take is not published, by none
// of the ways there are: the newsletter service is asked for nothing, and
// the brief stays open with the words as they are. The network refusing
// it once the email went out left a thread nobody could mend, on 21
// December 2026.
func TestABriefWithAPostNotTakenIsNotPublished(t *testing.T) {
	t.Parallel()
	n, m := &network{banned: "bridge."}, &month{room: 1_000_000}
	p, ghost, id := fourStories(t, n, m)
	for name, publish := range map[string]func() error{
		"Send":      func() error { _, err := p.Send(context.Background(), id, time.Time{}, ""); return err },
		"PostOnly":  func() error { _, err := p.PostOnly(id, ""); return err },
		"CopyEmail": func() error { _, _, err := p.CopyEmail(id); return err },
	} {
		if err := publish(); !errors.Is(err, errBanned) {
			t.Errorf("%s gave %v, want %v", name, err, errBanned)
		}
		b, err := p.Store.Brief(id)
		if err != nil || b.Step != "" || b.Out() || len(b.Threads) != 0 {
			t.Errorf("%s left the brief %q with %d threads, %v", name, b.Step, len(b.Threads), err)
		}
	}
	if ghost.post.Marker != "" || ghost.sent != nil || len(n.said()) != 0 {
		t.Errorf("Ghost holds %+v and sent %v, X holds %+v", ghost.post, ghost.sent, n.said())
	}
	n.banned = ""
	if b := send(t, p, id); len(b.Threads) != 1 {
		t.Errorf("once X takes it, the brief went out with %d threads", len(b.Threads))
	}
}

// Nothing is posted before Ghost took the send: a brief scheduled for
// later waits, and a brief published while the app was signed in to no
// network has no thread at all.
func TestNoThreadBeforeTheEmailOrWithoutASignIn(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, ghost, id := fourStories(t, n, m)
	ghost.at = time.Date(2026, 12, 10, 13, 0, 0, 0, store.Berlin)
	if err := p.step(id, func(b *store.Brief) {
		b.Step = store.StepScheduled
		b.Threads = []store.Thread{{Network: store.PaidX, Posts: []store.ThreadPost{{Text: "later"}}}}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Share(context.Background(), id); err != nil || len(n.said()) != 0 {
		t.Errorf("a scheduled brief gave %v and posted %d", err, len(n.said()))
	}

	p2, _, id2 := fourStories(t, n, m)
	p2.Networks = func() []Network { return nil }
	if b := send(t, p2, id2); len(b.Threads) != 0 {
		t.Errorf("a brief published signed in to nothing keeps %+v", b.Threads)
	}
}

// A month with no room left for a post stops the thread before the
// call, says why on it, and spends nothing. A sign-in removed since
// Publish says so on the thread too.
func TestAThreadStopsAtTheBudgetAndWithoutASignIn(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 2*15_000 + 1}
	p, _, id := fourStories(t, n, m)
	send(t, p, id)
	b, err := p.Share(context.Background(), id)
	if err == nil || !strings.Contains(b.Threads[0].Failed, "budget") || len(n.said()) != 2 || m.spent != 2*15_000 || m.room != 1 {
		t.Errorf("gave %v, the thread says %q, X holds %d, spent %d, room %d", err, b.Threads[0].Failed, len(n.said()), m.spent, m.room)
	}
	if b.Threads[0].Posts[2].Asked {
		t.Error("a post the month had no room for was marked asked")
	}
	p.Networks = func() []Network { return nil }
	if b, err := p.Share(context.Background(), id); err == nil || !strings.Contains(b.Threads[0].Failed, "Set it up under Publish to in Settings") {
		t.Errorf("signed out, Share gave %v and the thread says %q", err, b.Threads[0].Failed)
	}
}

// Share pressed while one runs, from the window and from the look at
// Ghost at once, posts each post once.
func TestSharesAtOncePostEachPostOnce(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, _, id := fourStories(t, n, m)
	send(t, p, id)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := p.Share(context.Background(), id); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(n.said()) != 4 || m.spent != 4*15_000 {
		t.Errorf("X holds %d posts, the month spent %d", len(n.said()), m.spent)
	}
}

// A brief that says it is sending but whose send Ghost never took, no
// publish line, posts nothing: the email decides, and it is not out.
func TestNoThreadBeforeGhostTookTheSend(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, _, id := fourStories(t, n, m)
	if err := p.step(id, func(b *store.Brief) {
		b.Step = store.StepSending
		b.Threads = []store.Thread{{Network: store.PaidX, Posts: []store.ThreadPost{{Text: "not yet"}}}}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Share(context.Background(), id); err != nil || len(n.said()) != 0 {
		t.Errorf("a send Ghost never took gave %v and posted %d", err, len(n.said()))
	}
}

// A send asked for again, after one whose answer was lost, keeps the
// threads of the first ask: what is posted is what Publish showed then,
// whatever the brief says since.
func TestASendAskedAgainKeepsItsThreads(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, _, id := fourStories(t, n, m)
	ghost := &shakyGhost{sendFails: 1, readFails: 1}
	p.Service = ghost
	b, _ := p.Store.Brief(id)
	post, _, _ := PostAt(p.Store, &b, p.Store.Now())
	if _, err := p.Send(context.Background(), id, time.Time{}, Version(post)); err == nil {
		t.Fatal("a send Ghost could not be reached for went through")
	}
	first, _ := p.Store.Brief(id)
	if first.Step != store.StepSending || len(first.Threads) != 1 {
		t.Fatalf("after a lost send the brief is %s with %+v", first.Step, first.Threads)
	}
	if err := p.step(id, func(b *store.Brief) { b.Stories[0].Drafts[0].Headline = "Changed since" }); err != nil {
		t.Fatal(err)
	}
	again, err := p.Send(context.Background(), id, time.Time{}, "")
	if err != nil || ghost.sends != 1 {
		t.Fatalf("the send asked again gave %v with %d sends", err, ghost.sends)
	}
	if fmt.Sprint(again.Threads) != fmt.Sprint(first.Threads) {
		t.Errorf("the threads changed from %+v to %+v", first.Threads, again.Threads)
	}
}

// longBlurbs gives the stories of the brief id from the place from on, 0
// for its first, a blurb longer than a post of every account.
func longBlurbs(t *testing.T, p *Publisher, id string, from int) {
	t.Helper()
	if err := p.step(id, func(b *store.Brief) {
		for _, s := range b.Stories[from:] {
			s.Drafts[0].Blurb = strings.Repeat("A long story told whole. ", 20)
		}
	}); err != nil {
		t.Fatal(err)
	}
}

// A story longer than 280 letters is posted whole, as the user's X
// Premium lets it, since 19 December 2026, and the post shorter than
// that has no short form to fall back on.
func TestALongStoryIsPostedWhole(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, _, id := fourStories(t, n, m)
	longBlurbs(t, p, id, 2)
	b := send(t, p, id)
	posts := b.Threads[0].Posts
	if posts[1].Short != "" || len(posts[2].Text) <= 280 || len(posts[2].Short) != 280 {
		t.Fatalf("the thread keeps %+v", posts)
	}
	if _, err := p.Share(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if said := n.said(); len(said) != 4 || said[2].text != posts[2].Text {
		t.Errorf("X took %+v", said)
	}
}

// An account X refuses a long post for gets the thread as every
// account may post it: the refused post and every post after it short,
// after one refusal, the thread keeping what was posted and the month
// paying only the posts made. The first story may be the long one, since
// it opens the thread.
func TestALongPostRefusedGoesShortForTheRestOfTheThread(t *testing.T) {
	t.Parallel()
	for name, from := range map[string]int{"the first post": 0, "the third": 2} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			n, m := &network{shortOnly: true}, &month{room: 1_000_000}
			p, _, id := fourStories(t, n, m)
			longBlurbs(t, p, id, from)
			short := send(t, p, id).Threads[0].Posts
			if len(short[from].Text) <= 280 || len(short[from].Short) != 280 {
				t.Fatalf("post %d is not a long one: %+v", from, short[from])
			}
			b, err := p.Share(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			said := n.said()
			if len(said) != 4 || n.tooLong != 1 || n.finds != 0 || m.spent != 4*15_000 {
				t.Fatalf("X took %d posts after %d refusals and %d look ups, the month spent %d", len(said), n.tooLong, n.finds, m.spent)
			}
			for j, post := range b.Threads[0].Posts {
				want := short[j].Text
				if short[j].Short != "" {
					want = short[j].Short
				}
				if post.Text != want || post.Short != "" || said[j].text != want {
					t.Errorf("post %d keeps %q and X took %q, want %q", j, post.Text, said[j].text, want)
				}
			}
		})
	}
}

// A brief scheduled for later whose look at Ghost after the send failed
// stays Sending, its time still ahead: its thread is not posted, and
// Shareable says why, until the time it goes. A send Ghost never took is
// not posted either.
func TestAScheduledBriefLeftSendingWaitsForItsTime(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, _, id := fourStories(t, n, m)
	p.Service = &shakyGhost{readFails: 1}
	b, _ := p.Store.Brief(id)
	post, _, _ := PostAt(p.Store, &b, p.Store.Now())
	later := p.Store.Now().Add(3 * time.Hour)
	b, err := p.Send(context.Background(), id, later, Version(post))
	if err != nil {
		t.Fatal(err)
	}
	if b.Step != store.StepSending || !b.SendAt.Equal(later) {
		t.Fatalf("a send whose look at Ghost failed is %s at %v", b.Step, b.SendAt)
	}
	if err := p.Shareable(id); !errors.Is(err, ErrNotDue) {
		t.Errorf("a brief three hours ahead is shareable: %v", err)
	}
	if _, err := p.Share(context.Background(), id); err != nil || len(n.said()) != 0 {
		t.Errorf("Share gave %v and posted %d hours before the email", err, len(n.said()))
	}

	p2, _, id2 := fourStories(t, n, m)
	if err := p2.step(id2, func(b *store.Brief) {
		b.Step = store.StepSent
		b.Threads = []store.Thread{{Network: store.PaidX, Posts: []store.ThreadPost{{Text: "not taken"}}}}
	}); err != nil {
		t.Fatal(err)
	}
	if err := p2.Shareable(id2); !errors.Is(err, ErrNotDue) || !strings.Contains(err.Error(), "has not taken the email") {
		t.Errorf("a send Ghost never took is shareable: %v", err)
	}
}

// Signed out since Publish, the thread says so by the network's name.
func TestASignedOutThreadNamesItsNetwork(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, _, id := fourStories(t, n, m)
	send(t, p, id)
	p.Networks = func() []Network { return nil }
	b, _ := p.Share(context.Background(), id)
	if !strings.Contains(b.Threads[0].Failed, "not signed in to X,") {
		t.Errorf("the thread says %q", b.Threads[0].Failed)
	}
}

// A brief sent through Substack keeps its thread as the email was
// copied, as one sent through Ghost keeps it as Publish was pressed, and
// Share posts it once the brief is marked sent, never before.
func TestABriefSentOnSubstackIsPostedOnceMarkedSent(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, _, id := fourStories(t, n, m)
	p.Service = nil
	if _, _, err := p.CopyEmail(id); err != nil {
		t.Fatal(err)
	}
	b, err := p.Store.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Threads) != 1 || len(b.Threads[0].Posts) != 4 {
		t.Fatalf("the email copied keeps the threads %+v, want one of 4 posts", b.Threads)
	}
	if _, err := p.Share(context.Background(), id); err != nil || len(n.said()) != 0 {
		t.Fatalf("Share before the brief was marked sent gave %v and posted %d", err, len(n.said()))
	}
	b, err = p.MarkSent(context.Background(), id, &feedOf{}, true)
	if err != nil {
		t.Fatal(err)
	}
	if b, err = p.Share(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if len(n.said()) != 4 || !b.Threads[0].Posted() {
		t.Errorf("marked sent, X took %d posts and the thread stands %+v", len(n.said()), b.Threads)
	}
}

// With no email place, Publish posts the brief on the social networks
// alone, as the user chose on 19 December 2026: the brief is marked
// sent now, logged once as published, its threads frozen, and Ghost is
// never called. Share then posts the thread. A brief that changed
// since the box, or one with no network set up, is refused, and one
// already out is never posted again.
func TestABriefWithNoEmailIsPostedOnTheNetworksAlone(t *testing.T) {
	t.Parallel()
	n, m := &network{}, &month{room: 1_000_000}
	p, ghost, id := fourStories(t, n, m)
	if _, err := p.PostOnly(id, "not what the box showed"); !errors.Is(err, ErrChanged) {
		t.Errorf("a brief changed since the box gave %v", err)
	}
	networks := p.Networks
	p.Networks = func() []Network { return nil }
	if _, err := p.PostOnly(id, ""); !errors.Is(err, ErrNoNetwork) {
		t.Errorf("no network set up gave %v", err)
	}
	p.Networks = networks
	if b, _ := p.Store.Brief(id); b.Out() {
		t.Fatal("a refused PostOnly marked the brief out")
	}
	b, _ := p.Store.Brief(id)
	post, _, err := PostAt(p.Store, &b, p.Store.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, err = p.PostOnly(id, Version(post))
	if err != nil {
		t.Fatal(err)
	}
	if b.Step != store.StepSent || b.Sent == nil || !b.Sent.NoEmail || b.Sent.Subject != post.Subject || len(b.Threads) != 1 || ghost.sent != nil || len(n.said()) != 0 {
		t.Fatalf("PostOnly left the brief at %s with %+v, Ghost sent %v, X holds %d", b.Step, b.Threads, ghost.sent != nil, len(n.said()))
	}
	if err := p.Shareable(id); err != nil {
		t.Fatalf("the brief posted alone may not be shared: %v", err)
	}
	if b, err = p.Share(context.Background(), id); err != nil || !b.Threads[0].Posted() || len(n.said()) != 4 {
		t.Errorf("Share gave %v, X holds %d", err, len(n.said()))
	}
	if _, err := p.PostOnly(id, ""); !errors.Is(err, ErrOut) {
		t.Errorf("posting a brief out again gave %v", err)
	}
	all, err := p.Store.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	logged := 0
	for _, d := range all {
		if d.Act == store.ActPublish && d.Brief == id {
			logged++
		}
	}
	if logged != 1 {
		t.Errorf("the brief was logged published %d times", logged)
	}
}
