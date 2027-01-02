package brief

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

var day = time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)

// fixture is a brief of two stories in two sections, both drafted, the
// second with Tim's own wording.
func fixture() store.Brief {
	mine := store.Draft{Headline: "Rollup fees fall", Blurb: "Both rollups cut fees a day after the blob change. Swaps cost cents."}
	return store.Brief{
		ID:    "2026-12-11",
		Order: []string{"l2", "fork"},
		Items: []store.Item{
			{ID: "a", Source: 1, Kind: "post", Author: "@client", URL: "https://x.com/client/status/1", Text: "Our fork release is out."},
			{ID: "b", Source: 2, Kind: "article", URL: "https://blog.example.org/fork", Title: "Fork release"},
			{ID: "c", Source: 3, Kind: "topic", URL: "https://forum.example.org/t/fees/7", Title: "Fees after blobs"},
		},
		Stories: []store.Story{
			{ID: "fork", Section: "protocol", Items: []string{"a", "b"}, Headline: "Release",
				Drafts: []store.Draft{{Headline: "Clients ship fork releases", Blurb: "Every execution client has a release for the fork. Operators upgrade before the date."}}},
			{ID: "l2", Section: "layer2", Items: []string{"c"}, Headline: "Fees", HandEdit: &mine, Mine: true,
				Drafts: []store.Draft{{Headline: "Fees", Blurb: "Not this one."}}},
		},
	}
}

func issue() Issue {
	return Issue{Number: 12, Day: day, Footer: "Send a tip to [tips](mailto:tips@example.org).", Cap: 90,
		Subject: store.DefaultSubject, Masthead: store.DefaultMasthead, Dateline: store.DefaultDateline,
		Sources: map[int64]store.Source{2: {Name: "Example blog"}, 3: {Name: "Example forum"}}}
}

// The brief runs its stories in the order they were put, whatever their
// sections, each with the wording picked or typed, its links credited,
// the original first, and the title names the top story.
func TestTheBriefAsItGoesOut(t *testing.T) {
	t.Parallel()
	b := fixture()
	out := Of(&b, issue())
	all := out.Stories()
	if len(all) != 2 || all[0].Story != "l2" || all[0].Headline != "Rollup fees fall" || all[1].Story != "fork" {
		t.Fatalf("stories %+v", all)
	}
	if len(out.Sections) != 1 || out.Sections[0].Name != "" {
		t.Errorf("sections %+v, want one with no name", out.Sections)
	}
	if got := all[1].Links; len(got) != 2 || got[0].Name != "Example blog" || got[1].Name != "@client" {
		t.Errorf("links %+v, want the article before the post about it, credited", got)
	}
	if out.Title != "Friday's brief · No. 12 · 11 December" || out.Masthead != "" || out.Dateline != "" {
		t.Errorf("title %q, masthead %q, dateline %q", out.Title, out.Masthead, out.Dateline)
	}
	b.Title = "My own title"
	if Of(&b, issue()).Title != "My own title" {
		t.Error("Tim's title did not go in")
	}
	if out.Seconds != all[0].Seconds+all[1].Seconds || all[0].Seconds == 0 {
		t.Errorf("seconds %d of %+v", out.Seconds, all)
	}
}

// The preview equals the Markdown, see the spec's Build batches: the
// preview is the HTML of the Markdown, and every headline, blurb and
// link of the Markdown is in it as it reads.
func TestThePreviewEqualsTheMarkdown(t *testing.T) {
	t.Parallel()
	b := fixture()
	b.Stories[0].Drafts[0].Blurb = "Uses *stars*, [brackets](javascript:alert(1)) and <script>x</script> as text."
	// A heading and a line under it as Settings can have them, none by
	// default.
	is := issue()
	is.Masthead, is.Dateline = "{weekday}'s brief", "{date} · No. {number} · {minutes} min read"
	md := Markdown(Of(&b, is))
	page := HTML(md)
	for _, want := range []string{
		">Friday&#39;s brief</h1>",
		// The headline is the link to the first source.
		`<a href="https://blog.example.org/fork" style="color:inherit;text-decoration:none">Clients ship fork releases</a></h3>`,
		"Uses *stars*, [brackets](javascript:alert(1)) and &lt;script&gt;x&lt;/script&gt; as text.",
		`<a href="mailto:tips@example.org" style="color:inherit">tips</a>`,
		">11 December 2026 · No. 12 · 1 min read</h2>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the preview lacks %q:\n%s", want, page)
		}
	}
	// No opening line and no reading time: the news alone, as Tim asked
	// on 11 December 2026.
	if strings.Contains(page, "seconds to read") {
		t.Errorf("the email says its reading time:\n%s", page)
	}
	// No section names and no row of other sources: the headline is a
	// story's one link.
	for _, not := range []string{"Layer 2", "Also:", "x.com/client"} {
		if strings.Contains(page, not) {
			t.Errorf("the email has %q:\n%s", not, page)
		}
	}
	if strings.Contains(page, "<script") || strings.Contains(page, "javascript:") && strings.Contains(page, `href="javascript`) {
		t.Errorf("text from outside became HTML:\n%s", page)
	}
	if HTML(md) != page {
		t.Error("the same Markdown gave two pages")
	}
}

// The email names no colour, so its words take the colour of the page
// they are shown on: dark on the white of the mail template, light on the
// black of Tim's site, where dark greys of its own all but vanished, 13
// December 2026. A link takes the colour of its words, or a mail app
// paints it blue.
func TestTheEmailTakesItsColourFromThePage(t *testing.T) {
	t.Parallel()
	b := fixture()
	is := issue()
	is.Masthead, is.Dateline = "{weekday}'s brief", "{date} · No. {number} · {minutes} min read"
	mail := Email(Of(&b, is))
	if hex := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(`).FindString(mail); hex != "" {
		t.Errorf("the email names the colour %q:\n%s", hex, mail)
	}
	for _, m := range regexp.MustCompile(`color:[^;"]*`).FindAllString(mail, -1) {
		if m != "color:inherit" {
			t.Errorf("the email sets %q:\n%s", m, mail)
		}
	}
	if n, links := len(regexp.MustCompile(`<a [^>]*style="color:inherit`).FindAllString(mail, -1)), strings.Count(mail, "<a "); n != links || links == 0 {
		t.Errorf("%d of %d links take the colour of their words:\n%s", n, links, mail)
	}
	// A rule, too: the browser's own style would make it grey.
	if n, rules := len(regexp.MustCompile(`<hr style="[^"]*color:inherit`).FindAllString(mail, -1)), strings.Count(mail, "<hr"); n != rules || rules != 2 {
		t.Errorf("%d of %d rules take the colour of the words:\n%s", n, rules, mail)
	}
}

// The email names the newsletter nowhere, since the sender does: Tim
// found the name three times over in his notification, 11 December 2026.
// It runs in one column, as wide as email is read, with no hidden preview
// text before it.
func TestTheEmailStartsWithItsHeadingInOneColumn(t *testing.T) {
	t.Parallel()
	b := fixture()
	out := Of(&b, issue())
	mail := Email(out)
	if strings.Contains(mail, "Ether Times") {
		t.Errorf("the email names the newsletter:\n%s", mail)
	}
	// By default no heading and no line under it: the email starts with
	// the lead story, the first text a notification shows under the
	// subject, the day's brief.
	if !strings.HasPrefix(mail, `<table role="presentation" width="600" align="center" cellpadding="0" cellspacing="0" border="0" style="width:100%;max-width:600px;margin:0 auto;color:inherit"><tr><td>`+"\n<h3") || !strings.HasSuffix(mail, "</p>\n</td></tr></table>\n") {
		t.Errorf("the email does not start with the lead story in one column:\n%s", mail)
	}
	// Nothing stands over the lead story then, so no room either, as Tim
	// saw in the preview: the stories after it keep theirs.
	if !strings.Contains(mail, "<tr><td>\n<h3 style=\""+headStyle+"font-size:20px;line-height:1.3;margin:0 0 6px\">") || strings.Count(mail, "margin:26px 0 6px") != strings.Count(mail, "<h3")-1 {
		t.Errorf("the lead story has room over it, or the later stories none:\n%s", mail)
	}
	is := issue()
	is.Masthead = "{weekday}'s brief"
	if !strings.Contains(Email(Of(&b, is)), `<tr><td>`+"\n<h1") {
		t.Error("with a heading the email does not start with it")
	}
	if headed := Email(Of(&b, is)); strings.Count(headed, "margin:26px 0 6px") != strings.Count(headed, "<h3") {
		t.Errorf("under a heading the lead story has no room over it:\n%s", headed)
	}
	b.Order = nil
	if got := Of(&b, issue()).Title; got != "Friday's brief · No. 12 · 11 December" {
		t.Errorf("a brief with no story is titled %q, want the day's brief", got)
	}
	is.Subject = "{headline}"
	if got := Of(&b, is).Title; got != "The Ether Times" {
		t.Errorf("a brief with no story and a headline for subject is titled %q, want the name, not an empty subject", got)
	}
}

// A reading time is told in whole minutes, never as none.
func TestMinutes(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ seconds, want int }{{0, 1}, {29, 1}, {89, 1}, {90, 2}, {150, 3}} {
		if got := Minutes(c.seconds); got != c.want {
			t.Errorf("Minutes(%d) = %d, want %d", c.seconds, got, c.want)
		}
	}
}

// ours are the tags HTML writes, a cashtag's span whole with nothing but
// the cashtag in it, and nothing else may come out as a tag.
var ours = regexp.MustCompile(`</?(h1|h2|h3|p|strong|hr|a|br)( [^<>]*)?>|<span style="color:#1d9bf0" data-cashtag="\d+">\$[A-Za-z][A-Za-z0-9]*</span>`)

func FuzzHTML(f *testing.F) {
	f.Add("# A\n\n**B**\n\nC [d](https://e.org) \\*f\\*\n\n---\n\nG")
	f.Add("[x](https://a.org/\"onmouseover=\"y)")
	f.Add("\\")
	f.Add("0  \n0")
	f.Add("**$OP [a](https://e.org)**\n\n($ETH<b>) [$ARB\\_](https://e.org) $12")
	f.Fuzz(func(t *testing.T, md string) {
		page := ours.ReplaceAllString(HTML(md), "")
		if strings.ContainsAny(page, "<>") {
			t.Errorf("a tag that is not ours in %q", page)
		}
	})
}

// failing are the fixtures made to fail each check that reads the brief
// alone, see the spec's Build batches.
func TestEachCheckFailsOnAFixtureMadeToFailIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		kind   string
		break_ func(b *store.Brief)
	}{
		// A story whose words were emptied, issue 498.
		{CheckWords, func(b *store.Brief) { b.Stories[0].HandEdit, b.Stories[0].Mine = &store.Draft{}, true }},
		{CheckCredits, func(b *store.Brief) { b.Stories[1].Items = nil }},
	} {
		b := fixture()
		is := issue()
		passing := Findings(&b, Of(&b, is), 0)
		for _, f := range passing {
			if f.Kind == c.kind {
				t.Errorf("%s fails on the brief made to pass: %+v", c.kind, f)
			}
		}
		c.break_(&b)
		failed := false
		for _, f := range Findings(&b, Of(&b, is), 0) {
			if f.Kind == c.kind && !f.Waiting {
				failed = true
			}
		}
		if !failed {
			t.Errorf("%s did not fail on the fixture made to fail it", c.kind)
		}
	}
}

// The check that asks the web fails on a fixture made to fail it, keeps
// what it found in the brief, and checks again only what changed.
func TestTheChecksThatAskFailAndAreKept(t *testing.T) {
	t.Parallel()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return day })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.NewBrief(day, day.Add(-24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief("2026-12-11", func(b *store.Brief) error {
		f := fixture()
		f.ID = b.ID
		*b = f
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	asked := 0
	c := &Checker{Store: st,
		Get: func(_ context.Context, link string) error {
			asked++
			if strings.Contains(link, "forum.example.org") {
				return errors.New("404 Not Found")
			}
			return nil
		},
	}
	if err := c.Run(context.Background(), "2026-12-11", issue(), nil); err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief("2026-12-11")
	got := map[string]string{}
	for _, f := range Findings(&b, Of(&b, issue()), 0) {
		got[f.Kind+" "+f.Story] = f.Says
	}
	if !strings.Contains(got["links l2"], "404") || len(got) != 1 {
		t.Errorf("findings %v", got)
	}
	before := asked
	if err := c.Run(context.Background(), "2026-12-11", issue(), nil); err != nil {
		t.Fatal(err)
	}
	if asked != before {
		t.Error("a check of what did not change ran again")
	}
}

// Issue 563: a check of links that ends while Publish sends the brief is
// kept once the send failed.
func TestTheCheckOfLinksWaitsForASend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return day })
		if err != nil {
			t.Fatal(err)
		}
		b, err := st.NewBrief(day, day.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
			f := fixture()
			f.ID = b.ID
			*b = f
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		var release func()
		c := &Checker{Store: st, Get: func(context.Context, string) error {
			if release == nil {
				if release, err = st.Hold(b.ID); err != nil {
					t.Error(err)
				}
			}
			return nil
		}}
		done := make(chan error, 1)
		go func() { done <- c.Run(t.Context(), b.ID, issue(), nil) }()
		synctest.Wait()
		release()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if b, err := st.Brief(b.ID); err != nil || len(b.Checks) == 0 {
			t.Errorf("the checks are not in the brief once the send failed, %v", err)
		}
	})
}

// A brief's number is one more than the briefs before it that went out,
// and a brief goes out every day, a weekend too: one whose window ends on
// a Friday afternoon goes out on Saturday at the send time, and one whose
// window ends on a Saturday morning that same Saturday.
func TestTheNumberAndTheDay(t *testing.T) {
	at := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC) // a Monday
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for n := range 3 {
		b, err := st.OpenBrief(at.AddDate(0, 0, n))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
		if n == 2 {
			continue // the third is today's, not out yet
		}
		if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
			b.Step, b.Link = store.StepSent, "https://example.org/"+b.ID
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []int{1, 2, 3} {
		b, err := st.Brief(ids[i])
		if err != nil {
			t.Fatal(err)
		}
		is, err := IssueOf(st, &b)
		if err != nil {
			t.Fatal(err)
		}
		if is.Number != want {
			t.Errorf("brief %s is No. %d, want %d", b.ID, is.Number, want)
		}
	}

	friday := store.Brief{Window: store.Window{To: time.Date(2026, 12, 11, 15, 0, 0, 0, store.Berlin)}}
	if got := SendDay(st, &friday); got.Day() != 12 || got.Hour() != 13 {
		t.Errorf("a window ending Friday 15:00 goes out %v", got)
	}
	saturday := store.Brief{Window: store.Window{To: time.Date(2026, 12, 12, 10, 0, 0, 0, store.Berlin)}}
	if got := SendDay(st, &saturday); got.Day() != 12 || got.Hour() != 13 {
		t.Errorf("a window ending Saturday 10:00 goes out %v", got)
	}
	thursday := store.Brief{Window: store.Window{To: time.Date(2026, 12, 10, 9, 0, 0, 0, store.Berlin)}}
	if got := SendDay(st, &thursday); got.Day() != 10 || got.Hour() != 13 {
		t.Errorf("a window ending Thursday 9:00 goes out %v", got)
	}
	// Tagged on the 1st after the send time the ten days end on the 11th after
	// it, so the brief of the 12th is the first that may, and one tagged
	// before it may be again on the 11th.
	for hour, day := range map[int]int{22: 12, 9: 11} {
		tagged := time.Date(2026, 12, 1, hour, 39, 0, 0, store.Berlin)
		got := TagsAgain(st, tagged)
		who := store.Tag{X: "aave"}
		if got.Day() != day || got.Hour() != 13 || !store.Free(who, map[string]time.Time{store.Key("aave"): tagged}, got) || store.Free(who, map[string]time.Time{store.Key("aave"): tagged}, got.AddDate(0, 0, -1)) {
			t.Errorf("tagged at %v they are tagged again at %v, want the 13:00 of the %dth, the first that may", tagged, got, day)
		}
	}
}

// A finding is credited to the dashboard it was read on, whose page it
// links, and one that links another site to that site: a price read on
// Kraken links CoinGecko.
func TestAFindingIsCreditedToTheSiteItLinks(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ kind, url, name, address, want string }{
		{"finding", "https://www.growthepie.com/fundamentals/transaction-count", "growthepie", "https://www.growthepie.com", "growthepie"},
		{"finding", "https://www.coingecko.com/en/coins/rarible", "Kraken", "https://www.kraken.com", "coingecko.com"},
		{"article", "https://links.example/a", "Example blog", "https://blog.example.org/feed", "Example blog"},
	} {
		if got := Credit(store.Item{Kind: tc.kind, URL: tc.url}, store.Source{Name: tc.name, Address: tc.address}); got != tc.want {
			t.Errorf("%s from %s is credited %q, want %q", tc.url, tc.name, got, tc.want)
		}
	}
}

// The main source chosen by hand is what the headline links to, while
// the story has it, and the subject, the masthead and the line under it
// are the settings filled in.
func TestTheMainSourceAndTheEmailsParts(t *testing.T) {
	t.Parallel()
	b := fixture()
	b.Stories[0].Main = "a"
	is := issue()
	is.Subject, is.Masthead, is.Dateline = "Ether #{number}: {headline} {x}", "Ether Daily", ""
	out := Of(&b, is)
	if got := out.Stories()[1].Links; got[0].Name != "@client" {
		t.Errorf("links %+v, want the post chosen as main first", got)
	}
	if out.Title != "Ether #12: Rollup fees fall {x}" || out.Masthead != "Ether Daily" || out.Dateline != "" {
		t.Errorf("title %q, masthead %q, dateline %q", out.Title, out.Masthead, out.Dateline)
	}
	md := Markdown(out)
	if !strings.HasPrefix(md, "# Ether Daily\n\n**[") {
		t.Errorf("the email starts %q, want the masthead and no line under it", md[:40])
	}
	// What tells other news than the story links to nothing, but for the
	// item chosen by hand.
	b.Stories[0].Beside = []string{"a"}
	chosen := Of(&b, is)
	if got := chosen.Stories()[1].Links; len(got) != 2 {
		t.Errorf("links %+v, want the item chosen though it stood beside", got)
	}
	b.Stories[0].Main = ""
	told := Of(&b, is)
	if got := told.Stories()[1].Links; len(got) != 1 || got[0].Name != "Example blog" {
		t.Errorf("links %+v, want none of the news beside", got)
	}
	b.Stories[0].Beside = nil
	b.Stories[0].Main = "gone"
	again := Of(&b, issue())
	if got := again.Stories()[1].Links; got[0].Name != "Example blog" {
		t.Errorf("links %+v, want the original when the main item is gone", got)
	}
}

// The cap of a brief is Settings' while it has not gone out to every
// subscriber, and the one it went out under once it has. A brief sent
// before the cap was kept went out under Settings' cap, or under the
// default when Settings changed it since.
func TestTheCapABriefIsHeldTo(t *testing.T) {
	t.Parallel()
	sent := day
	for _, c := range []struct {
		name    string
		brief   store.Brief
		changed time.Time
		want    int
	}{
		{"not sent", store.Brief{}, sent.Add(time.Hour), 240},
		{"tested only", store.Brief{Step: store.StepDraft}, sent.Add(time.Hour), 240},
		{"sent with its cap", store.Brief{Step: store.StepSent, SendAt: sent, Sent: &store.Email{Cap: 120}}, sent.Add(time.Hour), 120},
		{"on its way with its cap", store.Brief{Step: store.StepSending, SendAt: sent, Sent: &store.Email{Cap: 120}}, sent.Add(time.Hour), 120},
		{"sent before the cap was kept, Settings changed since", store.Brief{Step: store.StepSent, SendAt: sent, Sent: &store.Email{}}, sent.Add(time.Hour), 90},
		{"sent before the cap was kept, Settings changed before", store.Brief{Step: store.StepSent, SendAt: sent, Sent: &store.Email{}}, sent.Add(-time.Hour), 240},
	} {
		st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return sent })
		if err != nil {
			t.Fatal(err)
		}
		var got int
		err = st.Update(func(d *store.Data) error {
			if err := d.SetSetting(SecondsSetting, json.RawMessage("240"), c.changed); err != nil {
				return err
			}
			got = CapOf(d, &c.brief)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s: the cap is %d, want %d", c.name, got, c.want)
		}
	}
}

// A hack DefiLlama lists, dated at the start of its day, and the post
// that broke it are one story, and the story links to the post: the
// event's link is a dashboard's page of what was hacked, not anybody's
// account of the hack.
func TestAStoryOfAHackLinksToWhoReportedIt(t *testing.T) {
	items := map[string]store.Item{
		"hack": {ID: "hack", Kind: "event", URL: "https://defillama.com/protocol/pooltogether-v3", At: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)},
		"post": {ID: "post", Kind: "post", URL: "https://x.com/peckshieldalert/status/9", At: time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)},
	}
	s := store.Story{Items: []string{"hack", "post"}}
	if got := Main(&store.Brief{}, &s, items); got != "post" {
		t.Errorf("the story links to %q, want the post", got)
	}
}

// The post Tim bookmarked is the main source of its story, before an
// article about it, written earlier or not, until he chooses another by
// hand. Where he bookmarked a reply it is the post that one answers, and
// a story whose email went out with the article first stays as it went.
func TestABookmarkedPostIsTheMainSource(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	article := store.Item{ID: "article", Kind: "article", URL: "https://news.example/a_(b)?b=1&c=2", At: at.Add(-time.Hour)}
	first := store.Item{ID: "first", Kind: "post", URL: "https://x.com/one/status/1", At: at.Add(-time.Minute)}
	post := store.Item{ID: "post", Kind: "post", URL: "https://x.com/dev/status/2", At: at, Bookmarked: true}
	reply := store.Item{ID: "reply", Kind: "post", URL: "https://x.com/other/status/3", At: at, Bookmarked: true}
	answered := store.Item{ID: "answered", Kind: "post", URL: "https://x.com/dev/status/4", At: at, Answered: true}
	out := func(email string) *store.Brief {
		return &store.Brief{Step: store.StepSent, Sent: &store.Email{HTML: email}}
	}
	for _, c := range []struct {
		name  string
		brief *store.Brief
		story store.Story
		want  string
	}{
		{"with an article", &store.Brief{}, store.Story{Items: []string{"article", "first", "post"}}, "post"},
		{"whose story the Collect took in", &store.Brief{}, store.Story{Items: []string{"article", "by"}}, "by"},
		{"a reply bookmarked", &store.Brief{}, store.Story{Items: []string{"article", "reply", "answered"}}, "answered"},
		{"another chosen by hand", &store.Brief{}, store.Story{Items: []string{"article", "first", "post"}, Main: "first"}, "first"},
		{"none bookmarked", &store.Brief{}, store.Story{Items: []string{"first", "article"}}, "article"},
		{"about other news", &store.Brief{}, store.Story{Items: []string{"article", "post"}, Beside: []string{"post"}}, "article"},
		{"gone out with the article", out(HTML("[A headline](" + escapeURL(article.URL) + ")")), store.Story{Items: []string{"article", "post"}}, "article"},
		{"bookmarked with no page on the web", &store.Brief{}, store.Story{Items: []string{"article", "nowhere"}}, "article"},
		{"gone out with the post", out(HTML("[A headline](" + post.URL + ")")), store.Story{Items: []string{"article", "post"}}, "post"},
		{"left out of an email that went out", out(HTML("[A headline](https://news.example/other)")), store.Story{Items: []string{"article", "post"}}, "post"},
	} {
		items := map[string]store.Item{"article": article, "first": first, "post": post, "reply": reply, "answered": answered,
			"by":      {ID: "by", Kind: "post", URL: "https://x.com/dev/status/5", At: at, ByBookmark: true},
			"nowhere": {ID: "nowhere", Kind: "post", At: at, Bookmarked: true}}
		if got := Main(c.brief, &c.story, items); got != c.want {
			t.Errorf("%s: the headline links to %q, want %q", c.name, got, c.want)
		}
		if got := Links(c.brief, &c.story, items, nil); len(got) == 0 || got[0].URL != items[c.want].URL {
			t.Errorf("%s: the links are %v, want %s first", c.name, got, items[c.want].URL)
		}
	}
}

// The thread on X says what the email says, story by story, in the
// brief's order, the first story its first post: each story's headline
// over its blurb, in the lines Tim gave it, with no links and no source
// names, and nothing of the brief itself.
func TestTheThreadTellsTheBriefStoryByStory(t *testing.T) {
	t.Parallel()
	b := fixture()
	b.Stories = append(b.Stories,
		store.Story{ID: "bridge", Headline: "A bridge  pauses", Drafts: []store.Draft{{Headline: "A bridge pauses", Blurb: "Withdrawals stop\nfor an audit."}}},
		store.Story{ID: "date", Headline: "Testnet date set"})
	b.Order = []string{"l2", "fork", "bridge", "date"}
	out := Of(&b, issue())
	out.Title = "Friday's brief · No. 12 · 11 December"
	got := Thread(out, store.PaidX)
	want := []string{
		"Rollup fees fall\n\nBoth rollups cut fees a day after the blob change. Swaps cost cents.",
		"Clients ship fork releases\n\nEvery execution client has a release for the fork. Operators upgrade before the date.",
		"A bridge pauses\n\nWithdrawals stop\nfor an audit.",
		"Testnet date set",
	}
	if len(got) != len(want) {
		t.Fatalf("thread of %d posts %q, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("post %d is\n%q\nwant\n%q", i, got[i], want[i])
		}
	}
	for i, p := range got {
		if strings.Contains(p, "https://") || strings.Contains(p, "Example blog") || strings.Contains(p, "**") {
			t.Errorf("post %d carries a link, a source or bold: %q", i, p)
		}
	}
}

// A brief of one story is one post, and a brief with none has no thread
// to post.
func TestAThreadOfOneStoryAndOfNone(t *testing.T) {
	t.Parallel()
	one := Brief{Title: "Brief", Sections: []Section{{Entries: []Entry{{Headline: "Only one", Blurb: "It is all."}}}}}
	if got := Thread(one, store.PaidX); len(got) != 1 || got[0] != "Only one\n\nIt is all." {
		t.Errorf("thread of one story %q", got)
	}
	if got := Thread(Brief{Title: "Empty"}, store.PaidX); got != nil {
		t.Errorf("a brief with no stories has the thread %q", got)
	}
}

// A blurb keeps the line breaks Tim typed, issue 322: an empty line
// starts a paragraph and a single break a line, in the Markdown, in the
// email and in the preview, which is the email. Each line is still
// escaped, so a line that starts with a dash or a hash is text.
func TestABlurbKeepsItsLines(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, want string }{
		{"One  line.", "One line."},
		{"\n\nFirst\r\nsecond \n\n\n\n Third.\n\n", "First\nsecond\n\nThird."},
		{" \n \t\n", ""},
	} {
		if got := Lines(tc.in); got != tc.want {
			t.Errorf("Lines(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	b := fixture()
	b.Stories = append(b.Stories, store.Story{ID: "bridge", Headline: "A bridge pauses", Drafts: []store.Draft{{Headline: "A bridge pauses", Blurb: "Withdrawals stop\n- for an audit.\n\n# Funds are safe.\n+ 1. ===\n12. ok 2.5 million"}}})
	b.Order = []string{"bridge"}
	out := Of(&b, issue())
	md := Markdown(out)
	if !strings.Contains(md, "Withdrawals stop"+hardBreak+"\\- for an audit.\n\n\\# Funds are safe."+hardBreak+"\\+ 1. ==="+hardBreak+"12\\. ok 2.5 million\n\n") {
		t.Errorf("Markdown:\n%s", md)
	}
	email := Email(out)
	if !strings.Contains(email, `margin:0">Withdrawals stop<br>- for an audit.</p>`) || !strings.Contains(email, `margin:16px 0 0"># Funds are safe.<br>+ 1. ===<br>12. ok 2.5 million</p>`) {
		t.Errorf("email:\n%s", email)
	}
}

// Ghost lays the email and the page out itself, so it gets the brief
// without its column, and what never had this one stays whole.
func TestTheColumnComesOffWhole(t *testing.T) {
	t.Parallel()
	b := Brief{Sections: []Section{{Entries: []Entry{{Headline: "Fork date set", Blurb: "In March."}}}}}
	if got, want := Bare(Email(b)), HTML(Markdown(b)); got != want {
		t.Errorf("without its column the email is %q, want %q", got, want)
	}
	for _, s := range []string{"", "<p>In March.</p>", "<table><tr><td>\nIn March.</td></tr></table>\n", column + "In March."} {
		if got := Bare(s); got != s {
			t.Errorf("Bare(%q) is %q", s, got)
		}
	}
}

// Ghost breaks a style that holds a quote, and Gmail then drops it whole,
// so the headlines of an email came with no face, no size and a gap over
// the first one. No style of the email holds one, whatever part it is of.
func TestNoStyleOfTheEmailHoldsAQuote(t *testing.T) {
	t.Parallel()
	email := Email(Brief{
		Masthead: "Friday's brief", Dateline: "11 December", Footer: "[Unsubscribe](https://times.example)",
		Sections: []Section{{Entries: []Entry{{
			Headline: "Fork date set", Links: []Link{{URL: "https://blog.example/fork"}},
			Blurb: "$ETH holders wait, says @ada.\n\nIn March.",
			Tag:   &Tagged{Name: "Ada", Handle: "ada", X: "ada", Profile: "https://x.com/ada"},
		}}}},
	})
	for _, part := range []string{"<h1 ", "<h2 ", "<h3 ", "<p ", "<hr ", "data-tag=", "data-cashtag="} {
		if !strings.Contains(email, part) {
			t.Errorf("the email has no %q to look at:\n%s", part, email)
		}
	}
	styles := regexp.MustCompile(`style="([^"]*)"`).FindAllStringSubmatch(email, -1)
	if len(styles) != strings.Count(email, "style=") {
		t.Errorf("%d styles read of %d", len(styles), strings.Count(email, "style="))
	}
	for _, s := range styles {
		if strings.ContainsAny(s[1], "'&") {
			t.Errorf("the style %q holds a quote", s[1])
		}
	}
}
