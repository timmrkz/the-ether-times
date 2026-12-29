package stories

import (
	"context"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// fees is two findings as the dashboards' lists tell them, a sum over 30 days
// and one over a week, of 28 December 2026.
func fees() []store.Item {
	on := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	return []store.Item{
		{ID: "a", Kind: "finding", At: on, Title: "Invesco USTB climbs to 5th in fees paid on Ethereum in RWA, from 10th",
			Text: "Invesco USTB: $1.73 million in the last 30 days, 5th of 16 protocols on the board. In the 30 days before: $1.39 million, 10th. The top 5 now: Circle USYC $7.08 million, BlackRock BUIDL $3.25 million. The top 5 a month before: Grayscale $4.78 million, Re $2.26 million."},
		{ID: "b", Kind: "finding", At: on, Title: "Midas RWA up 244 % in a week in fees paid on Ethereum in RWA",
			Text: "Midas RWA: $599k in the last 7 days, $174k in the 7 days before, +244 %. The top 5 in the last 7 days: Ondo $912k."},
	}
}

// A sum over 30 days told as one day's is thirty times too much, so the days
// are written in. Every sentence that says them, or whose day is another
// number's, stays word for word.
func TestASumOverDaysIsNotToldAsOneDays(t *testing.T) {
	t.Parallel()
	page := store.Item{ID: "p", Kind: "article", At: time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC), Text: "Securitize: $6.02 million in the last 30 days."}
	level := store.Item{ID: "l", Kind: "finding", At: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), Text: "USDT: $104 billion now, $100 billion a week before, +4 %. The top 5 now: USDT $104 billion, USDC $50.2 billion."}
	steady := store.Item{ID: "s", Kind: "finding", At: level.At, Text: "CoWSwap: $3.14 million in the last 30 days, 1st of 2 protocols on the board. In the 30 days before: $3.1 million, 1st."}
	fell := store.Item{ID: "o", Kind: "finding", At: level.At, Text: "OKX Swap: $2.2 million in the last 30 days, 2nd of 2 protocols on the board. In the 30 days before: $2.24 million, 2nd."}
	proofs := store.Item{ID: "c", Kind: "finding", At: level.At, Text: "Aligned: 145 in the last 7 days, 2nd of 7 teams on the board."}
	summed := SummedOf(append(fees(), page, level, steady, fell, proofs))
	for _, c := range []struct{ text, want string }{
		// The three of 29 December 2026, and both ways to write a day.
		{"It moved up. On 28 December 2026, the fund paid $1.73 million in fees on Ethereum. It is early.",
			"It moved up. In the 30 days to 28 December 2026, the fund paid $1.73 million in fees on Ethereum. It is early."},
		{"Fees rose from $174k in the previous seven days to $599k on 28 December 2026.",
			"Fees rose from $174k in the previous seven days to $599k in the 7 days to 28 December 2026."},
		{"The fund paid $1.73 million in fees on December 28.", "The fund paid $1.73 million in fees in the 30 days to December 28."},
		// Rounded, and up to the end of the day before.
		{"On 27 December, the fund paid $1.7 million.", "In the 30 days to 27 December, the fund paid $1.7 million."},
		// The days of the sum before say nothing of this one, nor does how far
		// it moved.
		{"On 28 December 2026, the fund paid $1.73 million, up from $1.39 million in the 30 days before.",
			"In the 30 days to 28 December 2026, the fund paid $1.73 million, up from $1.39 million in the 30 days before."},
		{"On 28 December 2026, fees rose 244 % to $599k.", "In the 7 days to 28 December 2026, fees rose 244 % to $599k."},
		// The sentence says its days.
		{"On 28 December 2026, the project recorded $1.73 million in fees paid in the last 30 days.", ""},
		{"On 28 December 2026, its 30-day total was $1.73 million.", ""},
		{"On 28 December 2026, the fund had paid $1.73 million in the previous 30 days.", ""},
		{"Fees grew 244% to $599k in the 7 days ending 28 December 2026.", ""},
		{"Weekly fees hit $599k on 28 December 2026.", ""},
		{"The fund paid $1.73 million over the past month, it said on 28 December 2026.", ""},
		// The day is another number's, or another day.
		{"Fees of $1.73 million came as the token rose 5 % on 28 December 2026.", ""},
		{"The $599k in fees came as USDT grew 4 % on 28 December 2026.", ""},
		{"Of $599k in fees, $476k came on 28 December 2026.", ""},
		{"On 24 December 2026, the fund paid $599k.", ""},
		{"On 28 November 2026, the fund paid $1.73 million.", ""},
		// The sum of the days before those has no day here.
		{"On 28 December 2026, the fund paid $1.39 million.", ""},
		{"On 1 January 2027, the fund paid $1.39 million.", ""},
		// Close to this one, it is still not this one.
		{"On 28 December 2026, CoWSwap took $3.1 million.", ""},
		{"On 28 December 2026, OKX Swap took $2.2 million.", "In the 30 days to 28 December 2026, OKX Swap took $2.2 million."},
		// A level is of its day, and a page's words are not the app's.
		{"On 28 December 2026, USDT stood at $104 billion.", ""},
		{"On 28 December 2026, USDC stood at $50.2 billion.", ""},
		{"On 28 December 2026, Securitize took $6.02 million.", ""},
		// The others on the finding's list are counted over the same days.
		{"On 28 December 2026, BUIDL paid $3.25 million.", "In the 30 days to 28 December 2026, BUIDL paid $3.25 million."},
		{"On 28 December 2026, Ondo paid $912k.", "In the 7 days to 28 December 2026, Ondo paid $912k."},
		{"On 28 December 2026, Re paid $2.26 million.", ""},
		// A number close to a sum, of another thing, or a per cent is none.
		{"On 28 December 2026, Midas paid $1.71 million.", ""},
		{"Its coin had 1.73 million holders on 28 December 2026.", ""},
		{"Aligned made 145 proofs on 28 December 2026.", "Aligned made 145 proofs in the 7 days to 28 December 2026."},
		{"The token rose 145 % on 28 December 2026.", ""},
		// Nothing to put right.
		{"The fund paid $1.73 million in fees.", ""},
		{"On 28 December 2026, it moved from 10th to 5th.", ""},
		{"The fund paid $1.73 million by 28 December 2026.", ""},
		{"The fund paid $1.73 million between 27 December and 28 December.", ""},
	} {
		if c.want == "" {
			c.want = c.text
		}
		if got := summed.In(c.text); got != c.want {
			t.Errorf("%q\nis   %q\nwant %q", c.text, got, c.want)
		}
	}
}

// A sentence that names any time beside its day is left alone. "In the 30 days
// to 28 December 2026, daily fees hit $1.73 million" would be no better.
func TestASentenceThatNamesATimeIsLeftAlone(t *testing.T) {
	t.Parallel()
	summed := SummedOf(fees())
	for _, paid := range []string{
		"daily fees hit $1.73 million", "it paid $1.73 million in a single day", "it paid $1.73 million in 24 hours", "it paid $1.73 million in 24h",
		"hourly fees hit $1.73 million", "it paid $1.73 million in 30 days", "it paid $1.73 million in four weeks", "it ended a week of $1.73 million in fees",
		"weekly fees hit $1.73 million", "it paid $1.73 million in a month", "monthly fees hit $1.73 million", "it paid $1.73 million this quarter",
		"quarterly fees hit $1.73 million", "it paid $1.73 million this year", "yearly fees hit $1.73 million", "annual fees hit $1.73 million",
		"annualized fees hit $1.73 million", "annualised fees hit $1.73 million", "it paid $1.73 million over the period",
	} {
		text := "On 28 December 2026, " + paid + "."
		if got := summed.In(text); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
}

// The draft has its days before the fact check looks, which had called it
// right, and a mending does not lose them again. A headline has no room for
// them, and loses the day. The words it was written in stay with it, and the
// other draft stays as it is.
func TestADraftTellsASumOverItsDays(t *testing.T) {
	t.Parallel()
	const (
		daily = "On 28 December 2026, the fund paid $1.73 million in fees."
		over  = "In the 30 days to 28 December 2026, the fund paid $1.73 million in fees."
	)
	items := map[string]store.Item{"a": fees()[0]}
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: "Invesco USTB"}
	right := store.Draft{Headline: "Invesco USTB climbs", Blurb: "The fund paid $1.73 million in the last 30 days."}
	for name, c := range map[string]struct {
		check   map[string]ruling
		instead map[string]string
		blurb   string
		was     string
	}{
		"nothing else is wrong": {blurb: over, was: "Fund pays $1.73 million on 28 December\n" + daily},
		"a mending tells one day": {
			check:   map[string]ruling{"in fees": doubt},
			instead: map[string]string{"in fees": "On 28 December 2026, Invesco's fund paid $1.73 million."},
			blurb:   "In the 30 days to 28 December 2026, Invesco's fund paid $1.73 million.",
			was:     "Fund pays $1.73 million on 28 December\n" + daily + "\n" + over},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := &checker{checks: []map[string]ruling{c.check, nil}, instead: c.instead}
			var r Result
			got := backing(t, m.ask).checked(context.Background(), &r, []store.Draft{{Headline: "Fund pays $1.73 million on 28 December", Blurb: daily}, right}, func(drafts []store.Draft) factCheck {
				return BackedCheck(s, drafts, items, nil, "", nil)
			})
			if len(got) != 2 {
				t.Fatalf("%d drafts, want both", len(got))
			}
			if got[0].Headline != "Fund pays $1.73 million" || got[0].Blurb != c.blurb || got[0].Mended != c.was || r.Summed != 2 {
				t.Errorf("%d sums put right, the draft is %+v, want 2, %q and %q kept", r.Summed, got[0], c.blurb, c.was)
			}
			if got[1].Headline != right.Headline || got[1].Blurb != right.Blurb || got[1].Mended != "" {
				t.Errorf("the draft that says its days is %+v", got[1])
			}
		})
	}
}
