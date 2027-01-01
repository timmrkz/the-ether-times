package stories

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A post and an article keep the lines they were written in, issue 784, and the
// model is asked about them in the same words as when they were kept on one line,
// and they are grouped, taken for a hack and named the same.
func TestTheLinesOfAnItemChangeNothingItIsAskedOrGroupedBy(t *testing.T) {
	t.Parallel()
	day := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	titles := []string{"", "", "", "Wallets get ready", "Examplefi was exploited", ""}
	texts := []string{
		"JUST IN:\nAn attacker drained the bridge contract of Examplefi on Arbitrum\nLoss: $3.2 million\nChain: OP\nMainnet\nWithdrawals are paused until 4\nJanuary 2027.",
		"Examplefi exploit\nAn exploiter stole 1,100 ETH from the vaults of Examplefi\nThe layer\n2 it runs on is fine.",
		"Security update\nWe paused the bridge.\nIt opens again in the\nend of 2027\n- Deposits are safe\n- EIP\n7702 is not the cause",
		"Hardware wallets sign it at the end\nof\n2027\nWhat changes is in EIP\n7702",
		"The vault contract was drained by an attacker\nLoss: $3.2 million\nWhere: on\nBase",
		"The upgrade goes live next\nweek\n" + strings.Repeat("Every client of the network is ready for it\n", 9) + "Thank you",
	}
	brief := func(lines bool) *store.Brief {
		b := &store.Brief{ID: "2027-01-01"}
		for i, text := range texts {
			if !lines {
				text = strings.ReplaceAll(text, "\n", " ")
			}
			b.Items = append(b.Items, store.Item{ID: fmt.Sprint(i), Title: titles[i], Kind: "post", URL: fmt.Sprintf("https://x.com/a/status/%d", i), Author: "@a", At: day, Text: text})
		}
		return b
	}
	flat, lined := brief(false), brief(true)
	want, got := readsOf(flat, day), readsOf(lined, day)
	if len(want) < 3*len(texts) {
		t.Fatalf("%d readings, want several of each item", len(want))
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s\nin lines:    %q\non one line: %q", name, got[name], w)
		}
	}
	// The case can show a difference: the lines are there, and the hack is one.
	if s := Headline(lined.Items[0]); !strings.Contains(lined.Items[0].Text, "\n") || strings.Contains(s, "\n") || !strings.Contains(want["hack 0"], "true") || !strings.Contains(want["hack 0"], "Arbitrum") {
		t.Errorf("the headline %q, the hack %q", s, want["hack 0"])
	}
}

// readsOf is what the parts that read an item make of each of b, by their names.
func readsOf(b *store.Brief, day time.Time) map[string]string {
	out := map[string]string{"grouping": fmt.Sprintf("%+v", Plan(b, nil, nil).Joinings)}
	items := map[string]store.Item{}
	for _, it := range b.Items {
		items[it.ID] = it
	}
	for i, it := range b.Items {
		s := store.Story{ID: "s", Headline: Headline(it), Items: []string{it.ID}}
		say := func(what string, v ...any) { out[what+" "+it.ID] = fmt.Sprintf("%+v", v) }
		say("judge", JudgeAsk(s, "", "", nil, day, items, nil))
		say("lead", LeadAsk(s, "", "", nil, day, items, nil, -1))
		say("drafts", DraftAsk(s, "", "", "", Angles[:1], 40, day, items, nil, "", nil))
		say("same event", EventAsk(Pair{A: it, B: b.Items[(i+1)%len(b.Items)]}))
		event, topic := asksOf(it)
		say("meaning", event, topic)
		say("news", News(s, items), newsLines(s, items))
		say("hack", Hack(s, items), HackedOn(s, items), ChainsNamed(textOf(it)), headOf(it), incidentKinds(headOf(it)))
		say("waits", wordsLean(s, items, day))
		say("words", CryptoWords(it), wordCount(it), eips(it), inPassing(it))
		ours, theirs, _ := spokenOf(otherChain("Solana"), s, items)
		say("chain", ours, theirs)
	}
	return out
}
