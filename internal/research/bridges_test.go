package research

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// dataServiceStory is a story whose facts a reader cannot tell belong
// together: a company turns to AI, and customers of a service of its own
// move to another. What lies between is that it closes that service.
func dataServiceStory() (store.Story, []store.Item, pages) {
	it := store.Item{ID: "a", URL: "https://news.example/plan", Title: "Eigen Labs puts its work into AI", Text: "Eigen Labs puts its work into AI and burns 60 million EIGEN."}
	return store.Story{ID: "s", Items: []string{"a"}, Headline: "Eigen Labs puts its work into AI"}, []store.Item{it}, pages{
		it.URL: {Title: "The plan", Text: it.Text + "\nEigen Labs closes EigenDA, its data service.\nSix customers move to EspressoDA."},
	}
}

// eigenNotes notes each sentence of the page as a fact, 1 to 3 in order.
func eigenNotes(string) string {
	return `{"facts":[{"quote":"Eigen Labs puts its work into AI and burns 60 million EIGEN.","answers":[]},{"quote":"Eigen Labs closes EigenDA, its data service.","answers":[]},{"quote":"Six customers move to EspressoDA.","answers":[]}],"links":[],"note":"a plan"}`
}

func bridgesOf(says ...string) func(string) string {
	var list []string
	for _, s := range says {
		list = append(list, fmt.Sprintf(`{"fact":3,"tells":"six customers move","thing":"EigenDA","is":"a data service","news":"closed","says":%q}`, s))
	}
	return func(string) string { return `{"bridges":[` + strings.Join(list, ",") + `]}` }
}

const eigenBridge = "Eigen Labs turns to AI and closes EigenDA, its data service, so six customers move to EspressoDA."

// What lies between the facts is kept with the story, for its drafts, and
// the history of the run says it, with the page of the fact. The user missed
// EigenDA in every draft on 25 December 2026: "EigenDA is the bridge between
// customers leaving and eigenlayer leaning into AI".
func TestResearchKeepsWhatJoinsTheFacts(t *testing.T) {
	t.Parallel()
	s, items, read := dataServiceStory()
	var asked string
	m := &model{note: eigenNotes, narrow: keepAll, plan: noPlan, bridges: func(user string) string {
		asked = user
		return bridgesOf(eigenBridge)(user)
	}}
	res, c, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.Bridge{{Words: eigenBridge, Page: items[0].URL}}; !slices.Equal(res.Bridges, want) || c.Bridges != 1 {
		t.Errorf("bridges %+v, %d counted, want %+v", res.Bridges, c.Bridges, want)
	}
	if !strings.Contains(asked, "3. Six customers move to EspressoDA.\n") {
		t.Errorf("the ask does not list the facts by their numbers:\n%s", asked)
	}
	if want := (store.Step{What: store.StepBridge, Words: bridgeWords, Found: true, Answer: eigenBridge, Link: items[0].URL, At: res.At}); !slices.Equal(res.Ran[0].Steps, []store.Step{want}) {
		t.Errorf("the run says %+v, want %+v", res.Ran[0].Steps, want)
	}

	if strings.Contains(asked, "note") {
		t.Errorf("a story with no note is asked for what its note asks:\n%s", asked)
	}

	// A run that finds nothing new keeps it, asks nothing and says it again.
	s.Research = &res
	again, _, err := Run{Model: m.ask, Read: read.read}.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again.Bridges, res.Bridges) || m.asks["bridges"] != 1 || len(again.Ran[1].Steps) != 1 {
		t.Errorf("a run with nothing new keeps %+v, says %+v and asked %d times, want the bridge once more and one ask in all", again.Bridges, again.Ran[1].Steps, m.asks["bridges"])
	}
}

// What the thing in between is belongs to the bridge, since its name alone
// says nothing to a reader who does not know it.
func TestABridgeSaysWhatItsThingIs(t *testing.T) {
	t.Parallel()
	const bare = "Eigen Labs is shutting down its EigenDA service, requiring six large customers to migrate to EspressoDA."
	for _, c := range []struct{ says, thing, is, want string }{
		{bare, "EigenDA", "a data availability service launched in April 2024", bare + " EigenDA: a data availability service launched in April 2024."},
		{"Eigen Labs shuts down EigenDA, a data availability service, so six customers move.", "EigenDA", "a data availability service for Ethereum", "Eigen Labs shuts down EigenDA, a data availability service, so six customers move."},
		{bare, "Yukon", "a product for AI", bare},
		{bare, "EigenDA", "", bare},
		{bare, "EigenDA", strings.Repeat("a data availability service ", 7), bare},
	} {
		if got := explained(c.says, c.thing, c.is); got != c.want {
			t.Errorf("%q with %s, %q, reads %q, want %q", c.says, c.thing, c.is, got, c.want)
		}
	}
}

// Where only what the thing is stands in doubt, the bridge stays without it:
// told that EigenDA launched in April 2024, the check doubted the one bridge
// the user had asked for.
func TestABridgeLosesOnlyTheDoubtedWordsOnItsThing(t *testing.T) {
	t.Parallel()
	const bare = "Eigen Labs turns to AI and shuts down EigenDA, so six customers move to EspressoDA."
	for odds, want := range map[string]string{
		"[[1,0,0,0],[1,0,0,0]]":       bare + " EigenDA: a data service.",
		"[[1,0,0,0],[0.2,0.7,0.1,0]]": bare,
		"[[0.2,0.7,0.1,0],[0,1,0,0]]": "",
	} {
		s, items, read := dataServiceStory()
		m := &model{note: eigenNotes, narrow: keepAll, plan: noPlan, bridges: bridgesOf(bare), odds: odds}
		res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if got := append(res.Bridges, store.Bridge{})[0].Words; got != want {
			t.Errorf("sure by %s of the bridge and of what its thing is, kept %q, want %q", odds, got, want)
		}
	}
}

// The note often asks for just this, as the user's on Eigen Labs did: "the
// story doesn't at all explain how those two different things belong
// together". So the bridges it asks for come first, and a new note asks
// again, also where the run finds no new fact.
func TestTheNoteSaysWhichBridgesComeFirst(t *testing.T) {
	t.Parallel()
	const note = "How do the customers belong to the AI plan?"
	s, items, read := dataServiceStory()
	asked := ""
	m := &model{note: eigenNotes, narrow: keepAll, plan: noPlan, bridges: func(user string) string {
		asked = user
		return bridgesOf(eigenBridge)(user)
	}, split: func(string) string { return `{"questions":[]}` }}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	s.Research, s.Note = &res, note
	if _, _, err := run.Research(context.Background(), s, items); err != nil {
		t.Fatal(err)
	}
	if m.asks["bridges"] != 2 || !strings.Contains(asked, note) || !strings.Contains(asked, "first the ones the note asks about") {
		t.Errorf("asked %d times, the last without the note:\n%s", m.asks["bridges"], asked)
	}
}

// A sentence that joins nothing is worse than none, since a draft tells it:
// each of these the model gave, or could. The history then says that there
// is no bridge, and the drafts are asked for none.
func TestASentenceThatJoinsNothingIsNoBridge(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]func(string) string{
		"none":                       bridgesOf(),
		"a fact told alone":          bridgesOf("Franklin Templeton holds a fund of tokens on Ethereum that grows."),
		"two things side by side":    bridgesOf("Eigen Labs puts its work into AI, while six customers move to EspressoDA."),
		"a number no fact states":    bridgesOf("Eigen Labs closes EigenDA after it lost $40 million, so six customers move."),
		"a number of the ask's own":  bridgesOf("Eigen Labs closes EigenDA, which costs 35 % of its budget, so six customers move."),
		"a number of the background": bridgesOf("Eigen Labs closes EigenDA after it lost $7 million, so six customers move."),
		"a reason in passing":        bridgesOf("The turn of Eigen Labs to AI is fueled by six customers who move to EspressoDA."),
		"a word or two":              bridgesOf("Eigen Labs closes EigenDA."),
		"a fact that does not exist": func(string) string { return strings.Replace(bridgesOf(eigenBridge)(""), `"fact":3`, `"fact":9`, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items, read := dataServiceStory()
			m := &model{note: eigenNotes, narrow: func(string) string {
				return `{"core":"Eigen Labs turns to AI.","background":"EigenDA lost $7 million.","drop":[],"same":[],"sides":[],"maker":""}`
			}, plan: noPlan, bridges: answer}
			res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Facts) != 3 || len(res.Bridges) != 0 {
				t.Errorf("%d facts and the bridges %+v, want 3 and none", len(res.Facts), res.Bridges)
			}
			if want := (store.Step{What: store.StepBridge, Words: bridgeWords, At: res.At}); !slices.Equal(res.Ran[0].Steps, []store.Step{want}) {
				t.Errorf("the run says %+v, want %+v", res.Ran[0].Steps, want)
			}
		})
	}
}

// A bridge is held to the words of pages alone. The model reads its own core
// and background to find one, and what it made up there is no source: the
// check of the facts was sure of a loss only the background told.
func TestABridgeIsHeldToThePagesAlone(t *testing.T) {
	t.Parallel()
	s, items, read := dataServiceStory()
	var asked, held string
	m := &model{note: eigenNotes, narrow: func(string) string {
		return `{"core":"Eigen Labs turns to AI.","background":"EigenDA lost its largest customer.","drop":[],"same":[],"sides":[],"maker":""}`
	}, plan: noPlan, bridges: func(user string) string {
		asked = user
		return bridgesOf(eigenBridge)(user)
	}}
	run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Model: func(ctx context.Context, a stories.Ask) (string, error) {
		if a.System == bridgeSystem && a.Choices != nil {
			held = a.User
		}
		return m.ask(ctx, a)
	}}
	if _, _, err := run.Research(context.Background(), s, items); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "lost its largest customer") || strings.Contains(held, "largest customer") || strings.Contains(held, "turns to AI.\n") || !strings.Contains(held, "Six customers move to EspressoDA.") {
		t.Errorf("a bridge is found from\n%s\nand held to\n%s\nwant the background only in the first", asked, held)
	}
}

// A look that fails is no story without a bridge: the ones there are stay as
// long as the facts hold them, and with none the history says it failed.
func TestALookForBridgesThatFailsLosesNone(t *testing.T) {
	t.Parallel()
	const held, gone, unsaid = "Eigen Labs closes EigenDA, so six customers move.", "Eigen Labs closes EigenDA, as a page no fact is from said.", "Eigen Labs closes EigenDA, which held $9 million."
	for name, m := range map[string]*model{
		"an answer that does not fit":        {bridges: func(string) string { return "EigenDA joins them." }},
		"a check that does not read":         {bridges: bridgesOf(eigenBridge), odds: "right"},
		"a check that leaves a sentence out": {bridges: bridgesOf(eigenBridge, eigenBridge), odds: "[[1,0,0,0]]"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items, read := dataServiceStory()
			page := items[0].URL
			m.note, m.narrow, m.plan = eigenNotes, keepAll, noPlan
			run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}
			res, c, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if want := (store.Step{What: store.StepBridge, Words: bridgeWords, Failed: true, At: res.At}); len(res.Bridges) != 0 || !c.BridgesFailed || !slices.Equal(res.Ran[0].Steps, []store.Step{want}) {
				t.Errorf("a first run keeps %+v and says %+v, want none and %+v", res.Bridges, res.Ran[0].Steps, want)
			}
			s.Research = &store.Research{Bridges: []store.Bridge{{Words: held, Page: page}, {Words: gone, Page: "https://news.example/gone"}, {Words: unsaid, Page: page}}}
			res, _, err = run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if want := []store.Bridge{{Words: held, Page: page}}; !slices.Equal(res.Bridges, want) || !res.Ran[0].Steps[0].Found {
				t.Errorf("a run after one with bridges keeps %+v, want %+v", res.Bridges, want)
			}
		})
	}
}

// Every bridge is held to the facts by the check the drafts get, and one in
// doubt never reaches them: "those bridges obviously must be fact-based and
// true. So just hallucinating isn't good", the user said on 25 December 2026.
func TestABridgeInDoubtIsLeftOut(t *testing.T) {
	t.Parallel()
	const paid = "Eigen Labs burns 60 million EIGEN to pay for its work on AI."
	for odds, want := range map[string][]string{
		"[[0.97,0.02,0.01,0],[0.1,0.2,0.7,0]]": {eigenBridge},
		"[[0.6,0.1,0.3,0],[0.99,0,0.01,0]]":    {paid},
		"[[0.5,0.5,0,0],[0,1,0,0]]":            nil,
	} {
		t.Run(odds, func(t *testing.T) {
			t.Parallel()
			s, items, read := dataServiceStory()
			m := &model{note: eigenNotes, narrow: keepAll, plan: noPlan, bridges: bridgesOf(eigenBridge, paid), odds: odds}
			res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, b := range res.Bridges {
				got = append(got, b.Words)
			}
			if !slices.Equal(got, want) {
				t.Errorf("kept %q, want %q", got, want)
			}
		})
	}
}

// A model that fails as it looks for the bridges ends the run as one that
// fails anywhere else does, with what its turns found.
func TestAModelThatFailsAtTheBridgesKeepsTheTurns(t *testing.T) {
	t.Parallel()
	s, items, read := dataServiceStory()
	m := &model{note: eigenNotes, narrow: keepAll, plan: noPlan}
	broken := errors.New("the model is gone")
	run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Model: func(ctx context.Context, a stories.Ask) (string, error) {
		if a.System == bridgeSystem {
			return "", broken
		}
		return m.ask(ctx, a)
	}}
	res, c, err := run.Research(context.Background(), s, items)
	if !errors.Is(err, broken) || c.Turns == 0 || len(res.Facts) != 3 || res.At.IsZero() {
		t.Errorf("%d turns, %d facts, %v, want the turns kept beside the error", c.Turns, len(res.Facts), err)
	}
}
