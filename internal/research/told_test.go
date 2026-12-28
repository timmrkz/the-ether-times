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

// The maker is asked for once, as a run ends, from all the facts it found,
// whether it took every turn or stopped sooner. The core is written once too, by
// the first sorting. Each sorting wrote both, and all but the last were thrown
// away.
func TestWhatTheFileComesToIsWrittenOnce(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ pages, turns int }{{20, maxTurns}, {5, 2}} {
		s, items, read, m := clients(c.pages)
		var sorted []string
		cores := 0
		m.narrow = func(user string) string {
			sorted = append(sorted, user)
			schema := m.schemas["narrow"]
			if strings.Contains(schema, "maker") {
				t.Error("a sorting is asked for the maker")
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
		m.maker = func(user string) string {
			file = user
			return `{"maker":"Client teams"}`
		}
		run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?", "Why this way?", "Who runs it?", "Since when?", "How?", "Where?", "How many?"}}
		res, got, err := run.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if got.Turns != c.turns || len(sorted) != c.turns || cores != 1 || m.asks["maker"] != 1 {
			t.Fatalf("%d turns sorted %d times, wrote the core %d times and the maker %d times, want %d turns, each sorted, and the two written once", got.Turns, len(sorted), cores, m.asks["maker"], c.turns)
		}
		if len(res.Facts) < c.pages/2 {
			t.Fatalf("only %d facts", len(res.Facts))
		}
		for _, f := range res.Facts {
			if !strings.Contains(file, f.Quote) {
				t.Errorf("the maker was asked for without %q", f.Quote)
			}
		}
		if res.Core != "Devnet 3 started on Monday" || res.Maker != "Client teams" {
			t.Errorf("core %q, maker %q", res.Core, res.Maker)
		}
	}
}

// A run that finds nothing new keeps the maker there is and asks for none. An
// answer that does not fit or names nobody keeps it too, and the counts say the
// first.
func TestTheMakerIsAskedForOnlyOverNewFacts(t *testing.T) {
	t.Parallel()
	had := store.Research{Runs: 1, Core: "Devnet 3 started", Maker: "Client teams",
		Facts: []store.Fact{{ID: 1, Quote: "Devnet 3 runs.", Page: "https://a.example/1", Kind: KindNews}}}
	unnamed := had
	unnamed.Maker = ""
	for _, c := range []struct {
		name         string
		found        *store.Research
		links, asked int
		answer, want string
		failed       bool
	}{
		{"nothing new", &had, 0, 0, `{"maker":"New"}`, "Client teams", false},
		{"stopped before", &unnamed, 0, 1, `{"maker":"New"}`, "New", false},
		{"new facts", &had, 2, 1, `{"maker":"New"}`, "New", false},
		{"no fit", &had, 2, tries, `nothing that fits`, "Client teams", true},
		{"nobody named", &had, 2, 1, `{"maker":" "}`, "Client teams", false},
	} {
		s, items, read, m := clients(c.links)
		found := clone(*c.found)
		s.Research = &found
		m.maker = func(string) string { return c.answer }
		res, got, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"}}.Research(t.Context(), s, items)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if res.Maker != c.want || m.asks["maker"] != c.asked || got.MakerFailed != c.failed || len(res.Facts) != 1+c.links {
			t.Errorf("%s: maker %q asked %d times, failed %v, %d facts, want %q, %d, %v and %d", c.name, res.Maker, m.asks["maker"], got.MakerFailed, len(res.Facts), c.want, c.asked, c.failed, 1+c.links)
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

// Whose work the news is, is asked over the facts of the story alone, those of
// other matters marked by each run anew. With no fact of the story left nothing
// is asked, and where the embedding model fails every fact stays.
func TestTheMakerIsAskedForWithoutFactsOfOtherMatters(t *testing.T) {
	t.Parallel()
	had := store.Research{Runs: 1, Core: "Devnet 3 started",
		Facts: []store.Fact{{ID: 1, Quote: "Devnet 3 runs.", Page: "https://a.example/1", Kind: KindNews}, {ID: 2, Quote: "It has nine tasks.", Page: "https://b.example/1", Kind: KindNews}}}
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
		apart        func(context.Context, store.Research) (store.Research, error)
		asked, count int
		other        bool
		failed       bool
	}{
		{"one of another matter", marks(2), 1, 1, false, false},
		{"every fact of another matter", marks(1, 2), 0, 2, false, false},
		{"a model that fails", func(context.Context, store.Research) (store.Research, error) {
			return store.Research{}, errors.New("gone")
		}, 1, 0, true, true},
	} {
		s, items, read, m := clients(0)
		found := clone(had)
		s.Research = &found
		m.maker = func(user string) string {
			if strings.Contains(user, "nine tasks") != c.other || !strings.Contains(user, "Devnet 3 runs.") {
				t.Errorf("%s: the maker is asked for over %q", c.name, user)
			}
			return `{"maker":""}`
		}
		res, got, err := Run{Model: m.ask, Read: read.read, Apart: c.apart}.Research(t.Context(), s, items)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if m.asks["maker"] != c.asked || got.Apart != c.count || got.ApartFailed != c.failed || len(res.Facts) != 2 {
			t.Errorf("%s: asked %d times, %d apart, failed %v, %d facts", c.name, m.asks["maker"], got.Apart, got.ApartFailed, len(res.Facts))
		}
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
