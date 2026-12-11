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
	"ethertimes/internal/stories"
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
		Sources: map[int64]store.Source{2: {Name: "Example blog"}, 3: {Name: "Example forum"}}}
}

// The brief runs its sections in order, each story with the wording
// picked or typed, its links credited, and the title names the top
// story.
func TestTheBriefAsItGoesOut(t *testing.T) {
	t.Parallel()
	b := fixture()
	out := Of(&b, issue())
	all := out.Stories()
	if len(all) != 2 || all[0].Story != "fork" || all[1].Headline != "Rollup fees fall" {
		t.Fatalf("stories %+v", all)
	}
	if out.Sections[0].Name != "Protocol" || out.Sections[1].Name != "Layer 2" {
		t.Errorf("sections %+v", out.Sections)
	}
	if got := all[0].Links; len(got) != 2 || got[0].Name != "@client" || got[1].Name != "Example blog" {
		t.Errorf("links %+v, want the first source first, credited", got)
	}
	if out.Title != "The Ether Times #12 · 11 December: Clients ship fork releases" {
		t.Errorf("title %q", out.Title)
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
		"<h1", ">The Ether Times</h1>",
		// The headline is the link to the first source, the other source
		// after the blurb.
		`<a href="https://x.com/client/status/1" style="color:#111214;text-decoration:none">Clients ship fork releases</a></h3>`,
		"Uses *stars*, [brackets](javascript:alert(1)) and &lt;script&gt;x&lt;/script&gt; as text.",
		`Also: <a href="https://blog.example.org/fork" style="color:#111214">Example blog</a>`,
		`<a href="mailto:tips@example.org" style="color:#111214">tips</a>`,
		">Layer 2</h2>", ">No. 12 · 11 December 2026</p>",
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
	if strings.Contains(page, "<script") || strings.Contains(page, "javascript:") && strings.Contains(page, `href="javascript`) {
		t.Errorf("text from outside became HTML:\n%s", page)
	}
	if HTML(md) != page {
		t.Error("the same Markdown gave two pages")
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

// The checks that ask the model and the web fail on fixtures made to
// fail them, keep what they found in the brief, and check again only
// what changed.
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
		Model: func(_ context.Context, a stories.Ask) (string, error) {
			asked++
			if strings.Contains(a.User, "Operators upgrade") {
				return `{"unbacked": ["operators must upgrade before the date"]}`, nil
			}
			return `{"unbacked": []}`, nil
		},
		Get: func(_ context.Context, link string) error {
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
	if !strings.Contains(got["backed fork"], "operators must upgrade") || !strings.Contains(got["links l2"], "404") || len(got) != 2 {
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

// A model whose answers never fit leaves no check running for good: the
// story is said not checked, and Publish asks with it named.
func TestACheckTheModelCannotAnswerFails(t *testing.T) {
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
	c := &Checker{Store: st,
		Model: func(context.Context, stories.Ask) (string, error) { return `{"section":"protocol"}`, nil },
		Get:   func(context.Context, string) error { return nil },
	}
	if err := c.Run(context.Background(), "2026-12-11", issue(), nil); err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief("2026-12-11")
	backed := 0
	for _, f := range Findings(&b, Of(&b, issue()), Bounds{Least: 1, Most: 12}) {
		if f.Kind == CheckBacked {
			backed++
		}
		if f.Waiting || (f.Kind == CheckBacked && f.Says != NotChecked) {
			t.Errorf("a finding %+v", f)
		}
	}
	if backed == 0 {
		t.Error("no story was said not checked")
	}
}

func FuzzParseBacked(f *testing.F) {
	f.Add(`{"unbacked": ["a claim"]}`)
	f.Add(`{"unbacked": null}`)
	f.Fuzz(func(t *testing.T, answer string) {
		said, err := ParseBacked(answer)
		if err != nil {
			return
		}
		for _, s := range said {
			if s == "" || strings.ContainsAny(s, "\n\r") {
				t.Errorf("a claim %q", s)
			}
		}
		if len(said) > 5 {
			t.Errorf("%d claims", len(said))
		}
	})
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
