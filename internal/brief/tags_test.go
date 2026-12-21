package brief

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// tagged is the fixture with three stories, each a tag in its blurb,
// and the tags Tim keeps.
func tagged() (store.Brief, Issue) {
	b := fixture()
	b.Stories = append(b.Stories,
		store.Story{ID: "wallet", Drafts: []store.Draft{{Headline: "A wallet in a tap", Blurb: "@austingriffith ships a wallet. @dwr likes it."}}},
		store.Story{ID: "cast", Drafts: []store.Draft{{Headline: "Casts grow", Blurb: "@dwr says casts grew."}}},
		store.Story{ID: "uni", Drafts: []store.Draft{{Headline: "Uniswap v5", Blurb: "@Uniswap_Labs ships v5."}}})
	b.Order = []string{"wallet", "cast", "uni", "fork"}
	is := issue()
	is.Tags = store.Tags{
		{Name: "Austin Griffith", X: "austingriffith"},
		{Name: "Dan Romero", Farcaster: "dwr"},
		{Name: "Uniswap Labs", X: "Uniswap_Labs"},
	}
	return b, is
}

// A brief tags whom each story tags first, at most two, nobody twice,
// and names every other.
func TestABriefTagsTwoAtMost(t *testing.T) {
	t.Parallel()
	b, is := tagged()
	out := Of(&b, is)
	all := out.Stories()
	if all[0].Tag == nil || all[0].Tag.Handle != "austingriffith" || all[0].Blurb != "@austingriffith ships a wallet. Dan Romero likes it." {
		t.Errorf("first story %+v %q", all[0].Tag, all[0].Blurb)
	}
	if all[1].Tag == nil || all[1].Blurb != "@dwr says casts grew." {
		t.Errorf("second story %+v %q", all[1].Tag, all[1].Blurb)
	}
	if all[2].Tag != nil || all[2].Blurb != "Uniswap Labs ships v5." {
		t.Errorf("third story, over two, %+v %q", all[2].Tag, all[2].Blurb)
	}
	if got := out.Tagged(); len(got) != 2 || got[0] != "austingriffith" || got[1] != "dwr" {
		t.Errorf("tagged %v", got)
	}
}

// Somebody another brief tagged in the ten days before goes out as the
// name, and the next story's tag takes the place.
func TestABriefLeavesWhomABriefTaggedLately(t *testing.T) {
	t.Parallel()
	b, is := tagged()
	is.Tagged = map[string]time.Time{"austingriffith": is.Day.AddDate(0, 0, -4)}
	out := Of(&b, is)
	all := out.Stories()
	if all[0].Tag != nil || all[0].Blurb != "Austin Griffith ships a wallet. Dan Romero likes it." {
		t.Errorf("tagged lately: %+v %q", all[0].Tag, all[0].Blurb)
	}
	if all[2].Tag == nil || all[2].Tag.Handle != "Uniswap_Labs" {
		t.Errorf("the third story did not take the place: %+v", all[2].Tag)
	}
}

// The email links a tag to its profile in X's blue, Farcaster's when
// X does not know them, and each network's thread says their handle
// there or their name.
func TestATagGoesOutAsEachPlaceKnowsIt(t *testing.T) {
	t.Parallel()
	b, is := tagged()
	out := Of(&b, is)
	md := Markdown(out)
	for _, want := range []string{"[@austingriffith](https://x.com/austingriffith) ships", "[@dwr](https://farcaster.xyz/dwr) says"} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown lacks %q:\n%s", want, md)
		}
	}
	html := Email(out)
	if !strings.Contains(html, `<a href="https://x.com/austingriffith" style="`+tagLink+`" data-tag="austingriffith">@austingriffith</a>`) {
		t.Errorf("the email's tag is not X's blue:\n%s", html)
	}
	x := Thread(out, store.PaidX, nil)
	fc := Thread(out, store.NetworkFarcaster, nil)
	if !strings.HasSuffix(x[1], "@austingriffith ships a wallet. Dan Romero likes it.") || !strings.HasSuffix(x[2], "Dan Romero says casts grew.") {
		t.Errorf("X's thread: %q", x[1:3])
	}
	if !strings.HasSuffix(fc[1], "Austin Griffith ships a wallet. Dan Romero likes it.") || !strings.HasSuffix(fc[2], "@dwr says casts grew.") {
		t.Errorf("Farcaster's thread: %q", fc[1:3])
	}
}

// A handle with an _ is linked whole in Markdown, where the _ is
// escaped, and a longer handle that starts the same is not it.
func TestATagIsLinkedAsAWord(t *testing.T) {
	t.Parallel()
	tag := Tagged{Handle: "uni_labs", Profile: "https://x.com/uni_labs"}
	if got, ok := tagLinked(escape("@uni_labsx and @uni_labs."), tag); !ok || got != `@uni\_labsx and [@uni\_labs](https://x.com/uni_labs).` {
		t.Errorf("%q, %v", got, ok)
	}
	if !strings.Contains(HTML(`A [@uni\_labs](https://x.com/uni_labs) b`), `data-tag="uni_labs"`) {
		t.Error("an escaped handle is no tag in the email")
	}
	if strings.Contains(HTML(`A [@other](https://x.com/uni_labs) b`), `data-tag`) {
		t.Error("words that are not the profile's handle made a tag")
	}
}
