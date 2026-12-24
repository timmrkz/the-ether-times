package stories

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// countedOn is Ethereum's shares as DefiLlama counted them on 22
// December 2026: most of all lending is on Ethereum, and most prediction
// markets are not.
func countedOn() []store.Share {
	at := time.Date(2026, 12, 22, 16, 30, 0, 0, time.UTC)
	return []store.Share{
		{Subject: store.ShareLending, Ethereum: 55.2, Layer2: 13.5, Next: "Tron", NextShare: 6.8, By: "DefiLlama", At: at},
		{Subject: store.SharePredictions, Ethereum: 0.9, Next: "Polygon", NextShare: 93, By: "DefiLlama", At: at},
	}
}

// The judge reads how much of each part of the industry runs on
// Ethereum, in the turn that is the same for every story, and a subject
// nothing counts stands without a number.
func TestTheJudgeIsToldEthereumsShares(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC)
	items := map[string]store.Item{"i": {ID: "i", Title: "Lending grows", At: now}}
	ask := JudgeAsk(store.Story{ID: "s", Items: []string{"i"}}, "The brief.", "", countedOn(), now, items, nil)
	for _, want := range []string{
		"as DefiLlama counts it",
		"- lending: lending on chain. Ethereum 55 %, its layer 2s 14 %, Tron 7 %\n",
		"- predictions: prediction markets. Ethereum 1 %, Polygon 93 %\n",
		"- stablecoins: stablecoins\n",
		"- tokenized: tokenized stocks, funds, bonds and gold\n",
	} {
		if !strings.Contains(ask.System, want) {
			t.Errorf("the judge is not told %q:\n%s", want, ask.System)
		}
	}
	if none := JudgeAsk(store.Story{ID: "s", Items: []string{"i"}}, "The brief.", "", nil, now, items, nil).System; strings.Contains(none, "counts it") || strings.Contains(none, " %") {
		t.Errorf("with no share read the judge is told of one:\n%s", none)
	}
}

// The tokenized stocks of 17 December 2026, issue 451: an article of the
// story says most of them trade on BNB Chain, so the judge named that
// chain and the story went out as another's. Of a part of the industry
// whose titles name no chain it stays in, keeps what it is news of, and
// its drafts are told to say where Ethereum stands.
func TestNewsOfTheIndustryKeepsItsShare(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now,
		item("stocks", "https://a.example/1", "Tokenized Stocks Nearly Catch Tokenized Gold", "Most of them trade on BNB Chain."),
		item("rule", "https://b.example/2", "A rule for on-chain loans passes", "Lenders welcome it."),
		item("bnb", "https://c.example/3", "BNB Chain leads stock tokens", "BNB Chain grows."),
		item("lender", "https://f.example/6", "Marginfi opens loans to everyone", "The lender on Solana grew. Solana users can borrow, and Solana wallets show it."),
		item("fork", "https://d.example/4", "Clients ship the fork", ""),
		item("hack", "https://e.example/5", "DeFi protocol hacked, $3 million drained from its lending pool", "An attacker drained the contract."))
	if err := st.UpdateBrief(id, func(b *store.Brief) error { b.Shares = countedOn(); return nil }); err != nil {
		t.Fatal(err)
	}
	answer := func(chain, subject string) string {
		b, _ := json.Marshal(struct {
			Chain   string `json:"chain"`
			Subject string `json:"subject,omitempty"`
			Section string `json:"section"`
			Score   int    `json:"score"`
		}{chain, subject, "defi", 4})
		return string(b)
	}
	m := &model{judge: func(user string) string {
		switch {
		case strings.Contains(user, "Nearly Catch"):
			return answer("BNB Chain", "tokenized")
		case strings.Contains(user, "on-chain loans"):
			return answer("", "lending")
		case strings.Contains(user, "DeFi protocol hacked"):
			return answer("", "lending")
		case strings.Contains(user, "Marginfi"):
			return answer("Solana", "lending")
		case strings.Contains(user, "leads stock tokens"):
			return answer("BNB Chain", "tokenized")
		}
		return answer("", "")
	}}
	if _, err := (&Editor{Store: st, Model: m.ask}).Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	stories := map[string]store.Story{}
	for _, s := range b.Stories {
		stories[s.Items[0]] = s
	}
	if s := stories["stocks"]; s.Elsewhere || s.Share == nil || *s.Share != (store.Share{Subject: "tokenized"}) {
		t.Errorf("the tokenized stocks: elsewhere %v, share %+v", s.Elsewhere, s.Share)
	}
	if s := stories["rule"]; s.Share == nil || *s.Share != countedOn()[0] {
		t.Errorf("the rule for loans keeps the share %+v, want %+v", s.Share, countedOn()[0])
	}
	// Out are a story a title of which names BNB Chain, and one whose text
	// speaks of Solana alone.
	for _, id := range []string{"bnb", "lender"} {
		if s := stories[id]; !s.Elsewhere || s.Share != nil {
			t.Errorf("%s: elsewhere %v, share %+v", id, s.Elsewhere, s.Share)
		}
	}
	for _, id := range []string{"fork", "hack"} {
		if s := stories[id]; s.Elsewhere || s.Share != nil {
			t.Errorf("the %s: elsewhere %v, share %+v", id, s.Elsewhere, s.Share)
		}
	}
}

// A draft of news of the industry reads where Ethereum stands and who
// counted it, the fact check reads the same, and a number of it counts
// as stated, so its card marks none. Where nothing counts it the draft
// is told to say it only as a source does. No other story reads a word.
func TestADraftIsToldWhereEthereumStands(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC)
	items := map[string]store.Item{"i": {ID: "i", Title: "A rule for prediction markets", At: now}}
	drafting := func(share *store.Share) (store.Story, Ask) {
		s := store.Story{ID: "s", Items: []string{"i"}, Share: share}
		return s, DraftAsk(s, "Brief.", "Style.", "", Angles[:4], 50, now, items, nil, "", nil)
	}
	const stands = "Ethereum's share of prediction markets, by the value held, as DefiLlama counts it on 22 December 2026: Ethereum 1 %, Polygon 93 %."
	counted := countedOn()[1]
	s, ask := drafting(&counted)
	if !strings.Contains(ask.User, stands) || !strings.Contains(ask.User, "Where the news is of prediction markets as a whole") {
		t.Errorf("the drafting is not told where Ethereum stands:\n%s", ask.User)
	}
	d := store.Draft{Headline: "Polygon holds prediction markets", Blurb: "Polygon holds 93 % of all prediction markets."}
	if made := ask.unstated(d); made != "" {
		t.Errorf("a number of the share is marked as no source's: %q", made)
	}
	if check := BackedCheck(s, []store.Draft{d}, items, nil, "", nil).lookAsk(); !strings.Contains(check.User, stands) {
		t.Errorf("the fact check does not read the share:\n%s", check.User)
	}
	if _, ask = drafting(&store.Share{Subject: "tokenized"}); strings.Contains(ask.User, "share of tokenized") || !strings.Contains(ask.User, "Never guess it") {
		t.Errorf("the drafting of a subject nothing counts reads:\n%s", ask.User)
	}
	if _, ask = drafting(nil); strings.Contains(ask.User, "readers follow Ethereum") {
		t.Errorf("the drafting of any other story reads of a subject:\n%s", ask.User)
	}
}

// The judge's subject is one of the list or no answer that fits, and an
// answer with none reads as no subject.
func TestTheJudgesSubjectIsOneOfTheList(t *testing.T) {
	t.Parallel()
	for answer, want := range map[string]string{
		`{"chain":"","subject":"lending","section":"defi","score":3}`: "lending",
		`{"chain":"","section":"defi","score":3}`:                     "",
	} {
		if j, err := ParseJudgement(answer); err != nil || j.Subject != want {
			t.Errorf("%s reads as the subject %q, %v, want %q", answer, j.Subject, err, want)
		}
	}
	if _, err := ParseJudgement(`{"chain":"","subject":"memes","section":"defi","score":3}`); err == nil {
		t.Error("a subject of none of the list fits")
	}
}
