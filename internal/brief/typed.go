package brief

import (
	"ethertimes/internal/store"
)

// Typed is a story's wording once its words were typed into in the
// email, as Preview lets the user do since 22 December 2026: was is the
// draft the brief runs, e the story as the email has it, and headline
// and blurb what its two fields read now.
//
// The email does not read as the draft does: a tag that does not go out
// is a name there, see tag. So the words are not kept as the email has
// them, which would take the tag out of the draft for good. What was
// typed is put into the draft where it was typed, and a tag nobody
// typed into stays the tag it was.
func Typed(was store.Draft, e Entry, tags store.Tags, headline, blurb string) store.Draft {
	head := oneLine(was.Headline)
	named, _ := tags.Swaps(head, nil)
	words := Lines(was.Blurb)
	tagged, _ := tags.Swaps(words, func(t store.Tag) bool {
		return e.Tag != nil && store.Key(t.Handle()) == store.Key(e.Tag.Handle)
	})
	return store.Draft{Headline: typedInto(head, named, oneLine(headline)), Blurb: typedInto(words, tagged, Lines(blurb))}
}

// typedInto is text with the change that made typed of it as it was
// shown, its tokens swapped for other words, see store.Swap: all
// between the letters the two start with alike and those they end with
// alike. A change that reaches into swapped words takes the token with
// it, and leaves what is there now as words.
func typedInto(text string, swaps []store.Swap, typed string) string {
	shown := ""
	last := 0
	// Where each token's words stand in what is shown.
	at := make([]int, len(swaps))
	for i, s := range swaps {
		shown += text[last:s.Start]
		at[i] = len(shown)
		shown += s.Words
		last = s.End
	}
	shown += text[last:]
	if typed == shown {
		return text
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
