package stories

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"ethertimes/engine"
	"ethertimes/engine/runes"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// letters is a text of n letters, words of ten, each its own, so no two
// texts share a phrase.
func letters(mark string, n int) string {
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "%s%05d ", mark, i)
	}
	return b.String()[:n]
}

// distinctWords is a blurb of n words, each its own.
func distinctWords(mark string, n int) string {
	w := make([]string, n)
	for i := range w {
		w[i] = fmt.Sprintf("%s%03d", mark, i)
	}
	return strings.Join(w, " ")
}

// The largest Draft there is: eight long items that each link to a
// long page, Tim's twenty blurbs at their longest, eight drafts before
// and his own, a long editorial brief and house style, a note of
// noteMost letters, and four long pages it links to, at the most words
// and drafts Settings allows. It measured about 17,800 tokens on 13
// December 2026, more than the 16,384 the model is kept loaded with, so
// it loaded the model again with twice the room, issue 72. Every ask of
// its round fits now, the asks again with the drafts kept too. The
// pages give way first, and the note, the items and the drafts before
// never do.
func TestTheLargestDraftingFitsTheModelAsLoaded(t *testing.T) {
	t.Parallel()
	words := BlurbWords(1000)
	items := map[string]store.Item{}
	s := store.Story{Round: 1}
	for i := range judgeItems {
		id := fmt.Sprint("i", i)
		items[id] = store.Item{ID: id, URL: "https://a.example/" + id, Kind: "post", Text: letters("item"+id, sources.MaxText),
			Linked: []store.Linked{{URL: "https://b.example/" + id, Title: "A page", Text: letters("link"+id, sources.MaxLinked), Followed: true}}}
		s.Items = append(s.Items, id)
	}
	for i := range len(Angles) {
		s.Drafts = append(s.Drafts, store.Draft{Round: 1, Headline: letters(fmt.Sprint("head", i), headlineMost), Blurb: distinctWords(fmt.Sprint("b", i), words)})
	}
	s.HandEdit = &store.Draft{Headline: letters("own", headlineMost), Blurb: distinctWords("own", words)}
	var briefs []store.Brief
	for i := range ExampleBlurbs {
		briefs = append(briefs, store.Brief{Stories: []store.Story{{HandEdit: &store.Draft{
			Headline: letters(fmt.Sprint("past", i), headlineMost), Blurb: letters(fmt.Sprint("pastblurb", i), blurbsShown)}}}})
	}
	blurbs := Blurbs(briefs)
	var pages []store.Linked
	for i := range noteLinks {
		pages = append(pages, store.Linked{URL: fmt.Sprint("https://c.example/", i), Title: "A long page", Text: letters(fmt.Sprint("page", i), noteMost)})
	}
	note := letters("note", noteMost)
	brief, style := letters("brief", 2000), letters("style", 1000)
	day := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

	// Seven drafts that keep, and one left out for its length, so the
	// ask again names the seven kept and says by how much one missed.
	var good []string
	for i := range len(Angles) - 1 {
		good = append(good, fmt.Sprintf(`{"angle":%q,"headline":"Kept %c","blurb":%q}`, Angles[i].Key, 'a'+i, distinctWords(fmt.Sprint("k", i), words)))
	}
	answers := []string{
		`{"drafts":[` + strings.Join(good, ",") + `,{"angle":"fact","headline":"Short","blurb":"Too short."}]}`,
		`{"drafts":[{"angle":"fact","headline":"Last one","blurb":` + fmt.Sprintf("%q", distinctWords("last", words)) + `}]}`,
	}
	var asks []Ask
	e := &Editor{Model: func(_ context.Context, a Ask) (string, error) {
		asks = append(asks, a)
		return answers[min(len(asks), len(answers))-1], nil
	}}
	drafts, err := e.round(context.Background(), settings{words: words}, len(Angles), &Result{}, s.Drafts, func(angles []Angle) Ask {
		return DraftAsk(s, brief, style, blurbs, angles, words, day, items, nil, note, pages)
	})
	if err != nil || len(drafts) != len(Angles) {
		t.Fatalf("%d drafts, err %v, want %d", len(drafts), err, len(Angles))
	}
	if len(asks) != 2 || !strings.Contains(asks[1].User, "These drafts are written already") {
		t.Fatalf("%d asks, want the first and one again with the drafts kept", len(asks))
	}
	for i, a := range asks {
		size := runes.Len(a.System) + runes.Len(a.User)
		if room := engine.PromptRoom(a.MaxTokens, a.Think); size > room {
			t.Errorf("ask %d has %d letters, more than the %d the model as loaded has room for", i+1, size, room)
		}
		if !strings.Contains(a.User, "Tim asks for new drafts: "+cut(note, noteMost)+"\n") {
			t.Errorf("ask %d cut Tim's note", i+1)
		}
		for _, id := range s.Items {
			if !strings.Contains(a.User, items[id].Text[:drafted(len(s.Items)).item-1]) {
				t.Errorf("ask %d cut item %s", i+1, id)
			}
		}
		for _, d := range s.Drafts {
			if !strings.Contains(a.User, cut(d.Blurb, blurbsShown)) {
				t.Errorf("ask %d left out a draft before", i+1)
			}
		}
	}
	// The pages gave way, and the blurbs only once they had to.
	first := asks[0].User
	if strings.Contains(first, pages[noteLinks-1].Text) {
		t.Error("the last page the note links to was read whole")
	}
	if !strings.Contains(first, blurbs) {
		t.Error("Tim's blurbs gave way while the pages still had room to give")
	}
}

// What gives way gives way only as far as it must: an ask that fits is
// asked as it is, and a part that has to give keeps what still fits, a
// part of lines whole lines and its head with them.
func TestAnAskGivesWayOnlyAsFarAsItMust(t *testing.T) {
	t.Parallel()
	lines := "Head:\n- one\n- two\n- three\n"
	small := Ask{User: "items " + lines, MaxTokens: 100, yields: []yield{{text: lines, lines: true}}}
	if got := fit(small); got.User != small.User {
		t.Errorf("an ask that fits changed: %q", got.User)
	}
	room := engine.PromptRoom(100, 0)
	for _, c := range []struct {
		over int
		want string
	}{
		{1, "Head:\n- one\n- two\n"},
		{len("- three\n"), "Head:\n- one\n- two\n"},
		// With none of its lines left, the head goes too.
		{len("- two\n- three\n") + 1, ""},
		{len(lines), ""},
	} {
		rest := letters("x", room-len(lines)+c.over)
		got := fit(Ask{User: rest + lines, MaxTokens: 100, yields: []yield{{text: lines, lines: true}}})
		if got.User != rest+c.want {
			t.Errorf("%d over kept %q of the lines, want %q", c.over, strings.TrimPrefix(got.User, rest), c.want)
		}
	}
	page := letters("p", 1000)
	user := letters("x", room-500) + page
	got := fit(Ask{User: user, MaxTokens: 100, yields: []yield{{text: page}}})
	if runes.Len(got.User) != room || !strings.HasSuffix(got.User, "…\n") {
		t.Errorf("a page gave way to %d letters of %d, want exactly the room", runes.Len(got.User), room)
	}
}
