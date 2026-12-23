package brief

import (
	"ethertimes/internal/store"
)

// Words is what a story reads in the email: its headline, and its blurb
// with the lines and paragraphs it has there.
type Words struct {
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
}

// Typed is a story's draft once its words were typed into in the email,
// as Preview lets the user do since 22 December 2026: draft is the one
// kept, shown what the email read when it was kept, and typed what it
// reads now.
//
// The email does not read as the draft does: a tag that does not go out
// is a name there, see tag. So the words are not kept as the email has
// them, which would take the tag out of the draft for good. What was
// typed is put into the draft where it was typed, and a tag nobody
// typed into stays the tag it was.
//
// shown comes from the window. The email as it would be made now can
// read otherwise: what was typed a moment ago in this story, or in one
// before it, may have made a name of a tag, or a tag of a name.
//
// When the draft no longer reads as shown, as when a polish of it landed
// under the caret, the user gets both fields as they see them.
func Typed(draft store.Draft, tags store.Tags, shown, typed Words) store.Draft {
	head, blurb := oneLine(draft.Headline), Lines(draft.Blurb)
	inHead, ok := tags.Shown(head, oneLine(shown.Headline))
	inBlurb, same := tags.Shown(blurb, Lines(shown.Blurb))
	if !ok || !same {
		return store.Draft{Headline: typed.Headline, Blurb: typed.Blurb}
	}
	return store.Draft{
		Headline: typedInto(head, inHead, oneLine(shown.Headline), oneLine(typed.Headline)),
		Blurb:    typedInto(blurb, inBlurb, Lines(shown.Blurb), Lines(typed.Blurb)),
	}
}

// typedInto is text with the change that made typed of shown, which is
// text with its tokens in other words, swaps, see store.Tags.Shown: all
// between the letters the two start with alike and those they end with
// alike. A change that reaches into the words of a token takes the token
// with it, and leaves what is there now as words.
func typedInto(text string, swaps []store.Swap, shown, typed string) string {
	if typed == shown {
		return text
	}
	// Where each token's words stand in what is shown.
	at := make([]int, len(swaps))
	longer := 0
	for i, s := range swaps {
		at[i] = s.Start + longer
		longer += len(s.Words) - (s.End - s.Start)
	}
	short := min(len(shown), len(typed))
	from := 0
	for from < short && shown[from] == typed[from] {
		from++
	}
	alike := 0
	for alike < short-from && shown[len(shown)-1-alike] == typed[len(typed)-1-alike] {
		alike++
	}
	to := len(shown) - alike
	// The same two places in text: each token before one moves it by what
	// its words are longer or shorter, and one inside a token's words goes
	// to the token's own edge.
	start, end := from, to
	for i, s := range swaps {
		head, foot := at[i], at[i]+len(s.Words)
		if from >= foot {
			start = s.End + from - foot
		} else if from > head {
			from, start = head, s.Start
		}
		if to >= foot {
			end = s.End + to - foot
		} else if to > head {
			to, end = foot, s.End
		}
	}
	return text[:start] + typed[from:len(typed)-(len(shown)-to)] + text[end:]
}
