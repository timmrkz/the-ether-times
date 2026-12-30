package ghost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ethertimes/internal/publish"
)

// A test goes the way the brief itself does: the email of a post, through
// the newsletter, to one subscriber alone. Ghost has a test email of its
// own, and tests sent with it on 25 and 26 December 2026 never arrived
// where the brief had: it is another email than the readers get, its links
// not through the site, and Ghost keeps nothing of it, so nobody could say
// why. The email of a post is followed to the inbox, and Ghost keeps
// whether it was taken or refused, and with which words. Read in Ghost's
// code at v6.84.2 and tried on a site of it with one subscriber.

// testSlug begins the address of every test's post, by which those of the
// tests before are found and removed.
const testSlug = "test-of-"

// testMark stands before the subject of a test, as plain words with no
// brackets. Gmail groups emails of one sender whose subjects are the same,
// and leaves words in square brackets at the front out of that: under
// "[TEST]" the brief itself came as one more email of the test's
// conversation, as the user found on 29 December 2026.
const testMark = "Test of "

// farAhead is how far ahead a test is scheduled before it goes out. It is
// never left to go out then.
const farAhead = 365 * 24 * time.Hour

// Test sends p to the address TestTo gives, or to the one of the person
// whose token it is, and to nobody else. The post of the test before is
// removed first, and the one of this test stays until the next, so the
// links of its email go on working. It is never on the site.
func (g *Ghost) Test(ctx context.Context, p publish.Post) (publish.SentTest, error) {
	g.testing.Lock()
	defer g.testing.Unlock()
	to, whose := "", "The address in Send tests to"
	if g.TestTo != nil {
		to = g.TestTo()
	}
	if to == "" {
		whose = "The address of your profile in Ghost"
		var err error
		if to, err = g.mine(ctx); err != nil {
			return publish.SentTest{}, err
		}
	}
	letter, err := g.newsletter(ctx)
	if err != nil {
		return publish.SentTest{}, err
	}
	member, err := g.subscriber(ctx, to, whose, letter)
	if err != nil {
		return publish.SentTest{}, err
	}
	g.clear(ctx)
	d := draftOf(p)
	d.Title, d.Slug, d.EmailOnly = testMark+p.Subject, testSlug+slugOf(p.Marker), true
	made, err := g.make(ctx, d)
	if err != nil {
		return publish.SentTest{}, err
	}
	if err := g.sendTo(ctx, made, member, letter); err != nil {
		g.remove(ctx, made.ID)
		return publish.SentTest{}, err
	}
	return publish.SentTest{ID: made.ID, To: to}, nil
}

// step is a change of how a post stands and of nothing else in it.
type step struct {
	Status      string          `json:"status"`
	PublishedAt json.RawMessage `json:"published_at"`
	UpdatedAt   string          `json:"updated_at"`
}

// sendTo emails the draft was to the subscriber member alone. Ghost emails
// everybody when a call names no one, so the post is first scheduled for
// far ahead with whom it is for, and goes out only once Ghost says that it
// holds that one subscriber. Ghost keeps whom a scheduled post is for as
// it goes out, and both calls name the subscriber all the same, so a later
// Ghost that did not would still email nobody else.
func (g *Ghost) sendTo(ctx context.Context, was post, member string, letter newsletter) error {
	one := "id:'" + member + "'"
	alone := "&email_segment=" + url.QueryEscape(one) + "&newsletter=" + url.QueryEscape(letter.Slug)
	turn := func(to step) (post, error) {
		var got posts
		if err := g.call(ctx, http.MethodPut, "/posts/"+was.ID+"/?formats=plaintext"+alone, map[string][]step{"posts": {to}}, &got); err != nil {
			return post{}, err
		}
		if len(got.Posts) != 1 {
			return post{}, errors.New("Ghost's answer has no post in it")
		}
		return got.Posts[0], nil
	}
	at := json.RawMessage(g.now().Add(farAhead).UTC().Format(`"2006-01-02T15:04:05.000Z"`))
	held, err := turn(step{"scheduled", at, was.UpdatedAt})
	if err != nil {
		return err
	}
	if held.ID != was.ID || held.Status != "scheduled" || held.Segment != one || !held.EmailOnly {
		return errors.New("Ghost did not hold the test for one subscriber alone, so it was not sent")
	}
	_, err = turn(step{"published", json.RawMessage("null"), held.UpdatedAt})
	return err
}

// subscriber is the ID of the one subscriber of letter with the address
// to, or why a test to it would reach nobody. That names the address by
// whose it is, since it goes into the app's log.
func (g *Ghost) subscriber(ctx context.Context, to, whose string, letter newsletter) (string, error) {
	var answer struct {
		Members []struct {
			ID          string       `json:"id"`
			Newsletters []newsletter `json:"newsletters"`
			Suppression struct {
				Suppressed bool `json:"suppressed"`
			} `json:"email_suppression"`
		} `json:"members"`
	}
	if strings.ContainsAny(to, `'\`) {
		return "", fmt.Errorf("%s has a quote in it, which Ghost cannot look up. Put another one there", whose)
	}
	if err := g.call(ctx, http.MethodGet, "/members/?limit=2&filter="+url.QueryEscape("email:'"+to+"'"), nil, &answer); err != nil {
		return "", err
	}
	if len(answer.Members) != 1 || !isID(answer.Members[0].ID) {
		return "", fmt.Errorf("%s does not subscribe to your site, and a test goes out as the brief does. Subscribe it there, or put a subscriber's in Send tests to in Settings", whose)
	}
	m := answer.Members[0]
	if m.Suppression.Suppressed {
		return "", fmt.Errorf("%s gets no more email from Ghost, since one was refused or marked as spam there before. Open that member in Ghost and press Re-enable", whose)
	}
	for _, n := range m.Newsletters {
		if n.ID == letter.ID {
			return m.ID, nil
		}
	}
	return "", fmt.Errorf("%s is a member of your site and does not get the brief. Open that member in Ghost and switch the newsletter on", whose)
}

// clear removes the posts of the tests before. One that stays is seen by
// nobody but the user, so its removal failing is no failure of the test.
func (g *Ghost) clear(ctx context.Context) {
	var found posts
	if err := g.call(ctx, http.MethodGet, "/posts/?limit=20&formats=plaintext&filter="+url.QueryEscape("slug:~^'"+testSlug+"brief-'+status:[draft,scheduled,sent]"), nil, &found); err != nil {
		g.kept(err)
		return
	}
	for _, p := range found.Posts {
		if strings.HasPrefix(p.Slug, testSlug+"brief-") && p.EmailOnly && isID(p.ID) {
			g.remove(ctx, p.ID)
		}
	}
}

// remove removes the post id of a test, also when the test was called off.
func (g *Ghost) remove(ctx context.Context, id string) {
	if err := g.call(context.WithoutCancel(ctx), http.MethodDelete, "/posts/"+id+"/", nil, nil); err != nil && !errors.Is(err, errNotFound) {
		g.kept(err)
	}
}

func (g *Ghost) kept(err error) {
	if g.Kept != nil {
		g.Kept(err)
	}
}

// Tested says what became of the test sent as the post id, as far as Ghost
// has heard: it asks for the news of its emails about every five minutes.
func (g *Ghost) Tested(ctx context.Context, id string) (publish.Arrival, error) {
	p, err := g.read(ctx, id)
	if err != nil {
		return publish.Arrival{}, err
	}
	switch e := p.Email; {
	case e == nil:
		return publish.Arrival{Status: publish.ArrivalRefused, Why: "Ghost made no email of it"}, nil
	case e.Status == "failed":
		why := "Ghost could not send it"
		if e.Error != nil && *e.Error != "" {
			why = publish.OneLine(*e.Error)
		}
		return publish.Arrival{Status: publish.ArrivalRefused, Why: why}, nil
	case e.Delivered > 0:
		return publish.Arrival{Status: publish.ArrivalDelivered}, nil
	case !isID(e.ID):
		return publish.Arrival{}, errors.New("Ghost named no ID for the email of the test")
	}
	var answer struct {
		Failures []struct {
			Severity string `json:"severity"`
			Message  string `json:"message"`
		} `json:"failures"`
	}
	if err := g.call(ctx, http.MethodGet, "/emails/"+p.Email.ID+"/recipient-failures/?limit=5", nil, &answer); err != nil {
		return publish.Arrival{}, err
	}
	a := publish.Arrival{Status: publish.ArrivalUnderway}
	for _, f := range answer.Failures {
		a.Why = or(publish.OneLine(f.Message), "no reason given")
		if f.Severity == "permanent" {
			a.Status = publish.ArrivalRefused
			break
		}
	}
	return a, nil
}

// mine is the address of the person whose token it is.
func (g *Ghost) mine(ctx context.Context) (string, error) {
	var me struct {
		Users []struct {
			Email string `json:"email"`
		} `json:"users"`
	}
	if err := g.call(ctx, http.MethodGet, "/users/me/", nil, &me); err != nil {
		return "", err
	}
	if len(me.Users) != 1 || me.Users[0].Email == "" {
		return "", errors.New("Ghost did not say whose token it is, so the test has nowhere to go")
	}
	return me.Users[0].Email, nil
}
