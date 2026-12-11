package brief

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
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
	if out.Title != "Rollup fees fall" || out.Masthead != "Friday's brief" || out.Dateline != "11 December 2026 · No. 12 · 1 min read" {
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
	md := Markdown(Of(&b, issue()))
	page := HTML(md)
	for _, want := range []string{
		">Friday&#39;s brief</h1>",
		// The headline is the link to the first source.
		`<a href="https://blog.example.org/fork" style="color:#111214;text-decoration:none">Clients ship fork releases</a></h3>`,
		"Uses *stars*, [brackets](javascript:alert(1)) and &lt;script&gt;x&lt;/script&gt; as text.",
		`<a href="mailto:tips@example.org" style="color:#6b6c70">tips</a>`,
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

// The email names the newsletter nowhere, since the sender does, and an
// inbox shows the next headlines under the subject, the lead one: Tim
// found the name three times over in his notification, 11 December 2026.
// It runs in one column, as wide as email is read.
func TestTheEmailShowsTheNewsUnderTheSubject(t *testing.T) {
	t.Parallel()
	b := fixture()
	out := Of(&b, issue())
	mail := Email(out)
	if strings.Contains(mail, "Ether Times") {
		t.Errorf("the email names the newsletter:\n%s", mail)
	}
	hidden := `<div style="display:none;max-height:0;overflow:hidden;mso-hide:all">Also: Clients ship fork releases&#847;`
	if !strings.HasPrefix(mail, hidden) {
		t.Errorf("the email starts %q, want the preview text hidden first", mail[:min(len(mail), 120)])
	}
	if !strings.Contains(mail, `max-width:600px;margin:0 auto"><tr><td>`+"\n<h1") || !strings.HasSuffix(mail, "</p>\n</td></tr></table>\n") {
		t.Errorf("the brief is not in one column:\n%s", mail)
	}
	if strings.Contains(HTML(Markdown(out)), "display:none") {
		t.Error("the preview text is in the HTML of the Markdown, which the web copy shows too")
	}
	is := issue()
	is.Masthead = ""
	if !strings.Contains(Email(Of(&b, is)), `<tr><td>`+"\n<h2") {
		t.Error("with no title the email does not start with the line under it")
	}
	b.Order = nil
	if got := Of(&b, issue()).Title; got != "The Ether Times" {
		t.Errorf("a brief with no story is titled %q, want the name, not an empty subject", got)
	}
}

// Every link of the email is over https, the story's as the source gave
// it over http and the footer's as Tim typed it: no reader is sent to a
// page in the clear, as Tim asked, 11 December 2026.
func TestEveryLinkOfTheEmailIsHTTPS(t *testing.T) {
	t.Parallel()
	b := fixture()
	b.Items[1].URL = "http://blog.example.org/fork"
	is := issue()
	is.Footer = "Tips to [us](HTTP://example.org/tips) or [mail](mailto:tips@example.org)."
	page := HTML(Markdown(Of(&b, is)))
	for _, want := range []string{`href="https://blog.example.org/fork"`, `href="https://example.org/tips"`, `href="mailto:tips@example.org"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the email lacks %s:\n%s", want, page)
		}
	}
	if strings.Contains(strings.ToLower(page), `href="http:`) {
		t.Errorf("a link in the clear:\n%s", page)
	}
}

// A blurb of dashes reads as dashes, not as the rule over the footer,
// which would set every story after it in the footer's small grey.
func TestABlurbOfDashesIsNoRule(t *testing.T) {
	t.Parallel()
	b := fixture()
	b.Stories[1].HandEdit.Blurb = "---"
	page := HTML(Markdown(Of(&b, issue())))
	if n := strings.Count(page, "<hr"); n != 1 {
		t.Errorf("%d rules, want the footer's alone:\n%s", n, page)
	}
	if !strings.Contains(page, ">---</p>") || !strings.Contains(page, "font-size:16px;line-height:1.6;color:#2e2f33;margin:0\">Every execution client") {
		t.Errorf("the dashes or the story after them are not set as a story:\n%s", page)
	}
}

// The preview text names the two headlines after the first and how
// many more there are.
func TestThePreviewTextNamesTheNextHeadlines(t *testing.T) {
	t.Parallel()
	brief := func(heads ...string) Brief {
		var s Section
		for _, h := range heads {
			s.Entries = append(s.Entries, Entry{Headline: h})
		}
		return Brief{Sections: []Section{s}}
	}
	for _, c := range []struct {
		heads []string
		want  string
	}{
		{nil, ""},
		{[]string{"Lead"}, ""},
		{[]string{"Lead", "Fees fall"}, "Also: Fees fall"},
		{[]string{"Lead", "Fees fall", "A fork date"}, "Also: Fees fall and A fork date"},
		{[]string{"Lead", "Fees fall", "A fork  date", "Four", "Five"}, "Also: Fees fall, A fork date, and 2 more"},
	} {
		if got := Preview(brief(c.heads...)); got != c.want {
			t.Errorf("Preview of %q = %q, want %q", c.heads, got, c.want)
		}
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

// ours are the tags HTML writes, and nothing else may come out as a tag.
var ours = regexp.MustCompile(`</?(h1|h2|h3|p|strong|hr|a)( [^<>]*)?>`)

func FuzzHTML(f *testing.F) {
	f.Add("# A\n\n**B**\n\nC [d](https://e.org) \\*f\\*\n\n---\n\nG")
	f.Add("[x](https://a.org/\"onmouseover=\"y)")
	f.Add("\\")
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
		break_ func(b *store.Brief, is *Issue)
	}{
		{CheckDrafts, func(b *store.Brief, _ *Issue) { b.Stories[0].Drafts = nil }},
		{CheckRepeat, func(b *store.Brief, _ *Issue) { b.Stories[0].Covered = true }},
		{CheckLength, func(b *store.Brief, is *Issue) { is.Cap = 5 }},
		{CheckCredits, func(b *store.Brief, _ *Issue) { b.Stories[1].Items = nil }},
	} {
		b := fixture()
		is := issue()
		passing := Findings(&b, Of(&b, is), Bounds{Least: 1, Most: 12})
		for _, f := range passing {
			if f.Kind == c.kind {
				t.Errorf("%s fails on the brief made to pass: %+v", c.kind, f)
			}
		}
		c.break_(&b, &is)
		failed := false
		for _, f := range Findings(&b, Of(&b, is), Bounds{Least: 1, Most: 12}) {
			if f.Kind == c.kind && !f.Waiting {
				failed = true
			}
		}
		if !failed {
			t.Errorf("%s did not fail on the fixture made to fail it", c.kind)
		}
	}
	b := fixture()
	if f := Findings(&b, Of(&b, issue()), Bounds{Least: 3, Most: 12}); len(f) == 0 || f[0].Kind != CheckLength {
		t.Errorf("two stories where Settings asks for three: %+v", f)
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
	for _, f := range Findings(&b, Of(&b, issue()), Bounds{Least: 1, Most: 12}) {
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

// A brief's number is one more than the briefs before it that went out,
// and a brief goes out on a weekday: one whose window ends on a Friday
// afternoon goes out on Monday at the send time.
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
	if got := SendDay(st, &friday); got.Weekday() != time.Monday || got.Day() != 14 || got.Hour() != 13 {
		t.Errorf("a window ending Friday 15:00 goes out %v", got)
	}
	thursday := store.Brief{Window: store.Window{To: time.Date(2026, 12, 10, 9, 0, 0, 0, store.Berlin)}}
	if got := SendDay(st, &thursday); got.Day() != 10 || got.Hour() != 13 {
		t.Errorf("a window ending Thursday 9:00 goes out %v", got)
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
	b.Stories[0].Main = "gone"
	again := Of(&b, issue())
	if got := again.Stories()[1].Links; got[0].Name != "Example blog" {
		t.Errorf("links %+v, want the original when the main item is gone", got)
	}
}
