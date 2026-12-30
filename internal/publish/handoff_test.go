package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/brief"
	"ethertimes/internal/review"
	"ethertimes/internal/store"
)

// feedOf stands in for the newsletter's feed: one post, found under its
// title when it went out after since.
type feedOf struct {
	title, link string
	at          time.Time
	since       time.Time
}

func (f *feedOf) Find(_ context.Context, subject string, since time.Time) (string, time.Time, error) {
	f.since = since
	if f.title == "" || !SameTitle(f.title, subject) || f.at.Before(since) {
		return "", time.Time{}, nil
	}
	return f.link, f.at, nil
}

// A brief handed to Substack: the subject and the email copied are the
// email sent now, dated today, and marking it sent finds the post on the
// feed by that subject, keeps its page and its time, logs the act once,
// and the brief is out, so a second mark is refused.
func TestABriefHandedOverIsMarkedSentFromTheFeed(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	today, _, err := PostAt(st, &b, now)
	if err != nil {
		t.Fatal(err)
	}
	p := &Publisher{Store: st}
	subject, err := p.CopySubject(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if subject.Subject != today.Subject {
		t.Errorf("the subject copied is %q, want the one sent now, %q", subject.Subject, today.Subject)
	}
	if got, _ := st.Brief(b.ID); got.Step != b.Step || got.Out() {
		t.Errorf("copying the subject moved the brief to %q, out %v", got.Step, got.Out())
	}
	email, md, err := p.CopyEmail(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if email.HTML != today.HTML || md == "" {
		t.Error("the email copied is not the one sent now, or has no text for a plain paste")
	}
	// Copying the subject again leaves the email copied as it was.
	if _, err := p.CopySubject(b.ID); err != nil {
		t.Fatal(err)
	}
	copied, _ := st.Brief(b.ID)
	if copied.Step != store.StepEmailCopied || copied.Sent == nil || copied.Sent.Subject != today.Subject {
		t.Fatalf("the brief is at %q with %v, want the email copied", copied.Step, copied.Sent)
	}

	// What changes after the copy is not what went out: the log keeps
	// the text that was copied.
	if err := st.Update(func(d *store.Data) error {
		return d.SetSetting(brief.FooterSetting, json.RawMessage(`"A footer typed after the copy"`), now)
	}); err != nil {
		t.Fatal(err)
	}
	went := now.Add(3 * time.Minute)
	// Substack sets the apostrophe of {weekday}'s brief as a typographic one.
	feed := &feedOf{title: " " + strings.ReplaceAll(today.Subject, "'", "\u2019") + " ", link: "https://theethertimes.substack.com/p/one", at: went}
	got, err := p.MarkSent(context.Background(), b.ID, feed, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Step != store.StepSent || got.Link != feed.link || !got.SendAt.Equal(went) || !got.Out() {
		t.Errorf("marked sent, the brief is at %q, %q, %v", got.Step, got.Link, got.SendAt)
	}
	if !feed.since.Equal(now.Add(-Lead)) {
		t.Errorf("the feed was read from %v, want %v before the copy", feed.since, Lead)
	}
	if _, err := p.MarkSent(context.Background(), b.ID, feed, true); !errors.Is(err, ErrOut) {
		t.Errorf("a brief marked sent was marked again: %v", err)
	}
	if _, _, err := p.CopyEmail(b.ID); !errors.Is(err, ErrOut) {
		t.Errorf("a brief marked sent was copied again: %v", err)
	}
	logged := 0
	all, err := st.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(md)
	for _, d := range all {
		if d.Act == store.ActPublish && d.Brief == b.ID {
			logged++
			if string(d.After) != string(want) {
				t.Errorf("the log keeps %s, want the text copied", d.After)
			}
		}
	}
	if logged != 1 {
		t.Errorf("the publish act is %d lines of the log, want 1", logged)
	}
}

// A copy hands the newest brief to Substack only while Substack is on and
// the brief is not out. Every other copy is the preview's own words, and
// writes nothing: the subject and the email dated today, and once the
// brief is out, what went out, whatever Settings says since.
func TestACopyThatHandsNothingOverIsWhatThePreviewShows(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	set := func(key, value string) {
		t.Helper()
		if err := st.Update(func(d *store.Data) error { return d.SetSetting(key, json.RawMessage(value), now) }); err != nil {
			t.Fatal(err)
		}
	}
	p, r := &Publisher{Store: st}, &review.Review{Store: st}
	hands := func(id string, want bool) {
		t.Helper()
		if got, err := p.hands(id); err != nil || got != want {
			t.Errorf("a copy of %s hands it over %v, %v, want %v", id, got, err, want)
		}
	}
	same := func(when string) string {
		t.Helper()
		shown, err := r.Preview(b.ID)
		if err != nil {
			t.Fatal(err)
		}
		post, md, err := p.ForClipboard(b.ID, true)
		if err != nil || post.Subject != shown.Title || post.HTML != shown.HTML || md == "" {
			t.Errorf("%s, copied %q, the preview shows %q, the emails equal %v, text %v, %v", when, post.Subject, shown.Title, post.HTML == shown.HTML, md != "", err)
		}
		return post.Subject
	}
	set(store.PublishSubstack, "false")
	hands(b.ID, false)
	same("not out")
	if got, _ := st.Brief(b.ID); got.Step != b.Step || got.Sent != nil {
		t.Errorf("a copy moved the brief to %q", got.Step)
	}
	set(store.PublishSubstack, "true")
	hands(b.ID, true)
	if _, _, err := p.ForClipboard(b.ID, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Brief(b.ID); got.Step != b.Step {
		t.Errorf("a copy of the subject alone moved the brief to %q", got.Step)
	}

	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Step, b.Sent = store.StepSent, &store.Email{Subject: "As it went", HTML: "<p>As it went</p>"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	set(brief.SubjectSetting, `"Another subject"`)
	hands(b.ID, false)
	if got := same("out"); got != "As it went" {
		t.Errorf("the brief that went out is copied as %q", got)
	}

	// An earlier brief that never went out is read only, so a copy of it
	// is handed to nobody either.
	next, err := st.OpenBrief(now.Add(24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { b.Step, b.Sent = "", nil; return nil }); err != nil {
		t.Fatal(err)
	}
	hands(b.ID, false)
	hands(next.ID, true)
	same("left behind")
	if _, _, err := p.ForClipboard("../brief", true); err == nil {
		t.Error("a brief outside the folder was read")
	}
}

// A post the feed does not show is not marked sent by itself: Tim is
// asked, and his yes marks it sent without a page, at the time he said
// so. Nothing is marked before the email was copied.
func TestABriefTheFeedDoesNotShowIsMarkedSentOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	p := &Publisher{Store: st}
	ctx := context.Background()
	if _, err := p.MarkSent(ctx, b.ID, &feedOf{}, true); !errors.Is(err, ErrNotCopied) {
		t.Errorf("a brief never copied was marked sent: %v", err)
	}
	if _, _, err := p.CopyEmail(b.ID); err != nil {
		t.Fatal(err)
	}
	// An older post of the same title is an earlier brief's.
	old := &feedOf{title: "Wednesday's brief", link: "https://x.substack.com/p/old", at: now.Add(-24 * time.Hour)}
	if _, err := p.MarkSent(ctx, b.ID, old, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a brief the feed does not show was marked sent: %v", err)
	}
	if got, _ := st.Brief(b.ID); got.Out() {
		t.Fatal("a brief the feed does not show is out")
	}
	got, err := p.MarkSent(ctx, b.ID, old, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Step != store.StepSent || got.Link != "" || !got.SendAt.Equal(now) {
		t.Errorf("marked sent anyway, the brief is at %q, %q, %v", got.Step, got.Link, got.SendAt)
	}
}

// failing is a feed that cannot be read.
type failing struct{}

func (failing) Find(context.Context, string, time.Time) (string, time.Time, error) {
	return "", time.Time{}, errors.New("no answer")
}

// A feed that cannot be read is said as such, so Tim is asked, and is
// told apart from a failure of the app's own.
func TestAFeedThatCannotBeReadIsSaid(t *testing.T) {
	t.Parallel()
	st, b, _ := pastSendTime(t)
	p := &Publisher{Store: st}
	if _, _, err := p.CopyEmail(b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MarkSent(context.Background(), b.ID, failing{}, false); !errors.Is(err, ErrUnread) {
		t.Errorf("a feed that did not answer gave %v", err)
	}
}

// The email copied is what went out: a story rejected, queued or merged
// after Copy email counts as sent, so Today offers it no Queue and the
// next brief does not start with it, and one taken in after it is queued
// for the next brief. Issue 289.
func TestAStoryTakenOutAfterTheCopyWasSent(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		for _, id := range []string{"kept", "rejected", "queued", "merged", "again", "keeper", "late"} {
			b.Items = append(b.Items, store.Item{ID: "of " + id, Title: id, At: now})
			s := store.Story{ID: id, Headline: id, Items: []string{"of " + id}, Drafts: []store.Draft{{Headline: id, Blurb: "It is news."}}}
			if id != "keeper" && id != "late" && id != "again" {
				s.State = store.StateBrief
				b.Order = append(b.Order, id)
			}
			b.Stories = append(b.Stories, s)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p, r := &Publisher{Store: st}, &review.Review{Store: st}
	if _, _, err := p.CopyEmail(b.ID); err != nil {
		t.Fatal(err)
	}
	for name, act := range map[string]func() error{
		"reject": func() error { return r.Reject(b.ID, "rejected") },
		"queue":  func() error { return r.Queue(b.ID, "queued") },
		"merge": func() error {
			// Merged twice, it is found under the last story.
			return errors.Join(r.Merge(b.ID, "again", "merged"), r.Merge(b.ID, "keeper", "again"))
		},
		"take in": func() error { return r.TakeIn(b.ID, "late") },
	} {
		if err := act(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	got, err := p.MarkSent(context.Background(), b.ID, &feedOf{}, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"kept", "rejected", "queued", "keeper"}; !slices.Equal(got.Order, want) {
		t.Errorf("the brief sent %v, want %v", got.Order, want)
	}
	for _, s := range got.Stories {
		if unsent := review.Unsent(&got, s); unsent != (s.ID == "late") {
			t.Errorf("the story %s takes Queue after the send: %v", s.ID, unsent)
		}
	}
	next, err := st.OpenBrief(now.Add(24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Stories) != 1 || next.Stories[0].ID != "late" {
		t.Errorf("the next brief starts with %+v, want only the story taken in after the copy", next.Stories)
	}
}

// The brief keeps whom it tagged as it went out, so the next briefs
// leave them for store.TagDays.
func TestABriefKeepsWhomItTagged(t *testing.T) {
	t.Parallel()
	st, b, now := pastSendTime(t)
	if err := st.Update(func(d *store.Data) error {
		_, err := d.AddTag("https://x.com/austingriffith", false, now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Stories = []store.Story{{ID: "s", Drafts: []store.Draft{{Headline: "A wallet", Blurb: "@austingriffith ships a wallet."}}}}
		b.Order = []string{"s"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p := &Publisher{Store: st}
	if _, _, err := p.CopyEmail(b.ID); err != nil {
		t.Fatal(err)
	}
	copied, _ := st.Brief(b.ID)
	if copied.Sent == nil || len(copied.Sent.Tags) != 1 || copied.Sent.Tags[0] != "austingriffith" {
		t.Fatalf("the brief went out with tags %+v", copied.Sent)
	}
	if !strings.Contains(copied.Sent.HTML, `data-tag="austingriffith"`) {
		t.Error("the email went out with no tag")
	}
	// Copied is not out yet: marked sent, it is.
	if got, _ := st.Tagged(now.AddDate(0, 0, -store.TagDays), ""); len(got) != 0 {
		t.Errorf("a brief copied and not sent tagged %v", got)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	tagged, err := st.Tagged(now.AddDate(0, 0, -store.TagDays), "")
	if err != nil || !tagged["austingriffith"].Equal(now) {
		t.Errorf("tagged %v, %v", tagged, err)
	}
}

// With Ghost and Substack both on, a post the look before a Collect finds
// on Substack leaves the brief open with its page there kept, and Ghost
// still sends it, once, and it keeps both pages, issue 496: it was
// marked sent, and Ghost's subscribers never got it. With Ghost off the look
// marks it sent, and so it does once the brief's day is over, when Ghost
// sends it no more, by the page found before if the feed shows no more.
func TestABriefFoundOnSubstackStaysOpenUntilGhostSentIt(t *testing.T) {
	t.Parallel()
	const page = "https://theethertimes.substack.com/p/one"
	for name, c := range map[string]struct {
		ghost, over bool
		found       string
		step        string
	}{
		"Ghost on":                  {ghost: true, step: store.StepEmailCopied},
		"Ghost off":                 {step: store.StepSent},
		"Ghost on and the day over": {ghost: true, over: true, step: store.StepSent},
		"Ghost on, the day over, gone from the feed": {ghost: true, over: true, found: page, step: store.StepSent},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			now := time.Date(2026, 12, 9, 17, 0, 0, 0, store.Berlin)
			st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			if err := st.Update(func(d *store.Data) error {
				for key, on := range map[string]bool{store.PublishGhost: c.ghost, store.PublishSubstack: true} {
					if err := d.SetSetting(key, json.RawMessage(strconv.FormatBool(on)), now); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			b, err := st.OpenBrief(now)
			if err != nil {
				t.Fatal(err)
			}
			ghost := &oneGhost{}
			p := &Publisher{Store: st, Service: ghost}
			ctx := context.Background()
			post, _, err := p.CopyEmail(b.ID)
			if err != nil {
				t.Fatal(err)
			}
			feed := &feedOf{title: post.Subject, link: page, at: now}
			if c.found != "" {
				if sent, err := p.Look(ctx, b.ID, feed); sent || err != nil {
					t.Fatalf("the look on its day answered %v, %v", sent, err)
				}
				feed = &feedOf{}
			}
			if c.over {
				now = now.AddDate(0, 0, 1)
			}
			sent, err := p.Look(ctx, b.ID, feed)
			if err != nil || sent != (c.step == store.StepSent) {
				t.Fatalf("the look answered %v, %v", sent, err)
			}
			got, err := st.Brief(b.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Step != c.step || got.Out() != sent {
				t.Fatalf("found on Substack, the brief is at %q, out %v", got.Step, got.Out())
			}
			if sent {
				if got.Link != page || got.Substack != "" {
					t.Errorf("marked sent, its page is %q and the one beside it %q, want the page once", got.Link, got.Substack)
				}
				return
			}
			if got.Substack != page {
				t.Errorf("its page on Substack is %q", got.Substack)
			}
			if got, err = p.Send(ctx, b.ID, time.Time{}, ""); err != nil {
				t.Fatal(err)
			}
			if ghost.sent == nil || got.Step != store.StepSent || got.Link != "https://example.org/1" || got.Substack != page {
				t.Errorf("after Publish Ghost sent it %v, the brief is at %q with %q and %q", ghost.sent != nil, got.Step, got.Link, got.Substack)
			}
		})
	}
}

// refusingGhost is oneGhost whose calls of the names in no fail, and whose
// Find counts how often a draft was looked for.
type refusingGhost struct {
	oneGhost
	no    string
	finds int
}

func (k *refusingGhost) Create(ctx context.Context, p Post) (string, error) {
	if k.no == "create" {
		return "", errors.New("403")
	}
	return k.oneGhost.Create(ctx, p)
}

func (k *refusingGhost) Find(context.Context, string) (string, error) { k.finds++; return "", nil }

func (k *refusingGhost) Send(ctx context.Context, id string, p Post, at time.Time) error {
	if k.no == "send" {
		return errors.New("403")
	}
	return k.oneGhost.Send(ctx, id, p, at)
}

// A send Ghost refuses leaves a brief copied for Substack as it was before,
// with the email copied and when, issue 518: it may be out there, and it
// was forgotten. The look finds it still, whether it was found before
// the refusal or not, Mark sent takes it, and Ghost can be asked again.
func TestASendGhostRefusesKeepsTheEmailCopied(t *testing.T) {
	t.Parallel()
	const page = "https://theethertimes.substack.com/p/one"
	for _, no := range []string{"create", "send"} {
		for _, found := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s refused, found before %v", no, found), func(t *testing.T) {
				t.Parallel()
				now := time.Date(2026, 12, 9, 17, 0, 0, 0, store.Berlin)
				st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
				if err != nil {
					t.Fatal(err)
				}
				if err := st.Update(func(d *store.Data) error {
					return d.SetSetting(store.PublishGhost, json.RawMessage("true"), now)
				}); err != nil {
					t.Fatal(err)
				}
				b, err := st.OpenBrief(now)
				if err != nil {
					t.Fatal(err)
				}
				ghost := &refusingGhost{no: no}
				p := &Publisher{Store: st, Service: ghost}
				ctx := context.Background()
				post, _, err := p.CopyEmail(b.ID)
				if err != nil {
					t.Fatal(err)
				}
				feed := &feedOf{title: post.Subject, link: page, at: now}
				if found {
					if _, err := p.Look(ctx, b.ID, feed); err != nil {
						t.Fatal(err)
					}
				}
				was, _ := st.Brief(b.ID)
				if _, err := p.Send(ctx, b.ID, time.Time{}, ""); err == nil {
					t.Fatal("the send refused answered no error")
				}
				got, _ := st.Brief(b.ID)
				if got.Step != store.StepEmailCopied || got.Sent == nil || got.Sent.Markdown != was.Sent.Markdown || !got.SendAt.Equal(was.SendAt) || got.Copied != nil {
					t.Fatalf("after the refusal the brief is at %q, copied at %v, with the copy aside %v", got.Step, got.SendAt, got.Copied != nil)
				}
				if _, err := p.Look(ctx, b.ID, feed); err != nil {
					t.Errorf("the look after the refusal answered %v", err)
				}
				if got, _ = st.Brief(b.ID); got.Substack != page {
					t.Errorf("after the refusal the look keeps the page %q", got.Substack)
				}
				if no == "create" {
					// The answer may have been lost with a draft made.
					ghost.no, ghost.finds = "", 0
					if got, err = p.Send(ctx, b.ID, time.Time{}, ""); err != nil || got.Step != store.StepSent || got.Copied != nil {
						t.Errorf("Publish again ended at %q, the copy aside %v, %v", got.Step, got.Copied != nil, err)
					}
					if ghost.finds != 1 {
						t.Errorf("the draft whose answer was lost was looked for %d times, want 1", ghost.finds)
					}
					return
				}
				now = now.AddDate(0, 0, 1)
				if sent, err := p.Look(ctx, b.ID, feed); !sent || err != nil {
					t.Errorf("the next day's look marked it sent %v, %v", sent, err)
				}
			})
		}
	}
}
