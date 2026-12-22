package brief

import (
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// emailWords is what the two fields of the story at place i of the
// brief read in the email.
func emailWords(t *testing.T, i int) (store.Draft, Entry, store.Tags) {
	t.Helper()
	b, is := tagged()
	out := Of(&b, is)
	e := out.Stories()[i]
	at := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == e.Story })
	was, _ := b.Stories[at].Wording()
	return was, e, is.Tags
}

// What is typed into the email goes into the draft where it was typed:
// a tag the brief does not send is a name in the email and stays a tag
// in the draft, until its own words are typed into.
func TestWhatIsTypedInTheEmailGoesIntoTheDraft(t *testing.T) {
	t.Parallel()
	// The first story is "@austingriffith ships a wallet. @dwr likes it."
	// and the email reads "@austingriffith ships a wallet. Dan Romero
	// likes it.".
	for _, c := range []struct{ name, typed, want string }{
		{"nothing", "@austingriffith ships a wallet. Dan Romero likes it.", "@austingriffith ships a wallet. @dwr likes it."},
		{"before the name", "@austingriffith ships a good wallet. Dan Romero likes it.", "@austingriffith ships a good wallet. @dwr likes it."},
		{"after the name", "@austingriffith ships a wallet. Dan Romero loves it.", "@austingriffith ships a wallet. @dwr loves it."},
		{"right after the name", "@austingriffith ships a wallet. Dan Romero, too, likes it.", "@austingriffith ships a wallet. @dwr, too, likes it."},
		{"right before the name", "@austingriffith ships a wallet. And Dan Romero likes it.", "@austingriffith ships a wallet. And @dwr likes it."},
		{"in the name", "@austingriffith ships a wallet. Dan likes it.", "@austingriffith ships a wallet. Dan likes it."},
		{"a letter into the name", "@austingriffith ships a wallet. Dan J Romero likes it.", "@austingriffith ships a wallet. Dan J Romero likes it."},
		{"the name gone", "@austingriffith ships a wallet. Everybody likes it.", "@austingriffith ships a wallet. Everybody likes it."},
		{"into the tag sent", "Austin ships a wallet. Dan Romero likes it.", "Austin ships a wallet. @dwr likes it."},
		{"a line broken", "@austingriffith ships a wallet.\nDan Romero likes it.", "@austingriffith ships a wallet.\n@dwr likes it."},
		{"everything", "Something else.", "Something else."},
		{"emptied", "", ""},
	} {
		was, e, tags := emailWords(t, 0)
		if got := Typed(was, tags, Words{e.Headline, e.Blurb}, Words{e.Headline, c.typed}); got.Blurb != c.want || got.Headline != was.Headline {
			t.Errorf("%s: the draft reads %q under %q, want %q", c.name, got.Blurb, got.Headline, c.want)
		}
	}
}

// A headline tags nobody, so every tag in it is a name in the email, and
// stays a tag in the draft too. A handle no tag has lost its @ there.
func TestAHeadlineTypedInTheEmailKeepsItsTags(t *testing.T) {
	t.Parallel()
	was, e, tags := emailWords(t, 0)
	was.Headline, e.Headline = "@dwr and @nobody meet", "Dan Romero and nobody meet"
	if got := Typed(was, tags, Words{e.Headline, e.Blurb}, Words{"Dan Romero and nobody met", e.Blurb}); got.Headline != "@dwr and @nobody met" {
		t.Errorf("the headline reads %q", got.Headline)
	}
}

// Whatever is typed, the draft reads as it in the email: with the tags
// it still has shown as the email shows them, it is what was typed.
func TestTheDraftReadsAsWhatWasTyped(t *testing.T) {
	t.Parallel()
	was, e, tags := emailWords(t, 0)
	shown := e.Blurb
	for from := range len(shown) + 1 {
		for to := from; to <= len(shown); to++ {
			for _, put := range []string{"", "x", "ü ", "an o"} {
				typed := Lines(shown[:from] + put + shown[to:])
				got := Typed(was, tags, Words{e.Headline, e.Blurb}, Words{e.Headline, typed})
				// The words the two tokens stand for, put back by hand.
				read := strings.ReplaceAll(got.Blurb, "@dwr", "Dan Romero")
				if read != typed && got.Blurb != typed {
					t.Fatalf("typed %q, the draft reads %q", typed, got.Blurb)
				}
			}
		}
	}
}

// The draft is kept each time the hand rests, and typed on into from
// there: a tag nobody typed into stays a tag through it all, whatever
// the email made now would read.
func TestTypingOnKeepsTheTags(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		reads []string
		want  string
	}{
		{"over the first tag, and on",
			[]string{"Austin ships a wallet. Dan Romero likes it.", "Austin G. ships a wallet. Dan Romero likes it."},
			"Austin G. ships a wallet. @dwr likes it."},
		{"after a name, and then before it",
			[]string{"@austingriffith ships a wallet. Dan Romero loves it.", "@austingriffith ships a good wallet. Dan Romero loves it."},
			"@austingriffith ships a good wallet. @dwr loves it."},
		{"a handle no tag has, and then before it",
			[]string{"@austingriffith ships a wallet. Dan Romero likes it. @nobody", "@austingriffith ships one wallet. Dan Romero likes it. @nobody", "@austingriffith ships one wallet. Dan Romero likes it. @nobody too"},
			"@austingriffith ships one wallet. @dwr likes it. @nobody too"},
		{"a tag typed in, and on",
			[]string{"@austingriffith ships a wallet. Dan Romero likes it. So does @dwr", "@austingriffith ships a wallet. Dan Romero likes it. So does @dwr."},
			"@austingriffith ships a wallet. @dwr likes it. So does @dwr."},
		{"a space at the end, and on",
			[]string{"@austingriffith ships a wallet. Dan Romero likes it. ", "@austingriffith ships a wallet. Dan Romero likes it. Yes"},
			"@austingriffith ships a wallet. @dwr likes it. Yes"},
	} {
		d, e, tags := emailWords(t, 0)
		shown := Words{e.Headline, e.Blurb}
		for _, reads := range c.reads {
			typed := Words{e.Headline, reads}
			d = Typed(d, tags, shown, typed)
			shown = typed
		}
		if d.Blurb != c.want {
			t.Errorf("%s: the draft reads %q, want %q", c.name, d.Blurb, c.want)
		}
	}
}

// A draft that is not what the email showed any more, since new ones
// landed as the caret stood there, reads what the user sees.
func TestTypingOverANewDraftKeepsWhatIsSeen(t *testing.T) {
	t.Parallel()
	_, e, tags := emailWords(t, 0)
	got := Typed(store.Draft{Headline: "New", Blurb: "@dwr says something else."}, tags, Words{e.Headline, "Old words."}, Words{e.Headline, "Old words, typed on."})
	if got.Blurb != "Old words, typed on." || got.Headline != e.Headline {
		t.Errorf("the draft reads %+v", got)
	}
}
