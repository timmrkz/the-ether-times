package stories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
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
// headline line.
type model struct {
	mu    sync.Mutex
	judge func(user string) string
	// drafts answers a drafting, n drafts of one wording when nil.
	drafts func(a Ask) string
	// backed answers the check of a round against its sources, every
	// draft backed when nil.
	backed func(a Ask) string
	// news answers which line says the news, the first when nil.
	news  func(a Ask) string
	asked map[string]int
}

func (m *model) ask(ctx context.Context, a Ask) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// The app's log tells of every ask by its name and says whether its
	// answer fitted, so one without either stops every test here.
	if a.Name == "" || a.Try == 0 || a.Fits == nil {
		panic("an ask the log could not tell of: " + a.System)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asked == nil {
		m.asked = map[string]int{}
	}
	switch {
	case looks(a):
		m.asked["backed"]++
		if m.backed != nil {
			return m.backed(a), nil
		}
		return ruled(a, nil), nil
	case strings.Contains(a.Schema, `"drafts"`):
		m.asked["draft"]++
		if m.drafts != nil {
			return m.drafts(a), nil
		}
		return draftsOf(4, "Clients ship", aBlurb), nil
	case picksNews(a) || a.Name == "the answer on a page":
		m.asked["news"]++
		if m.news != nil {
			return m.news(a), nil
		}
		return `{"news":1}`, nil
	case strings.Contains(a.Schema, `"opening"`):
		m.asked["opening"]++
		return `{}`, nil
	default:
		m.asked["judge"]++
		return m.judge(a.System + "\n\n" + a.User), nil
	}
}

func judgement(section string, score int) string {
	b, _ := json.Marshal(map[string]any{"chain": "", "section": section, "score": score})
	return string(b)
}

// A run judges every story and leaves the brief to Tim: nothing is in
// it until he takes a story in, since the simulations went, as he chose
// on 15 December 2026. A second run with nothing new asks nothing.
func TestARunJudgesEveryStoryAndLeavesTheBriefToTim(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now,
		item("a", "https://a.example/1", "Always", ""),
		item("b", "https://b.example/2", "Filler", ""))
	m := &model{judge: func(user string) string {
		if strings.Contains(user, "Filler") {
			return judgement("defi", 1)
		}
		return judgement("protocol", 4)
	}}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Judged != 2 || r.Drafted != 0 || m.asked["draft"] != 0 {
		t.Errorf("result %+v, asked %v, want both judged and nothing drafted", r, m.asked)
	}
	b, _ := st.Brief(id)
	if len(b.Order) != 0 {
		t.Errorf("order %v, want an empty brief", b.Order)
	}
	for _, s := range b.Stories {
		if s.State != "" {
			t.Errorf("%s: state %q, want none", s.Headline, s.State)
		}
	}
	before := m.asked["judge"]
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if after := m.asked["judge"]; after != before {
		t.Errorf("a run with nothing new asked the model %d more times", after-before)
	}
}

// A model that answers two asks at once judges two stories at once, and
// what comes of it is what one after the other gives, whichever answer
// comes first.
func TestTwoStoriesJudgedAtOnceGiveWhatOneAfterTheOtherDoes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	judge := func(user string) string {
		for i, name := range []string{"One", "Two", "Three", "Four"} {
			if strings.Contains(user, name+" of them") {
				return judgement("protocol", i+1)
			}
		}
		return judgement("protocol", 0)
	}
	run := func(slots int, ask Model) ([]store.Story, []Progress) {
		st := openStore(t, now)
		id := withItems(t, st, now, item("a", "https://a.example/1", "One of them", ""), item("b", "https://b.example/2", "Two of them", ""),
			item("c", "https://c.example/3", "Three of them", ""), item("d", "https://d.example/4", "Four of them", ""))
		var told []Progress
		e := &Editor{Store: st, Model: ask, Slots: func() int { return slots }}
		if r, err := e.Run(context.Background(), func(p Progress) { told = append(told, p) }); err != nil || r.Judged != 4 {
			t.Fatalf("%d at once: result %+v, %v, want four judged", slots, r, err)
		}
		b, err := st.Brief(id)
		if err != nil {
			t.Fatal(err)
		}
		return b.Stories, told
	}
	m := &model{judge: judge}
	alone, toldAlone := run(1, m.ask)
	// The first ask of each two waits for the second one's answer, which
	// never comes when only one is asked at a time.
	var mu sync.Mutex
	asks, second := 0, make(chan struct{})
	both, toldBoth := run(2, func(ctx context.Context, a Ask) (string, error) {
		mu.Lock()
		first, beside := asks%2 == 0, second
		if asks++; !first {
			second = make(chan struct{})
		}
		mu.Unlock()
		if first {
			<-beside
		}
		answer, err := m.ask(ctx, a)
		if !first {
			close(beside)
		}
		return answer, err
	})
	if !reflect.DeepEqual(both, alone) || !reflect.DeepEqual(toldBoth, toldAlone) {
		t.Errorf("two at once gave %+v and told %+v, want %+v and %+v", both, toldBoth, alone, toldAlone)
	}
	for _, s := range both {
		if s.Judged == "" || s.Score == 0 {
			t.Errorf("%s is judged %q with %d", s.Headline, s.Judged, s.Score)
		}
	}
}

// The brief keeps the order Tim gave it, and a story newly in it goes
// on top, the judge's best first, as Tim asked on 17 December 2026.
func TestOrderKeepsTimsPlaceAndAddsTheBetterFirst(t *testing.T) {
	t.Parallel()
	b := store.Brief{Order: []string{"kept", "gone"}, Stories: []store.Story{
		{ID: "low", Score: 3, State: store.StateBrief},
		{ID: "kept", Score: 2, State: store.StateAccept},
		{ID: "gone", Score: 5, State: store.StateReject},
		{ID: "high", Score: 5, State: store.StateBrief},
		{ID: "out", Score: 5},
	}}
	Order(&b)
	if want := []string{"high", "low", "kept"}; !slices.Equal(b.Order, want) {
		t.Errorf("order %v, want %v", b.Order, want)
	}
}

// News a recent brief ran is a story like any other: nothing marks it a
// repeat, the judge is told what ran only as one of Tim's own decisions,
// and the editors read it, as Tim had it on 14 December 2026, since every
// repeat mark he looked at was wrong. A story sharing its very link with yesterday's brief waits
// in Rejected by its score like any other, and Tim rejects it on Today
// if it is old news.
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
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(judged) != 1 {
		t.Fatalf("judged %d times, want once", len(judged))
	}
	// As one of Tim's own decisions and nowhere else, see Decisions.
	if strings.Count(judged[0], "Devnet goes live") != 1 || !strings.Contains(judged[0], "- accepted: Devnet goes live\n") {
		t.Errorf("the judge was told what a recent brief ran as more than an example:\n%s", judged[0])
	}
	b, _ := st.Brief(id)
	if len(b.Stories) != 1 || b.Stories[0].Score != 4 || !Proposed(b.Stories[0]) {
		t.Errorf("stories %+v, want the story judged like any other", b.Stories)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(judged) != 1 {
		t.Errorf("a second run judged the story again")
	}
}

// The judge is told which stories of yesterday's brief Tim took in before
// those the app did, by the decision log, issue 609, and that one the app
// took in and he bookmarked after is his: the log has no line of that.
func TestTheJudgeKnowsWhoTookAStoryIn(t *testing.T) {
	t.Parallel()
	yesterday := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	st := openStore(t, yesterday)
	old, err := st.OpenBrief(yesterday)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(old.ID, func(b *store.Brief) error {
		b.Stories = []store.Story{
			{ID: "app", State: store.StateBrief, Headline: "The app's pick"},
			{ID: "tim", State: store.StateBrief, Headline: "Tim's pick"},
			{ID: "marked", State: store.StateBrief, Headline: "Marked after", Items: []string{"post"}},
		}
		post := item("post", "https://x.example/post", "Marked after", "")
		post.ByBookmark = true
		b.Items = append(b.Items, post)
		b.Order, b.SendAt, b.Step = []string{"app", "tim", "marked"}, yesterday, store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for story, act := range map[string]string{"app": store.ActAutoTakeIn, "marked": store.ActAutoTakeIn, "tim": store.ActTakeIn} {
		if _, err := st.Decisions().Append(store.Decision{Act: act, Brief: old.ID, Story: story}); err != nil {
			t.Fatal(err)
		}
	}
	withItems(t, st, yesterday.Add(24*time.Hour), item("a", "https://a.example/1", "One", ""))
	said := ""
	m := &model{judge: func(user string) string {
		said = user
		return judgement("protocol", 4)
	}}
	if _, err := (&Editor{Store: st, Model: m.ask}).Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(said, "- accepted: Tim's pick\n- accepted: Marked after\n- accepted: The app's pick\n") {
		t.Errorf("the judge was told:\n%s", said)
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
// marks: the judge and drafting each story until its turn is over, and
// grouping none, since the stories come out of it. Drafting drafts what
// Tim took in.
func TestEachStageNamesTheStoriesItStillWorksOn(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "One", ""), item("b", "https://b.example/2", "Two", ""))
	m := &model{judge: func(string) string { return judgement("protocol", 4) }}
	var told []Progress
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(context.Background(), func(p Progress) { told = append(told, p) })
	if err != nil || r.Judged != 2 {
		t.Fatalf("result %+v, err %v, want both stories judged", r, err)
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		for i := range b.Stories {
			b.Stories[i].State = store.StateBrief
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if r, err = e.Run(context.Background(), func(p Progress) { told = append(told, p) }); err != nil || r.Drafted != 2 {
		t.Fatalf("result %+v, err %v, want both stories drafted", r, err)
	}
	// How many stories each tell names, stage by stage.
	named := map[string][]int{}
	for _, p := range told {
		named[p.Stage] = append(named[p.Stage], len(p.Stories))
	}
	want := map[string][]int{
		StageGroup: {0, 0},
		StageJudge: {2, 1, 0},
		StageDraft: {2, 1, 0},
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
	}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(ctx, nil)
	if err != nil || !r.Stopped {
		t.Fatalf("result %+v, err %v", r, err)
	}
	r, err = e.Run(context.Background(), nil)
	if err != nil || r.Stopped || r.Judged != 1 {
		t.Errorf("result %+v, err %v, want the one story left judged", r, err)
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

// The judge is not asked why: its line showed nowhere and decided
// nothing, and Tim had the model's judgements taken off the story's pane
// on 14 December 2026, with the asks for them.
func TestTheJudgeIsNotAskedWhy(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	s := store.Story{ID: "a", Items: []string{"i"}, Headline: "Fork date set"}
	items := map[string]store.Item{"i": {ID: "i", Title: "Fork date set", At: now}}
	ask := JudgeAsk(s, "The brief.", "", nil, now, items, nil)
	if strings.Contains(ask.Schema, `"why"`) || strings.Contains(strings.ToLower(ask.System), "why") {
		t.Errorf("the judge is still asked why:\n%s\n%s", ask.System, ask.Schema)
	}
	if _, err := ParseJudgement(`{"chain":"","section":"protocol","score":3,"why":"It matters."}`); err == nil {
		t.Error("a judgement with a why fits, though the schema no longer has one")
	}
}

// The subjects Tim asked the briefs to follow closely reach the judge
// while he has not written an editorial brief of his own: the judge
// knows of a subject only what the brief says, and the Ethereum Economic
// Zone's audit of 16 December 2026 was judged a line worth, 3 of 5.
func TestTheJudgeKnowsTheSubjectsTimFollows(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	s := store.Story{ID: "a", Items: []string{"i"}, Headline: "EEZ core contracts audited"}
	items := map[string]store.Item{"i": {ID: "i", Title: "EEZ core contracts audited", At: now}}
	ask := JudgeAsk(s, (&store.Data{}).Text(store.EditorialBrief), "", nil, now, items, nil)
	for _, subject := range []string{"Ethereum Economic Zone", "prop AMMs"} {
		if !strings.Contains(ask.System, subject) {
			t.Errorf("the judge is not told to follow %s:\n%s", subject, ask.System)
		}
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
	f.Add(`{"chain":"","subject":"tokenized","section":"defi","score":4}`)
	f.Fuzz(func(t *testing.T, s string) {
		j, err := ParseJudgement(s)
		if err == nil && (SectionName(j.Section) == "" || j.Score < 1 || j.Score > 5 || strings.ContainsAny(j.Chain, "\n\r") || (j.Subject != "" && subjectName(j.Subject) == "")) {
			t.Errorf("a judgement that does not fit: %+v", j)
		}
	})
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
	m := &model{judge: func(string) string { return judgement("protocol", 4) }}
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
		e := &Editor{Store: st, Model: m.ask}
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
	m := &model{judge: func(string) string { return judgement("protocol", 4) }}
	ask, asked, release := held(m, `"score"`)
	done := make(chan error)
	go func() {
		_, err := (&Editor{Store: st, Model: ask}).Run(context.Background(), nil)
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

// elsewhere is the judge's answer that the story is not about Ethereum,
// with a score high enough that only that keeps it out.
func elsewhere() string {
	b, _ := json.Marshal(map[string]any{"chain": "Solana", "section": "defi", "score": 5})
	return string(b)
}

// A story the judge finds is not about Ethereum is not proposed and
// a wire's is not shown on Today, however high its score, as Tim asked on
// 13 and 21 December 2026 of a protocol on Solana. The
// run says how many it found, and a story judged again as Ethereum's
// comes back.
func TestAStoryNotAboutEthereumStaysOutOfTheBrief(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	wired(t, st)
	id := withItems(t, st, now,
		item("a", "https://a.example/1", "Clients ship the fork", ""),
		onWire(item("b", "https://b.example/2", "Lender opens on Solana", "")))
	onEthereum := false
	m := &model{
		judge: func(user string) string {
			if strings.Contains(user, "Lender opens") && !onEthereum {
				return elsewhere()
			}
			return judgement("protocol", 4)
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Judged != 2 || r.Elsewhere != 1 || r.Unlisted != 1 {
		t.Errorf("judged %d, elsewhere %d, unlisted %d, want 2, 1 and 1", r.Judged, r.Elsewhere, r.Unlisted)
	}
	b, _ := st.Brief(id)
	solana := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.Headline == "Lender opens on Solana" })
	fork := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.Headline == "Clients ship the fork" })
	if solana < 0 || fork < 0 {
		t.Fatalf("stories %+v", b.Stories)
	}
	if s := b.Stories[solana]; !s.Elsewhere || !s.Unlisted || Proposed(s) {
		t.Errorf("the story on Solana: elsewhere %v, unlisted %v, proposed %v", s.Elsewhere, s.Unlisted, Proposed(s))
	}
	if s := b.Stories[fork]; s.Elsewhere || s.Unlisted || !Proposed(s) {
		t.Errorf("the fork: elsewhere %v, want it proposed", s.Elsewhere)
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
	if s := b.Stories[solana]; s.Elsewhere || s.Unlisted || len(s.Items) != 2 || !Proposed(s) {
		t.Errorf("judged again as Ethereum's: elsewhere %v, unlisted %v, items %v", s.Elsewhere, s.Unlisted, s.Items)
	}
}

// A story is out only when the judge names the other chain it is about
// and its items name that chain too, by its name or its ticker. Asked yes or no, the model said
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
		"ticker": item("ticker", "https://f.example/5", "Treasury firm adds 4,950 SOL", ""),
		"tons":   item("tons", "https://g.example/6", "Whales buy a ton of memecoins", ""),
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
		{"Sola", []string{"solana"}, false},
		{"SOL", []string{"solana"}, true},
		{"Solana", []string{"ticker"}, true},
		{"TON", []string{"tons"}, false},
		{"Solana", []string{"missing"}, false},
		{"(", []string{"solana"}, false},
	} {
		if got := Elsewhere(c.chain, "", store.Story{Items: c.items}, items); got != c.out {
			t.Errorf("chain %q of %v: out %v, want %v", c.chain, c.items, got, c.out)
		}
	}
}

// A hack a title or DefiLlama puts on Ethereum is Ethereum's news whatever
// chain its money went to, and so is other news whose titles name
// Ethereum and never the chain the judge named. A title that names
// Ethereum beside that chain, as a comparison does, keeps no story in.
func TestAHackOnEthereumIsNeverAnotherChains(t *testing.T) {
	t.Parallel()
	listed := item("listed", "https://a.example/4", "Doge.gay Bridge hacked: $4,900,000 lost on Ethereum and BSC and Dogecoin", "")
	listed.Kind = "event"
	items := map[string]store.Item{
		"gala":   item("gala", "https://a.example/1", "Gala bridge drained of 20 tokens in single Ethereum block", ""),
		"minted": item("minted", "https://a.example/2", "Hacker mints 3.5 billion GALA on its Ethereum bridge", "The attacker sent the tokens to Solana."),
		"forged": item("forged", "https://a.example/3", "Attacker exploits a bridge to mint DOGE on Ethereum and BNB Chain", ""),
		"listed": listed,
		"solana": item("solana", "https://a.example/5", "Attacker drains a lender's pool on Solana", "Funds were bridged to Ethereum."),
		"stake":  item("stake", "https://a.example/6", "BitMine raises $250 million for its Ethereum treasury", "It once held bitcoin."),
		"earned": item("earned", "https://a.example/7", "Hyperliquid out-earned Ethereum in November", ""),
		"moved":  item("moved", "https://a.example/8", "What the attacker did next", "The funds went to Solana."),
	}
	for _, c := range []struct {
		chain string
		items []string
		out   bool
	}{
		{"Solana", []string{"minted", "gala", "moved"}, false},
		{"BNB", []string{"forged"}, false},
		{"Dogecoin", []string{"listed"}, false},
		{"Solana", []string{"solana"}, true},
		{"Bitcoin", []string{"stake"}, false},
		{"Hyperliquid", []string{"earned"}, true},
	} {
		if got := Elsewhere(c.chain, "", store.Story{Items: c.items}, items); got != c.out {
			t.Errorf("chain %q of %v: out %v, want %v", c.chain, c.items, got, c.out)
		}
	}
}

// Of the stories the judge took out, Today does not show one from wires
// alone that names the other chain in a title and hardly speaks of
// Ethereum. It still shows one about the industry, whose titles name no
// chain, one that names
// Ethereum in a title, or more than once and at least half as often as
// the other chain, since the judge is wrong about some of them, and
// every one on a source that is no wire. An everyday word a layer 2 is
// called by names nothing. A chain is named by its ticker too, which is
// all some headlines hold.
func TestAStoryThatSpeaksOfEthereumIsStillListed(t *testing.T) {
	t.Parallel()
	const wire, forum = 1, 2
	told := func(source int64, title, text string) store.Item {
		return store.Item{Source: source, Title: title, Text: text}
	}
	linked := told(wire, "Bitcoin", "Big day")
	linked.Linked = []store.Linked{{URL: "https://d.example", Title: "Bridge on Arbitrum", Text: "Bitcoin left the layer 2 at noon", Followed: true}}
	for name, c := range map[string]struct {
		chain    string
		items    []store.Item
		unlisted bool
	}{
		"Ethereum in a title":         {"Dogecoin", []store.Item{told(wire, "3 billion DOGE minted on Ethereum", "")}, false},
		"a layer 2 in a title":        {"Neon", []store.Item{told(wire, "Neon moves to Base", "")}, false},
		"half as often":               {"Bitcoin", []store.Item{told(wire, "Bitcoin, Bitcoin", "Bitcoin and Bitcoin. ETH on Ethereum")}, false},
		"less than half as often":     {"Bitcoin", []store.Item{told(wire, "Bitcoin, Bitcoin", "Bitcoin, Bitcoin and Bitcoin. ETH on Ethereum")}, true},
		"on a page it links to":       {"Bitcoin", []store.Item{linked}, false},
		"in passing":                  {"Monad", []store.Item{told(wire, "Monad unlocks 170 million MON", "Ethereum saw none this week")}, true},
		"in passing in two items":     {"Monad", []store.Item{told(wire, "Monad", "Not on Ethereum"), told(wire, "", "Ethereum saw none")}, false},
		"everyday words":              {"Aptos", []store.Item{told(wire, "Aptos founder speaks", "Scroll down for the base case, with optimism")}, true},
		"no chain in a title":         {"Bitcoin", []store.Item{told(wire, "Tokenized stocks nearly catch tokenized gold", "Bitcoin fell")}, false},
		"the chain in one title":      {"Bitcoin", []store.Item{told(wire, "Fees fall", ""), told(wire, "Bitcoin fees fall", "")}, true},
		"never named, on a forum":     {"Bitcoin", []store.Item{told(forum, "Bitcoin fees fall", "")}, false},
		"only its ticker in a title":  {"Solana", []store.Item{told(wire, "540,000 SOL worth $30.9M moved to four crypto exchanges", "")}, true},
		"its ticker with a dollar":    {"Solana", []store.Item{told(wire, "Whale sells $SOL", "")}, true},
		"the judge says the ticker":   {"SOL", []store.Item{told(wire, "Solana fees fall", "")}, true},
		"another name of it":          {"BNB Chain", []store.Item{told(wire, "BNB Smart Chain ships a hard fork", "")}, true},
		"a ticker as a word":          {"Near Protocol", []store.Item{told(wire, "Outflows near a record", "a ton of them")}, false},
		"a ticker beside ETH":         {"Solana", []store.Item{told(wire, "ETH and SOL funds lose money", "SOL, SOL and SOL")}, false},
		"a ticker inside another":     {"Bitcoin", []store.Item{told(wire, "WBTC supply grows", "")}, false},
		"a company named as a chain":  {"XRP Ledger", []store.Item{told(wire, "Moody's rates Ripple's stablecoin", "")}, false},
		"a forum's item beside wires": {"Bitcoin", []store.Item{told(wire, "Bitcoin fees fall", ""), told(forum, "Bitcoin fees", "")}, false},
	} {
		s := store.Story{Items: []string{"missing"}}
		items := map[string]store.Item{}
		for i, it := range c.items {
			id := fmt.Sprint(i)
			items[id] = it
			s.Items = append(s.Items, id)
		}
		if got := Unlisted(c.chain, s, items, map[int64]bool{wire: true}); got != c.unlisted {
			t.Errorf("%s: unlisted %v, want %v", name, got, c.unlisted)
		}
	}
}

// A story judged again, as when an item joins it, is never gone from
// Today when it was there before: one that was Ethereum's until now, and
// one Tim wrote a note on.
func TestAStoryOnceShownIsNeverGoneFromToday(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	wired(t, st)
	id := withItems(t, st, now,
		onWire(item("shown", "https://b.example/1", "Lender opens on Solana", "")),
		onWire(item("noted", "https://b.example/2", "Exchange closes on Solana", "")),
		onWire(item("new", "https://b.example/3", "Wallet comes to Solana", "")))
	e := &Editor{Store: st, Model: (&model{judge: func(string) string { return elsewhere() }}).ask}
	if _, err := e.group(context.Background(), id, &Result{}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		for i := range b.Stories {
			switch b.Stories[i].Items[0] {
			case "shown":
				b.Stories[i].Judged = "judged before another item joined"
			case "noted":
				b.Stories[i].Note = "Is this ours?"
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	for _, s := range b.Stories {
		if want := s.Items[0] == "new"; !s.Elsewhere || s.Unlisted != want {
			t.Errorf("%s: elsewhere %v, unlisted %v, want true and %v", s.Headline, s.Elsewhere, s.Unlisted, want)
		}
	}
	if len(b.Stories) != 3 || r.Unlisted != 1 {
		t.Errorf("%d stories, %d counted as unlisted, want 3 and 1", len(b.Stories), r.Unlisted)
	}
}

// wired gives st one source, a wire, whose items onWire marks.
func wired(t *testing.T, st *store.Store) {
	t.Helper()
	if err := st.Update(func(d *store.Data) error {
		d.Sources = []*store.Source{{ID: 1, Kind: store.KindFeed, Address: "https://wire.example/feed", State: store.Wire}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// onWire is it as wired's source gave it.
func onWire(it store.Item) store.Item {
	it.Source = 1
	return it
}

// runTaking runs e as a collection does, takes the story headed Picked
// into the brief as Tim does on Today, and runs e again, which drafts
// it. It returns the second run.
func runTaking(ctx context.Context, e *Editor) (Result, error) {
	if _, err := e.Run(ctx, nil); err != nil {
		return Result{}, err
	}
	id, err := Current(e.Store)
	if err != nil {
		return Result{}, err
	}
	if err := e.Store.UpdateBrief(id, func(b *store.Brief) error {
		for i := range b.Stories {
			if s := &b.Stories[i]; s.Headline == "Picked" && s.State == "" {
				s.State = store.StateBrief
			}
		}
		Order(b)
		return nil
	}); err != nil {
		return Result{}, err
	}
	return e.Run(ctx, nil)
}

// What Tim calls a source on Sources is his own: the model reads the
// address, as it did before a source could be named.
func TestTheModelReadsASourceByItsAddress(t *testing.T) {
	st := openStore(t, time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC))
	if err := st.Update(func(d *store.Data) error {
		d.Sources = []*store.Source{{ID: 7, Name: "My junk pile", Address: "https://blog.example.org"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := (&Editor{Store: st}).sourceNames()[7].Name; got != "https://blog.example.org" {
		t.Errorf("the model reads %q", got)
	}
}
