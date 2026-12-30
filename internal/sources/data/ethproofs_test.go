package data

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Ethproofs is read from its first collection on: its list of teams by
// their proofs in a week is its map, visited, and the charts it cannot
// read are named as unread. In the week recorded, MatterLabs nearly
// tripled its proofs and passed ZisK, and Aligned made proofs for the
// first time, which is what its findings say, each linking to the
// team's own page with the team's numbers and what a count of them is.
// A team with a few hundred proofs, LambdaClass, is on no list.
func TestEthproofsTellsWhichTeamsMakeTheMostProofs(t *testing.T) {
	a := serve(t)
	res, err := read(t, a.reader(1), "https://ethproofs.org", nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Map.Places) != 1 || res.Map.Places[0].Key() != "provers-week/" || !res.Map.Places[0].Visited || res.Map.Places[0].Failed != "" {
		t.Errorf("the map is %+v, want its list of a week, read", res.Map.Places)
	}
	if !slices.Contains(res.Map.Unread, "Cost of a proof") {
		t.Errorf("unread %q", res.Map.Unread)
	}
	found := map[string]store.Item{}
	for _, it := range res.Items {
		found[it.Title] = it
		if strings.Contains(it.Title, "LambdaClass") {
			t.Errorf("a team of a few hundred proofs is news: %q", it.Title)
		}
		if !strings.Contains(it.Text, "proves a block several times") {
			t.Errorf("%q does not say what a count is: %s", it.Title, it.Text)
		}
	}
	for title, want := range map[string]struct{ url, text string }{
		"MatterLabs passes ZisK to lead proofs of Ethereum blocks": {"https://ethproofs.org/teams/matter-labs",
			"MatterLabs: 145k in the 7 days to 12 December 2026, 1st of 7 teams on the board. MatterLabs in the 7 days before: 50,202, 3rd."},
		"Aligned enters the top 10 of proofs of Ethereum blocks": {"https://ethproofs.org/teams/aligned",
			"Aligned: 100k in the 7 days to 12 December 2026, 2nd of 7 teams on the board. Aligned was not on the board in the 7 days before."},
	} {
		it, ok := found[title]
		if !ok {
			t.Errorf("no finding %q in %q", title, slices.Sorted(maps.Keys(found)))
			continue
		}
		if it.URL != want.url || !strings.HasPrefix(it.Text, want.text) || it.Kind != "finding" {
			t.Errorf("%q is %+v, want %s and %q", title, it, want.url, want.text)
		}
	}
}

// A team that stopped is not in the week's answer, only in the 14 days',
// and still stands where it stood the week before: the team that passes
// the others passes the one that led, not the one the week's answer
// lists first. A week is read from 1,000 proofs, the least of a week,
// not of 30 days, and the 14 days a little behind the 7 is no week
// before below nothing.
func TestEthproofsReadsTheWeekBeforeFromTwoWeeks(t *testing.T) {
	week := []byte(`{"teams":[{"teamName":"A","teamSlug":"a","totalProofs":60000},{"teamName":"B","teamSlug":"b","totalProofs":50000},{"teamName":"Small","teamSlug":"small","totalProofs":2500}]}`)
	fortnight := []byte(`{"teams":[{"teamName":"Z","teamSlug":"z","totalProofs":100000},{"teamName":"A","teamSlug":"a","totalProofs":110000},{"teamName":"B","teamSlug":"b","totalProofs":95000},{"teamName":"Small","teamSlug":"small","totalProofs":2400}]}`)
	got, err := ethproofsBoards(week, fortnight)
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	var titles []string
	for _, f := range got[0].Leaders("https://ethproofs.org", firstDay) {
		titles = append(titles, f.item.Title)
	}
	if !slices.Contains(titles, "A passes Z to lead proofs of Ethereum blocks") {
		t.Errorf("findings %q, want A passing Z", titles)
	}
	small := got[0].Rows[slices.IndexFunc(got[0].Rows, func(r row) bool { return r.Name == "Small" })]
	if small.Month != 2500 || small.MonthBefore != 0 {
		t.Errorf("Small is %+v, want 2,500 now and none before", small)
	}
	if st, _, _, _ := got[0].standings(); len(st) != 3 {
		t.Errorf("%d teams on the list, want A, B and Small", len(st))
	}
}

// A team whose slug could lead anywhere but to its page on Ethproofs
// links to the page of every team instead, and an answer with a team of
// no count of proofs is no list at all.
func TestEthproofsListsOnlyWhatItCanRead(t *testing.T) {
	team := []byte(`{"teams":[{"teamName":"A","teamSlug":"../../evil.example","totalProofs":5000}]}`)
	got, err := ethproofsBoards(team, team)
	if err != nil || len(got) != 1 || len(got[0].Rows) != 1 || got[0].Rows[0].Slug != "" {
		t.Fatalf("%+v, %v", got, err)
	}
	if _, err := ethproofsBoards(team, []byte(`{"teams":[{"teamName":"A","teamSlug":"a"}]}`)); err == nil {
		t.Error("a team with no count of proofs was read")
	}
}

// A link to the front page of a dashboard the app reads names that
// dashboard, with or without www, and no other link does.
func TestADashboardIsRecognisedByItsFrontPage(t *testing.T) {
	for link, want := range map[string]string{
		"https://ethproofs.org":          "https://ethproofs.org",
		"https://ethproofs.org/":         "https://ethproofs.org",
		"https://ETHPROOFS.org/":         "https://ethproofs.org",
		"https://www.ethproofs.org":      "https://ethproofs.org",
		"https://growthepie.com":         "https://www.growthepie.com",
		"https://defillama.com/":         "https://defillama.com",
		"https://www.validatorqueue.com": "https://www.validatorqueue.com",
		"https://validatorqueue.com/":    "https://www.validatorqueue.com",
		"https://derive.xyz/":            "https://www.derive.xyz",
		"https://app.derive.xyz":         "",
		"https://ethproofs.org/teams":    "",
		"https://ethproofs.org/?days=7":  "",
		"https://user@ethproofs.org/":    "",
		"https://ethproofs.org.evil.io/": "",
		"https://example.org/":           "",
		"ethproofs.org":                  "",
	} {
		if got, err := Recognise(link); err != nil || got != want {
			t.Errorf("%s gave %q, %v: want %q", link, got, err, want)
		}
	}
}

// Ethproofs' two answers are kept on the map for the day, so only the
// first Collect of a day waits for its slow server, issue 190, and what
// is kept is read as the answer was: the next Collect tells the same.
func TestEthproofsIsAskedOnceADay(t *testing.T) {
	a := serve(t)
	at := recordedAt
	r := a.reader(1)
	r.Now = func() time.Time { return at }
	asked := func() int {
		a.mu.Lock()
		defer a.mu.Unlock()
		n := 0
		for _, u := range a.asked {
			if u == ethproofsWeek || u == ethproofsFortnight {
				n++
			}
		}
		return n
	}
	first, err := read(t, r, "https://ethproofs.org", nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	if asked() != 2 || len(first.Map.Kept) != 2 {
		t.Fatalf("the first Collect asked %d times and kept %d answers, want 2 and 2", asked(), len(first.Map.Kept))
	}
	at = recordedAt.Add(6 * time.Hour)
	again, err := read(t, r, "https://ethproofs.org", first.Map, 3)
	if err != nil {
		t.Fatal(err)
	}
	if asked() != 2 {
		t.Errorf("6 hours later Ethproofs was asked again, %d times in all", asked())
	}
	titles := func(res sources.Result) []string {
		var out []string
		for _, it := range res.Items {
			out = append(out, it.Title)
		}
		slices.Sort(out)
		return out
	}
	if !slices.Equal(titles(first), titles(again)) || len(titles(again)) == 0 {
		t.Errorf("what was kept told %q, the answers %q", titles(again), titles(first))
	}
	at = recordedAt.Add(21 * time.Hour)
	if _, err := read(t, r, "https://ethproofs.org", again.Map, 4); err != nil {
		t.Fatal(err)
	}
	if asked() != 4 {
		t.Errorf("21 hours later Ethproofs was asked %d times in all, want 4", asked())
	}
}

// A place read from two answers asks for both at once: here the first
// answer is only given once the second is asked for, so asking them one
// after the other would never end.
func TestTwoAnswersOfAPlaceAreAskedAtOnce(t *testing.T) {
	second := make(chan struct{})
	fetch := func(address string) ([]byte, error) {
		if address == "b" {
			close(second)
			return []byte("B"), nil
		}
		<-second
		return []byte("A"), nil
	}
	x, y, err := both(fetch, "a", "b")
	if err != nil || string(x) != "A" || string(y) != "B" {
		t.Errorf("%q, %q, %v", x, y, err)
	}
}

// Ethproofs' two answers are asked at once: here the week's is given
// only once the fortnight's was asked for, so asking them one after the
// other ends in the week's failing.
func TestEthproofsAsksForBothAnswersAtOnce(t *testing.T) {
	fortnight := make(chan struct{})
	var once sync.Once
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "ethproofs-week.json"
		if r.URL.Query().Get("days") == "14" {
			name = "ethproofs-fortnight.json"
			once.Do(func() { close(fortnight) })
		} else {
			select {
			case <-fortnight:
			case <-r.Context().Done():
				return
			}
		}
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	c := sources.Client()
	c.Transport = to{srv}
	r := Reader{Client: c, Now: func() time.Time { return recordedAt }}
	place := store.Place{Kind: "provers-week", Name: "Teams by proofs in a week"}
	m := store.Map{Mapped: 3, Version: ethproofs.version, Places: []store.Place{place}}
	res, err := read(t, r, "https://ethproofs.org", &m, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) == 0 || len(res.Walk) != 1 || res.Walk[0].Failed != "" {
		t.Errorf("found %d items, walk %+v, want the week's findings read", len(res.Items), res.Walk)
	}
}

// A panic while the second answer is read comes back on the caller's
// goroutine, where the collection's recover fails the source alone.
func TestAPanicReadingTheSecondAnswerReachesTheCaller(t *testing.T) {
	defer func() {
		if fault, _ := recover().(sources.Fault); fault.What != "a fault reading b" {
			t.Errorf("recovered %v, want the fault reading b", fault.What)
		}
	}()
	_, _, _ = both(func(address string) ([]byte, error) {
		if address == "b" {
			panic("a fault reading b")
		}
		return nil, nil
	}, "a", "b")
	t.Error("both returned after the second answer's reader panicked")
}
