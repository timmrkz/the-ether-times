package brief

import (
	"regexp"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// A story's cashtags are coloured in the email as a tag is, with no
// link, and counted from its headline on, each story by itself: the
// preview shows those past what X takes in red by that count. The words
// stay as they are, and money, the subject and the footer are left alone.
func TestTheEmailColoursAStorysCashtags(t *testing.T) {
	t.Parallel()
	html := Email(Brief{Title: "$ETH day", Masthead: "The $ETH Times", Footer: "Not advice on $ETH.", Sections: []Section{{Entries: []Entry{
		{Headline: "$ONDO falls [again]", Links: []Link{{Name: "a", URL: "https://a.example/$OP"}}, Blurb: "It lost $12 million.\n\n($ARB_) and $ETH & more."},
		{Headline: "Fees fall", Blurb: "Only $eth."},
	}}}})
	var got []string
	for _, m := range regexp.MustCompile(`<span style="color:#1d9bf0" data-cashtag="(\d)">([^<]*)</span>`).FindAllStringSubmatch(html, -1) {
		got = append(got, m[1]+m[2])
	}
	if want := "1$ONDO 2$ARB 3$ETH 1$eth"; strings.Join(got, " ") != want {
		t.Errorf("coloured %q, want %q in\n%s", got, want, html)
	}
	if n := strings.Count(html, "data-cashtag"); n != len(got) {
		t.Errorf("%d cashtags coloured, %d as they should be", n, len(got))
	}
	plain := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(html, "")
	for _, words := range []string{"$ONDO falls [again]", "It lost $12 million.", "($ARB_) and $ETH &amp; more.", "The $ETH Times", "Not advice on $ETH."} {
		if !strings.Contains(plain, words) {
			t.Errorf("the email no longer says %q:\n%s", words, plain)
		}
	}
}

// A story with more cashtags than a post takes is a finding, its headline
// counted with its blurb. The subject may hold any number, since no post
// says it, and so may a story where the brief is not posted on X.
func TestAStoryWithTooManyCashtagsIsAFinding(t *testing.T) {
	t.Parallel()
	found := func(cashtags int, change func(b *store.Brief)) []string {
		b := fixture()
		change(&b)
		var out []string
		for _, f := range Findings(&b, Of(&b, issue()), Bounds{Least: 1, Most: 12, Cashtags: cashtags}) {
			if f.Kind == CheckCashtags {
				out = append(out, f.Story)
			}
		}
		return out
	}
	first := fixture().Order[0]
	say := func(headline, blurb string) func(b *store.Brief) {
		return func(b *store.Brief) {
			for i := range b.Stories {
				if b.Stories[i].ID == first {
					b.Stories[i].HandEdit = nil
					b.Stories[i].Picked = 0
					b.Stories[i].Drafts = []store.Draft{{Headline: headline, Blurb: blurb}}
				}
			}
		}
	}
	for _, c := range []struct {
		name   string
		most   int
		change func(b *store.Brief)
		want   []string
	}{
		{"one", 1, say("$ONDO falls", "By $12 million."), nil},
		{"two across headline and blurb", 1, say("$ONDO falls", "And $ARB."), []string{first}},
		{"the same one twice", 1, say("Fees", "$ETH and $ETH."), []string{first}},
		{"X off", 0, say("$ONDO falls", "And $ARB."), nil},
		{"the subject", 1, func(b *store.Brief) { b.Title = "$ETH and $ARB" }, nil},
	} {
		if got := found(c.most, c.change); strings.Join(got, "|") != strings.Join(c.want, "|") || len(got) != len(c.want) {
			t.Errorf("%s: findings on %q, want %q", c.name, got, c.want)
		}
	}
}
