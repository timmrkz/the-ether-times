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

// validatorqueue.com is read from its page: its four places, the ETH
// waiting to enter and to exit staking, the ETH staked and the ETH
// staked by withdrawal credential, are all visited, and what the page
// shows that the reader does not read is named as unread. In the page
// recorded, the exit queue rose to its highest in a year on 8 December
// 2026, 1.21 million ETH, the entry queue fell to its lowest in a year on
// 10 December, 413,907 ETH, and 0x02 credentials passed 0x01 in the week
// to 14 December, a story Tim asked for. A brief from 1 November on is told
// all three, linking to the part of the page each is on.
func TestValidatorQueueTellsWhatTheQueuesDo(t *testing.T) {
	a := serve(t)
	r := a.reader(1)
	r.Now = func() time.Time { return lastRecorded }
	src := store.Source{Kind: store.KindData, Address: "https://www.validatorqueue.com"}
	res, err := r.Read(context.Background(), sources.Request{Source: src, Since: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC), Briefs: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Map.Places) != 4 {
		t.Fatalf("the map is %+v, want its four places", res.Map.Places)
	}
	for _, p := range res.Map.Places {
		if !p.Visited || p.Failed != "" {
			t.Errorf("%+v", p)
		}
	}
	if !slices.Contains(res.Map.Unread, "Staking APR") {
		t.Errorf("unread %q", res.Map.Unread)
	}
	want := map[string]struct{ text, url string }{
		"ETH waiting to exit staking at its highest in a year, 1.21 million": {"ETH waiting to exit staking was 1.21 million on 8 December 2026.", "https://www.validatorqueue.com/#validator-queue-eth"},
		"ETH waiting to enter staking at its lowest in a year, 414k":         {"ETH waiting to enter staking was 414k on 10 December 2026.", "https://www.validatorqueue.com/#validator-queue-eth"},
		"0x02 passes 0x01 to lead ETH staked by withdrawal credential":       {"0x02: 22.5 million on 17 December 2026, 1st of 3 kinds of credential on the board. 0x02 a week before: 21.8 million, 2nd. A 0x00 credential", "https://www.validatorqueue.com/#credentials-pct"},
	}
	if len(res.Items) != len(want) {
		t.Errorf("%d findings, want %d", len(res.Items), len(want))
	}
	for _, it := range res.Items {
		w, ok := want[it.Title]
		if !ok || !strings.HasPrefix(it.Text, w.text) || it.URL != w.url {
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

// The withdrawal credentials are read on the newest day all three are
// known, against the same day a week before: a day with one of them
// null is passed over, and a history with no day a week before the
// newest is no list.
func TestValidatorQueueComparesCredentialsWithAWeekBefore(t *testing.T) {
	day := func(date string, x00, x01, x02 string) string {
		return `{"date": "` + date + `", "value": {"total": 1, "0x00": ` + x00 + `, "0x01": ` + x01 + `, "0x02": ` + x02 + `}}`
	}
	page := `const historical_conversion_data = [` + strings.Join([]string{
		day("2026-12-01", "5000", "30000", "20000"),
		day("2026-12-07", "5000", "30000", "20000"),
		day("2026-12-08", "5000", "29000", "21000"),
		day("2026-12-14", "4000", "25000", "26000"),
		day("2026-12-15", "4000", "null", "27000"),
	}, ", ") + `];`
	got, err := validatorqueueCredentials([]byte(page))
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	want := []row{
		{Name: "0x00", Month: 4000, MonthBefore: 5000, Week: 4000, WeekBefore: 5000},
		{Name: "0x01", Month: 25000, MonthBefore: 30000, Week: 25000, WeekBefore: 30000},
		{Name: "0x02", Month: 26000, MonthBefore: 20000, Week: 26000, WeekBefore: 20000},
	}
	if !slices.Equal(got[0].Rows, want) {
		t.Errorf("rows %+v, want %+v", got[0].Rows, want)
	}
	if _, err := validatorqueueCredentials([]byte(`const historical_conversion_data = [` + day("2026-12-14", "1", "2", "3") + `];`)); err == nil {
		t.Error("a history of one day was read")
	}
}
