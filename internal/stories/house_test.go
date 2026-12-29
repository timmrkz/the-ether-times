package stories

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode"

	"ethertimes/internal/store"
)

// Every draft writes the house's words its way, however the model split
// or spelled them, with the capital that started a sentence and the s
// of more than one, and never inside a quote, which is a source's words:
// Tim corrected on-chain to onchain by hand, 19 December 2026.
func TestDraftsWriteTheHousesWords(t *testing.T) {
	t.Parallel()
	h := parseHouseWords(store.DefaultHouseWords)
	for _, c := range []struct{ in, want string }{
		{"Prices move on-chain and off chain.", "Prices move onchain and offchain."},
		{"On-chain volume rose on two layer 2s.", "Onchain volume rose on two L2s."},
		{"Layer-2 fees fell, and layer 1 fees rose.", "L2 fees fell, and L1 fees rose."},
		{`It said "all on-chain, all the time" on Monday.`, `It said "all on-chain, all the time" on Monday.`},
		{"It said “on-chain first” and moved on-chain.", "It said “on-chain first” and moved onchain."},
		{"Chainlink runs on Chainlink's network, not onchainlink.", "Chainlink runs on Chainlink's network, not onchainlink."},
		{"Players 2 and level 1 stay.", "Players 2 and level 1 stay."},
		{"It lives on chains like Base and on chain-specific rules.", "It lives on chains like Base and on chain-specific rules."},
		{"Fraxtal, a layer 2, and A layer-1 chain.", "Fraxtal, an L2, and An L1 chain."},
		{"A layer 2 and an on-chain vote.", "An L2 and an onchain vote."},
	} {
		if got := h.apply(c.in); got != c.want {
			t.Errorf("apply(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := houseSaid(h); got != "Write these words the house's way: onchain, offchain, L2 for layer 2 or layer-2, L1 for layer 1 or layer-1." {
		t.Errorf("the style says %q", got)
	}
	if len(parseHouseWords("\n  \n"+strings.Repeat("x", houseWordMost+1)+"\n: no word")) != 0 || houseSaid(nil) != "" {
		t.Error("an empty line, one too long or one with no word is a house word")
	}
	// A stray hyphen as another way, or a list typed with bullets, never
	// writes into every draft.
	for _, list := range []string{"L2: layer 2, -", "- onchain\n* L2: layer 2"} {
		got := parseHouseWords(list).apply("It moved onto a layer 2 on-chain today.")
		if strings.Contains(got, "L2It") || strings.Contains(got, "- ") || !strings.Contains(got, "an L2") {
			t.Errorf("the list %q writes %q", list, got)
		}
	}
}

// The house words of Settings reach the drafts of a round: the model is
// told them, and a draft it wrote otherwise is written the house's way.
func TestARoundWritesTheHouseWordsOfSettings(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	if err := st.Update(func(d *store.Data) error {
		return d.SetSetting(store.HouseWords, json.RawMessage(`"onchain\nTVL: total value locked"`), now)
	}); err != nil {
		t.Fatal(err)
	}
	e := &Editor{Store: st}
	set := e.settings()
	if !strings.Contains(set.style, "Write these words the house's way: onchain, TVL for total value locked.") {
		t.Errorf("the style does not tell the house words:\n%s", set.style)
	}
	e.Model = func(context.Context, Ask) (string, error) {
		return fmt.Sprintf(`{"drafts":[{"headline":"On-chain total value locked doubles","blurb":%q}]}`, distinctWords("w", 34)+" on-chain."), nil
	}
	drafts, err := e.round(context.Background(), "s", set, 1, &Result{}, nil, func([]Angle) Ask { return Ask{} })
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 1 || drafts[0].Headline != "Onchain TVL doubles" || !strings.HasSuffix(drafts[0].Blurb, " onchain.") {
		t.Errorf("the round is %+v, want the house's words", drafts)
	}
}

// The house words are Tim's text, read into patterns: any text reads,
// and applying them never panics.
func FuzzHouseWords(f *testing.F) {
	f.Add(store.DefaultHouseWords, "On-chain layer 2s “quoted on-chain” \"and\" off chain.")
	f.Add("a: b, c\n(\n[: ]", "a b c ( [ ]")
	f.Fuzz(func(t *testing.T, list, text string) {
		h := parseHouseWords(list)
		got := h.apply(text)
		_ = houseSaid(h)
		// A text with no letter or digit of any house word comes back
		// as it was.
		if !strings.ContainsFunc(text, func(r rune) bool {
			for _, w := range h {
				if strings.ContainsRune(strings.ToLower(w.word+strings.Join(w.others, "")), unicode.ToLower(r)) {
					return true
				}
			}
			return false
		}) && got != text {
			t.Errorf("%q became %q with the list %q", text, got, list)
		}
	})
}
