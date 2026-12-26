package prompts

import (
	"fmt"
	"strings"
)

// Show is every story of the set with what each version made of it, to read
// beside the table. It holds the words of the user's briefs, so it is for
// their own screen and goes into no pull request.
func Show(set Set, before, after []Answer) string {
	var b strings.Builder
	was, now := told(set, before), told(set, after)
	for i, s := range set.Stories {
		left := "left out"
		if s.Sent {
			left = "sent"
		}
		fmt.Fprintf(&b, "\n%s %s, %s\n", s.Brief, s.ID, left)
		if s.Words.Blurb != "" {
			fmt.Fprintf(&b, "  sent    %s\n          %s\n", s.Words.Headline, s.Words.Blurb)
		}
		for _, v := range []struct {
			name    string
			answers []Answer
		}{{"before", was[i].answers}, {"after ", now[i].answers}} {
			for _, a := range v.answers {
				switch {
				case a.Failed != "":
					fmt.Fprintf(&b, "  %s  no answer: %s\n", v.name, a.Failed)
				case a.Odds != nil:
					fmt.Fprintf(&b, "  %s ", v.name)
					for at, p := range a.Odds {
						fmt.Fprintf(&b, "  %d: %3.0f %%", at+1, 100*p)
					}
					if a.Elsewhere {
						b.WriteString("  news of another chain")
					}
					if a.Hack {
						b.WriteString("  a hack, before other news")
					}
					b.WriteString("\n")
				}
				for _, q := range a.Raised {
					what := "not found"
					switch {
					case q.Known:
						what = "had read it already"
					case q.Found:
						what = "a later page answered it"
					}
					fmt.Fprintf(&b, "  %s  %s: %s\n", v.name, q.Text, what)
				}
				for _, d := range a.Drafts {
					fmt.Fprintf(&b, "  %s  %s\n          %s\n", v.name, d.Headline, d.Blurb)
					if d.Red != "" {
						fmt.Fprintf(&b, "          red: %s\n", strings.ReplaceAll(d.Red, "\n", " / "))
					}
				}
			}
		}
	}
	return b.String()
}
