package research

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// onDays is what the briefs before told: a halt and what a storage network and
// a wallet did, beside news about nothing the stories here tell.
func onDays() []Earlier {
	out := []Earlier{
		{Brief: "2026-12-25", Story: "halt", Headline: "Fraxtal halts its chain", Blurb: "Fraxtal stopped on Monday. Nobody lost money.", Sent: true},
		{Brief: "2026-12-24", Story: "swarm", Headline: "Swarm stores more files", Blurb: "The network holds more."},
		{Brief: "2026-12-24", Story: "bug", Headline: "Fraxtal finds a bug", Blurb: "It was in a contract."},
		{Brief: "2026-12-23", Story: "keys", Headline: "Ethereum wallets change keys", Blurb: "Restarting is easy."},
	}
	for i := range ContinuesLeast {
		out = append(out, Earlier{Brief: "2026-12-20", Story: fmt.Sprint("o", i), Headline: "Prices fell", Blurb: "Most prices did."})
	}
	return out
}

// sameWay gives every text that holds one of words the same point and any other
// a point far from it, as if the texts with a word told of one matter.
func sameWay(words ...string) func(context.Context, []string) ([][]float32, error) {
	return func(_ context.Context, texts []string) ([][]float32, error) {
		var out [][]float32
		for _, t := range texts {
			p := []float32{1, 0}
			if slices.ContainsFunc(words, func(w string) bool { return strings.Contains(t, w) }) {
				p = []float32{1, 1}
			}
			out = append(out, p)
		}
		return out, nil
	}
}

// A story goes on from an earlier one that shares a name with it and lies close
// in meaning, by GoesOn, and from no other: not from one that only
// shares the name, as Swarm the protocol does with Swarm the storage, nor from
// one that is only close, nor by a word all the news has, like Ethereum, or
// one other stories write small.
func TestAStoryGoesOnFromOneOfTheSameNameAndMatter(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		told  store.Draft
		close []string
		want  []string
	}{
		"name and matter":           {store.Draft{Headline: "Fraxtal restarts", Blurb: "Blocks came again."}, []string{"Fraxtal restarts", "halts"}, []string{"halt"}},
		"two days of it":            {store.Draft{Headline: "Fraxtal restarts", Blurb: "Blocks came again."}, []string{"Fraxtal"}, []string{"halt", "bug"}},
		"a name in the blurb":       {store.Draft{Headline: "The chain is back", Blurb: "Today Fraxtal restarts. Blocks come."}, []string{"restarts", "halts"}, []string{"halt"}},
		"the name alone":            {store.Draft{Headline: "Swarm lets agents meet", Blurb: "It is a protocol."}, []string{"agents"}, nil},
		"the matter alone":          {store.Draft{Headline: "Optimism restarts", Blurb: "Blocks came again."}, []string{"restarts", "halts"}, nil},
		"a name of the whole trade": {store.Draft{Headline: "Ethereum wallets grow", Blurb: "They do."}, []string{"wallets"}, nil},
	} {
		near, err := Closest(t.Context(), sameWay(c.close...), c.told, onDays())
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		var ids []string
		for _, n := range near {
			if n.Named && n.Close >= ContinuesFrom {
				ids = append(ids, n.Story)
			}
		}
		if !slices.Equal(ids, c.want) {
			t.Errorf("%s: it goes on from %v, want %v", name, ids, c.want)
		}
	}
}

// With no embedding model, or so few earlier stories that their middle says
// nothing, a story goes on from none, and nothing is asked. A model that fails
// or answers short says so.
func TestWhereNothingCanBeSaidAStoryGoesOnFromNone(t *testing.T) {
	t.Parallel()
	told := store.Draft{Headline: "Fraxtal restarts"}
	if got, err := Closest(t.Context(), nil, told, onDays()); len(got) != 0 || err != nil {
		t.Errorf("with no model it goes on from %v, %v", got, err)
	}
	never := func(context.Context, []string) ([][]float32, error) {
		t.Error("the model was asked")
		return nil, nil
	}
	if got, err := Closest(t.Context(), never, told, onDays()[:ContinuesLeast-1]); len(got) != 0 || err != nil {
		t.Errorf("after a few stories it goes on from %v, %v", got, err)
	}
	gone := errors.New("the server is gone")
	if _, err := Closest(t.Context(), func(context.Context, []string) ([][]float32, error) { return nil, gone }, told, onDays()); !errors.Is(err, gone) {
		t.Errorf("a model that failed says %v", err)
	}
	if _, err := Closest(t.Context(), func(context.Context, []string) ([][]float32, error) { return [][]float32{{1, 0}}, nil }, told, onDays()); err == nil {
		t.Error("one point for every text is taken as an answer")
	}
}

// The closest earlier stories come with it, the closest first and ten at most,
// so the user can connect one it does not go on from: one that lies close and
// shares no name, for a story that names nobody too.
func TestTheClosestEarlierStoriesAreKept(t *testing.T) {
	t.Parallel()
	near, err := Closest(t.Context(), sameWay("Most chains", "halts", "bug"), store.Draft{Headline: "Most chains restarted", Blurb: "Blocks came again."}, onDays())
	if err != nil || len(near) != nearest {
		t.Fatalf("%d are kept, %v, want %d", len(near), err, nearest)
	}
	want := store.Continued{Brief: "2026-12-25", Story: "halt", Headline: "Fraxtal halts its chain", Sent: true}
	if near[0].Continued != want || near[0].Close != 1 || near[0].Named || near[1].Story != "bug" || near[2].Close >= ContinuesFrom {
		t.Errorf("the closest are %+v", near[:3])
	}
	near, err = Closest(t.Context(), sameWay("restarts"), store.Draft{Headline: "Fraxtal restarts"}, onDays())
	if err != nil || !slices.ContainsFunc(near, func(n store.Near) bool { return n.Story == "halt" && n.Named }) {
		t.Errorf("%+v, %v, want the one that shares the name marked", near, err)
	}
}

func TestWhomAPageNames(t *testing.T) {
	t.Parallel()
	for page, want := range map[string]bool{"Acme lost its keys in March.": true, "Zeta outbid the attacker.": false, "The attacker was outbid.": false, "": false} {
		if got := NamesAll(page, "Holders of Acme vote again", "The vote ends on Friday."); got != want {
			t.Errorf("%q names whom the story is about: %v, want %v", page, got, want)
		}
	}
	if !NamesAll("The token of Acme fell.", "Acme's token doubles", "") || NamesAll("The token of Zeta fell.", "Acme's token doubles", "") {
		t.Error("the name a headline opens with is not looked for")
	}
	if NamesAll("Fees fall again.", "fees fall again", "") {
		t.Error("a story that names nobody has a page that names them")
	}
	if post := "\U0001f525NEWS: @acme DAO has approved a loan of 39 ETH"; !NamesAll("The loan of Acme.", post, "") || NamesAll("NEWS: the loan of Zeta.", post, "") {
		t.Error("the account a post names is not looked for")
	}
}
