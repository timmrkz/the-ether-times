package research

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources/data"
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

// noReason is the step of a run that found no page that says why the story
// happened.
func noReason(at time.Time) store.Step {
	return store.Step{What: store.StepReason, Words: reasonWords, At: at}
}

// tiedBy ties the news to the first page sentence that holds quote, by says.
func tiedBy(quote, cause, says string) func(string) string {
	return func(user string) string {
		id := 0
		for line := range strings.Lines(user) {
			n, words, _ := strings.Cut(line, ". ")
			if i, err := strconv.Atoi(n); err == nil && id == 0 && strings.Contains(words, quote) {
				id = i
			}
		}
		return fmt.Sprintf(`{"fact":%d,"cause":%q,"says":%q}`, id, cause, says)
	}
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
	if want := (store.Step{What: store.StepBridge, Words: bridgeWords, Found: true, Answer: eigenBridge, Link: items[0].URL, At: res.At}); !slices.Equal(res.Ran[0].Steps, []store.Step{noReason(res.At), want}) {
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
	if !slices.Equal(again.Bridges, res.Bridges) || m.asks["bridges"] != 1 || len(again.Ran[1].Steps) != 2 {
		t.Errorf("a run with nothing new keeps %+v, says %+v and asked %d times, want the bridge once more and one ask in all", again.Bridges, again.Ran[1].Steps, m.asks["bridges"])
	}
}

// A page about something else is no end of a bridge: in the user's report of 27
// December 2026 every draft that told another matter had it from such a bridge.
// So the facts of that page are not offered, one named all the same is not
// taken, and a bridge to it that an earlier run kept goes.
func TestNoBridgeGoesToAPageOfAnotherMatter(t *testing.T) {
	t.Parallel()
	const far = "https://far.example/six"
	for _, c := range []struct {
		name   string
		apart  bool
		answer func(string) string
		want   int
	}{
		{"about the story", false, bridgesOf(eigenBridge), 1},
		{"about something else", true, bridgesOf(eigenBridge), 0},
		{"about something else, with an answer that does not fit", true, func(string) string { return "EigenDA joins them." }, 0},
	} {
		s, items, read := dataServiceStory()
		s.Research = &store.Research{Runs: 1, Core: "Eigen Labs puts its work into AI", Bridges: []store.Bridge{{Words: "Six customers move to EspressoDA.", Page: far}},
			Facts: []store.Fact{{ID: 1, Quote: "Eigen Labs puts its work into AI.", Page: items[0].URL, Kind: KindNews}, {ID: 2, Quote: "Eigen Labs closes EigenDA, its data service.", Page: items[0].URL, Kind: KindNews}, {ID: 3, Quote: "Six customers move to EspressoDA.", Page: far, Kind: KindNews}}}
		var asked string
		m := &model{note: eigenNotes, narrow: keepAll, plan: noPlan, bridges: func(user string) string {
			asked = user
			return c.answer(user)
		}}
		res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}, Apart: func(_ context.Context, found store.Research) (store.Research, error) {
			found = clone(found)
			for i, f := range found.Facts {
				found.Facts[i].Apart = c.apart && f.Page == far
			}
			return found, nil
		}}.Research(t.Context(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		to := 0
		for _, b := range res.Bridges {
			if b.Page == far {
				to++
			}
		}
		if to != c.want || strings.Contains(asked, "3. Six customers") == c.apart {
			t.Errorf("with a page %s the bridges are %+v, asked with\n%s", c.name, res.Bridges, asked)
		}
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
			if want := (store.Step{What: store.StepBridge, Words: bridgeWords, At: res.At}); !slices.Equal(res.Ran[0].Steps, []store.Step{noReason(res.At), want}) {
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
		return `{"core":"Eigen Labs turns to AI.","drop":[],"same":[]}`
	}, tell: func(string) string {
		return `{"background":"EigenDA lost its largest customer.","sides":[],"maker":""}`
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
			if want := (store.Step{What: store.StepBridge, Words: bridgeWords, Failed: true, At: res.At}); len(res.Bridges) != 0 || !c.BridgesFailed || !slices.Equal(res.Ran[0].Steps, []store.Step{noReason(res.At), want}) {
				t.Errorf("a first run keeps %+v and says %+v, want none and %+v", res.Bridges, res.Ran[0].Steps, want)
			}
			s.Research = &store.Research{Bridges: []store.Bridge{{Words: held, Page: page}, {Words: gone, Page: "https://news.example/gone"}, {Words: unsaid, Page: page}}}
			res, _, err = run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if want := []store.Bridge{{Words: held, Page: page}}; !slices.Equal(res.Bridges, want) || !res.Ran[0].Steps[1].Found {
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

// A bridge that only says the core again is none, since a draft tells the
// core and then its bridge: 6 of the 21 of 25 December 2026 made drafts say
// their news twice. An answer that does not read takes none away.
func TestABridgeThatSaysTheCoreAgainIsLeftOut(t *testing.T) {
	t.Parallel()
	const again = "Eigen Labs puts its work into AI as it turns to AI."
	for adds, want := range map[string][]string{
		"[[0.95,0.05],[0.1,0.9]]": {eigenBridge},
		"[[0,1],[0,1]]":           nil,
		"[[0,1]]":                 {eigenBridge, again},
		"no list":                 {eigenBridge, again},
	} {
		t.Run(adds, func(t *testing.T) {
			t.Parallel()
			s, items, read := dataServiceStory()
			m := &model{note: eigenNotes, narrow: keepAll, plan: noPlan, bridges: bridgesOf(eigenBridge, again), adds: adds}
			res, c, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, b := range res.Bridges {
				got = append(got, b.Words)
			}
			if !slices.Equal(got, want) || c.BridgesAgain != 2-len(want) || c.AddsFailed != !strings.Contains(adds, "],[") {
				t.Errorf("kept %q, counted %d, failed %v, want %q", got, c.BridgesAgain, c.AddsFailed, want)
			}
		})
	}
}

// A bridge that gives a thing of the news to another is wrong, though the
// check of the facts is sure of it: "Lido's breach forces Launchnodes to
// exit" was in the drafts of 25 December 2026, and the breach was at
// Launchnodes. An answer that does not read leaves the look failed, as an
// unread check does.
func TestABridgeThatGivesTheNewsToAnotherIsLeftOut(t *testing.T) {
	t.Parallel()
	const wrong = "EspressoDA's closure of EigenDA forces the customers of Eigen Labs to move."
	for answer, want := range map[string][]string{
		`{"whose":["Eigen Labs"]}`: {eigenBridge},
		`{"whose":["EspressoDA"]}`: {wrong + " EigenDA: a data service.", eigenBridge},
		`{"whose":[""]}`:           {wrong + " EigenDA: a data service.", eigenBridge},
		`{"whose":[]}`:             nil,
	} {
		t.Run(answer, func(t *testing.T) {
			t.Parallel()
			s, items, read := dataServiceStory()
			var asked string
			core := func(user string) string {
				return strings.Replace(keepAll(user), "A devnet started", "The closure of EigenDA sends customers of Eigen Labs to EspressoDA", 1)
			}
			m := &model{note: eigenNotes, narrow: core, plan: noPlan, bridges: bridgesOf(wrong, eigenBridge), whose: func(user string) string {
				asked = user
				return answer
			}}
			res, c, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, b := range res.Bridges {
				got = append(got, b.Words)
			}
			if !slices.Equal(got, want) || c.BridgesFailed != (want == nil) || (c.BridgesAnother > 0) != (len(want) == 1) {
				t.Errorf("kept %q, failed %v, counted %d, want %q", got, c.BridgesFailed, c.BridgesAnother, want)
			}
			if !strings.Contains(asked, "“closure of”") || strings.Contains(asked, "EspressoDA's") {
				t.Errorf("the ask names the owner the bridge gives, or no thing:\n%s", asked)
			}
		})
	}
}

// The reason a story has is kept though its core tells it: the history says
// it, and the drafts, which tell the core, are not asked for it once more.
func TestAReasonTheCoreTellsStaysInTheHistory(t *testing.T) {
	t.Parallel()
	const page, reason = "https://news.example/exit", "Launchnodes left Lido because an investigation found a breach of its own systems."
	it := store.Item{ID: "n", URL: page, Title: "Launchnodes leaves Lido", At: day, Text: reason}
	m := &model{plan: noPlan, narrow: keepAll, adds: "[[0.1,0.9]]", note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` },
		why:  func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` },
		tied: tiedBy(reason, "a breach", reason)}
	res, _, err := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Read: pages{page: {Text: reason}}.read}.Research(context.Background(), store.Story{ID: "s", Items: []string{"n"}, Headline: it.Title}, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bridges) != 1 || !res.Bridges[0].Reason || !res.Bridges[0].Told {
		t.Fatalf("the bridges are %+v, want the reason, told already", res.Bridges)
	}
	if step := res.Ran[0].Steps[0]; step.What != store.StepReason || step.Answer != reason {
		t.Errorf("the history says %+v, want the reason", step)
	}
}

// A reason worded so that it gives a thing of the news to another is no
// bridge, but what the page says is still why it happened: it stays marked
// as a reason, for the next run to word.
func TestAReasonThatBlamesAnotherIsWordedAgain(t *testing.T) {
	t.Parallel()
	const page, reason = "https://news.example/exit", "Launchnodes left Lido because an investigation found a breach of its own systems."
	it := store.Item{ID: "n", URL: page, Title: "Launchnodes leaves Lido after a breach", At: day, Text: reason}
	core := func(user string) string { return strings.Replace(keepAll(user), "A devnet started", it.Title, 1) }
	m := &model{plan: noPlan, narrow: core, whose: func(string) string { return `{"whose":["Launchnodes"]}` }, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` },
		why:  func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` },
		tied: tiedBy(reason, "a breach", "Launchnodes left because Lido's breach was found by an investigation.")}
	res, c, err := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Read: pages{page: {Text: reason}}.read}.Research(context.Background(), store.Story{ID: "s", Items: []string{"n"}, Headline: it.Title}, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bridges) != 0 || c.BridgesAnother != 1 || !c.ReasonFailed {
		t.Errorf("the bridges are %+v, counted %d, failed %v, want none, one and a reason to word again", res.Bridges, c.BridgesAnother, c.ReasonFailed)
	}
	if !slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return f.Joins == store.JoinsReason }) {
		t.Errorf("no fact is marked as the reason any more: %+v", res.Facts)
	}
}

// What only a page on another tells is given to nobody else, as a bridge or as
// the reason of the story, though the fact check is sure of both. It is there
// for the check with a page that names the story's own.
func TestABridgeGivesNobodyWhatAPageTellsOfAnother(t *testing.T) {
	t.Parallel()
	const own, other = "https://news.example/theft", "https://news.example/other"
	const told, reason = "The operation used malicious coding assignments.", "The operation lasted a year because victims downloaded infected repositories."
	it := store.Item{ID: "a", URL: own, Title: "Facehawk theft grows", At: day, Text: "The Facehawk theft at an exchange lasted a year."}
	facts := []store.Fact{{ID: 1, Quote: it.Text, Page: own}, {ID: 2, Quote: told, Page: other}, {ID: 3, Quote: reason, Page: other, Joins: store.JoinsReason}}
	for name, unnamed := range map[string][]string{"a page that names it": nil, "a page that never does": {"Facehawk"}} {
		res := store.Research{Core: "Facehawk robbed an exchange.", Facts: slices.Clone(facts)}
		res.Facts[1].Unnamed, res.Facts[2].Unnamed = unnamed, unnamed
		st := newState(&res, store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, nil, nil)
		m := &model{bridges: func(string) string {
			return `{"bridges":[{"fact":2,"says":"The Facehawk theft used malicious coding assignments.","thing":"","is":""}]}`
		},
			tied: tiedBy(reason, "downloaded infected repositories", "The Facehawk theft lasted a year because victims downloaded infected repositories.")}
		run, c := Run{Model: m.ask}, new(Counts)
		bridges, err := run.between(t.Context(), st, 2, c)
		if err != nil {
			t.Fatal(err)
		}
		why, err := run.tie(t.Context(), st, c)
		if err != nil {
			t.Fatal(err)
		}
		if want := 1 - len(unnamed); len(bridges) != want || len(why) != want || (c.Lent > 0) != (want == 0) {
			t.Errorf("%s gave the bridges %+v and the reasons %+v, %d left out, want %d of each", name, bridges, why, c.Lent, want)
		}
	}
}

// What a bridge says its thing is, is held to that too: the bridge stays, and
// the words after it go.
func TestABridgeIsNotExplainedByAPageOnAnother(t *testing.T) {
	t.Parallel()
	const says = "The Facehawk theft reached the Kestrel servers."
	it := store.Item{ID: "a", URL: "https://news.example/theft", Title: "Facehawk theft grows", At: day, Text: "The Facehawk theft lasted a year."}
	for _, c := range []struct {
		unnamed []string
		want    string
	}{{want: says + " Kestrel: malicious infected repositories."}, {unnamed: []string{"Facehawk"}, want: says}} {
		res := store.Research{Core: it.Title, Facts: []store.Fact{{ID: 1, Quote: says, Page: it.URL, Unnamed: []string{}}, {ID: 2, Quote: "Kestrel held malicious infected repositories.", Page: "https://news.example/other", Unnamed: c.unnamed}}}
		st := newState(&res, store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, nil, nil)
		m := &model{bridges: func(string) string {
			return `{"bridges":[{"fact":1,"says":"` + says + `","thing":"Kestrel","is":"malicious infected repositories"}]}`
		}}
		bridges, err := Run{Model: m.ask}.between(t.Context(), st, 2, new(Counts))
		if err != nil {
			t.Fatal(err)
		}
		if len(bridges) != 1 || bridges[0].Words != c.want {
			t.Errorf("with a page that never names %q the bridges are %+v, want %q", c.unnamed, bridges, c.want)
		}
	}
}

// A sentence found as the reason alone keeps whom its page never names.
func TestAReasonKeepsWhomItsPageNeverNames(t *testing.T) {
	t.Parallel()
	const own, other, reason = "https://news.example/exit", "https://news.example/other", "Ravenode left Lido because an investigation found a breach of its own systems."
	it := store.Item{ID: "n", URL: own, Title: "Launchnodes leaves Lido", At: day, Text: "Launchnodes leaves Lido.", Links: []string{other}}
	m := &model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[{"n":1,"for":[1]}],"note":"a page"}` },
		why: func(user string) string {
			if !strings.Contains(user, reason) {
				return `{"why":[]}`
			}
			return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}`
		},
		tied: tiedBy(reason, "a breach", "Launchnodes left Lido because an investigation found a breach.")}
	res, _, err := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Read: pages{own: {Text: it.Text, Links: it.Links}, other: {Text: reason}}.read}.Research(t.Context(), store.Story{ID: "s", Items: []string{"n"}, Headline: it.Title}, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Facts) != 1 || !slices.Equal(res.Facts[0].Unnamed, []string{"Launchnodes"}) {
		t.Errorf("the facts are %+v, want the reason, of a page that never names Launchnodes", res.Facts)
	}
}

// A bridge an earlier run kept goes once its page is known to leave out the one
// it gives its words to.
func TestAnOldBridgeIsHeldToItsPage(t *testing.T) {
	t.Parallel()
	const page, reason = "https://news.example/other", "The operation lasted because victims downloaded infected repositories."
	it := store.Item{ID: "a", URL: "https://news.example/theft", Title: "Facehawk theft grows", At: day, Text: "The Facehawk theft lasted a year."}
	st := newState(&store.Research{}, store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, nil, nil)
	st.unnamed[page] = []string{"Facehawk"}
	st.res.Facts = []store.Fact{st.factOf(page, reason)}
	old := []store.Bridge{{Words: "The Facehawk theft lasted because victims downloaded infected repositories.", Page: page}}
	if got := st.stillHeld(old); len(got) != 0 {
		t.Errorf("the old bridge %+v is kept", got)
	}
	st.note = "Victims downloaded infected repositories."
	if got := st.stillHeld(old); len(got) != 1 {
		t.Errorf("an old bridge whose words the note has too is gone")
	}
	st.note = ""
	st.res.Facts[0].Unnamed = nil
	if got := st.stillHeld(old); len(got) != 1 {
		t.Errorf("an old bridge of a page nobody knows that of is gone")
	}
}

// An answer found on a page later keeps whom that page never names, as every
// fact does.
func TestAnAnswerFoundLaterKeepsWhomItsPageNeverNames(t *testing.T) {
	t.Parallel()
	const page = "https://news.example/other"
	st := newState(&store.Research{}, store.Story{ID: "s"}, nil, nil, nil)
	st.unnamed[page] = []string{"Facehawk"}
	st.res.Questions = []store.Question{{ID: 1, State: store.QuestionOpen}}
	st.answeredBy(1, again{page: page, words: "The operation used fake job interviews."})
	if len(st.res.Facts) != 1 || !slices.Equal(st.res.Facts[0].Unnamed, []string{"Facehawk"}) {
		t.Errorf("the answer is kept as %+v, want whom its page never names", st.res.Facts)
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

// Why a story happened is its first bridge, in a sentence over the page's
// own, for news and for a data story alike, and the history of research says
// it in the page's words: "we need, that we find bridges for data stories.
// But those bridges obviously must be fact-based and true", and "use the
// research history", the user on 25 December 2026. A sentence in doubt, one
// that says more than the page or one that names no cause leaves the story
// with no reason, in its file and in the history.
func TestTheReasonOfAStoryIsItsFirstBridge(t *testing.T) {
	t.Parallel()
	const page, reason = "https://news.example/rescue", "Titan Builder earned 2,200 ETH on 18 December because a rescue team paid it to be first."
	const says = "Fees paid to Titan Builder rose 236 % in a week because a rescue team paid it 2,200 ETH to be first."
	news := store.Item{ID: "n", URL: page, Title: "Fees paid to Titan Builder up 236 % in a week", At: day, Text: reason}
	finding := news
	finding.Kind, finding.Place = "finding", "protocol-fees/titan-builder"
	for _, c := range []struct {
		name  string
		item  store.Item
		says  string
		cause string
		odds  string
		// kept says the sentence is the story's first bridge, and rest what
		// the history says beside the reason.
		kept bool
		rest []store.Step
		// lost is what the log says became of the page's reason.
		lost string
	}{
		{"news", news, says, "a rescue", "", true, []store.Step{{What: store.StepBridge, Words: bridgeWords}}, ""},
		{"a data story", finding, says, "a rescue", "", true, nil, ""},
		// Fraxtal's token is Frax's, and a reason on it may name either.
		{"by another name", finding, strings.Replace(says, "Titan Builder", "the builder", 1), "a rescue", "", true, nil, ""},
		{"in doubt", finding, says, "a rescue", "[[0.5,0.5,0,0]]", false, nil, LostDoubted},
		{"a number no page says", finding, strings.Replace(says, "2,200", "3,300", 1), "a rescue", "", false, nil, LostUnread},
		{"no cause", finding, says, "", "", false, nil, LostNoCause},
		{"the news again", finding, "Fees paid to Titan Builder rose 236 % in a week because they reached 236 % more than before.", "a rescue", "", false, nil, LostUnread},
		// The cause may state an amount of money the news does.
		{"the same amount", news, "Fees paid to Titan Builder reached 2,200 ETH because a rescue team paid it 2,200 ETH.", "a rescue", "", true, []store.Step{{What: store.StepBridge, Words: bridgeWords}}, ""},
		// The hack of another week, on a page beside the news of this one.
		{"other news", news, "A protocol compromise occurred because a rescue team was first.", "a rescue", "", false, []store.Step{{What: store.StepBridge, Words: bridgeWords}}, LostUnread},
		// The headline of a release is often its code name alone.
		{"a name of its items", store.Item{ID: "n", URL: page, Title: "geth: Earl of Earth", At: day, Text: reason}, "The Titan rescue came first because a team paid 2,200 ETH.", "a rescue", "", true, []store.Step{{What: store.StepBridge, Words: bridgeWords}}, ""},
		{"no because", finding, "Fees paid to Titan Builder rose 236 % in a week.", "a rescue", "", false, nil, LostUnread},
		{"none", finding, "", "", "", false, nil, LostNoCause},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var asked string
			m := &model{plan: noPlan, narrow: keepAll, odds: c.odds, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` },
				why: func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` },
				tied: func(user string) string {
					asked = user
					return tiedBy(reason, c.cause, c.says)(user)
				}}
			post := page
			if c.item.Kind == "finding" {
				post = "https://news.example/post"
			}
			run := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day },
				Archive: Join(ItemsOf(store.Brief{Items: []store.Item{{ID: "p", URL: post, Title: "Titan Builder earned fees for a rescue", At: day, Text: reason}}})),
				Numbers: func(context.Context, store.Item) data.Behind {
					return data.Behind{Course: data.Course{Shape: data.CourseDay, Day: day, Text: "One day made it."}}
				},
				Read: pages{page: {Text: reason}, post: {Text: reason}}.read}
			res, got, err := run.Research(context.Background(), store.Story{ID: "s", Items: []string{"n"}, Headline: c.item.Title}, []store.Item{c.item})
			if err != nil {
				t.Fatal(err)
			}
			if got.Reasons != 1 || !strings.Contains(asked, "The news: "+c.item.Title) || !strings.Contains(asked, "1. "+reason+"\n") {
				t.Fatalf("%d reasons, and the ask reads\n%s", got.Reasons, asked)
			}
			if got.ReasonLost != c.lost {
				t.Errorf("the log says of the reason %q, want %q", got.ReasonLost, c.lost)
			}
			// One day explains itself, not the month, so only its news is
			// told to say what the number did that day.
			if strings.Contains(asked, tiedDay) != (c.item.Kind == "finding") {
				t.Errorf("a %s of one day is asked\n%s", c.item.Kind, asked)
			}
			var want []store.Bridge
			if c.kept {
				want = []store.Bridge{{Words: c.says, Page: post, Reason: true, Fact: 1}}
			}
			if !slices.Equal(res.Bridges, want) {
				t.Errorf("the bridges are %+v, want %+v", res.Bridges, want)
			}
			why := store.Step{What: store.StepReason, Words: reasonWords}
			if c.kept {
				why.Found, why.Answer, why.Link = true, reason, post
			}
			if joins := res.Facts[0].Joins == store.JoinsReason; joins != c.kept {
				t.Errorf("the fact is kept as the reason %v, want %v", joins, c.kept)
			}
			steps := append([]store.Step{why}, c.rest...)
			for i := range steps {
				steps[i].At = res.At
			}
			if !slices.Equal(res.Ran[0].Steps, steps) {
				t.Errorf("the history says %+v, want %+v", res.Ran[0].Steps, steps)
			}
		})
	}
}

// A note that asks why the news happened has a row of its own in the
// history, so the reason every story has says it no second time. Once the
// note asks something else, it is back.
func TestAReasonTheNoteAsksForIsSaidOnce(t *testing.T) {
	t.Parallel()
	for is, want := range map[string]int{store.QuestionUnfound: 0, store.QuestionAside: 1} {
		st := &state{core: "a number", res: &store.Research{Questions: []store.Question{{ID: 1, Reason: true, Note: true, State: is}}}}
		if got := st.steps(Counts{}); len(got) != want {
			t.Errorf("a question %s gives the rows %+v, want %d", is, got, want)
		}
	}
}

// A look for the reason that goes wrong loses none the file holds, and with
// none the history says it failed, not that no page says why.
func TestALookForTheReasonThatFailsLosesNone(t *testing.T) {
	t.Parallel()
	const page, reason = "https://news.example/plan", "Eigen Labs closes EigenDA because its customers are too few."
	const held = "Eigen Labs closes EigenDA because its customers are too few."
	it := store.Item{ID: "a", URL: page, Title: "Eigen Labs closes EigenDA", Text: reason}
	for _, before := range []bool{false, true} {
		s := store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}
		if before {
			s.Research = &store.Research{Facts: []store.Fact{{ID: 1, Quote: "Its customers are too few.", Page: page, Joins: store.JoinsReason}}, Bridges: []store.Bridge{{Words: held, Page: page, Reason: true, Fact: 1}}}
		}
		m := &model{plan: noPlan, narrow: keepAll, tied: func(string) string { return "too few" },
			note: func(string) string {
				return `{"facts":[{"quote":"Eigen Labs closes EigenDA","answers":[]}],"links":[],"note":""}`
			},
			why: func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` }}
		res, c, err := Run{Model: m.ask, Read: pages{page: {Text: reason}}.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, []store.Item{it})
		if err != nil {
			t.Fatal(err)
		}
		if kept := len(res.Bridges) == 1 && res.Bridges[0].Words == held; !c.ReasonFailed || kept != before || res.Ran[0].Steps[0].Found != before || res.Ran[0].Steps[0].Failed == before {
			t.Errorf("with a reason before %v the run keeps %+v and says %+v", before, res.Bridges, res.Ran[0].Steps)
		}
	}
}

// The model says why twice, the second time with less of the news in it, and
// the first the check is sure of is the reason: a true one fell with a wrong
// detail of the news beside it, report of 25 December 2026. In doubt of both
// there is none.
func TestAReasonBesideAWrongDetailIsToldWithoutIt(t *testing.T) {
	t.Parallel()
	const full, short = "Eigen Labs and Succinct close EigenDA because its customers are too few.", "Eigen Labs closes EigenDA because its customers are too few."
	for odds, want := range map[string]string{
		"[[1,0,0,0],[1,0,0,0]]":         full,
		"[[0.1,0.9,0,0],[1,0,0,0]]":     short,
		"[[0.1,0.9,0,0],[0.5,0.5,0,0]]": "",
	} {
		s, items, web, m, _ := eigenReason()
		m.odds = odds
		m.tied = func(user string) string {
			return strings.TrimSuffix(tiedBy("too few", "its customers are too few", full)(user), "}") + `,"short":"` + short + `"}`
		}
		res, c, err := Run{Model: m.ask, Read: web.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, b := range res.Bridges {
			if b.Reason {
				got = b.Words
			}
		}
		if got != want || (c.ReasonLost == LostDoubted) != (want == "") {
			t.Errorf("sure by %s, the reason is %q and lost is %q, want %q", odds, got, c.ReasonLost, want)
		}
	}
}

// The short sentence of a number one day moved leaves out the day, and that
// day's news would explain the whole week. A page that says why one number
// changed says nothing of why another did.
func TestAReasonExplainsOnlyWhatItsPageSaysItDoes(t *testing.T) {
	t.Parallel()
	const day = "Fees paid to Titan Builder rose on 18 December because a rescue team paid it to be first."
	const short = "Fees paid to Titan Builder rose because of a rescue."
	const broad = "Stablecoin payment volume rose 46 % because of a broader base of transactions."
	for _, c := range []struct {
		name, headline, before, reason, says, short, odds, want string
		oneDay                                                  bool
	}{
		{"the day is told", "Fees paid to Titan Builder up in a week", "", "A rescue team paid Titan Builder to be first on 18 December.", day, short, "[[1,0,0,0]]", day, true},
		{"never the week", "Fees paid to Titan Builder up in a week", "", "A rescue team paid Titan Builder to be first on 18 December.", day, short, "[[0.1,0.9,0,0]]", "", true},
		{"another number", "Stablecoin payment volume up 46 % in 2026", "The number of payments increased 59 %.", "That is a broader base of transactions.", broad, "", "[[1,0,0,0]]", "", false},
		{"its number", "Stablecoin payment volume up 46 % in 2026", "The volume increased 46 %.", "That is a broader base of transactions.", broad, "", "[[1,0,0,0]]", broad, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			const page = "https://news.example/post"
			it := store.Item{ID: "n", URL: page, Title: c.headline, Text: c.headline + "."}
			res := store.Research{Facts: []store.Fact{{ID: 1, Quote: c.reason, Before: c.before, Page: page, Joins: store.JoinsReason}}}
			st := newState(&res, store.Story{ID: "s", Items: []string{"n"}, Headline: c.headline}, []store.Item{it}, nil, nil)
			if c.oneDay {
				st.day = time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
			}
			m := &model{odds: c.odds, tied: func(user string) string {
				return strings.TrimSuffix(tiedBy(c.reason, c.reason, c.says)(user), "}") + `,"short":"` + c.short + `"}`
			}}
			got, err := Run{Model: m.ask}.tie(context.Background(), st, &Counts{})
			if err != nil {
				t.Fatal(err)
			}
			words := ""
			if len(got) > 0 {
				words = got[0].Words
			}
			if words != c.want {
				t.Errorf("the reason is %q, want %q", words, c.want)
			}
		})
	}
}

// The reason is the sentence of a page that says the cause, whichever the
// model names, and none where the cause is only in what the page says around
// it: the history shows that sentence as why the news happened.
func TestTheReasonIsTheSentenceThatSaysTheCause(t *testing.T) {
	t.Parallel()
	reasons := []store.Fact{
		{ID: 1, Quote: "The company reached its target of holding 5% of the supply."},
		{ID: 2, Quote: "It said it would not buy beyond 5% for now."},
		{ID: 3, Before: "She filed a lawsuit that challenged his authority to lead the firm.", Quote: "The stakes reach beyond corporate titles."},
	}
	for _, c := range []struct {
		cause string
		said  int
		want  int
	}{
		{"it reached its target of holding 5% of the supply", 1, 0},
		{"it reached its target of holding 5% of the supply", 2, 0},
		{"she filed a lawsuit challenging his authority to lead", 3, -1},
		{"too few", 2, 1},
		{"too few", 0, -1},
	} {
		if got := saying(reasons, c.cause, c.said); got != c.want {
			t.Errorf("%q, said to be sentence %d, is in sentence %d of the list, want %d", c.cause, c.said, got, c.want)
		}
	}
}

// eigenReason is a page that tells the news and, in a sentence of its own,
// why, with a model that notes the first and gives the second as the reason.
func eigenReason() (store.Story, []store.Item, pages, *model, string) {
	const page, reason = "https://news.example/plan", "Eigen Labs closes EigenDA because its customers are too few."
	it := store.Item{ID: "a", URL: page, Title: "Eigen Labs closes EigenDA", Text: "Eigen Labs closes EigenDA in March. " + reason}
	m := &model{plan: noPlan, narrow: keepAll, tied: tiedBy("too few", "too few customers", reason),
		note: func(string) string {
			return `{"facts":[{"quote":"Eigen Labs closes EigenDA in March","answers":[]}],"links":[],"note":""}`
		},
		why: func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` }}
	return store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, pages{page: {Text: it.Text}}, m, reason
}

// A sentence a page gives as the reason is the story's reason only once the
// look for the bridges held it. A run that is stopped at that look, or gets
// an answer that does not fit, keeps the sentence as a fact like any other,
// so no draft reads it as true, and the next run checks it though it finds
// nothing new and a bridge is there, review of 25 December 2026.
func TestAReasonNobodyCheckedIsNoReasonAndIsNotLost(t *testing.T) {
	t.Parallel()
	for name, stop := range map[string]error{"stopped": context.Canceled, "an answer that does not fit": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items, read, m, reason := eigenReason()
			run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Model: func(ctx context.Context, a stories.Ask) (string, error) {
				if a.Schema == tiedSchema {
					return "too few", stop
				}
				return m.ask(ctx, a)
			}}
			res, _, err := run.Research(context.Background(), s, items)
			if !errors.Is(err, stop) {
				t.Fatal(err)
			}
			file := stories.ResearchFile(&res)
			if why, ok := res.Why(); ok || !strings.Contains(file, reason) || strings.Contains(file, "Why it happened") {
				t.Errorf("unchecked, %q is the reason, and the file reads\n%s", why.Quote, file)
			}
			if i := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Reason }); res.Questions[i].State == store.QuestionAnswered || len(res.Questions[i].Answer) > 0 {
				t.Errorf("unchecked, it answers %+v", res.Questions[i])
			}

			res.Bridges = []store.Bridge{{Words: "Eigen Labs closes EigenDA, so its customers move.", Page: items[0].URL}}
			s.Research, run.Model = &res, m.ask
			again, got, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			why, _ := again.Why()
			if step := again.Ran[1].Steps[0]; got.Facts != 0 || m.asks["tied"] != 1 || why.Quote != reason || !step.Found || step.Answer != reason {
				t.Errorf("run again with %d new facts and %d looks, the reason is %q and the history says %+v", got.Facts, m.asks["tied"], why.Quote, step)
			}
			if file := stories.ResearchFile(&again); !strings.Contains(file, "Why it happened, as its pages say it:\n- (news) \""+reason) {
				t.Errorf("held, it is not told as the reason:\n%s", file)
			}
		})
	}
}

// A sentence that says why repeats none that does not, whatever the sorting
// says: its words went, and the other fact stood in the history as the reason.
func TestAReasonIsNoRepeatOfAFactThatGivesNone(t *testing.T) {
	t.Parallel()
	s, items, read, m, reason := eigenReason()
	m.narrow = func(string) string {
		return `{"core":"Eigen Labs closes EigenDA.","background":"","drop":[],"same":[{"id":2,"as":1}],"sides":[]}`
	}
	res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if why, _ := res.Why(); len(res.Facts) != 2 || why.Quote != reason || res.Facts[0].Joins != "" {
		t.Errorf("of %+v the reason is %q, want both kept and %q", res.Facts, why.Quote, reason)
	}
}

// What a page tells of other news stays that when the check doubts it is the
// reason: asked for the reason, a story on Starknet had a lender's leaked key
// among its own facts, and not asked it had not.
func TestAReasonInDoubtOfOtherNewsIsNoFactOfTheStory(t *testing.T) {
	t.Parallel()
	const post, beside, other = "https://news.example/upgrade", "Starknet moved its upgrade forward to Monday.", "The lender lost its funds because a key had leaked."
	it := store.Item{ID: "p", Kind: "feed", URL: post, Title: "The upgrade of Starknet comes earlier", At: day, Text: beside}
	text := beside + " " + other + " " + strings.Repeat("The rest of the week was quiet for the market. ", 40)
	const wire = "https://wire.example/week"
	m := &model{plan: noPlan, narrow: keepAll, odds: "[[0,1,0,0]]", tied: tiedBy(other, "a leaked key", "The upgrade of Starknet comes earlier because a key had leaked."),
		note: func(string) string { return `{"facts":[],"links":[{"n":1,"for":[1]}],"note":"a page"}` },
		why:  func(string) string { return `{"why":[{"quote":"` + other + `","kind":"reason"}]}` }}
	res, got, err := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day },
		Read: pages{post: {Text: beside, Links: []string{wire}}, wire: {Title: "The week", Text: text + " Starknet starts it."}}.read}.Research(context.Background(), store.Story{ID: "s", Items: []string{"p"}, Headline: it.Title}, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.Fact{{ID: 1, Quote: other, Page: wire, Kind: KindOf(wire), Beside: beside, Unnamed: []string{}}}; got.Reasons != 1 || !reflect.DeepEqual(res.Facts, want) {
		t.Errorf("%d reasons, kept %+v, want %+v", got.Reasons, res.Facts, want)
	}
	if file := stories.ResearchFile(&res); strings.Contains(file, other) {
		t.Errorf("the drafts read it:\n%s", file)
	}
}

// Once a page at the source said why, the pages of the turns after are not
// asked: each ask costs a run half a second to two.
func TestNoPageIsAskedWhyOnceTheReasonIsKnown(t *testing.T) {
	t.Parallel()
	for kind, want := range map[string]int{"https://github.com/eigen/da/issues/1": 1, "https://news.example/plan": 2} {
		s, items, _, m, _ := eigenReason()
		items[0].URL = kind
		m.note = func(user string) string {
			if strings.Contains(user, "Page: "+kind+"\n") {
				return `{"facts":[],"links":[{"n":1,"for":[1]}],"note":""}`
			}
			return `{"facts":[],"links":[],"note":""}`
		}
		read := pages{kind: {Text: items[0].Text, Links: []string{"https://blog.example/more"}}, "https://blog.example/more": {Title: "EigenDA", Text: "EigenDA was a service of Eigen Labs."}}
		if _, got, err := (Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}).Research(context.Background(), s, items); err != nil || got.Pages != 2 || m.asks["why"] != want {
			t.Errorf("%s: of %d pages %d were asked why, %v, want %d", kind, got.Pages, m.asks["why"], err, want)
		}
	}
}

// News of the day a number broke is read whatever it names, and its reason
// may name nothing, since the look for the bridges ties it to the news. Its
// other facts are the story's only where they name it: a list of the day's
// news that had one line on Starknet told what Aave paid as the story's own,
// review of 25 December 2026.
func TestNewsOfTheDayGivesTheStoryNoFactOfOtherNews(t *testing.T) {
	t.Parallel()
	const told, link = "Active addresses of Starknet up 78 % in a week", "https://wire.example/round"
	const named, other, reason = "Starknet had more addresses than on any day of the month before.", "Aave paid $4 million to its users after its oracle failed.", "The team had to move every account to a new contract by midnight."
	broke := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	it := store.Item{ID: "f", Kind: "finding", Place: "daily-active-addresses/starknet", URL: "https://www.growthepie.com/fundamentals/daily-active-addresses", Title: told, At: day, Text: told + "."}
	filler := strings.Repeat("The rest of the week was quiet for the market. ", 40)
	archive := Join(ItemsOf(store.Brief{Items: []store.Item{{ID: "r", URL: link, Title: "The day in crypto", At: broke.Add(9 * time.Hour), Text: named + " " + filler + other + " " + filler + reason}}}))
	m := &model{plan: noPlan, narrow: keepAll, tied: tiedBy(reason, "a move of accounts", "Starknet had more active addresses that day because its team had to move every account to a new contract."),
		note: func(user string) string {
			if strings.Contains(user, "Page: "+link+"\n") {
				return `{"facts":[{"quote":"` + named + `","answers":[1]},{"quote":"` + other + `","answers":[1]}],"links":[],"note":""}`
			}
			return `{"facts":[],"links":[],"note":""}`
		},
		why: func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` }}
	res, _, err := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Archive: archive,
		Numbers: func(context.Context, store.Item) data.Behind {
			return data.Behind{Course: data.Course{Shape: data.CourseDay, Day: broke, Text: "One day made it."}}
		},
		Read: pages{}.read}.Research(context.Background(), store.Story{ID: "s", Items: []string{"f"}, Headline: told}, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	var own []string
	for _, f := range res.OwnNews().Facts {
		own = append(own, f.Quote)
	}
	if want := []string{named, reason}; !slices.Equal(own, want) {
		t.Errorf("the story's own facts are %q, want %q", own, want)
	}
	if file := stories.ResearchFile(&res); strings.Contains(file, other) || !strings.Contains(file, reason) {
		t.Errorf("the drafts read\n%s", file)
	}
}

// How a number moved stays known when the dashboard does not answer a later
// run, with the day it broke and who moved it, and goes when the story tells another finding.
func TestTheDaysOfANumberStayWhenTheDashboardIsDown(t *testing.T) {
	t.Parallel()
	const told, course, who = "Active addresses of Starknet up 78 % in a week", "One day made most of this rise.", "The account 0xde36…e537 sent most."
	broke := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	it := store.Item{ID: "f", Kind: "finding", URL: "https://www.growthepie.com/fundamentals/daily-active-addresses", Title: told, At: day, Text: told + "."}
	for core, want := range map[string]string{told: course, "Active addresses of Starknet up 40 % in a week": ""} {
		s := store.Story{ID: "s", Items: []string{"f"}, Headline: told, Research: &store.Research{Core: core, Course: course, CourseDay: broke, Who: who}}
		m := &model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[],"note":""}` }}
		res, _, err := Run{Model: m.ask, Numbers: func(context.Context, store.Item) data.Behind { return data.Behind{} }, Read: pages{}.read}.Research(context.Background(), s, []store.Item{it})
		if err != nil {
			t.Fatal(err)
		}
		if res.Course != want || res.CourseDay.IsZero() != (want == "") || strings.Contains(res.Questions[0].Text, "13 December") != (want != "") {
			t.Errorf("after %q the course is %q of %v, asked %q, want %q", core, res.Course, res.CourseDay, res.Questions[0].Text, want)
		}
		if (res.Who == who) != (want != "") || res.Nobody != "" {
			t.Errorf("after %q who moved it is %q, nobody %q", core, res.Who, res.Nobody)
		}
	}
}
