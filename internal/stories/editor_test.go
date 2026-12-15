package stories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// openStore is a store in memory whose clock stands at now.
func openStore(t *testing.T, now time.Time) *store.Store {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// withItems starts a brief at now with items in it.
func withItems(t *testing.T, st *store.Store, now time.Time, items ...store.Item) string {
	t.Helper()
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = append(b.Items, items...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return b.ID
}

// model answers as the test says: the judge by the story's first
// headline line, an editor by picking what picks says of the numbered
// stories it reads.
type model struct {
	mu    sync.Mutex
	judge func(user string) string
	picks func(lens string, stories []string) []string
	// drafts answers a drafting, n drafts of one wording when nil.
	drafts func(a Ask) string
	// joins answers which stories tell the same news, none when nil, and
	// same whether two texts are the same news, no when nil.
	joins func(user string) string
	same  func(user string) bool
	// backed answers the check of a round against its sources, every
	// draft backed when nil.
	backed func(a Ask) string
	asked  map[string]int
}

var numbered = regexp.MustCompile(`(?m)^(\d+)\. (.*?) \[`)

func (m *model) ask(ctx context.Context, a Ask) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asked == nil {
		m.asked = map[string]int{}
	}
	switch {
	case strings.Contains(a.Schema, `"same"`):
		m.asked["same"]++
		same := m.same != nil && m.same(a.User)
		if strings.Contains(a.Schema, `"first"`) {
			// The answer the schema asks for, whole: what each story
			// reports, then whether that is one piece of news.
			return fmt.Sprintf(`{"first": "A rollup ships fault proofs.", "second": "The same rollup ships fault proofs.", "same": %t}`, same), nil
		}
		return fmt.Sprintf(`{"same": %t}`, same), nil
	case strings.Contains(a.Schema, `"groups"`):
		m.asked["join"]++
		if m.joins != nil {
			return m.joins(a.User), nil
		}
		return `{"groups": []}`, nil
	case strings.Contains(a.Schema, `"unbacked"`):
		m.asked["backed"]++
		if m.backed != nil {
			return m.backed(a), nil
		}
		return `{"unbacked": []}`, nil
	case strings.Contains(a.Schema, `"drafts"`):
		m.asked["draft"]++
		if m.drafts != nil {
			return m.drafts(a), nil
		}
		return draftsOf(4, "Clients ship", aBlurb), nil
	case strings.Contains(a.Schema, `"opening"`):
		m.asked["opening"]++
		return `{}`, nil
	case strings.Contains(a.Schema, `"picks"`):
		m.asked["simulate"]++
		lens := strings.TrimSuffix(strings.SplitN(strings.SplitN(a.System, "You pick as ", 2)[1], " would pick.", 2)[0], "")
		var stories []string
		for _, n := range numbered.FindAllStringSubmatch(a.User, -1) {
			stories = append(stories, n[2])
		}
		var picks []string
		for _, h := range m.picks(lens, stories) {
			for i, s := range stories {
				if s == h {
					picks = append(picks, fmt.Sprintf(`{"story": %d, "section": "protocol"}`, i+1))
				}
			}
		}
		return `{"picks": [` + strings.Join(picks, ",") + `]}`, nil
	default:
		m.asked["judge"]++
		return m.judge(a.System + "\n\n" + a.User), nil
	}
}

func judgement(section string, score int) string {
	b, _ := json.Marshal(map[string]any{"chain": "", "section": section, "score": score})
	return string(b)
}

// Votes from fixed answers give the expected groups, see the spec's
// Build batches: a story eight of eight editors pick is picked, one four
// of eight pick is open, one picked by two is left out, and one judged
// below 2 is read by no editor. The brief aims for one story here, so
// nothing fills it up, see TestTheOpenStoriesFillTheBriefUpByVotes.
func TestVotesFromFixedAnswersGiveTheExpectedGroups(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	if err := st.Update(func(d *store.Data) error {
		return d.SetSetting(StoryCountMin, json.RawMessage("1"), now)
	}); err != nil {
		t.Fatal(err)
	}
	id := withItems(t, st, now,
		item("a", "https://a.example/1", "Always", ""),
		item("b", "https://b.example/2", "Half", ""),
		item("c", "https://c.example/3", "Seldom", ""),
		item("d", "https://d.example/4", "Never", ""),
		item("e", "https://e.example/5", "Filler", ""))
	run := 0
	m := &model{
		judge: func(user string) string {
			if strings.Contains(user, "Filler") {
				return judgement("defi", 1)
			}
			return judgement("protocol", 4)
		},
		picks: func(lens string, stories []string) []string {
			run++
			picks := []string{"Always"}
			if run%2 == 0 {
				picks = append(picks, "Half")
			}
			if run <= 2 {
				picks = append(picks, "Seldom")
			}
			for _, s := range stories {
				if s == "Filler" {
					t.Error("an editor read a story judged 1")
				}
			}
			return picks
		},
	}
	seeds := int64(0)
	e := &Editor{Store: st, Model: m.ask, Seed: func() int64 { seeds++; return seeds }}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Judged != 5 || r.Simulated != 8 || m.asked["simulate"] != 8 {
		t.Errorf("result %+v, asked %v", r, m.asked)
	}
	b, _ := st.Brief(id)
	want := map[string]string{"Always": store.DefaultPicked, "Half": store.DefaultOpen, "Seldom": store.DefaultLeftOut,
		"Never": store.DefaultLeftOut, "Filler": store.DefaultLeftOut}
	for _, s := range b.Stories {
		if s.Default != want[s.Headline] {
			t.Errorf("%s: default %q, want %q", s.Headline, s.Default, want[s.Headline])
		}
	}
	if len(b.Order) != 1 || b.Order[0] != b.Stories[0].ID {
		t.Errorf("order %v, want only the story every editor picked", b.Order)
	}
	lenses := map[string]bool{}
	for _, sim := range b.Simulations {
		lenses[sim.Lens] = true
	}
	if len(lenses) != 6 {
		t.Errorf("lenses %v, want the six in turn", lenses)
	}

	// Nothing new: a second run asks nothing.
	before := m.asked["judge"] + m.asked["simulate"]
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if after := m.asked["judge"] + m.asked["simulate"]; after != before {
		t.Errorf("a run with nothing new asked the model %d more times", after-before)
	}

	// A brief that aims for more takes the open story on the next run,
	// with no question to the model, but never one the votes left out.
	if err := st.Update(func(d *store.Data) error {
		return d.SetSetting(StoryCountMin, json.RawMessage("8"), now)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if after := m.asked["judge"] + m.asked["simulate"]; after != before {
		t.Errorf("counting the votes again asked the model %d times", after-before)
	}
	b, _ = st.Brief(id)
	want["Half"] = store.DefaultPicked
	for _, s := range b.Stories {
		if s.Default != want[s.Headline] {
			t.Errorf("filled up, %s: default %q, want %q", s.Headline, s.Default, want[s.Headline])
		}
	}
	if len(b.Order) != 2 || b.Order[0] != b.Stories[0].ID || b.Order[1] != b.Stories[1].ID {
		t.Errorf("filled up, order %v, want the story every editor picked, then the open one", b.Order)
	}
}

// The open stories fill the brief up by votes: the most votes first,
// one Tim decided never, and only up to the fewest the brief aims for.
func TestTheOpenStoriesFillTheBriefUpByVotes(t *testing.T) {
	t.Parallel()
	b := store.Brief{Stories: []store.Story{
		{ID: "picked", Default: store.DefaultPicked},
		{ID: "five", Default: store.DefaultOpen, Votes: 5, Rank: 3},
		{ID: "four-early", Default: store.DefaultOpen, Votes: 4, Rank: 1},
		{ID: "four-late", Default: store.DefaultOpen, Votes: 4, Rank: 2},
		{ID: "rejected", Default: store.DefaultOpen, Votes: 7, State: store.StateReject},
		{ID: "left", Default: store.DefaultLeftOut, Votes: 2},
	}}
	fill(&b, 3)
	got := map[string]string{}
	for _, s := range b.Stories {
		got[s.ID] = s.Default
	}
	want := map[string]string{"picked": store.DefaultPicked, "five": store.DefaultPicked, "four-early": store.DefaultPicked,
		"four-late": store.DefaultOpen, "rejected": store.DefaultOpen, "left": store.DefaultLeftOut}
	for id, d := range want {
		if got[id] != d {
			t.Errorf("%s: default %q, want %q", id, got[id], d)
		}
	}
	fill(&b, 1)
	if b.Stories[3].Default != store.DefaultOpen {
		t.Error("a brief already full took another story")
	}
}

// News a recent brief ran is a story like any other: nothing marks it a
// repeat, the judge is not told what ran, and the editors read it, as
// Tim had it on 14 December 2026, since every repeat mark he looked at
// was wrong. A story sharing its very link with yesterday's brief is
// picked when the editors pick it, and Tim rejects it on Today if it is
// old news.
func TestNewsARecentBriefRanIsAStoryLikeAnyOther(t *testing.T) {
	t.Parallel()
	yesterday := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	now := yesterday.Add(24 * time.Hour)
	st := openStore(t, yesterday)
	page := "https://blog.ethereum.org/2026/12/09/devnet"
	old, err := st.OpenBrief(yesterday)
	if err != nil {
		t.Fatal(err)
	}
	first := item("y", page, "Devnet goes live", "")
	if err := st.UpdateBrief(old.ID, func(b *store.Brief) error {
		*b = sentBrief(b.ID, first)
		b.Window = store.Window{From: yesterday.Add(-24 * time.Hour), To: yesterday}
		b.Stories[0].Headline = "Devnet goes live"
		b.SendAt = yesterday
		b.Step = store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	id := withItems(t, st, now, item("t", "https://x.com/z/status/1", "", "Devnet talk", page))
	var judged []string
	m := &model{
		judge: func(user string) string {
			judged = append(judged, user)
			return judgement("protocol", 4)
		},
		picks: func(_ string, stories []string) []string { return stories },
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(judged) != 1 {
		t.Fatalf("judged %d times, want once", len(judged))
	}
	if strings.Contains(judged[0], "Devnet goes live") || strings.Contains(judged[0], "last briefs ran") {
		t.Errorf("the judge was told what a recent brief ran:\n%s", judged[0])
	}
	b, _ := st.Brief(id)
	if len(b.Stories) != 1 || b.Stories[0].Default != store.DefaultPicked || !slices.Contains(b.Order, b.Stories[0].ID) {
		t.Errorf("stories %+v, order %v, want the story picked into the brief", b.Stories, b.Order)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(judged) != 1 {
		t.Errorf("a second run judged the story again")
	}
}

// Without a model, the items are grouped and nothing is judged.
func TestWithoutAModelItemsAreGroupedOnly(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "One", ""), item("b", "https://b.example/1", "", "Look", "https://a.example/1"))
	r, err := (&Editor{Store: st}).Run(context.Background(), nil)
	if err != nil || !r.NoModel || r.Stories != 1 {
		t.Errorf("result %+v, err %v", r, err)
	}
	b, _ := st.Brief(id)
	if len(b.Stories) != 1 || b.Stories[0].Judged != "" {
		t.Errorf("stories %+v", b.Stories)
	}
}

// Each stage names the stories it still works on, so Today runs their
// marks: the judge and drafting each story until its turn is over, the
// simulations every story they read until the last is made, and
// grouping none, since the stories come out of it.
func TestEachStageNamesTheStoriesItStillWorksOn(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	withItems(t, st, now, item("a", "https://a.example/1", "One", ""), item("b", "https://b.example/2", "Two", ""))
	m := &model{
		judge: func(string) string { return judgement("protocol", 4) },
		picks: func(string, []string) []string { return []string{"One", "Two"} },
	}
	var told []Progress
	r, err := (&Editor{Store: st, Model: m.ask}).Run(context.Background(), func(p Progress) { told = append(told, p) })
	if err != nil || r.Judged != 2 || r.Drafted != 2 {
		t.Fatalf("result %+v, err %v, want both stories judged and drafted", r, err)
	}
	// How many stories each tell names, stage by stage.
	named := map[string][]int{}
	for _, p := range told {
		named[p.Stage] = append(named[p.Stage], len(p.Stories))
	}
	want := map[string][]int{
		StageGroup:    {0},
		StageJudge:    {2, 1, 0},
		StageSimulate: {2, 2, 2, 2, 2, 2, 2, 2, 0},
		StageDraft:    {2, 1, 0},
	}
	for stage, n := range want {
		if !slices.Equal(named[stage], n) {
			t.Errorf("%s named %v stories in turn, want %v", stage, named[stage], n)
		}
	}
	// The story in hand is named first, and leaves once it is done.
	for i, p := range told {
		if p.Stage != StageJudge || p.Done == 0 || len(p.Stories) == 0 {
			continue
		}
		if before := told[i-1].Stories; slices.Contains(p.Stories, before[0]) {
			t.Errorf("the story judged, %s, is still named once it was done", before[0])
		}
	}
}

// A run that is stopped keeps what it did, and the next carries on with
// the rest.
func TestAStoppedRunCarriesOn(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	withItems(t, st, now, item("a", "https://a.example/1", "One", ""), item("b", "https://b.example/2", "Two", ""))
	ctx, stop := context.WithCancel(context.Background())
	judged := 0
	m := &model{
		judge: func(string) string {
			judged++
			if judged == 1 {
				stop()
			}
			return judgement("protocol", 3)
		},
		picks: func(string, []string) []string { return []string{"One"} },
	}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(ctx, nil)
	if err != nil || !r.Stopped {
		t.Fatalf("result %+v, err %v", r, err)
	}
	r, err = e.Run(context.Background(), nil)
	if err != nil || r.Stopped || r.Judged != 1 || r.Simulated != 8 {
		t.Errorf("result %+v, err %v, want the one story left judged and the simulations run", r, err)
	}
}

// A model that fails says why, and one whose answers never fit counts
// them and goes on.
func TestAnAnswerThatDoesNotFitIsAskedAgainOnce(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	withItems(t, st, now, item("a", "https://a.example/1", "One", ""))
	calls := 0
	unfit := func(context.Context, Ask) (string, error) { calls++; return `{"score": 9}`, nil }
	r, err := (&Editor{Store: st, Model: unfit}).Run(context.Background(), nil)
	if err != nil || r.Unfit != 1 || calls != 2 {
		t.Errorf("result %+v, err %v, calls %d", r, err, calls)
	}
	failed := errors.New("the model is not there")
	_, err = (&Editor{Store: st, Model: func(context.Context, Ask) (string, error) { return "", failed }}).Run(context.Background(), nil)
	if !errors.Is(err, failed) {
		t.Errorf("err %v, want the model's", err)
	}
}

// A simulation whose answer does not fit is asked again with a seed of
// its own, since the same seed would sample the same answer, and keeps
// the seed that answered.
func TestASimulationIsAskedAgainWithAnotherSeed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "One", ""))
	m := &model{
		judge: func(string) string { return judgement("protocol", 4) },
		picks: func(_ string, stories []string) []string { return stories },
	}
	var mu sync.Mutex
	var seeds []int64
	ask := func(ctx context.Context, a Ask) (string, error) {
		if strings.Contains(a.Schema, `"picks"`) {
			mu.Lock()
			seeds = append(seeds, a.Seed)
			first := len(seeds) == 1
			mu.Unlock()
			if first {
				return "not JSON", nil
			}
		}
		return m.ask(ctx, a)
	}
	next := int64(0)
	r, err := (&Editor{Store: st, Model: ask, Seed: func() int64 { next++; return next }}).Run(context.Background(), nil)
	if err != nil || r.Unfit != 0 {
		t.Fatalf("result %+v, err %v", r, err)
	}
	if len(seeds) < 2 || seeds[0] == seeds[1] {
		t.Fatalf("asked with the seeds %v, want a new one after the answer that did not fit", seeds)
	}
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Simulations[0].Seed; got != seeds[1] {
		t.Errorf("kept the seed %d, the one that answered was %d", got, seeds[1])
	}
}

func TestAgreement(t *testing.T) {
	t.Parallel()
	b := store.Brief{Link: "https://paragraph.com/p", Order: []string{"a", "b"},
		Stories:     []store.Story{{ID: "a", Default: store.DefaultPicked}, {ID: "b", Default: store.DefaultOpen}, {ID: "c", Default: store.DefaultPicked}},
		Simulations: []store.Simulation{{Lens: "Security", Picks: []store.Pick{{Story: "a"}, {Story: "c"}}}}}
	a := Agree([]store.Brief{b, {Order: []string{"x"}}})
	if a.Briefs != 1 || a.Had != 0.5 || a.Kept != 0.5 || len(a.Lenses) != 1 || a.Lenses[0].Had != 0.5 || a.Lenses[0].Kept != 0.5 {
		t.Errorf("agreement %+v", a)
	}
}

// The agreement Settings shows is counted over the briefs that went out
// only, read from the store.
func TestAgreementIsReadFromTheBriefsSent(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	a, err := AgreementOf(st)
	if err != nil || a.Briefs != 0 {
		t.Fatalf("with no brief %+v, %v", a, err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Link, b.Order = "https://paragraph.com/p", []string{"a"}
		b.Stories = []store.Story{{ID: "a", Default: store.DefaultPicked}, {ID: "b", Default: store.DefaultPicked}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if a, err = AgreementOf(st); err != nil || a.Briefs != 1 || a.Had != 1 || a.Kept != 0.5 {
		t.Errorf("agreement %+v, %v", a, err)
	}
}

func TestLenses(t *testing.T) {
	t.Parallel()
	ls := Lenses("Security: hacks\n\n  Tim  \nbad\x00name: x")
	if len(ls) != 3 || ls[0] != (Lens{"Security", "hacks"}) || ls[1].Name != "Tim" || ls[2].Name != "badname" {
		t.Errorf("lenses %+v", ls)
	}
	if got := Lenses(store.DefaultLenses); len(got) != 6 || got[5].Name != TimLens {
		t.Errorf("the default lenses %+v", got)
	}
}

// Neither the judge nor an editor is asked why: its line showed nowhere
// and decided nothing, and Tim had the model's judgements taken off the
// story's pane on 14 December 2026, with the asks for them.
func TestTheJudgeAndTheEditorsAreNotAskedWhy(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	s := store.Story{ID: "a", Items: []string{"i"}, Headline: "Fork date set"}
	items := map[string]store.Item{"i": {ID: "i", Title: "Fork date set", At: now}}
	judge := JudgeAsk(s, "The brief.", "", now, items, nil)
	editor := SimulationAsk([]store.Story{s}, Lens{Name: "Builder"}, "The brief.", "", 1, 3, now, items, 1, 0.7)
	for _, ask := range []Ask{judge, editor} {
		if strings.Contains(ask.Schema, `"why"`) || strings.Contains(strings.ToLower(ask.System), "why") {
			t.Errorf("an ask still asks why:\n%s\n%s", ask.System, ask.Schema)
		}
	}
	if _, err := ParseJudgement(`{"chain":"","section":"protocol","score":3,"why":"It matters."}`); err == nil {
		t.Error("a judgement with a why fits, though the schema no longer has one")
	}
}

func FuzzParseJudgement(f *testing.F) {
	f.Add(judgement("protocol", 4))
	f.Add(`{"section":"x","score":0}`)
	// An answer of the judge from before 14 December 2026, when it
	// still named repeats, no longer fits.
	f.Add(`{"chain":"","repeats":1,"section":"protocol","score":3,"update":true}`)
	// Nor does one from before the judge stopped saying why, the same
	// day: the grammar never writes it, so it is no answer to this ask.
	f.Add(`{"chain":"","section":"protocol","score":3,"why":"It matters."}`)
	f.Add(elsewhere())
	f.Fuzz(func(t *testing.T, s string) {
		j, err := ParseJudgement(s)
		if err == nil && (SectionName(j.Section) == "" || j.Score < 1 || j.Score > 5 || strings.ContainsAny(j.Chain, "\n\r")) {
			t.Errorf("a judgement that does not fit: %+v", j)
		}
	})
}

func FuzzParsePicks(f *testing.F) {
	f.Add(`{"picks":[{"story":1,"section":"protocol"}]}`)
	f.Add(`{"picks":[{"story":3,"section":"defi"},{"story":3,"section":"defi"}]}`)
	order := []store.Story{{ID: "a"}, {ID: "b"}}
	f.Fuzz(func(t *testing.T, s string) {
		picks, err := ParsePicks(s, order)
		if err != nil {
			return
		}
		seen := map[string]bool{}
		for _, p := range picks {
			if (p.Story != "a" && p.Story != "b") || seen[p.Story] {
				t.Errorf("picks %+v", picks)
			}
			seen[p.Story] = true
		}
	})
}

func FuzzParseAlike(f *testing.F) {
	f.Add(`{"first": "a", "second": "b", "same": true}`)
	f.Add(`{"same": true}`)
	f.Fuzz(func(t *testing.T, s string) { _, _ = parseAlike(s) })
}

func FuzzParseSame(f *testing.F) {
	f.Add(`{"same": true}`)
	f.Fuzz(func(t *testing.T, s string) { _, _ = parseSame(s) })
}

// The chain's own work around the model, for a day of 400 items, each
// about another thing, with a model that answers at once: what the app
// adds to the time llama-server takes, see Performance in the pull
// request. go test -run '^$' -bench TheChain ./internal/stories
func BenchmarkTheChainAroundTheModel(b *testing.B) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	var items []store.Item
	for i := range 400 {
		items = append(items, item(fmt.Sprintf("i%d", i), fmt.Sprintf("https://s%d.example/%d", i%40, i), fmt.Sprintf("Story %d about thing %d", i, i*7919), ""))
	}
	m := &model{
		judge: func(string) string { return judgement("protocol", 4) },
		picks: func(_ string, stories []string) []string { return stories[:min(8, len(stories))] },
	}
	for b.Loop() {
		b.StopTimer()
		st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
		if err != nil {
			b.Fatal(err)
		}
		brief, err := st.OpenBrief(now)
		if err != nil {
			b.Fatal(err)
		}
		if err := st.UpdateBrief(brief.ID, func(br *store.Brief) error { br.Items = items; return nil }); err != nil {
			b.Fatal(err)
		}
		e := &Editor{Store: st, Model: m.ask, Seed: func() int64 { return 1 }}
		b.StartTimer()
		if _, err := e.Run(context.Background(), nil); err != nil {
			b.Fatal(err)
		}
	}
}

// held is a model that holds its first answer of one kind until the test
// lets it go, so the test can change the brief while the model thinks,
// as a collection or the user's acts do.
func held(m *model, kind string) (ask Model, asked chan struct{}, release chan struct{}) {
	asked, release = make(chan struct{}), make(chan struct{})
	var once sync.Once
	return func(ctx context.Context, a Ask) (string, error) {
		hold := false
		if strings.Contains(a.Schema, kind) {
			once.Do(func() { hold = true })
		}
		if hold {
			asked <- struct{}{}
			<-release
		}
		return m.ask(ctx, a)
	}, asked, release
}

// A judgement of a story that gained an item while the model judged it is
// not written, since it judged what the story was. What the user did
// meanwhile stays as they left it.
func TestAJudgementOfAStoryThatChangedIsNotWritten(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "One", ""), item("b", "https://b.example/2", "Two", ""))
	m := &model{
		judge: func(string) string { return judgement("protocol", 4) },
		picks: func(_ string, stories []string) []string { return stories },
	}
	ask, asked, release := held(m, `"score"`)
	done := make(chan error)
	go func() {
		_, err := (&Editor{Store: st, Model: ask, Seed: func() int64 { return 1 }}).Run(context.Background(), nil)
		done <- err
	}()
	<-asked
	var first, other string
	err := st.UpdateBrief(id, func(b *store.Brief) error {
		first, other = b.Stories[0].ID, b.Stories[1].ID
		b.Items = append(b.Items, item("c", "https://c.example/3", "One more", ""))
		b.Stories[0].Items = append(b.Stories[0].Items, "c")
		b.Stories[1].State, b.Stories[1].Note = store.StateReject, "Not for builders."
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range b.Stories {
		switch s.ID {
		case first:
			if s.Judged != "" || s.Score != 0 {
				t.Errorf("the judgement of what the story was is written: judged %q, score %d", s.Judged, s.Score)
			}
		case other:
			if s.State != store.StateReject || s.Note != "Not for builders." {
				t.Errorf("the user's act is lost: state %q, note %q", s.State, s.Note)
			}
		}
	}
}

// A pool judged again while the simulations ran is not voted on, since
// the simulations picked from another pool. The next run votes.
func TestNoVoteOnAPoolThatChanged(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "One", ""), item("b", "https://b.example/2", "Two", ""))
	m := &model{
		judge: func(string) string { return judgement("protocol", 4) },
		picks: func(_ string, stories []string) []string { return stories },
	}
	ask, asked, release := held(m, `"picks"`)
	done := make(chan error)
	go func() {
		_, err := (&Editor{Store: st, Model: ask, Seed: func() int64 { return 1 }}).Run(context.Background(), nil)
		done <- err
	}()
	<-asked
	err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].Judged, b.Stories[0].Score = "judged again", 5
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if b.Voted != "" {
		t.Errorf("voted on %q, a pool that is no more", b.Voted)
	}
	for _, s := range b.Stories {
		if s.Default != "" {
			t.Errorf("%s has the default %q from a vote on another pool", s.ID, s.Default)
		}
	}
}

// elsewhere is the judge's answer that the story is not about Ethereum,
// with a score high enough that only that keeps it out.
func elsewhere() string {
	b, _ := json.Marshal(map[string]any{"chain": "Solana", "section": "defi", "score": 5})
	return string(b)
}

// A story the judge finds is not about Ethereum is read by no editor,
// fills no place in the brief and waits in Rejected, however high its
// score, as Tim asked on 13 December 2026 of a protocol on Solana. The
// run says how many it found, and a story judged again as Ethereum's
// comes back.
func TestAStoryNotAboutEthereumStaysOutOfTheBrief(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now,
		item("a", "https://a.example/1", "Clients ship the fork", ""),
		item("b", "https://b.example/2", "Lender opens on Solana", ""))
	onEthereum := false
	m := &model{
		judge: func(user string) string {
			if strings.Contains(user, "Lender opens") && !onEthereum {
				return elsewhere()
			}
			return judgement("protocol", 4)
		},
		picks: func(lens string, stories []string) []string {
			for _, s := range stories {
				if strings.Contains(s, "Solana") && !onEthereum {
					t.Errorf("%s read the story not about Ethereum", lens)
				}
			}
			return stories
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Judged != 2 || r.Elsewhere != 1 {
		t.Errorf("judged %d, elsewhere %d, want 2 and 1", r.Judged, r.Elsewhere)
	}
	b, _ := st.Brief(id)
	solana := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.Headline == "Lender opens on Solana" })
	fork := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.Headline == "Clients ship the fork" })
	if solana < 0 || fork < 0 {
		t.Fatalf("stories %+v", b.Stories)
	}
	if s := b.Stories[solana]; !s.Elsewhere || s.Default != store.DefaultLeftOut || s.Votes != 0 || slices.Contains(b.Order, s.ID) {
		t.Errorf("the story on Solana: elsewhere %v, default %q, votes %d, order %v", s.Elsewhere, s.Default, s.Votes, b.Order)
	}
	if s := b.Stories[fork]; s.Elsewhere || s.Default != store.DefaultPicked {
		t.Errorf("the fork: elsewhere %v, default %q, want it picked", s.Elsewhere, s.Default)
	}

	// Judged again, as when an item joins it, and found Ethereum's, it is
	// suggested like any other.
	onEthereum = true
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Items = append(b.Items, item("c", "https://b.example/2/", "", "Now on mainnet too"))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	b, _ = st.Brief(id)
	if s := b.Stories[solana]; s.Elsewhere || len(s.Items) != 2 || s.Default != store.DefaultPicked {
		t.Errorf("judged again as Ethereum's: elsewhere %v, items %v, default %q", s.Elsewhere, s.Items, s.Default)
	}
}

// A story is out only when the judge names the other chain it is about
// and its items name that chain too. Asked yes or no, the model said
// no Ethereum to 94 of 118 stories on Tim's Mac on 13 December 2026, most
// of them Ethereum's own news that never said the word. A chain the
// items never name, Ethereum's test networks and layer 2s, and a word
// put for nothing keep a story in.
func TestOnlyAChainTheItemsNameTakesAStoryOut(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{
		"solana": item("solana", "https://a.example/1", "Lender opens on Solana", ""),
		"proofs": item("proofs", "https://b.example/2", "", "We checked how fast proofs reach the network on Hoodi"),
		"linked": {ID: "linked", URL: "https://c.example/3", Text: "Big day", Linked: []store.Linked{{URL: "https://d.example", Title: "Bitcoin miners vote", Followed: true}}},
		"mixed":  item("mixed", "https://e.example/4", "", "The bridge moves funds from Base to Ethereum mainnet"),
	}
	for _, c := range []struct {
		chain string
		items []string
		out   bool
	}{
		{"Solana", []string{"solana"}, true},
		{"solana", []string{"solana"}, true},
		{"Bitcoin", []string{"linked"}, true},
		{"", []string{"solana"}, false},
		{"Solana", []string{"proofs"}, false},
		{"Hoodi", []string{"proofs"}, false},
		{"Base", []string{"mixed"}, false},
		{"Ethereum mainnet", []string{"mixed"}, false},
		{"None", []string{"proofs"}, false},
		{"Sol", []string{"solana"}, false},
		{"Solana", []string{"missing"}, false},
		{"(", []string{"solana"}, false},
	} {
		if got := Elsewhere(c.chain, store.Story{Items: c.items}, items); got != c.out {
			t.Errorf("chain %q of %v: out %v, want %v", c.chain, c.items, got, c.out)
		}
	}
}
