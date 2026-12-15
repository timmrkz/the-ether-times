package data

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// validatorqueue.com is read from its page: its three places, the ETH
// waiting to enter and to exit staking and the ETH staked, are all
// visited, and what the page shows that the reader does not read is
// named as unread. In the page recorded, the exit queue rose to its
// highest in a year on 8 December 2026, 1.21 million ETH, and the entry
// queue fell to its lowest in a year on 10 December, 413,907 ETH. A brief
// from 1 November on is told both, linking to the queues on the page.
func TestValidatorQueueTellsWhatTheQueuesDo(t *testing.T) {
	a := serve(t)
	r := a.reader(1)
	r.Now = func() time.Time { return lastRecorded }
	src := store.Source{Kind: store.KindData, Address: "https://www.validatorqueue.com"}
	res, err := r.Read(context.Background(), sources.Request{Source: src, Since: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC), Briefs: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Map.Places) != 3 {
		t.Fatalf("the map is %+v, want its three places", res.Map.Places)
	}
	for _, p := range res.Map.Places {
		if !p.Visited || p.Failed != "" {
			t.Errorf("%+v", p)
		}
	}
	if !slices.Contains(res.Map.Unread, "Staking APR") {
		t.Errorf("unread %q", res.Map.Unread)
	}
	want := map[string]string{
		"ETH waiting to exit staking at its highest in a year, 1.21 million": "ETH waiting to exit staking was 1.21 million on 8 December 2026.",
		"ETH waiting to enter staking at its lowest in a year, 413,907":      "ETH waiting to enter staking was 413,907 on 10 December 2026.",
	}
	if len(res.Items) != len(want) {
		t.Errorf("%d findings, want %d", len(res.Items), len(want))
	}
	for _, it := range res.Items {
		text, ok := want[it.Title]
		if !ok || !strings.HasPrefix(it.Text, text) || it.URL != "https://www.validatorqueue.com/#validator-queue-eth" || it.Series == nil {
			t.Errorf("finding %+v", it)
		}
	}
}

// The history is read from where the page's script holds it: a day
// whose number is null is left out, and a page with no history, a date
// that is no date, or a number that is none is not read at all.
func TestValidatorQueueReadsOnlyItsHistory(t *testing.T) {
	parse := validatorqueue.kinds["exit-queue"].parse
	got, err := parse([]byte(`<script>
      const historical_data = [{"date": "2026-01-01", "exit_queue": 5000}, {"date": "2026-01-02", "exit_queue": null}, {"date": "2026-01-03", "exit_queue": 7000, "apr": null}];
      const historical_conversion_data = [];</script>`))
	if err != nil {
		t.Fatal(err)
	}
	wantPoints := []point{{At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Value: 5000}, {At: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), Value: 7000}}
	if !slices.Equal(got, wantPoints) {
		t.Errorf("read %v, want %v", got, wantPoints)
	}
	for _, page := range []string{
		`<html>no history here</html>`,
		`const historical_data = [{"date": "1 January", "exit_queue": 5}];`,
		`const historical_data = [{"date": "2026-01-01", "exit_queue": "many"}];`,
		`const historical_data = [{"date": "2026-01-01", "exit_queue": -5}];`,
		`const historical_data = [];`,
	} {
		if p, err := parse([]byte(page)); err == nil {
			t.Errorf("%s read as %v", page, p)
		}
	}
}
