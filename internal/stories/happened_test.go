package stories

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

func on(day string) time.Time {
	at, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return at
}

// The first two are how CertiK and BlockSec date the hack of Truebit.
func TestDaysReadsEveryDayNamedWithItsYear(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ text, want string }{
		{"On January 8, 2026, the Truebit Protocol was exploited.", "2026-01-08"},
		{"On 08 January 2026 Truebit was exploited for ~$26.6M.", "2026-01-08"},
		{"Posted 2026-12-05, updated Dec. 6, 2026.", "2026-12-06 2026-12-05"},
		{"It ran from 22 to 30 October 2026.", ""},
		{"Spot volume from January through Dec. 13, 2026, was $77 billion.", ""},
		{"The largest since Aug 15, 2026, due by 2026-12-01", ""},
		{"After the January 8, 2026 exploit", "2026-01-08"},
		{"Drained on 8th January 2026, and on the 3rd of December 2026", "2026-01-08 2026-12-03"},
		{"Block time 2026-01-08T12:00:11Z", "2026-01-08"},
		{"On January 8, 2026, and again on 8 Jan 2026", "2026-01-08"},
		{"On January 8 it was exploited, 30 markets later.", ""},
		{"February 30, 2026 and 2026-13-01", ""},
	} {
		var got []string
		for _, d := range Days(c.text) {
			got = append(got, d.Format(time.DateOnly))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%q names %v, want %s", c.text, got, c.want)
		}
	}
}

// The letter of the senators of 3 August 2026, told as new on 27 December:
// its page has a deadline as still to come that is long gone. Every other
// sentence stood in the app's briefs of December and says nothing of the
// kind, the wrong year among them.
func TestAPageOlderThanItsOwnDeadlineIsOldNews(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	for _, c := range []struct{ says, want string }{
		{"What's next The CFTC has been asked to answer the lawmakers' questions by August 14, 2026.", "2026-08-14"},
		{"Public comments are due 1 December 2026.", "2026-12-01"},
		{"Issuers have until the 2nd of November 2026 to file.", "2026-11-02"},
		{"The agency has to answer by December 1, 2026, and has been told to publish by 2026-11-05.", "2026-11-05"},
		{"Public comments are due Feb. 8, 2027.", ""},
		{"The agency must answer by December 25, 2026.", ""},
		{"Stablecoin issuers have until January 18, 2026, to come into compliance.", ""},
		{"DeFi United helped Kelp restore the backing of rsETH in full by 26 May 2026.", ""},
		{"Three vault pairs created by December 11, 2026.", ""},
		{"Galaxy never got a version that met their agreement by the July 31, 2022 deadline.", ""},
		{"The rule takes effect 2026-12-17.", ""},
		{"The CFTC has been asked to answer. The letter was sent by 14 August 2026.", ""},
		{"The airdrop will go to wallets that were active before October 1, 2026.", ""},
		{"Users must have bridged by October 1, 2026.", ""},
		{"The CFTC has been asked to answer by August 14, 2026, a letter of December 26, 2026 says.", ""},
	} {
		got := PastDue(store.Item{}, []store.Fact{dated(1, "Nine senators sent a letter."), dated(2, c.says)}, now)
		if (got == nil) != (c.want == "") || got != nil && (got.On.Format(time.DateOnly) != c.want || got.Words != c.says || got.Page != dated(2, "").Page || !got.Latest) {
			t.Errorf("%q gives %+v, want %q", c.says, got, c.want)
		}
	}
	news := store.Item{URL: "https://example.org/letter", Text: "Nine senators wrote to the CFTC. It has until August 14, 2026."}
	if got := PastDue(news, nil, now); got == nil || got.Page != news.URL {
		t.Errorf("the item's own words give %+v", got)
	}
	if got := PastDue(news, []store.Fact{dated(1, "The CFTC refused on December 26, 2026.")}, now); got != nil {
		t.Errorf("a page of now that looks back gives %+v", got)
	}
	if news.Kind = "finding"; PastDue(news, nil, now) != nil {
		t.Error("a dashboard's number is old by its own day alone")
	}
}

// A page that told of the news is asked about by the day it came out, but
// for a day the facts name themselves.
func TestAPageFoundForTheDayIsAskedAbout(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	told := func(day string) Dated {
		return Dated{On: on(day), Facts: []store.Fact{dated(9, "Senators write to the CFTC")}, Latest: true}
	}
	dates := DatesToAsk(store.Item{}, []store.Fact{dated(1, "On August 3, 2026 nine senators sent a letter.")}, []Dated{told("2026-08-04"), told("2026-08-03"), told("2026-12-29")}, now)
	if len(dates) != 2 || !dates[0].Latest || dates[1].Latest {
		t.Fatalf("asks of %+v, want the page's day and the one the fact names", dates)
	}
	dates = append([]Dated{told("2026-08-06"), told("2026-08-05")}, dates...)
	for answer, want := range map[string]string{
		`[[0,0,0,0.96,0.04]]`:   "by 2026-08-04",
		`[[0,0,0,0.04,0.96]]`:   "2026-08-03",
		`[[0,0,0.5,0.5,0]]`:     "by 2026-08-05",
		`[[0,0.5,0.5,0,0]]`:     "by 2026-08-06",
		`[[0,0,0,0.5,0.5]]`:     "by 2026-08-04",
		`[[0.5,0,0.25,0.25,0]]`: "",
	} {
		got, err := ParseHappened(answer, dates)
		if err != nil {
			t.Fatal(err)
		}
		gave := ""
		if got != nil {
			gave = map[bool]string{true: "by "}[got.Latest] + got.On.Format(time.DateOnly)
		}
		if gave != want {
			t.Errorf("%s gives %q, want %q", answer, gave, want)
		}
	}
}

func dated(id int, words string) store.Fact {
	return store.Fact{ID: id, Quote: words, Page: "https://example.org/" + string(rune('a'+id))}
}

// The model is asked only where a day is old, and then of the fresh ones
// too, since one of those may be the day the news happened. Pages that name
// the same day are one day.
func TestOnlyAnOldDateIsAskedAbout(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	fresh, old := dated(1, "On December 23, 2026 it was drained."), dated(2, "On December 22, 2026 it was drained.")
	again, ahead := dated(3, "Drained on 22 December 2026."), dated(4, "It ends on January 3, 2027.")
	if got := DatesToAsk(store.Item{}, []store.Fact{fresh, ahead}, nil, now); got != nil {
		t.Errorf("with no old day it asks of %+v", got)
	}
	got := DatesToAsk(store.Item{}, []store.Fact{old, ahead, fresh, again, old}, nil, now)
	if len(got) != 2 || !got[0].On.Equal(on("2026-12-23")) || !got[1].On.Equal(on("2026-12-22")) || len(got[1].Facts) != datedBy || got[1].Facts[1].ID != 3 {
		t.Errorf("asks of %+v, want the fresh day and then the old one with two facts", got)
	}
	// The hack of TokenWorks of 18 December: its fact kept a part of the
	// item's sentence, with the day of an earlier one alone.
	hack := store.Item{URL: "https://defillama.com/protocol/tokenworks", Title: "TokenWorks hacked", Text: "What failed: Access Control. On Dec. 18, 2026, FwogStrategy was exploited as NFTStrategy was on December 5, 2026. It was discontinued."}
	part := dated(5, "FwogStrategy was exploited as NFTStrategy was on December 5, 2026.")
	got = DatesToAsk(hack, []store.Fact{part}, nil, now)
	if len(got) != 2 || !got[0].On.Equal(on("2026-12-18")) || got[0].Facts[0].Page != hack.URL || !strings.HasPrefix(got[0].Facts[0].Quote, "On Dec. 18") || len(got[1].Facts) != 2 {
		t.Errorf("asks of %+v, want the days of the item and of the fact", got)
	}
	if hack.Kind = "event"; DatesToAsk(hack, []store.Fact{part}, nil, now) != nil {
		t.Error("asks when a hack DefiLlama dates itself happened")
	}
	var many []store.Fact
	for i := range datesMost + 3 {
		many = append(many, dated(i, on("2026-12-01").AddDate(0, 0, -i).Format(time.DateOnly)))
	}
	if got := DatesToAsk(store.Item{}, many, nil, now); len(got) != datesMost || !got[0].On.Equal(on("2026-12-01")) {
		t.Errorf("asks of %d days, want the %d newest", len(got), datesMost)
	}
	// The fresh days and more old ones than there is room for.
	for i := range store.FreshDays {
		many = append(many, dated(i, store.DateOf(now).AddDate(0, 0, -i).Format(time.DateOnly)))
	}
	got = DatesToAsk(store.Item{}, many, nil, now)
	if len(got) != datesMost || !got[0].On.Equal(on("2026-12-25")) || !got[store.FreshDays].On.Equal(on("2026-12-01")) {
		t.Errorf("asks of %+v, want the fresh ones and the newest of the old", got)
	}
}

func TestTheDayOfTheNewsIsOneTheModelIsSureOf(t *testing.T) {
	t.Parallel()
	dates := datesOf(dated(1, "today, 2026-12-24"), dated(2, "the fifth, 2026-12-05"), dated(3, "January, 2026-01-08"))
	for _, c := range []struct {
		name, answer, want string
	}{
		{"an old day", `[[0.1,0,0.9,0]]`, "2026-12-05"},
		{"another", `[[0,0,0.05,0.95]]`, "2026-01-08"},
		{"not sure enough", `[[0.15,0,0,0.85]]`, ""},
		{"a fresh day", `[[0,1,0,0]]`, "2026-12-24"},
		{"none of them", `[[1,0,0,0]]`, ""},
	} {
		got, err := ParseHappened(c.answer, dates)
		if err != nil {
			t.Fatal(err)
		}
		if (got == nil) != (c.want == "") || got != nil && got.On.Format(time.DateOnly) != c.want {
			t.Errorf("%s: %+v, want %q", c.name, got, c.want)
		}
	}
	if got, err := ParseHappened(`[[0,0,0,1]]`, dates); err != nil || got.Words != "January, 2026-01-08" || got.Page != dates[2].Facts[0].Page {
		t.Errorf("it keeps %+v, %v, want the sentence and its page", got, err)
	}
	for _, bad := range []string{"", "[]", `[[1,0]]`, `[[2,0,0,0]]`, `[[1,0,0,0],[1,0,0,0]]`} {
		if _, err := ParseHappened(bad, dates); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

// datesOf is the days facts name, newest first.
func datesOf(facts ...store.Fact) []Dated {
	return DatesToAsk(store.Item{}, facts, nil, time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC))
}

func FuzzParseHappened(f *testing.F) {
	dates := datesOf(dated(1, "today, 2026-12-24"), dated(2, "January, 2026-01-08"))
	f.Add(`[[0,0.01,0.99]]`)
	f.Add(`[[0,1,0]]`)
	f.Fuzz(func(t *testing.T, answer string) {
		got, err := ParseHappened(answer, dates)
		if got != nil && (err != nil || !slices.ContainsFunc(dates, func(d Dated) bool { return d.On.Equal(got.On) })) {
			t.Errorf("%q gives %+v, %v", answer, got, err)
		}
	})
}

// A sentence of a page is untrusted, and a day is read from any of them.
func FuzzDays(f *testing.F) {
	f.Add("On January 8, 2026, and 31 Feb 2026, 2026-99-99")
	f.Fuzz(func(t *testing.T, text string) {
		for _, d := range Days(text) {
			if d.Year() < 2000 || d.Year() > 2099 || !store.DateOf(d).Equal(d) {
				t.Errorf("%q names %v", text, d)
			}
		}
	})
}

// The user may bring old news back into the brief, and its drafts then say
// when it was. News of the day is told nothing of it.
func TestTheDraftsOfOldNewsAreToldItsDay(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: "Truebit drained"}
	items := map[string]store.Item{"a": {ID: "a", Title: "Truebit drained"}}
	ask := func() string {
		return DraftAsk(s, "", "", "", Angles[:1], 60, on("2026-12-25"), items, nil, "", nil).User
	}
	const day = "This happened on 8 January 2026."
	if strings.Contains(ask(), day) {
		t.Error("news of the day is told as old")
	}
	s.Research = &store.Research{Happened: &store.Happened{On: on("2026-01-08")}}
	if !strings.Contains(ask(), day) {
		t.Errorf("the drafts are not told the day: %s", ask())
	}
	s.Research.Happened.Latest = true
	if got := ask(); strings.Contains(got, day) || !strings.Contains(got, "This happened by 8 January 2026 at the latest") {
		t.Errorf("the drafts are not told it is the latest day: %s", got)
	}
	if got := BackedCheck(s, nil, map[string]store.Item{}, nil, "", nil).sources; !strings.Contains(got, "had happened by 8 January 2026") {
		t.Errorf("the fact check is not told the day the drafts are to say: %s", got)
	}
	s.Research.Happened.Latest = false
	s.Research.Aside = true
	if strings.Contains(ask(), day) {
		t.Error("research set aside still says the day")
	}
}

// A story the app rejected since its news was old is no verdict of the
// user's on what is news, so the judge does not learn from it.
func TestOldNewsIsNoExampleForTheJudge(t *testing.T) {
	t.Parallel()
	b := store.Brief{Stories: []store.Story{
		{ID: "a", Headline: "A meme coin", State: store.StateReject},
		{ID: "b", Headline: "Truebit drained", State: store.StateReject, Research: &store.Research{Happened: &store.Happened{On: on("2026-01-08")}}},
	}}
	if got := Decisions([]store.Brief{b}, nil); !strings.Contains(got, "A meme coin") || strings.Contains(got, "Truebit") {
		t.Errorf("the judge reads %s", got)
	}
}

// The ask gives the model the news, its day and each day with what its pages
// say of it, and room for none.
func TestTheAskHoldsEachDayWithItsSentences(t *testing.T) {
	t.Parallel()
	dates := datesOf(dated(1, "On January 8, 2026, it was exploited."), dated(2, "Drained on 8 January 2026."))
	a := HappenedAsk(store.Item{Text: "Truebit drained", At: on("2026-12-24")}, "A hacker drained Truebit.", dates)
	for _, want := range []string{"told on 24 December 2026: Truebit drained", "In one sentence: A hacker drained Truebit.", `a. 8 January 2026: "On January 8, 2026, it was exploited." "Drained on 8 January 2026."`} {
		if !strings.Contains(a.User, want) {
			t.Errorf("the ask lacks %q: %s", want, a.User)
		}
	}
	if !slices.Equal(a.Choices, []string{"none", "a"}) || !strings.Contains(a.Schema, `["none","a"]`) {
		t.Errorf("it asks for the odds of %v by %s", a.Choices, a.Schema)
	}
}
