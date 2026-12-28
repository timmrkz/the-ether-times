package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// days is a review of a brief for each of days, one a day, whose stories are
// all in it, named a to z, the last brief the one being made and the others
// sent. A story named "c from a" is c, which research found goes on from a.
func days(t *testing.T, days ...[]string) (r *Review, briefs []string) {
	t.Helper()
	at := now
	r, _ = briefAt(t, now)
	for i, names := range days {
		b, err := r.Store.NewBrief(at, at.Add(-time.Hour))
		if i == 0 {
			b, err = r.Store.OpenBrief(at)
		}
		if err != nil {
			t.Fatal(err)
		}
		at = at.Add(24 * time.Hour)
		if err := r.Store.UpdateBrief(b.ID, func(b *store.Brief) error {
			for _, name := range names {
				id, from, _ := strings.Cut(name, " from ")
				s := drafted(id)
				s.Drafts = []store.Draft{{Headline: "The headline of " + id, Blurb: "Its blurb."}}
				if from != "" {
					s.Research = &store.Research{Runs: 1, Continues: []store.Continued{{Story: from}},
						Near: []store.Near{{Continued: store.Continued{Story: from}, Close: 0.7, Named: true}}}
				}
				b.Stories, b.Order = append(b.Stories, s), append(b.Order, id)
			}
			if i < len(days)-1 {
				b.Step = store.StepSent
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		briefs = append(briefs, b.ID)
	}
	return r, briefs
}

// runShown is the running story the pane of id shows: the later days, the story
// itself in brackets, and the earlier ones, the newest first.
func runShown(t *testing.T, r *Review, brief, id string) string {
	t.Helper()
	s, err := r.Story(brief, id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range s.Later {
		out = append(out, c.Story)
	}
	out = append(out, "["+id+"]")
	for _, c := range s.Earlier {
		out = append(out, c.Story)
	}
	return strings.Join(out, " ")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A story missed between two days of a running story is connected with either
// of them, and its day puts it between them, on every day.
func TestAStoryConnectedStandsAtItsDayOnEveryDay(t *testing.T) {
	t.Parallel()
	for _, with := range []int{0, 2} {
		r, b := days(t, []string{"a", "x"}, []string{"b", "y"}, []string{"c from a"})
		must(t, r.Connect(b[1], "b", b[with], []string{"a", "", "c"}[with]))
		for i, want := range []string{"c b [a]", "c [b] a", "[c] b a"} {
			if got := runShown(t, r, b[i], []string{"a", "b", "c"}[i]); got != want {
				t.Errorf("connected with day %d, day %d shows %s, want %s", with+1, i+1, got, want)
			}
		}
		if got := runShown(t, r, b[1], "y"); got != "[y]" {
			t.Errorf("a story nobody connected shows %s", got)
		}
	}
}

// Two running stories connected by any of their stories are one.
func TestTwoRunningStoriesBecomeOne(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a", "x"}, []string{"b from a", "y from x"}, []string{"c"})
	must(t, r.Connect(b[0], "a", b[1], "y"))
	// a is of the same day, so it is no day before x, and none after.
	if got := runShown(t, r, b[0], "x"); got != "y b [x]" {
		t.Errorf("it shows %s", got)
	}
}

// A story taken out is gone from every day, also where the app had put it
// there. The others stay one, though it joined them, and
// none that comes later joins it to them again. Connected again by hand it is
// back.
func TestAStoryTakenOutIsGoneFromEveryDay(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a"}, []string{"b from a"}, []string{"c from b"}, []string{"d"})
	must(t, r.Disconnect(b[2], "c", b[1], "b"))
	is := func(when string, want ...string) {
		t.Helper()
		for i, w := range want {
			if got := runShown(t, r, b[i], string(rune('a'+i))); got != w {
				t.Errorf("%s: day %d shows %s, want %s", when, i+1, got, w)
			}
		}
	}
	is("taken out", "c [a]", "[b]", "[c] a", "[d]")
	must(t, r.Store.UpdateBrief(b[3], func(b *store.Brief) error { b.Stories[0].Research = &store.Research{Runs: 1}; return nil }))
	must(t, r.GoesOn(b[3], "d", []store.Continued{{Story: "c"}, {Story: "b"}}, nil))
	is("by way of a third", "d c [a]", "[b]", "d [c] a", "[d] c a")
	must(t, r.Connect(b[1], "b", b[3], "d"))
	is("connected again", "d c b [a]", "d c [b] a", "d [c] b a", "[d] c b a")
}

// On the page of the story that does not belong, that one is taken out and the
// others stay one, and nothing is said of a story that goes on over no days.
func TestTheStoryOpenIsTakenOutOfItsRunningStory(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a"}, []string{"b from a"}, []string{"c from b"})
	must(t, r.Disconnect(b[2], "c", b[2], "c"))
	for i, want := range []string{"b [a]", "[b] a", "[c]"} {
		if got := runShown(t, r, b[i], string(rune('a'+i))); got != want {
			t.Errorf("day %d shows %s, want %s", i+1, got, want)
		}
	}
	must(t, r.Disconnect(b[2], "c", b[2], "c"))
	done := acts(t, r)
	var m mark
	if len(done) != 1 || json.Unmarshal(done[0].After, &m) != nil || *m.Running.Seen != (runningSeen{Itself: true, With: "b", Made: true, Place: 1, Close: 0.7, Named: true}) {
		t.Errorf("the log holds %+v, the last with %+v", done, m.Running)
	}
	if _, err := r.Undo(b[2]); err != nil {
		t.Fatal(err)
	}
	if got := runShown(t, r, b[2], "c"); got != "[c] b a" {
		t.Errorf("after Z it shows %s", got)
	}
}

// Each day has its own Undo, so two acts on the same stories are taken back in
// either order, and only what still stands counts.
func TestActsOfTwoDaysAreTakenBackInAnyOrder(t *testing.T) {
	t.Parallel()
	for name, order := range map[string][]int{"the first first": {0, 1}, "the last first": {1, 0}} {
		r, b := days(t, []string{"a"}, []string{"b"})
		must(t, r.Connect(b[0], "a", b[1], "b"))
		must(t, r.Disconnect(b[1], "b", b[0], "a"))
		is := func(when, want string) {
			t.Helper()
			if got := runShown(t, r, b[0], "a"); got != want {
				t.Errorf("%s, %s: it shows %s, want %s", name, when, got, want)
			}
		}
		_, err := r.Undo(b[order[0]])
		must(t, err)
		is("one back", map[int]string{0: "[a]", 1: "b [a]"}[order[0]])
		_, err = r.Undo(b[order[1]])
		must(t, err)
		is("both back", "[a]")
		_, err = r.Redo(b[0])
		must(t, err)
		is("connected again", "b [a]")
	}
}

// What was said of a story since merged into another is taken back by
// connecting that one, or the two would stay apart for good.
func TestConnectingTakesBackWhatWasSaidOfAMergedStory(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a"}, []string{"b", "m from a"})
	must(t, r.Disconnect(b[1], "m", b[0], "a"))
	must(t, r.Merge(b[1], "b", "m"))
	must(t, r.Connect(b[1], "b", b[0], "a"))
	if got := runShown(t, r, b[0], "a"); got != "b [a]" {
		t.Errorf("connected it shows %s", got)
	}
	must(t, r.Disconnect(b[1], "b", b[0], "a"))
	if got := runShown(t, r, b[0], "a"); got != "[a]" {
		t.Errorf("taken out it shows %s", got)
	}
}

// Z takes each act back and Shift Z does it again, on the brief it was made
// on, one that went out and an earlier one among them. Nothing else done on
// those is reached.
func TestConnectingIsTakenBackOnEveryBrief(t *testing.T) {
	t.Parallel()
	for i, id := range []string{"a", "b", "c"} {
		r, b := days(t, []string{"a"}, []string{"b"}, []string{"c"}, []string{"d"})
		if i == 0 {
			// The sent brief has an act from before it went out.
			must(t, r.log(store.Decision{Act: store.ActAccept, Brief: b[0], Story: "a"}, proposed{}, mark{Done: ptr(false)}, mark{Done: ptr(true)}))
		}
		must(t, r.Connect(b[i], id, b[3], "d"))
		must(t, r.Disconnect(b[i], id, b[3], "d"))
		for _, step := range []struct {
			do   func(string) (Step, error)
			act  string
			want string
		}{
			{r.Undo, store.ActDisconnect, "d [" + id + "]"},
			{r.Undo, store.ActConnect, "[" + id + "]"},
			{r.Undo, "", "[" + id + "]"},
			{r.Redo, store.ActConnect, "d [" + id + "]"},
			{r.Redo, store.ActDisconnect, "[" + id + "]"},
		} {
			did, err := step.do(b[i])
			if err != nil || did.Act != step.act {
				t.Fatalf("on %s Z took %+v, %v, want %q", id, did, err, step.act)
			}
			if got := runShown(t, r, b[i], id); got != step.want {
				t.Errorf("on %s after %q it shows %s, want %s", id, step.act, got, step.want)
			}
		}
	}
}

// A story that waited in Queued is connected under the brief it is told in,
// and one merged into another is that one.
func TestWhatWasSaidFollowsAStory(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a"}, []string{"b", "m"})
	must(t, r.Connect(b[1], "m", b[0], "a"))
	must(t, r.Merge(b[1], "b", "m"))
	if got := runShown(t, r, b[0], "a"); got != "b [a]" {
		t.Errorf("after the merge it shows %s", got)
	}
	must(t, r.Queue(b[1], "b"))
	if got := runShown(t, r, b[0], "a"); got != "[a]" {
		t.Errorf("while the other waits in Queued it shows %s", got)
	}
	if got := runShown(t, r, b[1], "b"); got != "[b] a" {
		t.Errorf("a queued story shows %s", got)
	}
	must(t, r.Store.UpdateBrief(b[1], func(b *store.Brief) error { b.Step = store.StepSent; return nil }))
	next, err := r.Store.OpenBrief(now.Add(72 * time.Hour))
	must(t, err)
	must(t, r.TakeIn(next.ID, "b"))
	if s, err := r.Story(b[0], "a"); err != nil || len(s.Later) != 1 || s.Later[0].Brief != next.ID || !s.Later[0].Open {
		t.Errorf("told in the next brief it is %+v, %v", s.Later, err)
	}
}

// The log says how the app had seen the two stories, from whichever day the
// act was made, whether it had tied them itself and which place the earlier
// one had among the closest, since that is what the app can learn from. What
// stands already is no act.
func TestTheLogSaysHowTheAppSawTheTwo(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a", "x"}, []string{"b from a"})
	must(t, r.Connect(b[1], "b", b[0], "a"))
	must(t, r.Disconnect(b[1], "b", b[0], "x"))
	must(t, r.Connect(b[0], "x", b[1], "b"))
	must(t, r.Disconnect(b[0], "a", b[1], "b"))
	want := []struct {
		act  string
		seen runningSeen
	}{
		{store.ActConnect, runningSeen{With: "b", Brief: b[1]}},
		{store.ActDisconnect, runningSeen{With: "b", Brief: b[1], Made: true, Place: 1, Close: 0.7, Named: true}},
	}
	done := acts(t, r)
	if len(done) != len(want) {
		t.Fatalf("the log holds %d acts, want %d: %+v", len(done), len(want), done)
	}
	for i, w := range want {
		var m mark
		if err := json.Unmarshal(done[i].After, &m); err != nil || m.Running == nil || m.Running.Seen == nil || done[i].Act != w.act || *m.Running.Seen != w.seen {
			t.Errorf("line %d is %s with %s, %v, want %s with %+v", i+1, done[i].Act, done[i].After, err, w.act, w.seen)
		}
		if strings.Contains(string(done[i].After), "headline") {
			t.Errorf("line %d holds words: %s", i+1, done[i].After)
		}
	}
}

// Only a story another day's brief tells is connected.
func TestOnlyAStoryOfAnotherDayIsConnected(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a", "left"}, []string{"b", "c"})
	must(t, r.Store.UpdateBrief(b[0], func(b *store.Brief) error { b.Order = []string{"a"}; return nil }))
	for name, c := range map[string][2]string{
		"left out": {b[0], "left"}, "not there": {b[0], "nobody"}, "the same day": {b[1], "c"}, "itself": {b[1], "b"}, "a path": {"../settings", "a"},
	} {
		if r.Connect(b[1], "b", c[0], c[1]) == nil {
			t.Errorf("%s: connected", name)
		}
	}
	if err := r.Connect(b[1], "nobody", b[0], "a"); !errors.Is(err, ErrNoStory) {
		t.Errorf("a story there is not: %v", err)
	}
	if n := len(acts(t, r)); n != 0 {
		t.Errorf("the log holds %d acts", n)
	}
}

// The search offers the stories of other days not one with it yet, the closest
// first and then the newest, with the words they were told in. One of the brief
// being made with no draft yet has the headline it is listed under.
func TestTheClosestStoriesAreOfferedFirst(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a", "k", "l"}, []string{"b", "c from a"}, []string{"d"})
	must(t, r.Store.UpdateBrief(b[1], func(b *store.Brief) error {
		b.Stories[1].Research.Near = []store.Near{{Continued: store.Continued{Story: "a"}}, {Continued: store.Continued{Story: "l"}}}
		return nil
	}))
	must(t, r.Store.UpdateBrief(b[2], func(b *store.Brief) error {
		b.Stories[0].Drafts, b.Stories[0].Headline = nil, "Listed as this"
		return nil
	}))
	got, err := r.Connectable(b[1], "c")
	must(t, err)
	var is []string
	for _, c := range got {
		is = append(is, fmt.Sprintf("%s: %s, %s", c.Story, c.Headline, c.Blurb))
	}
	want := []string{"l: The headline of l, Its blurb.", "d: Listed as this, ", "k: The headline of k, Its blurb."}
	if !slices.Equal(is, want) {
		t.Errorf("it offers %q, want %q", is, want)
	}
}

// Opening a story reads which others it goes on from out of every brief kept,
// here 30 days of 200 stories, 12 of them told.
func BenchmarkStoryOfThirtyBriefs(b *testing.B) {
	r, id := briefAt(b, now)
	for day := range 30 {
		if err := r.Store.UpdateBrief(id, func(b *store.Brief) error {
			for i := range 200 {
				s := drafted(fmt.Sprintf("d%ds%d", day, i))
				s.Drafts = []store.Draft{{Headline: "The headline of " + s.ID, Blurb: strings.Repeat("A sentence of its blurb. ", 15)}}
				if b.Stories = append(b.Stories, s); i < 12 {
					b.Order = append(b.Order, s.ID)
				}
			}
			return nil
		}); err != nil {
			b.Fatal(err)
		}
		if day < 29 {
			next, err := r.Store.NewBrief(now.Add(time.Duration(day+1)*24*time.Hour), now)
			if err != nil {
				b.Fatal(err)
			}
			id = next.ID
		}
	}
	for b.Loop() {
		if _, err := r.Story(id, "d29s1"); err != nil {
			b.Fatal(err)
		}
	}
}

// An answer in the Laboratory is of two stories alone: it reaches the running
// story on Today only where it says the same there, and Undo on Today passes over
// it. A story connected on Today is an answer about the two the press names, and
// one taken out about every story it was taken from.
func TestAPairIsJudgedForItselfAlone(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a"}, []string{"b from a"}, []string{"c from b", "d", "e from a"})
	answers := func() string {
		var out []string
		r.Store.Read(func(d *store.Data) {
			for _, c := range d.Judged {
				out = append(out, c.A+c.B+" "+string(d.JudgedAs(c.A, c.B)))
			}
		})
		return strings.Join(out, ", ")
	}
	for i, w := range []struct {
		do      func() error
		answers string
		// The running story of c, and of d.
		c, d string
	}{
		{func() error { return r.Judge(b[2], "c", b[0], "a", store.SaidApart) }, "ac apart", "[c] b a", "[d]"},
		{func() error { return r.Judge(b[2], "c", b[1], "b", store.SaidOne) }, "ac apart, bc one", "[c] b a", "[d]"},
		{func() error { return r.Judge(b[2], "d", b[0], "a", store.SaidOne) }, "ac apart, ad one, bc one", "[c] b a", "[d] b a"},
		{func() error { return r.Judge(b[2], "d", b[0], "a", store.SaidOne) }, "ac apart, ad one, bc one", "[c] b a", "[d] b a"},
		{func() error { return r.Judge(b[2], "d", b[0], "a", store.SaidApart) }, "ac apart, ad apart, bc one", "[c] b a", "[d]"},
		{func() error { return r.Judge(b[2], "d", b[0], "a", store.SaidNothing) }, "ac apart, bc one", "[c] b a", "[d]"},
		{func() error { return r.Connect(b[2], "d", b[1], "b") }, "ac apart, bc one, bd one", "[c] b a", "[d] b a"},
		{func() error { _, err := r.Undo(b[2]); return err }, "ac apart, bc one", "[c] b a", "[d]"},
		{func() error { _, err := r.Undo(b[2]); return err }, "ac apart, bc one", "[c] b a", "[d]"},
		{func() error { return r.Disconnect(b[2], "c", b[1], "b") }, "ab apart, ac apart, bc apart, be apart", "[c] a", "[d]"},
	} {
		if err := w.do(); err != nil {
			t.Fatalf("act %d: %v", i, err)
		}
		if got := answers(); got != w.answers {
			t.Errorf("after act %d the answers are %q, want %q", i, got, w.answers)
		}
		if c, d := runShown(t, r, b[2], "c"), runShown(t, r, b[2], "d"); c != w.c || d != w.d {
			t.Errorf("after act %d Today shows %s and %s, want %s and %s", i, c, d, w.c, w.d)
		}
	}
	if r.Judge(b[2], "c", b[2], "d", store.SaidOne) == nil {
		t.Error("two stories of one day were judged")
	}
}

// An answer in the Laboratory taken back leaves what the user had said on Today
// before it.
func TestAnAnswerTakenBackLeavesWhatTodaySaid(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a"}, []string{"b from a"}, []string{"c from b"})
	must(t, r.Disconnect(b[1], "b", b[1], "b"))
	for _, other := range []struct{ brief, story, in, of string }{{b[1], "b", b[0], "a"}, {b[2], "c", b[1], "b"}} {
		for _, said := range []store.Said{store.SaidOne, store.SaidNothing, store.SaidApart, store.SaidNothing} {
			must(t, r.Judge(other.brief, other.story, other.in, other.of, said))
		}
	}
	if got := runShown(t, r, b[1], "b"); got != "[b]" {
		t.Errorf("a story taken out on its own page is back as %s", got)
	}

	r, b = days(t, []string{"a"}, []string{"b"})
	must(t, r.Connect(b[1], "b", b[0], "a"))
	// A build before the Laboratory kept no answer of the two alone.
	must(t, r.Store.Update(func(d *store.Data) error { d.Judged = nil; return nil }))
	for _, said := range []store.Said{store.SaidOne, store.SaidNothing, store.SaidApart, store.SaidNothing} {
		must(t, r.Judge(b[1], "b", b[0], "a", said))
	}
	if got := runShown(t, r, b[1], "b"); got != "[b] a" {
		t.Errorf("two connected on Today are left as %s", got)
	}
}

// A running story of two alone that is no such thing is taken apart by the
// answer, and put together by the next.
func TestAnAnswerTakesTwoApart(t *testing.T) {
	t.Parallel()
	r, b := days(t, []string{"a"}, []string{"b from a"})
	for _, w := range []struct {
		said store.Said
		want string
	}{{store.SaidApart, "[b]"}, {store.SaidNothing, "[b] a"}, {store.SaidApart, "[b]"}, {store.SaidOne, "[b] a"}} {
		must(t, r.Judge(b[1], "b", b[0], "a", w.said))
		if got := runShown(t, r, b[1], "b"); got != w.want {
			t.Errorf("said %q, Today shows %s, want %s", w.said, got, w.want)
		}
	}
}

// What the user says on Today stands over what they answered before, and a Yes
// over a story taken out: neither leaves an answer that says another thing.
func TestTodayAndTheAnswersSayTheSame(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		do            func(r *Review, b []string) error
		shown, judged string
	}{
		"a story linked by a Yes is taken out on its own page": {func(r *Review, b []string) error {
			return errors.Join(r.Judge(b[1], "b", b[0], "a", store.SaidOne), r.Disconnect(b[1], "b", b[1], "b"))
		}, "[b]", "ab apart"},
		"a Yes for a story taken out": {func(r *Review, b []string) error {
			return errors.Join(r.Connect(b[1], "b", b[0], "a"), r.Connect(b[2], "c", b[1], "b"), r.Disconnect(b[2], "c", b[2], "c"),
				r.Judge(b[2], "c", b[1], "b", store.SaidOne))
		}, "c [b] a", "ab one, bc one"},
		"a No, and the two are connected by way of a third": {func(r *Review, b []string) error {
			return errors.Join(r.Judge(b[1], "b", b[0], "a", store.SaidApart), r.Connect(b[2], "c", b[0], "a"), r.Connect(b[2], "c", b[1], "b"))
		}, "c [b] a", "ac one, bc one"},
	} {
		r, b := days(t, []string{"a"}, []string{"b"}, []string{"c"})
		must(t, c.do(r, b))
		var judged []string
		r.Store.Read(func(d *store.Data) {
			for _, p := range d.Judged {
				judged = append(judged, p.A+p.B+" "+string(d.JudgedAs(p.A, p.B)))
			}
		})
		if got := runShown(t, r, b[1], "b"); got != c.shown || strings.Join(judged, ", ") != c.judged {
			t.Errorf("%s: Today shows %s and the answers are %q, want %s and %q", name, got, judged, c.shown, c.judged)
		}
	}
}
