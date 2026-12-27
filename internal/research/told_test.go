package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// clients is a story whose item leads to n pages, each with a fact of its
// own, enough for as many turns as there are.
func clients(n int) (store.Story, []store.Item, pages, *model) {
	s, items := story()
	read := pages{}
	for i := range n {
		link := fmt.Sprintf("https://client%d.example/devnet", i)
		read[link] = Page{Title: "Devnet 3", Text: fmt.Sprintf("Devnet 3 has client number %d on it.", i)}
		items[0].Links = append(items[0].Links, link)
	}
	return s, items, read, &model{plan: noPlan, narrow: keepAll, note: func(user string) string {
		i := strings.Index(user, "Devnet 3 has client number")
		if i < 0 {
			return `{"facts":[],"links":[]}`
		}
		return `{"facts":[{"quote":"` + strings.SplitN(user[i:], ".", 2)[0] + `","answers":[]}],"links":[]}`
	}}
}

// The background, the sides and the maker are written once, as a run ends,
// from all the facts it found, whether it took every turn or stopped
// sooner. The core is written once too, by the first sorting. Each sorting
// wrote them all, and all but the last were thrown away.
func TestWhatTheFileComesToIsWrittenOnce(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ pages, turns int }{{20, maxTurns}, {5, 2}} {
		s, items, read, m := clients(c.pages)
		var sorted []string
		cores := 0
		m.narrow = func(user string) string {
			sorted = append(sorted, user)
			schema := m.schemas["narrow"]
			for _, never := range []string{"background", "sides", "maker"} {
				if strings.Contains(schema, never) {
					t.Errorf("a sorting is asked for the %s", never)
				}
			}
			if strings.Contains(schema, `"core"`) {
				cores++
				return `{"core":"Devnet 3 started on Monday","drop":[],"same":[]}`
			}
			return `{"drop":[],"same":[]}`
		}
		if c.turns == maxTurns {
			// Every question keeps a lead, so the run goes on.
			m.plan = func(string) string {
				return `{"open":[{"question":1,"links":[1,2,3,4]},{"question":2,"links":[1,2,3,4,5,6,7,8]},{"question":3,"links":[5,6,7,8]}]}`
			}
		}
		var file string
		m.tell = func(user string) string {
			file = user
			return `{"background":"A devnet tests a fork.","sides":[],"maker":"Client teams"}`
		}
		run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?", "Why this way?", "Who runs it?", "Since when?", "How?", "Where?", "How many?"}}
		res, got, err := run.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if got.Turns != c.turns || len(sorted) != c.turns || cores != 1 || m.asks["tell"] != 1 {
			t.Fatalf("%d turns sorted %d times, wrote the core %d times and the background %d times, want %d turns, each sorted, and the two written once", got.Turns, len(sorted), cores, m.asks["tell"], c.turns)
		}
		if len(res.Facts) < c.pages/2 {
			t.Fatalf("only %d facts", len(res.Facts))
		}
		for _, f := range res.Facts {
			if !strings.Contains(file, f.Quote) {
				t.Errorf("the background was written without %q", f.Quote)
			}
		}
		if res.Core != "Devnet 3 started on Monday" || res.Background != "A devnet tests a fork." || res.Maker != "Client teams" {
			t.Errorf("core %q, background %q, maker %q", res.Core, res.Background, res.Maker)
		}
	}
}

// A run that finds nothing new keeps the background there is and asks for
// none. One stopped before it was written has it written by the next. An
// answer that does not fit keeps what was found, and the counts say so.
func TestTheBackgroundIsWrittenOnlyFromNewFacts(t *testing.T) {
	t.Parallel()
	had := store.Research{Runs: 1, Core: "Devnet 3 started", Background: "A devnet tests a fork.",
		Facts: []store.Fact{{ID: 1, Quote: "Devnet 3 runs.", Page: "https://a.example/1", Kind: KindNews}}}
	stopped := had
	stopped.Background = ""
	for _, c := range []struct {
		name         string
		found        *store.Research
		links, asked int
		answer, want string
		failed       bool
	}{
		{"nothing new", &had, 0, 0, `{"background":"New.","sides":[],"maker":""}`, "A devnet tests a fork.", false},
		{"stopped before", &stopped, 0, 1, `{"background":"New.","sides":[],"maker":""}`, "New.", false},
		{"new facts", &had, 2, 1, `{"background":"New.","sides":[],"maker":""}`, "New.", false},
		{"no fit", &had, 2, tries, `nothing that fits`, "A devnet tests a fork.", true},
		{"empty", &had, 2, 1, `{"background":" ","sides":[],"maker":""}`, "A devnet tests a fork.", true},
	} {
		s, items, read, m := clients(c.links)
		found := clone(*c.found)
		s.Research = &found
		m.tell = func(string) string { return c.answer }
		res, got, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"}}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		// The history says it only where it could not be written.
		if says := slices.ContainsFunc(res.Ran[len(res.Ran)-1].Steps, func(s store.Step) bool { return s.What == store.StepBackground }); says != c.failed {
			t.Errorf("%s: the history says %+v, want the background in it %v", c.name, res.Ran[len(res.Ran)-1].Steps, c.failed)
		}
		if res.Background != c.want || m.asks["tell"] != c.asked || got.TellFailed != c.failed || len(res.Facts) != 1+c.links {
			t.Errorf("%s: background %q asked %d times, failed %v, %d facts, want %q, %d, %v and %d", c.name, res.Background, m.asks["tell"], got.TellFailed, len(res.Facts), c.want, c.asked, c.failed, 1+c.links)
		}
	}
}

// A run that ends early once its facts moved leaves the background it had,
// for the drafts, and the next run writes it again from what is there now,
// though it finds nothing new. One written before the look for the bridges
// was stopped is kept.
func TestABackgroundOlderThanItsFactsIsWrittenAgain(t *testing.T) {
	t.Parallel()
	const old, fresh = `A devnet tests a fork.`, `New.`
	for _, c := range []struct {
		name string
		// tell answers the ask for the background, and atBridges says the
		// run is stopped only after it.
		tell      func(stop func()) string
		atBridges bool
		after     string
		asked     int
	}{
		{"stopped as it is written", func(stop func()) string { stop(); return "" }, false, old, 1},
		{"it does not fit", func(func()) string { return "nothing that fits" }, false, old, 1},
		{"stopped at the bridges", func(stop func()) string { stop(); return `{"background":"New.","sides":[],"maker":""}` }, true, fresh, 0},
	} {
		s, items, read, m := clients(2)
		s.Research = &store.Research{Runs: 1, Core: "Devnet 3 started", Background: old,
			Facts: []store.Fact{{ID: 1, Quote: "Devnet 3 runs.", Page: "https://a.example/1", Kind: KindNews}}}
		ctx, stop := context.WithCancel(t.Context())
		m.tell = func(string) string { return c.tell(stop) }
		run := Run{Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"}, Model: func(asked context.Context, a stories.Ask) (string, error) {
			// A stop as the background is written loses it, one after
			// that ends the next ask.
			if c.atBridges && asked.Err() != nil {
				return "", asked.Err()
			}
			text, err := m.ask(asked, a)
			if !c.atBridges && asked.Err() != nil {
				return "", asked.Err()
			}
			return text, err
		}}
		res, _, err := run.Research(ctx, s, items)
		if len(res.Facts) != 3 || res.Background != c.after || res.Untold != (c.asked > 0) {
			t.Errorf("%s: %d facts, background %q, untold %v, %v, want 3, %q and %v", c.name, len(res.Facts), res.Background, res.Untold, err, c.after, c.asked > 0)
		}
		s.Research = &res
		again := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[]}` },
			tell: func(string) string { return `{"background":"New.","sides":[],"maker":""}` }}
		res, _, err = Run{Model: again.ask, Read: pages{}.read, Questions: run.Questions}.Research(t.Context(), s, items)
		if err != nil || res.Background != fresh || res.Untold || again.asks["tell"] != c.asked {
			t.Errorf("%s: the next run has background %q, untold %v, written %d times, %v, want %q written %d times", c.name, res.Background, res.Untold, again.asks["tell"], err, fresh, c.asked)
		}
	}
}

// The plan is asked only for what is used: each open question once, with the
// facts that answer it or where to look, never one answered before, and
// as many questions of the story's own as it has room for, none once
// ownOpen are open.
func TestThePlanIsAskedOnlyForWhatIsUsed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		own, room int
		ids       []any
	}{{0, 3, []any{1.0}}, {2, 1, []any{1.0, 3.0, 4.0}}, {3, 0, []any{1.0, 3.0, 4.0, 5.0}}} {
		res := &store.Research{Questions: []store.Question{{ID: 1, Text: "What exactly happened?", State: store.QuestionOpen}, {ID: 2, Text: "Compared to what?", State: store.QuestionAnswered}}}
		for i := range c.own {
			res.Questions = append(res.Questions, store.Question{ID: 3 + i, Text: fmt.Sprintf("Who runs client %d?", i), Own: true, State: store.QuestionOpen})
		}
		m := &model{plan: noPlan}
		var system string
		answer := func(ctx context.Context, a stories.Ask) (string, error) {
			system = a.System
			return m.ask(ctx, a)
		}
		if _, err := (Run{Model: answer}).ask(t.Context(), &state{res: res}); err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties struct {
				Open struct {
					MaxItems int
					Items    struct {
						Properties struct{ Question struct{ Enum []any } }
					}
				}
				Own *struct{ MaxItems int }
			}
		}
		if err := json.Unmarshal([]byte(m.schemas["ask"]), &schema); err != nil {
			t.Fatal(err)
		}
		if asks := fmt.Sprintf("up to %d new questions", c.room); strings.Contains(system, asks) != (c.room > 0) || strings.Contains(system, "new questions") != (c.room > 0) {
			t.Errorf("with %d of its own open the plan is told %q", c.own, system)
		}
		p := schema.Properties
		if got := p.Open.Items.Properties.Question.Enum; !slices.Equal(got, c.ids) || p.Open.MaxItems != len(c.ids) {
			t.Errorf("with %d of its own the plan goes through %v, at most %d, want %v once each", c.own, got, p.Open.MaxItems, c.ids)
		}
		if room := 0; p.Own != nil {
			if room = p.Own.MaxItems; room != c.room {
				t.Errorf("with %d of its own open the plan may raise %d, want %d", c.own, room, c.room)
			}
		} else if c.room != 0 {
			t.Errorf("with %d of its own open the plan may raise none, want %d", c.own, c.room)
		}
	}
}

// What a run comes to is told from the facts of the story alone, and not from
// what was told before from all of them. A file from before the app looked is
// told again though the run finds nothing new, and one already marked is not.
// With no fact of the story left nothing is told, and where the embedding model
// fails every fact stays.
func TestTheBackgroundIsToldWithoutFactsOfOtherMatters(t *testing.T) {
	t.Parallel()
	const old, fresh = "A framework measures agents.", "A devnet tests a fork."
	had := store.Research{Runs: 1, Core: "Devnet 3 started", Background: old, Sides: []store.Side{{Who: "The framework", Says: "It helps.", Facts: []int{2}}},
		Facts: []store.Fact{{ID: 1, Quote: "Devnet 3 runs.", Page: "https://a.example/1", Kind: KindNews}, {ID: 2, Quote: "It has nine tasks.", Page: "https://b.example/1", Kind: KindNews}}}
	known := clone(had)
	known.Facts[1].Apart, known.Background, known.Sides = true, fresh, nil
	marks := func(apart ...int) func(context.Context, store.Research) (store.Research, error) {
		return func(_ context.Context, found store.Research) (store.Research, error) {
			found = clone(found)
			for i, f := range found.Facts {
				found.Facts[i].Apart = slices.Contains(apart, f.ID)
			}
			return found, nil
		}
	}
	for _, c := range []struct {
		name         string
		found        store.Research
		apart        func(context.Context, store.Research) (store.Research, error)
		asked, count int
		want         string
		failed       bool
	}{
		{"a file never looked at", had, marks(2), 1, 1, fresh, false},
		{"a file marked before", known, marks(2), 0, 1, fresh, false},
		{"every fact of another matter", had, marks(1, 2), 0, 2, "", false},
		{"a model that fails", had, func(context.Context, store.Research) (store.Research, error) {
			return store.Research{}, errors.New("gone")
		}, 0, 0, old, true},
	} {
		s, items, read, m := clients(0)
		s.Research = &c.found
		m.tell = func(user string) string {
			if strings.Contains(user, "nine tasks") || strings.Contains(user, "framework") || !strings.Contains(user, "Devnet 3 runs.") {
				t.Errorf("%s: the background is told from %q", c.name, user)
			}
			return `{"background":"` + fresh + `","sides":[],"maker":""}`
		}
		res, got, err := Run{Model: m.ask, Read: read.read, Apart: c.apart}.Research(t.Context(), s, items)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if m.asks["tell"] != c.asked || got.Apart != c.count || got.ApartFailed != c.failed || res.Background != c.want || len(res.Facts) != 2 || res.ToTell() {
			t.Errorf("%s: asked %d times, %d apart, failed %v, background %q, %d facts, to tell %v", c.name, m.asks["tell"], got.Apart, got.ApartFailed, res.Background, len(res.Facts), res.ToTell())
		}
	}
}

// Why the story happened is its own, whatever its page is about. Once new facts
// have the reason looked for again and it does not hold, the background is told
// again without it.
func TestTheBackgroundIsToldAgainOnceTheReasonIsGone(t *testing.T) {
	t.Parallel()
	s, items, read, m := clients(2)
	s.Research = &store.Research{Runs: 1, Core: "Devnet 3 started", Background: "Old.", Bridges: []store.Bridge{{Reason: true, Fact: 2, Words: "It has 77 tasks.", Page: "https://b.example/1"}},
		Facts: []store.Fact{{ID: 1, Quote: "Devnet 3 runs.", Page: "https://a.example/1", Kind: KindNews}, {ID: 2, Quote: "It has nine tasks.", Page: "https://b.example/1", Kind: KindNews}}}
	var told []bool
	m.tell = func(user string) string {
		told = append(told, strings.Contains(user, "nine tasks"))
		return `{"background":"New.","sides":[],"maker":""}`
	}
	res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"}, Apart: func(_ context.Context, found store.Research) (store.Research, error) {
		found = clone(found)
		for i, f := range found.Facts {
			found.Facts[i].Apart = f.ID == 2
		}
		return found, nil
	}}.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bridges) != 0 || !slices.Equal(told, []bool{true, false}) || res.Background != "New." || res.ToTell() {
		t.Errorf("with bridges %v the background was told with the far page %v and is %q", res.Bridges, told, res.Background)
	}
}

// A question of the note whose every answer is left out is not found, so the
// next run looks for it again. One with an answer that stays is as it was.
func TestAQuestionAnsweredByAnotherMatterIsLookedForAgain(t *testing.T) {
	t.Parallel()
	res := store.Research{
		Facts: []store.Fact{{ID: 1, Quote: "Devnet 3 runs.", Page: "https://a.example/1"}, {ID: 2, Quote: "It has nine tasks.", Page: "https://b.example/1", Apart: true}},
		Questions: []store.Question{
			{ID: 1, Text: "Does it run?", Note: true, State: store.QuestionAnswered, Answer: []int{1, 2}},
			{ID: 2, Text: "How many tasks?", Note: true, State: store.QuestionAnswered, Answer: []int{2}},
		},
	}
	st := &state{res: &res}
	st.unanswered()
	if a, b := res.Questions[0].State, res.Questions[1].State; a != store.QuestionAnswered || b != store.QuestionUnfound {
		t.Errorf("the questions are %s and %s", a, b)
	}
}
