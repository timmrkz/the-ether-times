package research

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// model stands in for the language model: each of the three asks has
// its own answer, made from what it was asked.
type model struct {
	mu                 sync.Mutex
	note, narrow, plan func(user string) string
	// why says why the story happened, asked of a page after its note, the
	// page and the question given to it as one, nil for a model that finds no reason.
	why func(user string) string
	// check is the last turn's ask of what the facts answer, plan's answer
	// when it is nil.
	check func(user string) string
	// split splits Tim's note, nil for a model whose split fails.
	split func(user string) string
	// bridges finds the bridges of the story, nil for a model that finds
	// none.
	bridges func(user string) string
	// tell writes what the file comes to as a run ends, nil for a model
	// that writes nothing.
	tell func(file string) string
	// tied says why the story happened in one sentence, asked once a page
	// gave a reason, nil for a model that says none.
	tied func(user string) string
	// odds are how sure it is of each bridge, see stories.LookAt, empty for
	// one that is sure of all.
	odds string
	// adds are the odds that each bridge tells more than the core and that it
	// says the core again, see stories.AddsAsk, empty for bridges that all do.
	adds string
	// whose says whose the things in the bridges are, see stories.WhoseAsk, nil
	// for a model whose news does not say.
	whose func(user string) string
	// short gives the history its short lines, nil for a model that takes
	// every first sentence for the answer and has no fit line for one.
	short func(user string) string
	// kept picks the pages of the archive that may answer a question, nil for
	// a model that takes none.
	kept func(user string) string
	// again finds the answers in what was read already, nil for a model that
	// finds none.
	again func(user string) string
	asks  map[string]int
	// schemas is the schema of each ask, by the ask.
	schemas map[string]string
}

// quoteOf is a fact as a test writes it, by the words of the page.
var quoteOf = regexp.MustCompile(`"quote":("(?:[^"\\\\]|\\\\.)*")`)

// pointed is answer with each quote as the model gives it, the number of
// the first line of the page in user that holds it, so a test names a fact
// by its words. One no line holds is a line the page has not.
func pointed(answer, user string) string {
	_, text, _ := strings.Cut(user, "Text, in numbered lines:\n")
	text, _, _ = strings.Cut(text, "\nLinks on the page:")
	return quoteOf.ReplaceAllStringFunc(answer, func(q string) string {
		var words string
		_ = json.Unmarshal([]byte(strings.TrimPrefix(q, `"quote":`)), &words)
		for l := range strings.Lines(text) {
			n, said, _ := strings.Cut(l, ". ")
			if quoted(said, words) {
				return `"line":` + n
			}
		}
		return `"line":9999`
	})
}

// shortLines answers shortAsk: each question by its first sentence, with the
// lines say gives it, and by none where say answers no.
func shortLines(user string, say func(question string) (asked, answer string)) string {
	var lines []string
	for _, q := range shortQuestion.FindAllStringSubmatch(user, -1) {
		asked, answer := say(q[2])
		from := 1
		if answer == "no" {
			from, answer = 0, ""
		}
		lines = append(lines, fmt.Sprintf(`%q:{"from":%d,"asked":%q,"answer":%q}`, q[1], from, asked, answer))
	}
	return "{" + strings.Join(lines, ",") + "}"
}

var shortQuestion = regexp.MustCompile(`(?m)^(q\d+): (.*)$`)

func (m *model) ask(_ context.Context, a stories.Ask) (string, error) {
	// The app's log tells of every ask by its name and says whether its
	// answer fitted, so one without either stops every test here.
	if a.Name == "" || a.Try == 0 || a.Fits == nil {
		panic("an ask the log could not tell of: " + a.System)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asks == nil {
		m.asks = map[string]int{}
	}
	switch {
	case strings.Contains(a.Schema, `"why"`):
		m.asks["why"]++
		if m.why == nil {
			return `{"why":[]}`, nil
		}
		return pointed(m.why(a.User+a.Then), a.User), nil
	case a.Schema == tiedSchema:
		m.asks["tied"]++
		if m.tied == nil {
			return `{"fact":0,"says":""}`, nil
		}
		return m.tied(a.User), nil
	case a.Then == tellAsk:
		m.asks["tell"]++
		if m.tell == nil {
			return `{"background":"What came before.","sides":[],"maker":""}`, nil
		}
		return m.tell(a.User), nil
	case strings.HasPrefix(a.System, narrowSystem):
		m.asks["narrow"]++
		if m.schemas == nil {
			m.schemas = map[string]string{}
		}
		m.schemas["narrow"] = a.Schema
		return m.narrow(a.User), nil
	case strings.HasPrefix(a.System, askSystem):
		m.asks["ask"]++
		if m.schemas == nil {
			m.schemas = map[string]string{}
		}
		m.schemas["ask"] = a.Schema
		return m.plan(a.User), nil
	}
	switch a.System {
	case keptSystem:
		m.asks["kept"]++
		if m.kept == nil {
			return `{}`, nil
		}
		return m.kept(a.User), nil
	case againSystem:
		m.asks["again"]++
		if m.again == nil {
			return `{}`, nil
		}
		return m.again(a.User), nil
	case shortSystem:
		m.asks["short"]++
		if m.short != nil {
			return m.short(a.User), nil
		}
		return shortLines(a.User, func(string) (string, string) { return "", "" }), nil
	case noteSystem:
		m.asks["note"]++
		return pointed(m.note(a.User), a.User), nil
	case checkSystem:
		m.asks["check"]++
		if m.check == nil {
			return m.plan(a.User), nil
		}
		return m.check(a.User), nil
	case splitSystem:
		if m.split == nil {
			return "", errors.New("the model failed")
		}
		m.asks["split"]++
		return m.split(a.User), nil
	case bridgeSystem:
		if a.Choices != nil {
			m.asks["odds"]++
			if m.odds != "" {
				return m.odds, nil
			}
			_, sentences, _ := strings.Cut(a.Schema, `"minItems":`)
			n := int(sentences[0] - '0')
			return "[" + strings.TrimSuffix(strings.Repeat("[1,0,0,0],", n), ",") + "]", nil
		}
		m.asks["bridges"]++
		if m.bridges == nil {
			return `{"bridges":[]}`, nil
		}
		return m.bridges(a.User), nil
	case stories.WhoseAsk("", nil).System:
		m.asks["whose"]++
		if m.whose != nil {
			return m.whose(a.User), nil
		}
		return `{"whose":["` + strings.Repeat(`","`, strings.Count(a.User, "Whose is")-1) + `"]}`, nil
	case stories.AddsAsk("", nil).System:
		m.asks["adds"]++
		if m.adds != "" {
			return m.adds, nil
		}
		_, sentences, _ := strings.Cut(a.Schema, `"minItems":`)
		n := int(sentences[0] - '0')
		return "[" + strings.TrimSuffix(strings.Repeat("[1,0],", n), ",") + "]", nil
	}
	return "", errors.New("an ask no step makes")
}

// keepAll is a narrowing that keeps every fact it is shown, old and new,
// as it was: it drops none.
func keepAll(string) string {
	return `{"core":"A devnet started","background":"","drop":[],"same":[],"sides":[]}`
}

func noPlan(string) string { return `{"open":[],"own":[]}` }

// answered is the line of a plan or a check that says the facts of the file
// with one of says in them answer question q, and links may.
func answered(user string, q int, says ...string) string {
	_, file, _ := strings.Cut(user, "\nFacts by id:\n")
	file, _, _ = strings.Cut(file, "\nLinks not read yet:")
	var ids []string
	for _, f := range regexp.MustCompile(`(?m)^(\d+)\. (.*)$`).FindAllStringSubmatch(file, -1) {
		if slices.ContainsFunc(says, func(s string) bool { return strings.Contains(f[2], s) }) {
			ids = append(ids, f[1])
		}
	}
	return fmt.Sprintf(`{"question":%d,"says":"the answer","facts":[%s],"links":[1,2,3,4,5,6,7,8]}`, q, strings.Join(ids, ","))
}

// pages stands in for the page reader.
type pages map[string]Page

func (p pages) read(_ context.Context, link string) (Page, error) {
	if page, ok := p[link]; ok {
		return page, nil
	}
	return Page{}, errors.New("not found")
}

var day = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

func story() (store.Story, []store.Item) {
	it := store.Item{ID: "a", URL: "https://news.example/devnet", Title: "Devnet 3 starts",
		Text:  "Client teams started devnet 3 on Monday with every change of the fork.",
		Links: []string{"https://github.com/ethereum/pm/issues/1"}}
	return store.Story{ID: "s", Items: []string{"a"}, Headline: "Devnet 3 starts"}, []store.Item{it}
}

// A fact enters the file only with the words of the page that state it:
// one whose quote the page lacks was made up, and stays out. The page's
// links go on the frontier.
func TestAFactNeedsThePagesOwnWords(t *testing.T) {
	t.Parallel()
	s, items := story()
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		if strings.Contains(user, "Page: https://news.example/devnet") {
			return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[1]},` +
				`{"quote":"the devnet holds nine EIPs","answers":[1]}],"links":[{"n":1,"for":[1]}],"note":"a news post"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Facts) != 1 || res.Facts[0].Quote != "Client teams started devnet 3 on Monday with every change of the fork." || res.Facts[0].Says != "" || res.Facts[0].Page != "https://news.example/devnet" || res.Facts[0].Kind != KindNews {
		t.Fatalf("facts %+v, want only the one the page states, with its page", res.Facts)
	}
	// One retelling is not enough to stop looking: the question keeps
	// the fact and stays open.
	if q := res.Questions[0]; q.State != store.QuestionOpen || len(q.Answer) != 1 || c.Facts != 1 || c.Closed != 0 {
		t.Errorf("question %+v, counts %+v, want the fact on it and the question still open", q, c)
	}
	if res.Runs != 1 || !res.At.Equal(day) {
		t.Errorf("runs %d at %v", res.Runs, res.At)
	}
}

// Two turns in a row that add nothing stop the run, and the second of
// them only explores.
func TestTwoTurnsWithNothingNewStopTheRun(t *testing.T) {
	t.Parallel()
	s, items := story()
	read := pages{}
	for i := range 12 {
		link := fmt.Sprintf("https://site%d.example/p", i)
		read[link] = Page{Text: fmt.Sprintf("page %d says nothing of use", i)}
		items[0].Links = append(items[0].Links, link)
	}
	m := &model{narrow: keepAll, plan: func(string) string {
		return `{"open":[{"question":1,"links":[1,2,3,4,5,6]},{"question":2,"links":[1,2,3,4,5,6]}],"own":[]}`
	}, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` }}
	var turns []Turn
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?", "Why this way?", "Who runs it?"}, Told: func(t Turn) { turns = append(turns, t) }}
	_, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if c.Stopped != StopProgress || c.Turns != 2 || len(turns) != 2 || turns[0].Explore || !turns[1].Explore {
		t.Errorf("stopped %q after %d turns %+v, want no progress after a turn that explored", c.Stopped, c.Turns, turns)
	}
	if m.asks["narrow"] != 0 {
		t.Errorf("narrowed %d times with no new fact", m.asks["narrow"])
	}
}

// A model that answers two asks at once notes two pages of a turn at once,
// and the run comes out as with one after the other, whichever notes come
// first: the facts by the same ids, the trail in the same order, a page
// that says what the one under way says read once, and the model shown
// the same.
func TestTwoPagesNotedAtOnceGiveWhatOneAfterTheOtherDoes(t *testing.T) {
	t.Parallel()
	s, items := story()
	read := pages{}
	items[0].Links = nil
	for i := range 8 {
		link := fmt.Sprintf("https://devnet%d.example/p", i)
		text := fmt.Sprintf("Devnet 3 has client number %d on it.", i)
		if i == 2 || i == 5 {
			// The page before it, copied, long enough to be told by.
			text = fmt.Sprintf("Devnet 3 has client number %d on it.", i-1)
		}
		text += strings.Repeat(" Every client team runs its own nodes there.", 8)
		// Each page links to the one before and the one after.
		read[link] = Page{Title: "Devnet 3", Text: text, Links: []string{fmt.Sprintf("https://devnet%d.example/p", i+1), fmt.Sprintf("https://devnet%d.example/p", i-1), fmt.Sprintf("https://deep%d.example/p", i)}}
		items[0].Links = append(items[0].Links, link)
	}
	read["https://devnet3.example/p"] = Page{Title: "Devnet 3", Text: "The model makes nothing of it."}
	delete(read, "https://devnet6.example/p")
	note := func(user string) string {
		i := strings.Index(user, "Devnet 3 has client number")
		if strings.Contains(user, "The model makes nothing of it.") {
			return "nothing that fits"
		}
		if i < 0 {
			return `{"facts":[],"links":[],"note":"nothing"}`
		}
		return `{"facts":[{"quote":"` + strings.SplitN(user[i:], ".", 2)[0] + `","answers":[1]}],"links":[{"n":1,"for":[2]},{"n":2,"for":[3]}],"note":"a client"}`
	}
	type ran struct {
		Research store.Research
		Counts   Counts
		Turns    []Turn
		Kept     []store.Read
		Pages    []store.ResearchPage
	}
	run := func(slots int, notes func(ctx context.Context, a stories.Ask, answer stories.Model) (string, error)) (ran, []string) {
		var got ran
		var mu sync.Mutex
		var shown []string
		m := &model{narrow: keepAll, plan: noPlan, note: note}
		r := Run{Slots: slots, Read: read.read, Now: func() time.Time { return day },
			Questions: []string{"What exactly happened?", "Compared to what?", "Why this way?", "Who runs it?", "Since when?"},
			Told:      func(t Turn) { got.Turns = append(got.Turns, t) },
			Kept:      func(r store.Read) { got.Kept = append(got.Kept, r) },
			KeepPages: func(p []store.ResearchPage) { got.Pages = append(got.Pages, p...) },
			Model: func(ctx context.Context, a stories.Ask) (string, error) {
				if a.System != noteSystem {
					return m.ask(ctx, a)
				}
				mu.Lock()
				shown = append(shown, a.User)
				mu.Unlock()
				return notes(ctx, a, m.ask)
			}}
		var err error
		if got.Research, got.Counts, err = r.Research(context.Background(), s, items); err != nil {
			t.Fatal(err)
		}
		slices.Sort(shown)
		return got, shown
	}
	alone, shownAlone := run(1, func(ctx context.Context, a stories.Ask, answer stories.Model) (string, error) { return answer(ctx, a) })
	if len(alone.Research.Facts) < 3 || alone.Counts.Failed < 2 || alone.Counts.Turns < 2 {
		t.Fatalf("%+v found %d facts, want several, over turns, with one page that cannot be read and one that cannot be noted", alone.Counts, len(alone.Research.Facts))
	}
	// The story's own item is noted only once another page is, which
	// would never come one after the other.
	other := make(chan struct{})
	var once sync.Once
	both, shownBoth := run(2, func(ctx context.Context, a stories.Ask, answer stories.Model) (string, error) {
		if strings.Contains(a.User, "Page: https://news.example/devnet") {
			<-other
		} else {
			defer once.Do(func() { close(other) })
		}
		return answer(ctx, a)
	})
	if !reflect.DeepEqual(both, alone) {
		t.Errorf("two at once gave %+v, want %+v", both, alone)
	}
	if !slices.Equal(shownBoth, shownAlone) {
		t.Errorf("two at once showed the model %q, want %q", shownBoth, shownAlone)
	}
}

// One page under two links, or its text copied onto another site, is
// read once: the copy is on the trail as dead, and the model never reads
// it.
func TestNothingIsReadTwice(t *testing.T) {
	t.Parallel()
	s, items := story()
	text := strings.Repeat("The fork moves the gas limit and the blob count for every client team. ", 5)
	items[0].Links = []string{"https://blog.example/fork?utm_source=x", "https://copy.example/fork#top", "https://www.blog.example/fork/"}
	read := pages{"https://blog.example/fork": {Text: text}, "https://copy.example/fork": {Text: text}}
	var noted []string
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		noted = append(noted, strings.SplitN(strings.SplitN(user, "Page: ", 2)[1], "\n", 2)[0])
		return `{"facts":[],"links":[],"note":"x"}`
	}}
	// Three questions give the run pages enough for all three links.
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?", "Why this way?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, r := range res.Trail {
		count[r.Link]++
	}
	if count["https://blog.example/fork"] != 1 || count["https://copy.example/fork"] != 1 || strings.Contains(strings.Join(noted, " "), "copy.example") {
		t.Errorf("trail %+v, noted %v, want each page once and the copy never noted", res.Trail, noted)
	}
}

// Research again starts from what the last run kept: it reads no page
// of the trail again and keeps the facts found.
func TestResearchAgainStartsWhereTheLastRunStopped(t *testing.T) {
	t.Parallel()
	s, items := story()
	read := pages{"https://github.com/ethereum/pm/issues/1": {Title: "Devnet 3", Text: "The call agreed devnet 3 ships nine EIPs and starts Monday."}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		if strings.Contains(user, "github.com") {
			return `{"facts":[{"quote":"devnet 3 ships nine EIPs","answers":[]}],"links":[],"note":"the call"}`
		}
		return `{"facts":[],"links":[],"note":"x"}`
	}}
	// Each run says when it started, and each page which run read it and
	// when, for the story's pane.
	at := time.Date(2026, 12, 17, 13, 6, 0, 0, time.UTC)
	// The pane hears each page as it is read and as it is kept, and the
	// model's work after the pages of a turn.
	var reading, steps []string
	var kept []store.Read
	run := Run{
		Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return at },
		Doing: func(step, link string) {
			steps = append(steps, step)
			if step == StepReading {
				reading = append(reading, link)
			}
		},
		Kept: func(r store.Read) { kept = append(kept, r) },
	}
	first, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) == 0 || !reflect.DeepEqual(kept, first.Trail) || len(reading) != len(kept) || reading[0] != kept[0].Link {
		t.Errorf("heard reading %q and kept %+v, the trail is %+v", reading, kept, first.Trail)
	}
	if i := slices.Index(steps, StepSorting); i < 1 || steps[i-1] != StepReading || i+1 >= len(steps) || steps[i+1] != StepPlanning {
		t.Errorf("heard the steps %q, want a page read, then the facts sorted, then the next pages planned", steps)
	}
	notes := m.asks["note"]
	s.Research = &first
	s.Note = "When does it reach mainnet?"
	second, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if m.asks["note"] != notes || len(second.Facts) != 1 || second.Runs != 2 || len(first.Questions) != 2 {
		t.Errorf("noted %d pages again, facts %+v, runs %d, the first run's questions %d", m.asks["note"]-notes, second.Facts, second.Runs, len(first.Questions))
	}
	if q := second.Questions[0]; !q.Note || q.Text != "When does it reach mainnet?" {
		t.Errorf("first question %+v, want Tim's note first", q)
	}
	if len(second.Ran) != 2 || !second.Ran[0].Start.Equal(at) || len(first.Ran) != 1 {
		t.Errorf("the runs say %+v, the first %+v, want two starts", second.Ran, first.Ran)
	}
	for _, r := range second.Trail {
		if r.Run != 1 || !r.At.Equal(at) {
			t.Errorf("page %+v, want read by run 1 at %v", r, at)
		}
	}
}

// A run of research searches the web once for a question the story raised
// that it could not answer, before its last turn, so its drafts are
// written from the answer too and it takes no turn more. What the search
// found is read before the links left, though they stood there first.
func TestAQuestionLeftOpenIsSearchedForBeforeTheLastTurn(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Research = &store.Research{Runs: 1, Questions: []store.Question{
		{ID: 1, Text: "Who runs devnet 3?", Own: true, State: store.QuestionDead, Pages: 2, Dead: 2},
		{ID: 2, Text: "When did devnet 2 end?", Own: true, State: store.QuestionAnswered},
		{ID: 3, Text: "Asked no more", Own: true, State: store.QuestionAside},
		{ID: 4, Text: "Did my friend say this first?", Note: true, State: store.QuestionDead},
	}}
	// Eight questions of Settings give the run pages enough for every
	// turn, and keep their leads.
	var asked, ids []string
	for i := range 8 {
		asked = append(asked, fmt.Sprintf("Compared to what, %d?", i))
		ids = append(ids, fmt.Sprintf(`{"question":%d,"links":[1,2,3,4,5,6,7,8]}`, 5+i))
	}
	plan := func(user string) string {
		return `{"open":[` + strings.Join(append(slices.Clone(ids), answered(user, 1, "testing team")), ",") + `],"own":[]}`
	}
	read := pages{}
	for i := range 20 {
		link := fmt.Sprintf("https://devnet%d.example/p", i)
		read[link] = Page{Title: "Devnet 3", Text: fmt.Sprintf("Devnet 3 has client number %d on it.", i)}
		items[0].Links = append(items[0].Links, link)
	}
	const team, forum = "https://relays.example/who", "https://forum.example/who"
	read[team] = Page{Title: "Devnet 3", Text: "The testing team of the foundation runs devnet 3 on its own machines."}
	read[forum] = Page{Title: "Devnet 3", Text: "We, the testing team, run devnet 3 from our own racks."}
	m := &model{narrow: keepAll, plan: plan, note: func(user string) string {
		for _, says := range []string{"The testing team of the foundation runs devnet 3", "We, the testing team, run devnet 3"} {
			if strings.Contains(user, says) {
				return `{"facts":[{"quote":"` + says + `","answers":[1]}],"links":[],"note":"who runs it"}`
			}
		}
		if i := strings.Index(user, "Devnet 3 has client number"); i >= 0 {
			return `{"facts":[{"quote":"` + strings.SplitN(user[i:], ".", 2)[0] + `","answers":[]}],"links":[],"note":"a client"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	var mu sync.Mutex
	var order []string
	turns, searches := 0, 0
	run := Run{Model: m.ask, Questions: asked, Told: func(Turn) { turns++ },
		Read: func(ctx context.Context, link string) (Page, error) {
			mu.Lock()
			defer mu.Unlock()
			order = append(order, link)
			return read.read(ctx, link)
		},
		Seek: func(_ context.Context, found store.Research, open []store.Question, fresh func(string) bool) []store.Lead {
			searches++
			if turns != maxTurns-1 || len(open) != 2 || !open[0].Reason || open[1].ID != 1 || len(found.Facts) == 0 {
				t.Errorf("searched after %d turns for %+v with %d facts, want the one for the reason and the one question left before the last turn", turns, open, len(found.Facts))
			}
			if fresh(order[0]) || fresh(order[0]+"?utm_source=exa") || !fresh(team) {
				t.Error("a page read is said to be new, or a new one read")
			}
			order = append(order, "searched")
			return []store.Lead{{Link: team, Step: 1, For: []int{1}}, {Link: forum + "#top", Step: 1, For: []int{1}}}
		},
	}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if searches != 1 || c.Turns != maxTurns || c.Sought != 2 {
		t.Fatalf("%d searches gave %d pages over %d turns, want one search and no turn more", searches, c.Sought, c.Turns)
	}
	var after []string
	for _, r := range res.Trail {
		if r.Turn == maxTurns {
			after = append(after, r.Link)
		}
	}
	if len(after) != perTurn || !slices.Contains(after[:2], team) || !slices.Contains(after[:2], forum) {
		t.Errorf("the last turn read %q, want the two pages found first, of %d", after, perTurn)
	}
	if q := res.Questions[0]; q.State != store.QuestionAnswered {
		t.Errorf("the question is %+v, want it answered", q)
	}
	var from []string
	for _, f := range c.Answer {
		from = append(from, f.Page)
	}
	if slices.Sort(from); !slices.Equal(from, []string{forum, team}) {
		t.Errorf("the answer is from %q, want the two pages searched for", from)
	}
}

// No turn reads what the last one would plan, so it is not asked for
// links or for questions of the story's own, only which questions its
// facts answer, and that still closes them. A question it leaves open
// stays open while links are left, which the drafts are not told as not
// found.
func TestTheLastTurnPlansNothingNobodyReads(t *testing.T) {
	t.Parallel()
	s, items := story()
	read := pages{}
	for i := range 20 {
		link := fmt.Sprintf("https://devnet%d.example/p", i)
		read[link] = Page{Title: "Devnet 3", Text: fmt.Sprintf("Devnet 3 has client number %d on it.", i)}
		items[0].Links = append(items[0].Links, link)
	}
	var asked []string
	for i := range 8 {
		asked = append(asked, fmt.Sprintf("Compared to what, %d?", i))
	}
	var plans, checks []string
	m := &model{narrow: keepAll, note: func(user string) string {
		i := strings.Index(user, "Devnet 3 has client number")
		if i < 0 {
			return `{"facts":[],"links":[],"note":"nothing"}`
		}
		return `{"facts":[{"quote":"` + strings.SplitN(user[i:], ".", 2)[0] + `","answers":[]}],"links":[],"note":"a client"}`
	}, plan: func(user string) string {
		plans = append(plans, user)
		return noPlan(user)
	}, check: func(user string) string {
		checks = append(checks, user)
		return `{"open":[{"question":2,"says":"yes","facts":[1,2]}]}`
	}}
	var steps []string
	run := Run{Model: m.ask, Read: read.read, Questions: asked, Doing: func(step, _ string) { steps = append(steps, step) }}
	prior := store.Research{Runs: 1}
	for i, q := range asked {
		prior.Questions = append(prior.Questions, store.Question{ID: i + 1, Text: q, State: store.QuestionOpen})
	}
	for i := range 20 {
		prior.Frontier = append(prior.Frontier, store.Lead{Link: fmt.Sprintf("https://devnet%d.example/p", i), Step: 1, For: []int{2, 3, 4, 5, 6, 7, 8}})
	}
	s.Research = &prior
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if c.Turns != maxTurns || len(plans) != maxTurns-1 || len(checks) != 1 {
		t.Fatalf("%d turns made %d plans and %d checks, want a plan after each turn but the last, and one check", c.Turns, len(plans), len(checks))
	}
	if !strings.Contains(plans[0], "https://devnet") || strings.Contains(checks[0], "https://") || !strings.Contains(checks[0], "Compared to what, 1?") || !strings.Contains(checks[0], "Devnet 3 has client number") {
		t.Errorf("the check was shown %q, want the questions and the facts, and no link", checks[0])
	}
	if q := res.Questions[1]; q.State != store.QuestionAnswered || c.Closed != 1 {
		t.Errorf("the question the check answered is %+v, %d closed", q, c.Closed)
	}
	if len(res.Frontier) == 0 || res.Questions[2].State != store.QuestionOpen {
		t.Errorf("a question with links left for it is %+v with %d links left, want it open", res.Questions[2], len(res.Frontier))
	}
	if last := steps[len(steps)-1]; last != StepSorting {
		t.Errorf("the last step said is %q, want %q, since no page is planned", last, StepSorting)
	}
}

// A question no link is left for is not found after the last turn as after
// any other, so the drafts are told no page answered it, though this turn
// picks no links. With no question open it asks the model nothing.
func TestAQuestionLeftAfterTheLastTurnIsNotFound(t *testing.T) {
	t.Parallel()
	for name, turn := range map[string]int{"a turn that planned": 2, "the last": maxTurns} {
		st := &state{res: &store.Research{Questions: []store.Question{{ID: 1, Text: "Who?", State: store.QuestionOpen}}, Frontier: []store.Lead{{Link: "https://a.example/1", Step: 1}}}}
		if st.settle(turn); st.res.Questions[0].State != store.QuestionUnfound {
			t.Errorf("after %s the question is %s, want it not found", name, st.res.Questions[0].State)
		}
	}
	m := &model{plan: noPlan}
	st := &state{res: &store.Research{Questions: []store.Question{{ID: 1, Text: "Who?", State: store.QuestionAnswered}}}}
	if n, err := (Run{Model: m.ask}).check(context.Background(), st); n != 0 || err != nil || m.asks["check"] != 0 {
		t.Errorf("with nothing open the model was asked %d times and closed %d, %v", m.asks["check"], n, err)
	}
}

// The turn that reads the pages searched for reads what the user's note
// asks beside them, before what the questions of Settings ask, and
// explores nothing.
func TestTheNoteKeepsItsPagesBesideThoseSearchedFor(t *testing.T) {
	t.Parallel()
	res := &store.Research{Questions: []store.Question{
		{ID: 1, Text: "Compared to what?", State: store.QuestionOpen},
		{ID: 2, Text: "What does Ada say?", Note: true, State: store.QuestionOpen},
		{ID: 3, Text: "Who runs devnet 3?", Own: true, State: store.QuestionOpen},
	}, Frontier: []store.Lead{
		{Link: "https://github.com/a/b/pull/1", For: []int{1}}, {Link: "https://github.com/a/b/pull/2", For: []int{1}},
		{Link: "https://branch.example/x"},
		{Link: "https://ada.example/1", Step: 2, For: []int{2}}, {Link: "https://ada.example/2", Step: 2, For: []int{2}},
		{Link: "https://found.example/1", Step: 1, For: []int{3}}, {Link: "https://found.example/2", Step: 1, For: []int{3}},
	}}
	st := &state{res: res, sought: map[string]bool{"https://found.example/1": true, "https://found.example/2": true}}
	var got []string
	for _, p := range st.pick(perTurn, false) {
		got = append(got, p.lead.Link)
	}
	if want := []string{"https://found.example/1", "https://found.example/2", "https://ada.example/1", "https://ada.example/2"}; !slices.Equal(got, want) {
		t.Errorf("the turn reads %q, want %q", got, want)
	}
}

// A run that would stop sooner searches then, whatever stops it, and
// reads what was found. With nothing found it stops as it would have.
func TestARunThatStopsSoonerSearchesFirst(t *testing.T) {
	t.Parallel()
	const found = "https://relays.example/who"
	dead := store.Question{ID: 1, Text: "Who runs devnet 3?", Own: true, State: store.QuestionDead, Pages: 2, Dead: 2}
	for _, c := range []struct {
		stopped string
		links   int
		ask     []string
	}{
		// The question closed before opens anew, and two pages that give
		// nothing close it again.
		{StopComplete, 2, nil},
		{StopNoLead, 0, []string{"What exactly happened?"}},
		{StopProgress, 20, []string{"What exactly happened?", "Compared to what?", "Why this way?"}},
		{StopPages, 20, []string{"What exactly happened?"}},
	} {
		for _, finds := range []bool{true, false} {
			t.Run(fmt.Sprint(c.stopped, " ", finds), func(t *testing.T) {
				t.Parallel()
				s, items := story()
				items[0].Links = nil
				s.Research = &store.Research{Runs: 1, Questions: []store.Question{dead}}
				read := pages{found: {Title: "Devnet 3", Text: "The testing team of the foundation runs devnet 3."}}
				for i := range c.links {
					link := fmt.Sprintf("https://devnet%d.example/p", i)
					read[link] = Page{Title: "Devnet 3", Text: fmt.Sprintf("Page %d on devnet 3 says nothing.", i)}
					items[0].Links = append(items[0].Links, link)
				}
				m := &model{narrow: keepAll, plan: func(user string) string {
					if c.links == 0 {
						return noPlan(user)
					}
					// Every question keeps a lead, so none is closed as not
					// found and the run ends for the reason named.
					return `{"open":[{"question":2,"links":[1,2,3,4,5,6,7,8]},{"question":3,"links":[1,2,3,4,5,6,7,8]},{"question":4,"links":[1,2,3,4,5,6,7,8]}],"own":[]}`
				}, note: func(user string) string {
					if strings.Contains(user, "The testing team") {
						return `{"facts":[{"quote":"The testing team of the foundation runs devnet 3","answers":[1]}],"links":[],"note":"who"}`
					}
					if i := strings.Index(user, "Page "); c.stopped == StopPages && i >= 0 {
						// A page that gives a fact closes no question as dead.
						return `{"facts":[{"quote":"` + strings.SplitN(user[i:], ".", 2)[0] + `","answers":[]}],"links":[],"note":"x"}`
					}
					return `{"facts":[],"links":[],"note":"nothing"}`
				}}
				if c.stopped == StopComplete {
					// The run before read the story's own page and answered the
					// question every story has for its reason, so all it has
					// left is the one question and its two pages.
					s.Research.Trail = []store.Read{{Link: items[0].URL, Facts: 1, Turn: 1}}
					s.Research.Questions = append(slices.Clone(s.Research.Questions), store.Question{ID: 2, Reason: true, State: store.QuestionAnswered})
				}
				searches, turns := 0, 0
				res, got, err := (Run{Model: m.ask, Read: read.read, Questions: c.ask, Told: func(Turn) { turns++ },
					Seek: func(context.Context, store.Research, []store.Question, func(string) bool) []store.Lead {
						searches++
						// A run stops for want of progress after two turns.
						if turns >= maxTurns-1 && c.stopped != StopProgress {
							t.Errorf("searched after %d turns, want the run to stop sooner", turns)
						}
						if !finds {
							return nil
						}
						return []store.Lead{{Link: found, Step: 1, For: []int{1}}}
					}}).Research(context.Background(), s, items)
				if err != nil {
					t.Fatal(err)
				}
				was := slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == found })
				if searches != 1 || was != finds || got.Turns > maxTurns {
					t.Errorf("%d searches, the page read %v, %d turns", searches, was, got.Turns)
				}
				if !finds && got.Stopped != c.stopped {
					t.Errorf("stopped %q, want %q", got.Stopped, c.stopped)
				}
				// One retelling answers nothing, so the question stays unanswered.
				if len(got.Answer) != 0 {
					t.Errorf("counted as answered by %+v", got.Answer)
				}
			})
		}
	}
}

// A question the story raises must grow from a fact of the file, serve
// a research question, differ from every question asked before, and ask
// something.
func TestAQuestionTheStoryRaisesIsChecked(t *testing.T) {
	t.Parallel()
	s, items := story()
	m := &model{narrow: keepAll, note: func(user string) string {
		if strings.Contains(user, "news.example") {
			return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[]}],"links":[],"note":"post"}`
		}
		return `{"facts":[],"links":[],"note":"x"}`
	}, plan: func(string) string {
		return `{"open":[],"own":[` +
			`{"text":"Which clients joined devnet 3 first?","serves":1,"from":1,"guess":"Geth","links":[]},` +
			`{"text":"Devnet 3 has two engineers.","serves":1,"from":1,"guess":"Two of the team","links":[]},` +
			`{"text":"What exactly happened here?","serves":1,"from":1,"guess":"","links":[]},` +
			`{"text":"Who pays for the devnet?","serves":9,"from":1,"guess":"","links":[]},` +
			`{"text":"Why Monday?","serves":1,"from":77,"guess":"","links":[]}]}`
	}}
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	var own []string
	for _, q := range res.Questions {
		if q.Own {
			own = append(own, q.Text)
		}
	}
	if len(own) != 1 || own[0] != "Which clients joined devnet 3 first?" {
		t.Errorf("the story's own questions %q, want only the one that is new, serves and grows from a fact", own)
	}
}

// The file drafting reads names each fact's kind of page, the page's
// own words for it, and what was not found, but never that no page gave the
// reason of the story, which the drafts told to the readers.
func TestTheFileNamesWhereEachFactComesFrom(t *testing.T) {
	t.Parallel()
	res := &store.Research{Core: "Devnet 3 started", Facts: []store.Fact{{ID: 1, Says: "It holds nine EIPs", Page: "https://github.com/x/y", Kind: KindCode, Quote: "nine EIPs are included"}},
		Questions: []store.Question{{ID: 1, Text: "Compared to what?", State: store.QuestionUnfound}, {ID: 2, Text: "Why did this happen?", Reason: true, State: store.QuestionUnfound}}}
	got := stories.ResearchFile(res)
	if !strings.Contains(got, "- (repository) It holds nine EIPs") || !strings.Contains(got, "Not found: Compared to what?") ||
		!strings.Contains(got, `  The page: "nine EIPs are included"`) || strings.Contains(got, "Why did this happen?") {
		t.Errorf("file %q", got)
	}
	if stories.ResearchFile(&store.Research{}) != "" || stories.ResearchFile(nil) != "" {
		t.Error("a file with no fact is no file")
	}
}

// A reason keeps the two sentences its page has right before it, without
// which "the rescue team had to outbid it" says of nobody who they are, the
// post behind Titan Builder's fees of 18 December 2026. Long ones are left
// out rather than cut.
func TestAReasonKeepsWhatThePageSaysRightBeforeIt(t *testing.T) {
	t.Parallel()
	const first, second, reason = "A whitehat team competed against the attacker's bot.", "The bot pays up to 99.5% of the balance.", "The rescue team had to outbid it."
	long := "It " + strings.Repeat("really ", 60) + "ends."
	for _, c := range []struct{ name, text, want string }{
		{"two sentences", "I own two validators. " + first + " " + second + " " + reason + " Titan built the block.", first + " " + second},
		{"one sentence", first + " " + reason, first},
		{"the first of the page", reason + " " + first, ""},
		{"a long one", long + " " + second + " " + reason, second},
		{"a table before it", "# Rates\n- " + second + "\n|| Chain | Loss\n| Base | $1m\n" + reason, ""},
		{"an entry before it", "# Rates\n- " + second + "\n" + reason, "Rates " + second},
		{"a heading before it", first + " " + second + " Why now | " + reason, first + " " + second},
	} {
		lines := linesOf("", c.text)
		n := slices.IndexFunc(lines, func(l line) bool { return strings.HasSuffix(l.text, reason) })
		if got := before(lines, n+1); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestLinksAreKeptOnePerPage(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"https://www.Blog.example/a/?utm_source=x&id=2#top": "https://blog.example/a?id=2",
		"http://x.com/v/status/1?s=20":                      "https://x.com/v/status/1",
		"https://x.com/v/status/1/photo/2":                  "https://x.com/v/status/1",
		"https://twitter.com/v/status/1/video/1":            "https://twitter.com/v/status/1",
		"https://x.com/v/photo/1":                           "https://x.com/v/photo/1",
		"https://example.org/":                              "https://example.org/",
		"mailto:a@example.org":                              "",
		"https://user:pw@example.org/":                      "",
	} {
		if got := clean(in); got != want {
			t.Errorf("clean(%q) = %q, want %q", in, got, want)
		}
	}
	for link, want := range map[string]string{
		"https://github.com/ethereum/EIPs/pull/1":                                KindCode,
		"https://eips.ethereum.org/EIPS/eip-7928":                                KindSpec,
		"https://ethresear.ch/t/x/1":                                             KindForum,
		"https://governance.aave.com/t/x":                                        KindForum,
		"https://x.com/a/status/1":                                               KindPost,
		"https://explorer.neynar.com/0x1a2b3c4d5e6f708192a3b4c5d6e7f80912345678": KindPost,
		"https://blog.lido.fi/x":                                                 KindBlog,
		"https://coindesk.com/x":                                                 KindNews,
		"https://www.coingecko.com/en/coins/rarible":                             KindDashboard,
	} {
		if got := KindOf(link); got != want {
			t.Errorf("KindOf(%q) = %q, want %q", link, got, want)
		}
	}
	if !quoted("It ships, on Monday: nine EIPs.", "ships on monday nine") || quoted("It ships on Monday", "ships Tuesday") || quoted("a b c", "a b") {
		t.Error("quoted reads words wrong")
	}
}

// quoted says text holds quote, word for word, ignoring case and
// punctuation, and that it is at least 3 words: the tests' own check
// that a fact kept is on its page, read apart from linesOf.
func quoted(text, quote string) bool {
	q := stories.Words(quote)
	if len(q) < 3 {
		return false
	}
	return strings.Contains(" "+strings.Join(stories.Words(text), " ")+" ", " "+strings.Join(q, " ")+" ")
}

// A line the model points at is a whole sentence of the page, so a fact
// keeps what it is about. On Tim's Mac research kept "which Sepolia and
// Hoodi have and mainnet gets on 26 January 2027" of the Rattle client's
// page, and its drafts said the client reaches mainnet then, when Amsterdam
// does, report of 21 December 2026, issue 397.
func TestALineOfAPageIsAWholeSentence(t *testing.T) {
	t.Parallel()
	long := "The attacker stole 40 ETH and 2 Bored Apes " + strings.Repeat("and more of the same kind ", 16) + "and left 7 Punks"
	points := []string{
		"Buterin discussed the role of artificial intelligence in decentralized governance in an interview on the stage of a conference that was held in the spring of the year",
		"He rejected giving such a model access to the root of the chain, since it could be exploited and would act by itself, with nobody there who could still stop it",
		"A summary of a person in 10,000 tokens would fail to capture what that person wants, he argued, if a model were to use it to vote in the name of the person"}
	for _, c := range []struct {
		text string
		want []string
	}{
		{"Quickstart · How it works · Contributing eth-rattle checks blocks under the rules of every fork to Amsterdam, which mainnet gets on 26 January 2027. For test networks, it also has Bogota.", []string{
			"Quickstart How it works Contributing eth-rattle checks blocks under the rules of every fork to Amsterdam, which mainnet gets on 26 January 2027.",
			"For test networks, it also has Bogota."}},
		{"The U.S. Treasury said on Monday that the pool held $4.28 million. Then it fell.", []string{
			"The U.S. Treasury said on Monday that the pool held $4.28 million.", "Then it fell."}},
		// A heading and a cell go before the line under them, and what
		// holds no word is no line.
		{"Fees\n—\nThe rollup charges a tenth of a cent for each transfer.\nTotal value locked\n$5m", []string{
			"Fees The rollup charges a tenth of a cent for each transfer.", "Total value locked $5m"}},
		// A list's number goes with what it counts.
		{"The apps with the most: 1. Frax Swap, with $4,145 of fees in a day.", []string{
			"The apps with the most: 1. Frax Swap, with $4,145 of fees in a day."}},
		// The key points of a news page have no full stops, and together
		// they are longer than a fact may be.
		{"Outputs 1 " + points[0] + " 2 " + points[1] + " 3 " + points[2], []string{"Outputs", points[0], points[1], points[2]}},
		{points[0] + " 1. " + points[1] + " 1. " + points[2], points},
		// A number that counts no entry stays with its words.
		{long, []string{long}},
		{"", nil},
	} {
		if got := textsOf(linesOf("", c.text)); !slices.Equal(got, c.want) {
			t.Errorf("the lines of %q are %q, want %q", c.text, got, c.want)
		}
	}
}

// A line is a fact only as a whole sentence of the page: a run of text with
// no end is a table or a menu, and a row of a table has a number beside the
// wrong name, the numbers of RISE before the name of Base here.
func TestOnlyASentenceIsAFact(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, text string
		want       bool
	}{
		{"a sentence", "On April 18, 2026, an attacker took 116,500 rsETH, about $290 million, from the bridge in 3 steps.", true},
		{"a headline", "Tokenized Stocks Hit $4.6B, Yet US Issuers Hold Just $190M", true},
		{"a sentence of numbers", "The attacker drained 4.3B $TAC, 439K $USDT, 5.55 $cbBTC, 107 $WETH and 130K $USDT0.", true},
		{"a sentence of dates", "Anonick's CFTC term ends June 19, 2031, while Rowland's ends April 13, 2028.", true},
		{"a row", "188.53+41.4% 603.98 on 21 Aug 2026 847.46 M+5.23% 1.00 3 Base Chain Base Chain Optimistic Rollup This project is based on OP Stack's code base.", false},
		{"cells", "Ethereum $478.47m Arbitrum $128.08m Sui $59.45m Plasma $22.46m Base $13.04m", false},
		{"a run of text", "Aave v4 goes live on mainnet today, " + strings.Repeat("and more of the pools move over ", 20) + "by May.", false},
	} {
		if got := factOf(c.text); (got != "") != c.want || c.want && got != c.text {
			t.Errorf("%s: %q, want a fact %t", c.name, got, c.want)
		}
	}
	for _, n := range []int{-1, 0, 2} {
		if _, ok := lineAt(linesOf("", "Client teams started devnet 3."), n); ok {
			t.Errorf("line %d can be a fact, and the page has none such", n)
		}
	}
}

// A page whose facts were lost on their way, a line it does not have or
// a row of a table, is not one with nothing to say: it closes no
// question and is counted, where before such a page was dead with nothing
// said, and two of them closed a question for good.
func TestAPageWhoseFactsWereLostClosesNoQuestion(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, note, why string
		reason          string
		lost, dead      int
		state           string
	}{
		// The question every story has for its reason is answered but in the
		// third, so both pages are read for the other.
		{"lost", `{"facts":[{"line":99,"answers":[1]}],"links":[],"note":"x"}`, `{"why":[]}`, store.QuestionAnswered, 2, 0, store.QuestionOpen},
		{"nothing to say", `{"facts":[],"links":[],"note":"x"}`, `{"why":[]}`, store.QuestionAnswered, 0, 2, store.QuestionDead},
		{"a reason lost", `{"facts":[],"links":[],"note":"x"}`, `{"why":[{"line":99,"kind":"reason"}]}`, store.QuestionOpen, 2, 0, store.QuestionOpen},
	} {
		s, items := story()
		s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 9, Text: "Why did this happen?", Reason: true, State: c.reason}}}
		items[0].Links = []string{"https://a.example/devnet-3"}
		read := pages{items[0].Links[0]: {Title: "Devnet 3", Text: "Devnet 3 runs on machines of its own."}}
		var lost, dead int
		m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return c.note }, why: func(string) string { return c.why }}
		res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"},
			Told: func(t Turn) { lost, dead = lost+t.Lost, dead+t.Dead }}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		q := res.Questions[slices.IndexFunc(res.Questions, func(q store.Question) bool { return !q.Reason })]
		if lost != c.lost || dead != c.dead || q.State != c.state {
			t.Errorf("%s: %d facts lost, %d pages dead, the question %s, want %d, %d and %s", c.name, lost, dead, q.State, c.lost, c.dead, c.state)
		}
	}
}

// Research pressed again asks a question again whose pages gave nothing,
// as it does one not found: closed for good, only a new note or a web
// search could open it.
func TestResearchAgainAsksAQuestionWhosePagesGaveNothing(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: "Who runs devnet 3?", Own: true, State: store.QuestionDead, Pages: 2, Dead: 2}}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		if strings.Contains(user, "1. Who runs devnet 3?") {
			return `{"facts":[{"quote":"Client teams started devnet 3 on Monday","answers":[1]}],"links":[],"note":"who"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	res, _, err := Run{Model: m.ask, Read: pages{}.read}.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if q := res.Questions[0]; q.Dead != 0 || len(q.Answer) != 1 {
		t.Errorf("the question is %+v, want it asked again and answered in part", q)
	}
}

// A line named twice is one fact, which answers one question,
// as every fact does.
func TestALineNamedTwiceIsOneFact(t *testing.T) {
	t.Parallel()
	s, items := story()
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		if strings.Contains(user, "Page: https://news.example/devnet") {
			return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[1]},` +
				`{"quote":"with every change of the fork","answers":[2]}],"links":[],"note":"a news post"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?", "What changes?"}, Now: func() time.Time { return day }}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Facts) != 1 {
		t.Fatalf("facts %+v, want the one sentence once", res.Facts)
	}
	for _, q := range res.Questions {
		if q.Text == "What changes?" && len(q.Answer) != 0 {
			t.Errorf("the line named again answered %q too", q.Text)
		}
	}
}

// Whatever a page says, its lines hold every word of it, in order, and none
// is empty. The numbers are left out: an entry of a list loses its own.
func textsOf(lines []line) []string {
	var out []string
	for _, l := range lines {
		out = append(out, l.text)
	}
	return out
}

// An entry and a row, as the page reader lays them out, are facts that say
// what they are of: the page, the heading over them and each number's
// column. Before, research could keep no number of a table, issue 600.
func TestARowIsAFactThatNamesItsNumbers(t *testing.T) {
	t.Parallel()
	const none = ""
	long := strings.Repeat("a long name ", 20)
	for _, c := range []struct {
		name, title, text string
		want              []string
	}{
		{"a table", "Activity - ETHBEAT", "# Activity\n|| # | — | Name | Past day UOPS 7D | Max UOPS\n| 2 | — | RISE | 255.26 −14.7% | 603.98 on 21 Aug 2026\n| 3 | — | Base Chain | 189.70 +21.4% | —",
			[]string{none, none, "Activity, RISE, Past day UOPS 7D: 255.26 −14.7%, Max UOPS: 603.98 on 21 Aug 2026", "Activity, Base Chain, Past day UOPS 7D: 189.70 +21.4%"}},
		{"numbers under a heading", "Uniswap TVL, Fees & Volume - DefiLlama", "# Uniswap ($UNI)\n* Total Value Locked $2.66b\n## Fees by chain\n* Base $14.13m\n# Uniswap ($UNI)\n* Audits 9",
			[]string{none, "Uniswap ($UNI): Total Value Locked $2.66b", none, "Uniswap ($UNI), Fees by chain: Base $14.13m", none, "Uniswap ($UNI): Audits 9"}},
		{"entries under a line with a colon", "", "The losses of the week by cause:\n- Phishing: $1M\n- Two exchanges lost their keys to the same group, and one of them closed.",
			[]string{"The losses of the week by cause:", "The losses of the week by cause: Phishing: $1M", "Two exchanges lost their keys to the same group, and one of them closed."}},
		{"entries that leave to the page of whom they are", "Base Metrics Dashboard | growthepie", "# Key facts\n- Daily transactions: 15.5M, up 25.2% week over week.\n- Fees paid by users: $94.2K, up 10.3% week over week.",
			[]string{none, "Base Metrics Dashboard, Key facts: Daily transactions: 15.5M, up 25.2% week over week.", "Base Metrics Dashboard, Key facts: Fees paid by users: $94.2K, up 10.3% week over week."}},
		{"a name and a number that only follow each other", "", "Cleared monthly\n$1B\nUsers", []string{none, none}},
		{"a list's sums in lines of their own", "", "4.\nRonin Network\n$624,000,000 | 03/23/2022\n5.\nPoly Network\n$611,000,000 | 08/10/2021\nThe bridge of BNB Chain was attacked by one who forged a proof.",
			[]string{none, none, none, none, "The bridge of BNB Chain was attacked by one who forged a proof."}},
		{"all the headings over a number", "Protocol report", "## 2025\n### Revenue\n- Fees: $5m\n## 2026 (planned)\n### Revenue\n|| Item | Cost\n| Staff | $9m",
			[]string{none, "Protocol report, 2025, Revenue: Fees: $5m", none, none, "Protocol report, 2026 (planned), Revenue, Staff, Cost: $9m"}},
		{"rows whose names begin with a number", "ETF flows", "|| — | ETHA | Total\n| 24 Dec 2026 | 0.0 | 36.4\n|| # | Name | Volume\n| 1 | 1inch | $5m\n|| Version | Support\n| 26.04 LTS | May 2031",
			[]string{none, "ETF flows, 24 Dec 2026, ETHA: 0.0, Total: 36.4", none, "ETF flows, Name: 1inch, Volume: $5m", none, "ETF flows, Version: 26.04 LTS, Support: May 2031"}},
		{"a row named by a column that is not its first", "", "|| Price | Token\n| $5 | Aero", []string{none, "Token: Aero, Price: $5"}},
		{"a row whose numbers nothing names", "", "|| Name | Fees\n| Base | $5m\n|- Ink | 12,345,678", []string{none, "Base, Fees: $5m", none}},
		{"tickers and sums in turn", "", "USDT $44.48 M USDC $36.63 M ETH $13.41 M\nHoldings: ETH USDC $44m $36m", []string{none, none}},
		{"headlines of other news", "Aave pauses markets - News", "# Aave pauses markets\n- Binance Hacked For $6 Billion In October 2026\n- Bitcoin Falls to $60K\n# Read more\n- Bitcoin Falls to $60K",
			[]string{none, "Binance Hacked For $6 Billion In October 2026", "Bitcoin Falls to $60K", none, "Read more: Bitcoin Falls to $60K"}},
		{"a number with a time of its own", "Aave V3", "# Aave V3\n## Fees (30d)\n* Fees (7d) $5.97m\n* Volume (7d) $8m\n* Ethereum $4m\n### Fees (24h)\n* Ethereum $715,816",
			[]string{none, "Aave V3: Fees (7d) $5.97m", "Aave V3, Fees: Volume (7d) $8m", "Aave V3, Fees (30d): Ethereum $4m", none, "Aave V3, Fees (24h): Ethereum $715,816"}},
		{"one number for many names", "Aave V3", "## TVL by chain\n* Ethereum $11.105b\n* Base $393.81m\n* Arbitrum $368.07m\n# Key Metrics\n* Fees (30d) $79.88m\n* Fees (7d) $5.97m\n* Users 5k",
			[]string{none, "Aave V3, TVL by chain: Ethereum $11.105b, Base $393.81m, Arbitrum $368.07m", none, "Aave V3, Key Metrics: Fees (30d) $79.88m", "Aave V3, Key Metrics: Fees (7d) $5.97m", "Aave V3, Key Metrics: Users 5k"}},
		{"facts kept of a page before", "", "= Base, DEX Volume (24h): $558.31m, DEX Volume (7d): $3.721b, Change (7d): -15.40%, DEX Volume (30d): $25.135b\n= Ink, Key Metrics: RWA Active AUM $35.4m",
			[]string{"Base, DEX Volume (24h): $558.31m, DEX Volume (7d): $3.721b, Change (7d): -15.40%, DEX Volume (30d): $25.135b", "Ink, Key Metrics: RWA Active AUM $35.4m"}},
		{"a row that names nothing", "", "|| Name | Fees\n| 3 | $5m", []string{none, none}},
		{"a row with no columns", "", "| Base | $5m", []string{none}},
		{"a row of another table", "", "|| Name | Fees\n| Base | $5m | 3", []string{none, none}},
		{"a row longer than a fact", "", "|| Name | Fees | About | Users\n| Base | $5m | " + long + long + "| 7", []string{none, "Base, Fees: $5m"}},
	} {
		var got []string
		for _, l := range linesOf(c.title, c.text) {
			got = append(got, l.fact)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the facts are %q, want %q", c.name, got, c.want)
		}
	}
}

func FuzzLinesOf(f *testing.F) {
	f.Add("Docs · The U.S. pool held $4.28 million. Then it fell.\nNext")
	f.Add("Outputs 1 " + strings.Repeat("Buterin spoke at a talk about it and more ", 8) + "2 He said (3) no 4) The end")
	f.Add("# Fees (30d)\n- Base $14.13m\n#\n|| Name | Fees\n| Base | $5m\n| Ink\nThe top:\n- Aero, which moved to Base.")
	f.Add("### a\n# b\n* USDT $4\n|- Ink | $2m | 7\n= A fact.\n##\n4.\nRonin\n$6 | 03/23/2022\n5.\nPoly")
	f.Add("a. b! c? d\ne · f • g | h" + strings.Repeat(" Word 1", 100) + strings.Repeat("x", 900))
	f.Fuzz(func(t *testing.T, text string) {
		var all []string
		for _, l := range linesOf("Base - ETHBEAT", text) {
			if l.text == "" {
				t.Errorf("a line with nothing in it of %q", text)
			}
			if utf8.RuneCountInString(l.fact) > sentenceMost {
				t.Errorf("the fact %q is too long", l.fact)
			}
			all = append(all, l.text)
		}
		bare := func(s string) string {
			return strings.Map(func(r rune) rune {
				if unicode.IsLetter(r) {
					return r
				}
				return -1
			}, s)
		}
		if got, want := bare(strings.Join(all, " ")), bare(text); got != want {
			t.Errorf("the lines hold %q, want %q", got, want)
		}
	})
}

// Whatever the model answers, a run ends without a panic, and every fact
// it keeps is one its page states.
func FuzzARunOnAnyAnswer(f *testing.F) {
	f.Add(`{"facts":[{"line":1,"answers":[1]}],"links":[{"n":1,"for":[1,99]}],"note":"n"}`,
		`{"core":"c","background":"b","drop":[1,1,-4],"same":[{"id":1,"as":1},{"id":2,"as":1}],"sides":[{"who":"w","says":"s","facts":[1,2]}]}`,
		`{"open":[{"question":1,"says":"yes","facts":[1,5],"links":[0,1,999]}],"own":[{"text":"t?","serves":1,"from":1,"guess":"g","links":[-1]}]}`,
		`{"bridges":[{"fact":1,"tells":"t","thing":"devnet 3","is":"a test network of 9 teams","news":"n","says":"Client teams started devnet 3 on Monday, 40 days before the fork."},{"fact":-1,"tells":"","thing":"","is":"","news":"","says":"Client teams started devnet 3 on Monday."}]}`)
	f.Add("", "null", "[]", `{"bridges":null}`)
	f.Fuzz(func(t *testing.T, note, narrow, plan, bridges string) {
		s, items := story()
		m := &model{note: func(string) string { return note }, narrow: func(string) string { return narrow }, plan: func(string) string { return plan }, bridges: func(string) string { return bridges }}
		read := pages{"https://github.com/ethereum/pm/issues/1": {Text: "The call agreed devnet 3 starts on Monday.", Links: []string{"https://a.example/1", "::"}}}
		res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"}}.Research(context.Background(), s, items)
		if err != nil {
			return
		}
		texts := map[string]string{"https://news.example/devnet": items[0].Text, "https://github.com/ethereum/pm/issues/1": read["https://github.com/ethereum/pm/issues/1"].Text}
		for _, fact := range res.Facts {
			if !quoted(texts[fact.Page], fact.Quote) {
				t.Fatalf("fact %+v is not on its page", fact)
			}
		}
		var held strings.Builder
		held.WriteString(items[0].Title + " " + items[0].Text + "\n")
		listFacts(&held, res.Facts)
		for _, b := range res.Bridges {
			if texts[b.Page] == "" || !stories.Stated(b.Words, held.String()) || utf8.RuneCountInString(b.Words) > saysMost {
				t.Fatalf("the bridge %+v goes to no page read, is too long or states a number no page does", b)
			}
		}
	})
}

// A note written while research runs is a question from its next turn
// on, the first one.
func TestANoteWrittenWhileResearchRunsSteersTheNextTurn(t *testing.T) {
	t.Parallel()
	s, items := story()
	m := &model{narrow: keepAll, note: func(user string) string {
		return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[]}],"links":[],"note":"x"}`
	}, plan: noPlan}
	read := pages{"https://github.com/ethereum/pm/issues/1": {Text: "Client teams started devnet 3 on Monday."}}
	for i := range 6 {
		link := fmt.Sprintf("https://client%d.example/devnet", i)
		read[link] = Page{Text: fmt.Sprintf("Client %d started devnet 3 on Monday.", i)}
		items[0].Links = append(items[0].Links, link)
	}
	var asked []string
	m.note = func(user string) string {
		asked = append(asked, user)
		return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[]}],"links":[],"note":"x"}`
	}
	note := ""
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"},
		Note: func() string { return note }, Told: func(Turn) { note = "Which clients are ready?" }}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if c.Turns < 2 || !res.Questions[0].Note || res.Questions[0].Text != "Which clients are ready?" {
		t.Fatalf("turns %d, first question %+v, want the note asked from the second turn", c.Turns, res.Questions[0])
	}
	if strings.Contains(asked[0], "Which clients are ready?") || !strings.Contains(asked[len(asked)-1], "Which clients are ready?") {
		t.Error("the note reached the pages of the first turn, or not those of the last")
	}
}

// An earlier brief's story about the same thing is read first, from
// what it told its readers, not from the web, and a fact from it says
// it came from that brief.
func TestAnEarlierBriefIsReadFirst(t *testing.T) {
	t.Parallel()
	s, items := story()
	var first string
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		if first == "" {
			first = user
		}
		if strings.Contains(user, "Page: brief:2026-12-12/s1") {
			return `{"facts":[{"quote":"devnet 2 ran for a week","answers":[1]}],"links":[],"note":"the earlier brief"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What is actually new about this?"}, Now: func() time.Time { return day },
		Earlier: []Earlier{{Brief: "2026-12-12", Story: "s1", Headline: "Devnet 2 runs", Blurb: "Client teams say devnet 2 ran for a week without a split."}}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(first, "Page: brief:2026-12-12/s1") {
		t.Errorf("the first page read was not the earlier brief's story:\n%s", first)
	}
	if len(res.Facts) != 1 || res.Facts[0].Kind != KindBrief || res.Facts[0].Page != "brief:2026-12-12/s1" {
		t.Errorf("facts %+v, want the earlier brief's, named so", res.Facts)
	}
}

// Related picks the earlier stories about the same thing, by meaning
// when there are points and by shared words when there are none.
func TestRelatedFindsTheEarlierStoriesOfTheSameThing(t *testing.T) {
	t.Parallel()
	s, items := story()
	earlier := []Earlier{
		{Brief: "2026-12-11", Story: "a", Headline: "Stablecoin supply grows", Blurb: "Supply passed a record."},
		{Brief: "2026-12-12", Story: "b", Headline: "Devnet 2 starts", Blurb: "Client teams started devnet 2 with most changes of the fork."},
		{Brief: "2026-12-14", Story: "c", Headline: "Devnet 3 planned", Blurb: "Client teams plan devnet 3 with every change of the fork."},
	}
	got, _ := Related(context.Background(), nil, s, items, earlier)
	if len(got) != 2 || got[0].Story == "a" || got[1].Story == "a" {
		t.Errorf("by words got %+v, want the two devnet stories", got)
	}
	embed := func(_ context.Context, texts []string) ([][]float32, error) {
		points := make([][]float32, len(texts))
		for i, text := range texts {
			// What starts with the word, after the task the text is asked
			// under, is about stablecoins: the story read as one text starts
			// with its headline, which is not.
			if strings.HasPrefix(strings.TrimPrefix(text, stories.SameEvent("")), "Stablecoin") {
				points[i] = []float32{1, 0}
			} else {
				points[i] = []float32{0, 1}
			}
		}
		return points, nil
	}
	got, best := Related(context.Background(), embed, s, items, earlier)
	if len(got) != 2 || got[0].Story == "a" || got[1].Story == "a" || !slices.Equal(best, []float64{1, 1, 0}) {
		t.Errorf("by meaning got %+v, best %v, want the two devnet stories at 1", got, best)
	}
	// One item of a story of several is held to the earlier stories on
	// its own, so the stablecoin item finds the stablecoin story, which
	// the story read as one text would not.
	more := append(slices.Clone(items), store.Item{ID: "coin", Title: "Stablecoin supply grows again", Text: "Supply passed another record."})
	if got, _ := Related(context.Background(), embed, s, more, earlier); !slices.ContainsFunc(got, func(e Earlier) bool { return e.Story == "a" }) {
		t.Errorf("by meaning, with a stablecoin item, got %+v, want the stablecoin story among them", got)
	}
}

// The maker research names is kept on the story, and a later run that
// names none leaves it.
func TestTheMakerResearchNamesIsKept(t *testing.T) {
	t.Parallel()
	s, items := story()
	read := pages{"https://github.com/ethereum/pm/issues/1": {Title: "Devnet 3", Text: "The call agreed devnet 3 ships nine EIPs."}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		if strings.Contains(user, "nine EIPs") {
			return `{"facts":[{"quote":"The call agreed devnet 3 ships nine EIPs","answers":[1]}],"links":[]}`
		}
		return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[1]}],"links":[]}`
	}}
	for i, maker := range []string{"Ethereum Foundation", ""} {
		m.tell = func(string) string { return `{"background":"","sides":[],"maker":"` + maker + `"}` }
		run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }}
		if i == 1 {
			run.Read = read.read
			s.Research.Frontier = []store.Lead{{Link: "https://github.com/ethereum/pm/issues/1", Step: 1}}
		}
		res, _, err := run.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if res.Maker != "Ethereum Foundation" || m.asks["tell"] != i+1 || len(res.Facts) != i+1 {
			t.Errorf("run %d: maker %q, %d facts, told %d times", i+1, res.Maker, len(res.Facts), m.asks["tell"])
		}
		s.Research = &res
	}
}

// What one page's note ties to a question closes nothing by itself: the
// note names a question for every fact, close or not. In the report of 25
// December 2026, 22:20, what an outage cost in 2023 closed how many
// validators Launchnodes ran, and research stopped after two turns. The
// plan, which reads every fact, closes it, and only the facts it names are
// kept as the answer. One retelling is enough once no page is left to read,
// so the drafts are never told Not found beside the answer.
func TestOnlyThePlanClosesAQuestion(t *testing.T) {
	t.Parallel()
	const outage, runs = "losses have been calculated to be 15.15 ETH", "Launchnodes runs 6,900 validators in Lido"
	for _, c := range []struct {
		name, second string
		plan         []string
		want         bool
	}{
		{"nothing answers it", "https://forum.example/outage", nil, false},
		{"a forum answers it", "https://forum.example/launchnodes", []string{runs}, true},
		{"one retelling with no page left", "https://wire.example/launchnodes", []string{runs}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			it := store.Item{ID: "a", URL: "https://news.example/exit", Title: "Launchnodes exits Lido", Text: "Launchnodes exits Lido. In 2023, " + outage + ".", Links: []string{c.second}}
			s := store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}
			words := runs
			if len(c.plan) == 0 {
				words = outage
			}
			read := pages{c.second: {Title: "Launchnodes", Text: "On Launchnodes and Lido: " + words + "."}}
			m := &model{narrow: keepAll, plan: func(user string) string {
				return `{"open":[` + answered(user, 1, c.plan...) + `],"own":[]}`
			}, note: func(user string) string {
				for _, says := range []string{runs, outage} {
					if strings.Contains(user, says) {
						return `{"facts":[{"quote":"` + says + `","answers":[1]}],"links":[]}`
					}
				}
				return `{"facts":[],"links":[]}`
			}}
			res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"How many validators did Launchnodes run?"}}.Research(context.Background(), s, []store.Item{it})
			if err != nil {
				t.Fatal(err)
			}
			q := res.Questions[0]
			if (q.State == store.QuestionAnswered) != c.want {
				t.Errorf("the question is %s, want it answered: %v", q.State, c.want)
			}
			if want := map[bool]int{true: 1, false: 2}[c.want]; len(q.Answer) != want {
				t.Errorf("the facts %v are kept for it, want the one that answers it, or both while it is open", q.Answer)
			}
		})
	}
}

// While pages are left to read one retelling closes nothing, and a fact only
// a page's note attached never makes up the second one. A second page the
// plan names in a later turn does.
func TestASecondPageIsOneThePlanNamed(t *testing.T) {
	t.Parallel()
	st := &state{res: &store.Research{
		Questions: []store.Question{{ID: 1, Text: "How many validators did Launchnodes run?", State: store.QuestionOpen}},
		Facts: []store.Fact{
			{ID: 1, Quote: "Launchnodes lost 15.15 ETH in 2023.", Page: "https://a.example/1", Kind: KindNews},
			{ID: 2, Quote: "Launchnodes ran 6,900 validators.", Page: "https://b.example/1", Kind: KindNews},
			{ID: 3, Quote: "Its 6,900 validators leave.", Page: "https://c.example/1", Kind: KindNews},
		},
		Frontier: []store.Lead{{Link: "https://d.example/1", For: []int{1}}},
	}}
	st.fromNotes(map[int][]int{1: {1}})
	q := &st.res.Questions[0]
	if n := st.answer(map[int][]int{1: {2}}) + st.settle(2); n != 0 || q.State != store.QuestionOpen {
		t.Errorf("%d closed and the question is %s on one retelling, want it open while a page is left", n, q.State)
	}
	if n := st.answer(map[int][]int{1: {3}}); n != 1 || q.State != store.QuestionAnswered || !slices.Equal(q.Answer, []int{2, 3}) {
		t.Errorf("%d closed and the question is %s by %v, want it answered by the two pages the plan named", n, q.State, q.Answer)
	}
}

// What the plan writes for an answer has to be one: words that say there is
// none, or a number the facts it names do not state, answer nothing.
func TestAWrittenAnswerIsHeldToItsFacts(t *testing.T) {
	t.Parallel()
	st := &state{res: &store.Research{
		Questions: []store.Question{{ID: 1, Text: "What did Launchnodes run in 2026?"}},
		Facts:     []store.Fact{{ID: 4, Quote: "Losses have been calculated to be 15.15 ETH."}, {ID: 5, Quote: "Launchnodes runs 6,900 validators."}},
	}}
	for _, c := range []struct {
		says string
		fact int
		want bool
	}{
		{"6,900 validators", 5, true},
		{"6,900 validators in 2026", 5, true},
		{"Validators for Lido", 5, true},
		{"6,900 validators", 4, false},
		{"", 4, false},
		{"None", 4, false},
		{"unknown.", 4, false},
		{"Not stated in the facts", 4, false},
		{"Not explicitly stated", 4, false},
		{"No information given", 4, false},
	} {
		var got asked
		if err := json.Unmarshal(fmt.Appendf(nil, `{"open":[{"question":1,"says":%q,"facts":[%d]}]}`, c.says, c.fact), &got); err != nil {
			t.Fatal(err)
		}
		if answers := st.answers(got); (len(answers) == 1) != c.want {
			t.Errorf("%q by fact %d answers %v, want an answer: %v", c.says, c.fact, answers, c.want)
		}
	}
}

// One fact tied to every question closes at most one, and only once a
// second page or a page at the source backs it, so a run does not stop
// after its first page. Research again on a story whose questions are
// all answered still reads further, once.
func TestOneFactDoesNotCloseEveryQuestion(t *testing.T) {
	t.Parallel()
	s, items := story()
	read := pages{"https://github.com/ethereum/pm/issues/1": {Text: "Agenda: devnet 3 launched with every change of the fork, and the next call is on Thursday."}}
	m := &model{narrow: keepAll, plan: func(user string) string {
		return `{"open":[` + answered(user, 2, "devnet 3 launched") + `],"own":[]}`
	}, note: func(user string) string {
		switch {
		case strings.Contains(user, "Page: https://news.example/devnet"):
			return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[1,2,3]}],"links":[],"note":"news"}`
		case strings.Contains(user, "Page: https://github.com/ethereum/pm/issues/1"):
			return `{"facts":[{"quote":"devnet 3 launched with every change of the fork","answers":[2]}],"links":[],"note":"the call"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What happened?", "What does it hold?", "What comes next?"}, Now: func() time.Time { return day }}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	states := map[int]string{}
	for _, q := range res.Questions {
		states[q.ID] = q.State
	}
	if states[1] != store.QuestionOpen && states[1] != store.QuestionUnfound {
		t.Errorf("question 1 is %s on one retelling", states[1])
	}
	if states[2] != store.QuestionAnswered {
		t.Errorf("question 2 is %s, want answered by the repository's page", states[2])
	}
	if states[3] == store.QuestionAnswered {
		t.Error("question 3 was closed by a fact tied to every question")
	}
	if len(res.Trail) < 2 {
		t.Errorf("read %d pages, want the item and the link it gives", len(res.Trail))
	}
}

// Research again on a story whose questions are all answered reads one
// more turn from the leads left, so a press always reads further.
func TestResearchAgainReadsFurtherWhenAllIsAnswered(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Research = &store.Research{
		Questions: []store.Question{{ID: 1, Text: "What happened?", State: store.QuestionAnswered}},
		Trail:     []store.Read{{Link: "https://news.example/devnet"}},
		Frontier:  []store.Lead{{Link: "https://ethresear.ch/t/devnets/1", Step: 1}},
	}
	read := pages{"https://ethresear.ch/t/devnets/1": {Text: "A post on devnets."}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` }}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What happened?"}, Now: func() time.Time { return day }}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if c.Turns != 1 || !slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == "https://ethresear.ch/t/devnets/1" }) {
		t.Errorf("counts %+v, trail %+v, want one more turn that read the lead left", c, res.Trail)
	}
}

// A link in the note is where the note says to look: a story of the
// user's own, with no items, reads it first, for the note's question.
func TestALinkInTheNoteIsReadFirst(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "own", Note: "Why did devnet 3 start late? https://forum.example/t/devnet-3"}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string {
		return `{"facts":[{"quote":"a week late","answers":[1]}],"links":[],"note":"x"}`
	}}
	read := pages{"https://forum.example/t/devnet-3": {Text: "Devnet 3 started a week late because of a client bug."}}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(context.Background(), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Trail) == 0 || res.Trail[0].Link != "https://forum.example/t/devnet-3" {
		t.Fatalf("trail %+v, want the note's link read first", res.Trail)
	}
	if len(res.Facts) == 0 {
		t.Error("the note's page gave no fact")
	}
}

// Research reads the briefs that ran a story, sent or not, newest first
// and no more than EarlierBriefs of them, each story in the brief's
// order in the words chosen for it. What was in a brief on its day was
// told, as Tim said on 19 December 2026, so a brief Kit refused counts.
// A brief that ran nothing is not counted.
func TestEarlierReadsEveryBriefThatRanAStory(t *testing.T) {
	t.Parallel()
	ran := func(id, step string) store.Brief {
		return store.Brief{ID: id, Step: step, Order: []string{"a"}, Stories: []store.Story{
			{ID: "a", Picked: 0, Drafts: []store.Draft{{Headline: "Fees fall " + id, Blurb: "b"}}},
			{ID: "left", Picked: 0, Drafts: []store.Draft{{Headline: "Not run"}}},
		}}
	}
	briefs := []store.Brief{
		ran("unsent", ""),
		{ID: "empty", Stories: ran("x", "").Stories},
	}
	for i := range EarlierBriefs + 5 {
		briefs = append(briefs, ran(fmt.Sprintf("%02d", i), store.StepSent))
	}
	got := EarlierFrom(slices.Values(briefs))
	if len(got) != EarlierBriefs || got[0].Brief != "unsent" || got[0].Headline != "Fees fall unsent" || got[1].Brief != "00" {
		t.Fatalf("%d earlier stories, first %+v, want %d, the unsent brief's story first and the empty brief not counted", len(got), got[:min(len(got), 2)], EarlierBriefs)
	}
}

// A data story's numbers reach research worked out in Go, so a fact can
// quote them from the item.
func TestAFindingIsReadWithWhatItsNumbersSay(t *testing.T) {
	t.Parallel()
	values := make([]float64, 40)
	for i := range values {
		values[i] = 3
	}
	values[39] = 1
	it := store.Item{ID: "f", Kind: "finding", Author: "Fees", Text: "Fees fell.",
		Series: &store.Series{Unit: "count", First: day.AddDate(0, 0, -39), Values: values}}
	if got := itemText(it); !strings.HasPrefix(got, "Fees fell.\n\n") || !strings.Contains(got, "67 % lower than a week before") {
		t.Errorf("finding read as %q", got)
	}
	it.Kind = "post"
	if itemText(it) != "Fees fell." {
		t.Error("a post was read with numbers")
	}
}

// Research reads a finding's numbers first and the dashboard's page
// after them, where it read the longer of the two. The page as it
// stands that day is longer and holds no change of a week, so research
// read BOB's page, 7.47 % down in a day, and never the finding's 83 %
// in a week, report of 17 December 2026. Another item is still read as
// the longer of its own text and its page.
func TestAFindingIsReadBeforeItsDashboardsPage(t *testing.T) {
	t.Parallel()
	finding := "Weekly operations on BOB was 13,656 on 13 December 2026. A week before: 78,599, -83 %."
	dashboard := strings.Repeat("BOB is an OP Stack rollup. Value secured $7.92 M, down 7.47 % in a day. ", 20)
	items := []store.Item{
		{ID: "f", Kind: "finding", URL: "https://ethbeat.org/scaling/projects/bob", Title: "Weekly operations on BOB down 83 % in a week", Text: finding},
		{ID: "n", Kind: "article", URL: "https://news.example/bob", Text: "BOB opens a gateway."},
	}
	st := newState(&store.Research{}, store.Story{}, items, nil, nil)
	read := func(_ context.Context, link string) (Page, error) {
		return Page{Link: link, Title: "BOB", Text: dashboard}, nil
	}
	got, err := st.page(context.Background(), read, "https://ethbeat.org/scaling/projects/bob")
	if err != nil || !strings.HasPrefix(got.Text, finding) || !strings.Contains(got.Text, "down 7.47 % in a day") {
		t.Errorf("the finding's page was read as %q, %v, want its numbers first and the dashboard after", got.Text, err)
	}
	if got, err := st.page(context.Background(), read, "https://news.example/bob"); err != nil || got.Text != dashboard {
		t.Errorf("an article's page was read as %q, %v, want the longer page alone", got.Text, err)
	}
}

// Two exchanges' findings of one asset link one page, and research reads
// what both say.
func TestTwoFindingsOfOnePageAreBothRead(t *testing.T) {
	t.Parallel()
	const page = "https://www.coingecko.com/en/coins/rarible"
	st := newState(&store.Research{}, store.Story{}, []store.Item{
		{ID: "a", Kind: "finding", URL: page, Title: "RARI up 80 % in a day", Text: "RARI rose 80 % on Coinbase."},
		{ID: "b", Kind: "finding", URL: page, Title: "RARI up 78 % in a day", Text: "RARI rose 78 % on Kraken."},
	}, nil, nil)
	if got := st.items[clean(page)].Text; got != "RARI rose 80 % on Coinbase.\n\nRARI rose 78 % on Kraken." {
		t.Errorf("the page of both is read as %q", got)
	}
}

// A run that fails keeps what its whole turns found, so Research again
// goes on from there rather than reading the same pages again.
func TestAFailedRunKeepsItsWholeTurns(t *testing.T) {
	t.Parallel()
	s, items := story()
	read := pages{"https://github.com/ethereum/pm/issues/1": {Text: "Client teams started devnet 3 on Monday."}}
	for i := range 6 {
		link := fmt.Sprintf("https://client%d.example/devnet", i)
		read[link] = Page{Text: fmt.Sprintf("Client %d started devnet 3 on Monday.", i)}
		items[0].Links = append(items[0].Links, link)
	}
	plans := 0
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string {
		return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[]}],"links":[],"note":"x"}`
	}}
	gone := func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.HasPrefix(a.System, askSystem) {
			if plans++; plans > 1 {
				return "", errors.New("the language model is gone")
			}
		}
		return m.ask(ctx, a)
	}
	run := Run{Model: gone, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?", "Why?", "For whom?"}}
	res, c, err := run.Research(context.Background(), s, items)
	if err == nil {
		t.Fatalf("a run whose second turn failed did not fail: %+v %+v", c, m.asks)
	}
	if c.Turns != 1 || res.Turns != 1 || len(res.Facts) == 0 || len(res.Trail) == 0 {
		t.Errorf("turns %d/%d, %d facts, %d pages read, want the first turn kept", c.Turns, res.Turns, len(res.Facts), len(res.Trail))
	}
}

// A plan, a sorting or the last check that does not fit costs the run that
// answer and nothing it found: it reads on, keeps its facts, asks nothing a
// third time and ends as any other. Two researches ended at one on 24
// December 2026, 18:08 and 18:47, the first with two whole turns of facts,
// and neither story got its drafts.
func TestARunGoesOnWithoutAnAnswerThatFits(t *testing.T) {
	t.Parallel()
	const cutOff = `{"open":[{"question":1,"says":"on Mon`
	for name, c := range map[string]struct {
		narrow, plan, check string
		core                string
		unsorted, unplanned []bool
	}{
		"the plan":       {plan: cutOff, core: "A devnet started", unsorted: []bool{false, false, false}, unplanned: []bool{true, true, false}},
		"the last check": {check: cutOff, core: "A devnet started", unsorted: []bool{false, false, false}, unplanned: []bool{false, false, true}},
		"the sorting":    {narrow: cutOff, core: "Devnet 3 starts", unsorted: []bool{true, true, true}, unplanned: []bool{false, false, false}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			s.Headline = "Devnet 3 starts"
			read := pages{}
			for i := range 20 {
				link := fmt.Sprintf("https://client%d.example/devnet", i)
				read[link] = Page{Text: fmt.Sprintf("Client %d started devnet 3 on Monday.", i)}
				items[0].Links = append(items[0].Links, link)
			}
			or := func(answer, fits string) func(string) string {
				return func(string) string { return cmp.Or(answer, fits) }
			}
			// A plan that names links, so its question stays open.
			const reads = `{"open":[{"question":1,"says":"","facts":[],"links":[1,2,3,4,5,6,7,8]}],"own":[]}`
			m := &model{narrow: or(c.narrow, keepAll("")), plan: or(c.plan, reads), check: or(c.check, noPlan("")), note: func(string) string {
				return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[]}],"links":[]}`
			}}
			var turns []Turn
			run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?", "For whom?", "How does it work?", "Since when?", "Who says so?", "Who disagrees?", "What next?"}, Told: func(t Turn) { turns = append(turns, t) }}
			res, count, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatalf("one answer that did not fit ended the run: %v", err)
			}
			if count.Turns != maxTurns || len(turns) != maxTurns || len(res.Facts) != count.Facts || count.Facts < 2*perTurn {
				t.Fatalf("%d turns, %d told, %d facts in the file of %d found, want all %d turns read and every fact kept", count.Turns, len(turns), len(res.Facts), count.Facts, maxTurns)
			}
			for i, told := range turns {
				if told.Unsorted != c.unsorted[i] || told.Unplanned != c.unplanned[i] {
					t.Errorf("turn %d says unsorted %v, unplanned %v, want %v and %v", i+1, told.Unsorted, told.Unplanned, c.unsorted[i], c.unplanned[i])
				}
			}
			if res.Core != c.core {
				t.Errorf("the core is %q, want %q", res.Core, c.core)
			}
			if q := res.Questions[0]; c.check != "" && q.State != store.QuestionOpen {
				t.Errorf("%q, which the last check never held beside the facts, is %s, want it open", q.Text, q.State)
			}
			want := map[string]int{"narrow": maxTurns, "ask": maxTurns - 1, "check": 1}
			for ask, answer := range map[string]string{"narrow": c.narrow, "ask": c.plan, "check": c.check} {
				if answer != "" {
					want[ask] *= tries
				}
				if m.asks[ask] != want[ask] {
					t.Errorf("%s was asked %d times, want %d", ask, m.asks[ask], want[ask])
				}
			}
		})
	}
}

// A page the model cannot note is one page lost, never the run: the
// pages after it are read, it stands on the trail as failed, and
// Research again does not ask of it again. The notes on one page of a
// client's repository ended the research of a story each time Tim
// pressed it, reports of 24 December 2026, 18:20 and 18:48.
func TestAPageTheModelCannotNoteIsPassedOver(t *testing.T) {
	t.Parallel()
	const counts, good = "https://client.example/repository", "https://blog.example/devnet"
	s, items := story()
	items[0].Links = []string{counts, good}
	read := pages{counts: {Text: "The devnet client is deprecated."}, good: {Text: "The devnet runs until Friday with every client."}}
	asked := 0
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		if strings.Contains(user, "Page: "+counts) {
			asked++
			// Cut off as its tokens were spent.
			return `{"facts":[],"links":[{"n":1,"for":[3,7,4,8,9,10,11,12,13`
		}
		if strings.Contains(user, "Page: "+good) {
			return `{"facts":[{"quote":"The devnet runs until Friday","answers":[1]}],"links":[],"note":"x"}`
		}
		return `{"facts":[],"links":[],"note":"x"}`
	}}
	var told Turn
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"}, Told: func(t Turn) { told.Failed += t.Failed; told.Unfit += t.Unfit }}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatalf("one page the model could not note ended the run: %v", err)
	}
	if len(res.Facts) != 1 || res.Facts[0].Page != good {
		t.Errorf("the file holds %+v, want the fact of the page after it", res.Facts)
	}
	i := slices.IndexFunc(res.Trail, func(r store.Read) bool { return r.Link == counts })
	if i < 0 || res.Trail[i].Failed == "" || told.Failed != 1 || told.Unfit != 1 {
		t.Errorf("the trail is %+v and %d failed, %d of them unfit, want the page there as failed", res.Trail, told.Failed, told.Unfit)
	}
	s.Research = &res
	if _, _, err := run.Research(context.Background(), s, items); err != nil || asked != tries {
		t.Errorf("asked %d times of the page over two runs, %v, want %d", asked, err, tries)
	}
}

// Every list the model writes has an end, or it may count on until its
// tokens are spent, see ask.
func TestEveryListOfAnAnswerHasAnEnd(t *testing.T) {
	t.Parallel()
	var walk func(name string, v any)
	walk = func(name string, v any) {
		switch v := v.(type) {
		case map[string]any:
			if v["type"] == "array" && v["maxItems"] == nil {
				t.Errorf("%s is a list with no maxItems", name)
			}
			for k, in := range v {
				walk(name+"."+k, in)
			}
		case []any:
			for _, in := range v {
				walk(name, in)
			}
		}
	}
	st := &state{res: &store.Research{Questions: []store.Question{{ID: 1, Text: "Who?", State: store.QuestionOpen}}}}
	for name, schema := range map[string]string{"note": noteSchema(12), "why": whySchema(12), "narrow": narrowSchema(true, 0, 32), "plan": st.askSchema(ownOpen, 8), "tell": tellSchema, "split": splitSchema} {
		// Without its range the model wrote the id of a fact there.
		if name == "plan" && !strings.Contains(schema, `"serves":{"type":"integer","minimum":1,"maximum":8}`) {
			t.Error("the plan may name a research question there is not")
		}
		var v any
		if err := json.Unmarshal([]byte(schema), &v); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		walk(name, v)
	}
}

// A steer that is gone stops steering: the question of a note since
// rewritten, and a question taken out of Settings, are set aside, and a
// question put back is asked again.
func TestAQuestionNoLongerAskedIsSetAside(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Note = "Which clients are ready?"
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` }}
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?", "Compared to what?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	state := func(res store.Research, text string) string {
		i := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Text == text })
		if i < 0 {
			return "none"
		}
		return res.Questions[i].State
	}
	s.Research, s.Note = &res, "When does the fork go live?"
	run.Questions = []string{"What exactly happened?"}
	again, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"Which clients are ready?": store.QuestionAside,
		"Compared to what?":        store.QuestionAside,
	} {
		if got := state(again, text); got != want {
			t.Errorf("%q is %s, want %s", text, got, want)
		}
	}
	if got := state(again, "When does the fork go live?"); got == store.QuestionAside || got == "none" {
		t.Errorf("the new note's question is %s", got)
	}
	if strings.Contains(stories.ResearchFile(&store.Research{Facts: []store.Fact{{Says: "x"}}, Questions: again.Questions}), "Compared to what?") {
		t.Error("the file names a question set aside")
	}
	s.Research, s.Note = &again, "Which clients are ready?"
	run.Questions = []string{"What exactly happened?", "Compared to what?"}
	third, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if got := state(third, "Compared to what?"); got == store.QuestionAside {
		t.Error("a question put back in Settings stays aside")
	}
	if got := state(third, "Which clients are ready?"); got == store.QuestionAside {
		t.Error("a note written again stays aside")
	}
}

// Research set aside by Undo steers nothing: Research again starts
// afresh, and the file drafts read is empty, so Write drafts from the
// items.
func TestResearchSetAsideStartsAfresh(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Research = &store.Research{Runs: 3, Aside: true, Facts: []store.Fact{{ID: 1, Says: "A wrong turn"}},
		Trail: []store.Read{{Link: "https://github.com/ethereum/pm/issues/1"}}}
	if s.Found() != nil {
		t.Fatal("research set aside is still found")
	}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` }}
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if res.Aside || res.Runs != 1 || len(res.Facts) != 0 {
		t.Errorf("research again is run %d with %d facts, aside %v, want a fresh first run", res.Runs, len(res.Facts), res.Aside)
	}
}

// An item kept without links is read from its page on the web, so the
// report the article cites is a link research can follow.
func TestAnItemIsReadFromItsPageForItsLinks(t *testing.T) {
	t.Parallel()
	it := store.Item{ID: "a", URL: "https://wire.example/hacks", Title: "Hacks hit a record", Text: "Hack losses hit a record."}
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: "Hacks hit a record"}
	report := "https://auditor.example/report-2026"
	read := pages{
		"https://wire.example/hacks": {Title: "Hacks hit a record", Text: "Hack losses hit a record of 9.6 billion dollars in 2026, the auditor's report says.", Links: []string{report}},
		report:                       {Text: "Losses reached 9.6 billion dollars across 700 incidents."},
	}
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		if strings.Contains(user, report) && !strings.Contains(user, "700 incidents") {
			return `{"facts":[{"quote":"9.6 billion dollars","answers":[1]}],"links":[{"n":1,"for":[1]}],"note":"x"}`
		}
		return `{"facts":[{"quote":"700 incidents","answers":[1]}],"links":[],"note":"x"}`
	}}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"}}
	res, _, err := run.Research(context.Background(), s, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == report }) {
		t.Errorf("trail %+v, want the report the item's page links to read", res.Trail)
	}
}

// Every kind a fact is labelled with in the research file, which the
// drafts read, is one a draft is read without when the model cites it
// like a footnote, report of 18 December 2026: "XMSS signatures [news]".
// The kinds are read from this package's own constants, so a new kind of
// page that stories' list of them lacks fails here.
func TestEveryKindOfPageIsTakenOffADraft(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			spec, ok := n.(*ast.ValueSpec)
			if !ok {
				return true
			}
			for i, id := range spec.Names {
				if lit, ok := valueOf(spec, i).(*ast.BasicLit); ok && strings.HasPrefix(id.Name, "Kind") && lit.Kind == token.STRING {
					kinds = append(kinds, strings.Trim(lit.Value, "`\""))
				}
			}
			return true
		})
	}
	if len(kinds) < 8 {
		t.Fatalf("found the kinds %q, want every kind of page", kinds)
	}
	for _, kind := range kinds {
		if got := stories.Uncited("It ships [" + kind + "]. It ran (" + kind + ")."); got != "It ships. It ran." {
			t.Errorf("a draft citing %q reads %q, want it without", kind, got)
		}
	}
}

// valueOf is the value the i-th name of spec is given, nil when none.
func valueOf(spec *ast.ValueSpec, i int) ast.Expr {
	if i < len(spec.Values) {
		return spec.Values[i]
	}
	return nil
}

// The model writes the core, the background, the facts and the sides by
// the numbers of the facts it was shown, in square or round brackets, and
// a draft copied them as footnotes, report of 16 December 2026. They are
// kept without them: a side's ids are its Facts.
func TestTheBackgroundAndSidesKeepNoFactIDs(t *testing.T) {
	t.Parallel()
	s, items := story()
	m := &model{plan: noPlan, narrow: func(user string) string {
		return strings.Replace(keepAll(user), `"core":"A devnet started"`, `"core":"A devnet started (1, 2)"`, 1)
	}, tell: func(string) string {
		return `{"background":"Client teams test a fork on a devnet [1, 2].","sides":[{"who":"Client teams","says":"Devnet 3 runs every change [1].","facts":[1]}],"maker":""}`
	}, note: func(user string) string {
		if strings.Contains(user, "Page: https://news.example/devnet") {
			return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[1]}],"links":[],"note":"a news post"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if res.Core != "A devnet started" || res.Background != "Client teams test a fork on a devnet." {
		t.Errorf("core %q, background %q, want them without the fact ids", res.Core, res.Background)
	}
	if len(res.Facts) != 1 || res.Facts[0].Words() != "Client teams started devnet 3 on Monday with every change of the fork." {
		t.Errorf("facts %+v, want the page's own words, with no id", res.Facts)
	}
	if len(res.Sides) != 1 || res.Sides[0].Says != "Devnet 3 runs every change." || fmt.Sprint(res.Sides[0].Facts) != "[1]" {
		t.Errorf("sides %+v, want one without the fact ids in its words, with them in its facts", res.Sides)
	}
}

// What the model writes of the file gives no day to one that no page gives it
// to: the core of 26 December 2026 gave Asset Management One's to Hanwha, and
// the draft that went out was written from it, issue 653.
func TestTheFileGivesNoDayToAnother(t *testing.T) {
	t.Parallel()
	it := store.Item{ID: "a", URL: "https://news.example/ondo", Title: "Ondo works with Asset Management One",
		Text: "On Dec. 23, Ondo Finance announced a memorandum with Asset Management One.", Links: []string{"https://ondo.example/hanwha"}}
	const wrote, want = "Ondo signed with Asset Management One and Hanwha on December 23.", "Ondo signed with Asset Management One and Hanwha."
	const right = "Ondo signed with Asset Management One on December 23."
	m := &model{plan: noPlan, narrow: func(user string) string {
		return strings.Replace(keepAll(user), `"core":"A devnet started"`, `"core":"`+wrote+`"`, 1)
	}, tell: func(string) string {
		return `{"background":"Ondo makes tokens. ` + wrote + `","sides":[{"who":"Ondo","says":"` + wrote + `","facts":[1]},{"who":"The manager","says":"` + right + `","facts":[1]}],"maker":""}`
	}, note: func(user string) string {
		_, text, _ := strings.Cut(user, "Text, in numbered lines:\n1. ")
		text, _, _ = strings.Cut(text, "\n")
		return `{"facts":[{"quote":"` + text + `","answers":[]}],"links":[],"note":"a page"}`
	}}
	read := pages{"https://ondo.example/hanwha": {Text: "Ondo Finance has signed an MOU with Hanwha Asset Management."}}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }}
	res, c, err := run.Research(context.Background(), store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if res.Core != want || res.Background != "Ondo makes tokens. "+want {
		t.Errorf("core %q, background %q, want %q in both", res.Core, res.Background, want)
	}
	if len(res.Sides) != 2 || res.Sides[0].Says != want || res.Sides[1].Says != right {
		t.Errorf("sides %+v, want %q and %q", res.Sides, want, right)
	}
	if c.Undated < 3 {
		t.Errorf("%d texts counted, want the core, the background and a side", c.Undated)
	}
}

// A data story's core is its finding, as its headline names it, all
// through a run, whatever a sorting writes. Left to write it, research
// made Weighted Pool AMM's rise of 235 % the whole chain's fall of 48 %,
// and 3 of its 4 drafts told other numbers, report of 18 December 2026,
// issue 264. Another story keeps the core the sorting wrote.
func TestADataStoryKeepsItsFindingAsItsCore(t *testing.T) {
	t.Parallel()
	const told = "Weighted Pool AMM up 235 % in a week in DEX volume on Ethereum"
	items := []store.Item{
		{ID: "w", Kind: "finding", URL: "https://defillama.com/dexs/chain/ethereum", Title: told, At: day, Text: "Weighted Pool AMM: $9.18 million over the last week, +235 %."},
		{ID: "h", Kind: "finding", URL: "https://defillama.com/dexs/chain/ethereum", Title: "Hook-based AMM passes CLMM to lead DEX volume on Ethereum", At: day, Text: "Hook-based AMM: $2.9 billion over the last week, -53 %."},
	}
	s := store.Story{ID: "d", Items: []string{"h", "w"}, Headline: told}
	var cores []string
	m := &model{plan: noPlan, narrow: func(user string) string {
		core, _, _ := strings.Cut(strings.TrimPrefix(user, "Core: "), "\n")
		cores = append(cores, core)
		return `{"core":"Ethereum DEX volume fell 48 % in a week","background":"","drop":[],"same":[],"sides":[],"maker":""}`
	}, note: func(user string) string {
		return `{"facts":[{"quote":"Weekly Change -48.26%","answers":[1]}],"links":[],"note":"a dashboard"}`
	}}
	board := pages{"https://defillama.com/dexs/chain/ethereum": {Link: "https://defillama.com/dexs/chain/ethereum", Text: "DEX volume. Weekly Change -48.26%"}}
	run := Run{Model: m.ask, Read: board.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	// Its facts are numbers, and what lies between two of them the model
	// made up. Nor is one the reason of another, as no page says.
	if m.asks["bridges"] != 0 || m.asks["tied"] != 0 || !slices.Equal(res.Ran[0].Steps, []store.Step{noReason(res.At)}) {
		t.Errorf("a data story was asked for its bridges %d times and says %+v", m.asks["bridges"], res.Ran[0].Steps)
	}
	if res.Core != told || len(cores) == 0 || cores[0] != told {
		t.Errorf("core %q, the sorting was shown %q, want the finding the headline names, %q", res.Core, cores, told)
	}

	news, newsItems := story()
	m = &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[1]}],"links":[],"note":"a news post"}`
	}}
	run.Model, run.Read = m.ask, pages{}.read
	if res, _, err := run.Research(context.Background(), news, newsItems); err != nil || res.Core != "A devnet started" {
		t.Errorf("a story of news has the core %q, %v, want the sorting's", res.Core, err)
	}
}

// The sorting reads what the story's own items tell before the facts, so
// the core is the story's news and not the other news of a page it read:
// Securitize's story of 23 December 2026 went out saying it moved the
// whole market's $16.6 billion. A data story needs none, its core is its
// finding, and a story of Tim's own is told by his note.
func TestTheCoreIsWrittenFromTheStorysItems(t *testing.T) {
	t.Parallel()
	const says = "Tokenized assets across the market added a record $16.6 billion in 2026, Securitize said."
	long := strings.Repeat("More of the market. ", 60)
	items := []store.Item{
		{ID: "a", URL: "https://x.com/securitize/status/1", Text: says + "\n\n" + long},
		{ID: "b", URL: "https://wire.example/1", Title: "A record year", Text: long},
		{ID: "c", URL: "https://wire.example/2", Title: "The start of a third", Text: long},
		{ID: "d", URL: "https://wire.example/3", Title: "One too many", Text: long},
	}
	s := store.Story{ID: "s", Items: []string{"a", "b", "c", "d"}, Headline: "Tokenized assets added $16.6B"}
	// asked is what a sorting of one new fact into the file of s reads.
	asked := func(s store.Story, items []store.Item) string {
		t.Helper()
		var read string
		m := &model{narrow: func(user string) string {
			read = user
			return keepAll(user)
		}}
		st := newState(&store.Research{}, s, items, nil, nil)
		if _, err := (Run{Model: m.ask}).narrow(context.Background(), st, []store.Fact{{ID: 1, Says: "a fact", Page: "https://read.example/a"}}, nil); err != nil {
			t.Fatal(err)
		}
		return read
	}
	got, _, _ := strings.Cut(asked(s, items), "Old facts:")
	want := "The story: Tokenized assets added $16.6B\n- " + says + " More of the market."
	if !strings.HasPrefix(got, want) || !strings.Contains(got, "\n- A record year More of the market.") || strings.Contains(got, "One too many") || len(got) > 1700 {
		t.Errorf("the sorting reads %d letters of the story:\n%s", len(got), got)
	}
	finding := []store.Item{{ID: "a", Kind: "finding", URL: "https://growthepie.com/x", Title: "Weekly transactions on Ink up 99 % in a week", Text: "Ink had a record week."}}
	if got := asked(store.Story{ID: "d", Items: []string{"a"}, Headline: finding[0].Title}, finding); !strings.HasPrefix(got, "Core: "+finding[0].Title) {
		t.Errorf("a data story's sorting begins %q", got[:60])
	}
	if got := storyOf(store.Story{Headline: "My own", Note: "Aave votes\non Monday"}, nil); got != "My own\n- Aave votes on Monday" {
		t.Errorf("a story of Tim's own is told as %q", got)
	}
}

// Sorting new facts into the file answers only what changes, issue 188:
// the facts that leave and the new ones that repeat another, old or new.
// The facts that stay keep the words of their page's note, and a repeat
// adds its page to the fact it repeats and answers by it, and a repeat of
// a fact that leaves, or a fact that leaves, is no repeat.
func TestSortingAnswersOnlyWhatChanges(t *testing.T) {
	t.Parallel()
	s, items := story()
	res := store.Research{Facts: []store.Fact{
		{ID: 1, Says: "Devnet 3 started on Monday", Page: "https://a.example"},
		{ID: 2, Says: "The call was long", Page: "https://a.example"},
	}}
	st := newState(&res, s, items, []string{"What exactly happened?"}, nil)
	pool := []store.Fact{
		{ID: 3, Says: "Devnet 3 began Monday", Page: "https://b.example"},
		{ID: 4, Says: "It holds nine EIPs", Page: "https://b.example"},
		{ID: 5, Says: "Lunch was served", Page: "https://b.example"},
		{ID: 6, Says: "Nine EIPs are in it", Page: "https://c.example"},
		{ID: 7, Says: "The call ran long", Page: "https://c.example"},
		{ID: 8, Says: "Devnet 3 started Monday", Page: "https://a.example"},
	}
	var asked string
	m := &model{narrow: func(user string) string {
		asked = user
		return `{"core":"A devnet started","background":"","drop":[2,5],"same":[{"id":3,"as":1},{"id":6,"as":4},{"id":7,"as":2},{"id":8,"as":1}],"sides":[],"maker":""}`
	}}
	answers := map[int][]int{1: {3}}
	got, err := Run{Model: m.ask}.narrow(context.Background(), st, pool, answers)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "1. Devnet 3 started on Monday") || !strings.Contains(asked, "4. It holds nine EIPs") ||
		!strings.Contains(asked, "hold 8 facts") || !strings.Contains(asked, "Drop at least 0.") {
		t.Errorf("the model was not shown the old and the new facts by id, and how many to drop: %q", asked)
	}
	want := fmt.Sprint([]store.Fact{
		{ID: 1, Says: "Devnet 3 started on Monday", Page: "https://a.example", Also: []string{"https://b.example"}},
		{ID: 4, Says: "It holds nine EIPs", Page: "https://b.example", Also: []string{"https://c.example"}},
		{ID: 7, Says: "The call ran long", Page: "https://c.example"},
	})
	if fmt.Sprint(res.Facts) != want || got != (sorted{added: 2, dropped: 2}) {
		t.Errorf("facts %v, %+v, want %s, 2 added, 2 dropped", res.Facts, got, want)
	}
	if fmt.Sprint(answers) != "map[1:[1]]" {
		t.Errorf("the repeat answers %v, want by the fact it repeats", answers)
	}
}

// A second Research keeps the facts behind the numbers the story's
// drafts tell, and the facts that answer a question, whatever the model
// drops. On 20 December 2026 the third Research on Fraxtal dropped the 8
// facts the second had read on DefiLlama's page of the chain, so the
// numbers the second's drafts told had no source left and were marked as
// made up, issue 369. A fact nothing needs may still be dropped.
func TestASecondRunKeepsTheFactsItsDraftsAndQuestionsNeed(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Drafts = []store.Draft{{Headline: "Fraxtal's DEX volume hits $18.1 million", Blurb: "Frax Swap's volume rose 1021 percent to $16.5 million."}}
	res := store.Research{Facts: []store.Fact{
		{ID: 24, Says: "DEX volume on Fraxtal was $18.1 million in a week", Page: "https://defillama.com/chain/Fraxtal"},
		{ID: 25, Says: "Frax Swap volume rose 1021 % to $16.5 million", Page: "https://defillama.com/chain/Fraxtal"},
		{ID: 26, Says: "Fraxtal runs on the OP Stack", Page: "https://docs.frax.com"},
		{ID: 27, Says: "Abstract's fees rose", Page: "https://abs.example"},
	}}
	st := newState(&res, s, items, []string{"What exactly happened?"}, nil)
	res.Questions[0].Answer = []int{26}
	m := &model{narrow: func(string) string {
		return `{"core":"Fraxtal's transactions rose","background":"","drop":[24,25,26,27],"same":[],"sides":[],"maker":""}`
	}}
	got, err := Run{Model: m.ask}.narrow(context.Background(), st, nil, map[int][]int{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []int
	for _, f := range res.Facts {
		ids = append(ids, f.ID)
	}
	if fmt.Sprint(ids) != "[24 25 26]" || got != (sorted{dropped: 1}) {
		t.Errorf("the file holds facts %v, %+v, want [24 25 26] and only the fact about Abstract dropped", ids, got)
	}
}

// A full file never loses the fact behind a number the story's drafts
// tell, whatever the model drops: the app cuts the newest fact the file
// does not need instead, so a redraft can still back the number. Fraxtal's
// first Research noted 32 facts, so its file was full, issue 369.
func TestAFullFileKeepsTheFactBehindADraftsNumber(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Drafts = []store.Draft{{Headline: "Fraxtal's DEX volume hits $18.1 million", Blurb: "Frax Swap carried most of it."}}
	full := store.Research{}
	for i := range maxFacts {
		full.Facts = append(full.Facts, store.Fact{ID: i + 1, Says: "an old fact", Page: "https://a.example"})
	}
	full.Facts[0].Says = "DEX volume on Fraxtal was $18.1 million in a week"
	st := newState(&full, s, items, []string{"What exactly happened?"}, nil)
	m := &model{narrow: func(string) string {
		return `{"core":"c","background":"","drop":[1],"same":[],"sides":[],"maker":""}`
	}}
	got, err := Run{Model: m.ask}.narrow(context.Background(), st, []store.Fact{{ID: maxFacts + 1, Says: "a new fact", Page: "https://b.example"}}, map[int][]int{})
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Facts) != maxFacts || full.Facts[0].ID != 1 || got != (sorted{added: 0, cut: 1}) {
		t.Errorf("a full file kept %d facts, the first %d, %+v, want %d, the one the draft tells kept and the newest cut", len(full.Facts), full.Facts[0].ID, got, maxFacts)
	}
}

// A file with more facts than it holds tells the model how many to
// drop, and holds it to dropping them. When it drops too few, the app
// cuts the newest fact that answers no question first, so a fact read
// for a question still open stays.
func TestAFullFileCutsWhatAnswersNothingFirst(t *testing.T) {
	t.Parallel()
	s, items := story()
	full := store.Research{}
	for i := range maxFacts {
		full.Facts = append(full.Facts, store.Fact{ID: i + 1, Says: "an old fact", Page: "https://a.example"})
	}
	st := newState(&full, s, items, []string{"What exactly happened?"}, nil)
	m := &model{narrow: keepAll}
	got, err := Run{Model: m.ask}.narrow(context.Background(), st, []store.Fact{{ID: maxFacts + 1, Says: "a new fact", Page: "https://b.example"}}, map[int][]int{1: {maxFacts + 1}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.schemas["narrow"], `"drop":{"type":"array","minItems":1,`) {
		t.Errorf("the model is not held to dropping one fact: %s", m.schemas["narrow"])
	}
	last := full.Facts[len(full.Facts)-1].ID
	if len(full.Facts) != maxFacts || got != (sorted{added: 1, cut: 1}) || last != maxFacts+1 || slices.ContainsFunc(full.Facts, func(f store.Fact) bool { return f.ID == maxFacts }) {
		t.Errorf("a full file kept %d facts, the last %d, %+v, want %d, the new one that answers kept and the newest old one cut", len(full.Facts), last, got, maxFacts)
	}
}

// A file full of facts that each answer something, as the first research of
// a story leaves it, still takes what is found for a note written since, and
// not the sentence that states no number of a how much.
func TestAFullFileTakesWhatAnswersTheNote(t *testing.T) {
	t.Parallel()
	full := &store.Research{Questions: []store.Question{
		{ID: 1, Text: "What exactly happened?", State: store.QuestionAnswered},
		{ID: 2, Text: "How big is the server for Nethermind?", Note: true, Subject: []string{"Nethermind"}, State: store.QuestionOpen},
	}}
	for i := range maxFacts {
		full.Facts = append(full.Facts, store.Fact{ID: i + 1, Quote: "fact " + strconv.Itoa(i+1), Page: "https://a.example"})
		full.Questions[0].Answer = append(full.Questions[0].Answer, i+1)
	}
	full.Facts[maxFacts-1].Joins = store.JoinsReason
	st := &state{res: full, told: func(string) bool { return false }, titles: map[string]string{}}
	m := &model{narrow: func(string) string { return `{"core":"c","drop":[],"same":[]}` }}
	pool := []store.Fact{
		{ID: maxFacts + 1, Quote: "Nethermind now fits on an ordinary server.", Page: "https://b.example"},
		{ID: maxFacts + 2, Quote: "Nethermind takes 2.3 TB on disk.", Page: "https://b.example"},
	}
	got, err := Run{Model: m.ask}.narrow(context.Background(), st, pool, map[int][]int{2: {maxFacts + 1, maxFacts + 2}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(full.Facts, func(f store.Fact) bool { return f.Joins != "" }) {
		t.Error("a fact for the note took the place of why the story happened")
	}
	if last := full.Facts[len(full.Facts)-1].ID; len(full.Facts) != maxFacts || last != maxFacts+2 || got != (sorted{added: 1, cut: 2}) {
		t.Errorf("a full file kept %d facts, the last %d, %+v, want %d and the one that says how big", len(full.Facts), last, got, maxFacts)
	}
}

// A full file whose every fact answers a question makes room for the reason
// a page gave, by cutting the newest of the others. A second Research on the
// Bank of Japan's tests read two reasons and cut both, since they were the
// newest facts, report of 25 December 2026.
func TestAFullFileKeepsTheReason(t *testing.T) {
	t.Parallel()
	s, items := story()
	full := store.Research{}
	var all []int
	for i := range maxFacts {
		full.Facts = append(full.Facts, store.Fact{ID: i + 1, Says: "an old fact", Page: "https://a.example"})
		all = append(all, i+1)
	}
	st := newState(&full, s, items, []string{"What exactly happened?"}, nil)
	m := &model{narrow: keepAll}
	reason, led, beside := maxFacts+1, maxFacts+2, maxFacts+3
	_, err := Run{Model: m.ask}.narrow(context.Background(), st, []store.Fact{
		{ID: reason, Says: "why it happened", Page: "https://b.example", Joins: store.JoinsReason},
		{ID: led, Says: "what led up to it", Page: "https://b.example", Joins: store.JoinsLed},
		{ID: beside, Says: "a new fact", Page: "https://b.example"},
	}, map[int][]int{1: append(all, reason, beside)})
	if err != nil {
		t.Fatal(err)
	}
	if last := full.Facts[len(full.Facts)-1].ID; len(full.Facts) != maxFacts || last != reason {
		t.Errorf("a full file kept %d facts, the last %d, want %d with the reason, %d, kept", len(full.Facts), last, maxFacts, reason)
	}
}

// A full file weighs what was just read against what it has: what the model
// names as needed least goes, old or new, before anything it did not name,
// then what answers nothing, then a fact of the question that has the most.
// The only fact a question has stays whatever the model says, and so does the
// only one the plan named as its answer. Cut by age, a second Research on the
// Bank of Japan's tests read for four minutes and kept none of it, and the
// file stayed full of the ECB's rates, report of 25 December 2026, 22:20,
// issue 618.
func TestAFullFileTakesTheBetterFact(t *testing.T) {
	t.Parallel()
	// Fact 1 is the only one of the first question, and all the others are of
	// the second, the newest of them last.
	const lone, newest = 1, maxFacts
	better, worse := maxFacts+1, maxFacts+2
	for name, c := range map[string]struct {
		drop string
		// set changes the file and what the new facts answer.
		set  func(st *state, answers map[int][]int)
		gone []int
	}{
		"the model names an old and a new one": {drop: fmt.Sprintf("[7,%d]", worse), gone: []int{7, worse}},
		"it names the only one of a question":  {drop: fmt.Sprintf("[%d,7]", lone), gone: []int{7, newest}},
		"it names one too few":                 {drop: "[7]", gone: []int{7, newest}},
		"a new one it kept answers nothing": {drop: "[7,8]", gone: []int{7, 8}, set: func(_ *state, answers map[int][]int) {
			answers[3] = []int{worse}
		}},
		"it names nothing, and a new one answers nothing": {drop: "[]", gone: []int{newest, better}, set: func(_ *state, answers map[int][]int) {
			answers[3] = []int{worse}
		}},
		"the plan named the newest as the answer": {drop: fmt.Sprintf("[%d]", newest), gone: []int{newest - 2, newest - 1}, set: func(st *state, _ map[int][]int) {
			st.stateFor(2, newest)
		}},
		"the only one of a question answers a crowded one too": {drop: fmt.Sprintf("[%d]", lone), gone: []int{newest - 1, newest}, set: func(st *state, _ map[int][]int) {
			st.res.Questions[1].Answer = append(st.res.Questions[1].Answer, lone)
		}},
		"the question of the only one is set aside": {drop: "[]", gone: []int{lone, newest}, set: func(st *state, _ map[int][]int) {
			st.res.Questions[0].State = store.QuestionAside
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			full := store.Research{}
			for i := range maxFacts {
				full.Facts = append(full.Facts, store.Fact{ID: i + 1, Quote: "an old fact", Page: "https://a.example"})
			}
			st := newState(&full, s, items, []string{"What exactly happened?", "Compared to what?", "Since when?"}, nil)
			full.Questions[0].Answer = []int{lone}
			for id := lone + 1; id <= newest; id++ {
				full.Questions[1].Answer = append(full.Questions[1].Answer, id)
			}
			answers := map[int][]int{3: {better, worse}}
			if c.set != nil {
				c.set(st, answers)
			}
			m := &model{narrow: func(string) string { return `{"core":"c","drop":` + c.drop + `,"same":[]}` }}
			got, err := Run{Model: m.ask}.narrow(context.Background(), st, []store.Fact{
				{ID: better, Quote: "a new fact", Page: "https://b.example"},
				{ID: worse, Quote: "another new fact", Page: "https://b.example"},
			}, answers)
			if err != nil {
				t.Fatal(err)
			}
			var gone []int
			for id := 1; id <= worse; id++ {
				if !slices.ContainsFunc(full.Facts, func(f store.Fact) bool { return f.ID == id }) {
					gone = append(gone, id)
				}
			}
			if !slices.Equal(gone, c.gone) || got.cut != 2 || got.dropped != 0 {
				t.Errorf("facts %v went, %+v, want %v", gone, got, c.gone)
			}
		})
	}
}

// A fact cut from the file may be named by its question still, so no later
// run gives its number to another, which would answer that question.
func TestANumberOfAFactIsNeverGivenTwice(t *testing.T) {
	t.Parallel()
	s, items := story()
	res := store.Research{
		Facts:     []store.Fact{{ID: 4, Quote: "an old fact", Page: "https://a.example"}},
		Questions: []store.Question{{ID: 1, Text: "Compared to what?", State: store.QuestionAnswered, Answer: []int{4, 9}}},
	}
	if id := newState(&res, s, items, nil, nil).nextID(); id != 10 {
		t.Errorf("the next fact is %d, want 10, since question 1 names 9", id)
	}
}

// The plan is asked with each fact once, by its id, without the quotes
// and pages a draft is shown, issue 188.
func TestThePlanReadsEachFactOnce(t *testing.T) {
	t.Parallel()
	s, items := story()
	res := store.Research{Core: "A devnet started", Facts: []store.Fact{
		{ID: 1, Says: "Devnet 3 started on Monday", Quote: "started devnet 3 on Monday", Page: "https://a.example", Kind: "news"},
	}}
	st := newState(&res, s, items, []string{"What exactly happened?"}, nil)
	var asked string
	m := &model{plan: func(user string) string {
		asked = user
		return noPlan(user)
	}}
	if _, err := (Run{Model: m.ask}).ask(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(asked, "Devnet 3 started on Monday"); n != 1 || strings.Contains(asked, "started devnet 3 on Monday") ||
		!strings.Contains(asked, "Core: A devnet started") {
		t.Errorf("the plan read the fact %d times, or its quote, or not the core: %q", n, asked)
	}
}

// A data story reads first what the dashboard's own numbers say behind
// its finding, given whole and never read from the web: Fraxtal's
// research looked on the web for why its transactions rose and read
// pages of other chains, when DefiLlama said Frax Swap's fees rose that
// week, issue 344. A story of news asks for none.
func TestADataStoryReadsWhatMovedItsFindingFirst(t *testing.T) {
	t.Parallel()
	const told = "Weekly transactions on Fraxtal up 61 % in a week"
	items := []store.Item{{ID: "f", Kind: "finding", Place: "txcount/fraxtal", URL: "https://www.growthepie.com/fundamentals/transaction-count", Title: told, At: day, Text: "Weekly transactions on Fraxtal: 1.2 million, +61 %."}}
	s := store.Story{ID: "d", Items: []string{"f"}, Headline: told}
	const apps = "Fees paid on Fraxtal in the last 7 days: $6,550. The apps with the most: 1. Frax Swap (Dexs, part of Frax Finance), $4,145, $1,723 the week before, +141 %."
	const others = "Of the 24 other chains it follows, 5 went up by 10 % or more over the same days."
	breakdown := "https://defillama.com/chain/Fraxtal"
	var asked []string
	numbers := func(_ context.Context, it store.Item) data.Behind {
		asked = append(asked, it.ID)
		return data.Behind{Pages: []store.Linked{{URL: breakdown, Title: "The apps behind Fraxtal's fees and trades on DefiLlama", Text: apps},
			{URL: "https://www.growthepie.com/fundamentals/transaction-count", Title: "The other chains beside Fraxtal on growthepie", Text: others}}}
	}
	var noted []string
	m := &model{plan: noPlan, narrow: keepAll, note: func(user string) string {
		noted = append(noted, user)
		return `{"facts":[],"links":[],"note":"numbers"}`
	}}
	read := map[string]bool{}
	run := Run{Model: m.ask, Questions: []string{"Why?"}, Now: func() time.Time { return day }, Numbers: numbers,
		Read: func(_ context.Context, link string) (Page, error) {
			read[link] = true
			return Page{Link: link, Text: "A dashboard."}, nil
		}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "f" || read[breakdown] {
		t.Errorf("the breakdown was asked for %v and read from the web %v, want asked once for the finding and never read", asked, read[breakdown])
	}
	// The page as it reads without the numbers of its lines.
	numbered := regexp.MustCompile(`\n\d+\. `)
	for _, page := range []string{apps, others} {
		if !slices.ContainsFunc(noted, func(u string) bool { return strings.Contains(numbered.ReplaceAllString(u, " "), page) }) {
			t.Errorf("no page noted says %q of the finding: %q", page, noted)
		}
	}
	if !slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == breakdown }) {
		t.Errorf("the trail holds no breakdown: %+v", res.Trail)
	}
	// Research again asks again, its link known only from the answer,
	// and does not read the same breakdown twice.
	s.Research = &res
	asked = nil
	m.asks = nil
	again, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(slices.DeleteFunc(slices.Clone(again.Trail), func(r store.Read) bool { return r.Link != breakdown })); n != 1 {
		t.Errorf("Research again read the breakdown %d times in all, want once", n)
	}

	news, newsItems := story()
	asked = nil
	run.Read = pages{}.read
	if _, _, err := run.Research(context.Background(), news, newsItems); err != nil || len(asked) != 0 {
		t.Errorf("a story of news asked for a breakdown %v, %v", asked, err)
	}
}

// Where one day made the change of a number, the news of that day which
// names the thing, or the project it is of, is read before anything else,
// whatever it shares with the finding: Fraxtal's token rose 74 % on the
// day an article told of Frax's license, which names no Fraxtal, and the
// app held it unread, report of 24 December 2026. Other news of the day,
// news of the project from another week, another dashboard's number and
// news from after the day are not. A number with no such day reads none.
func TestTheNewsOfTheDayANumberBrokeIsReadFirst(t *testing.T) {
	t.Parallel()
	const told = "Market cap of Fraxtal's token up 74 % in a week"
	broke := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	items := []store.Item{{ID: "f", Kind: "finding", Place: "market-cap/fraxtal", URL: "https://www.growthepie.com/fundamentals/market-cap", Title: told, At: broke.AddDate(0, 0, 4), Text: "Market cap of Fraxtal's token: $35 million, +74 %."}}
	s := store.Story{ID: "d", Items: []string{"f"}, Headline: told}
	kept := []store.Item{
		{ID: "late", URL: "https://news.example/after", Title: "Frax opens an office", At: broke.AddDate(0, 0, 2)},
		{ID: "text", URL: "https://news.example/named-in-text", Title: "Stablecoins in Congress", At: broke.Add(20 * time.Hour), Text: "Issuers such as Frax asked for a license."},
		{ID: "title", URL: "https://news.example/license", Title: "Frax gets a US stablecoin license", At: broke.Add(-10 * time.Hour), Text: "The regulator approved it on Tuesday."},
		{ID: "old", URL: "https://news.example/old", Title: "Frax plans a chain", At: broke.AddDate(0, 0, -9)},
		{ID: "other", URL: "https://news.example/other", Title: "Aave votes on a fee", At: broke.Add(9 * time.Hour)},
		{ID: "number", Kind: "finding", URL: "https://defillama.com/protocol/frax", Title: "Frax fees up 40 % in a week", At: broke.Add(9 * time.Hour)},
	}
	archive := Join(ItemsOf(store.Brief{Items: kept}))
	want := []string{"https://news.example/license", "https://news.example/named-in-text"}
	for _, c := range []struct {
		name   string
		behind data.Behind
		first  []string
	}{
		{"one day", data.Behind{Course: data.Course{Shape: data.CourseDay, Day: broke, Text: "One day made it."}, Project: "Frax Finance"}, want},
		{"spread", data.Behind{Course: data.Course{Shape: data.CourseSpread, Text: "No one day made it."}, Project: "Frax Finance", Who: "Frax Swap had it."}, nil},
		{"nobody", data.Behind{Project: "Frax Finance", Nobody: "Many small ones did."}, nil},
	} {
		run := Run{Model: (&model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` }}).ask,
			Questions: []string{"Why?"}, Now: func() time.Time { return day }, Archive: archive,
			Numbers: func(context.Context, store.Item) data.Behind { return c.behind },
			Read:    func(_ context.Context, link string) (Page, error) { return Page{Link: link, Text: "A dashboard."}, nil }}
		res, counts, err := run.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if res.Course != c.behind.Course.Text || counts.Course != c.behind.Course.Shape || counts.DayNews != len(c.first) {
			t.Errorf("%s: kept the course %q, shape %q and %d pages of news, want %d", c.name, res.Course, counts.Course, counts.DayNews, len(c.first))
		}
		if res.Who != c.behind.Who || res.Nobody != c.behind.Nobody {
			t.Errorf("%s: kept that %q moved it, nobody %q", c.name, res.Who, res.Nobody)
		}
		var read []string
		for _, r := range res.Trail {
			read = append(read, r.Link)
		}
		if n := len(c.first); len(read) < n || !slices.Equal(read[:n], c.first) {
			t.Errorf("%s: read %q, want the news of the day first, %q", c.name, read, c.first)
		}
		for _, never := range []string{"https://news.example/after", "https://news.example/old", "https://news.example/other"} {
			if slices.Contains(read, never) && len(c.first) > 0 {
				t.Errorf("%s: read %s, which is no news of the day about it", c.name, never)
			}
		}
	}
}

// Every page is asked why the story happened, and only a sentence a page
// itself gives as the reason answers that: the question of Settings that
// asked it before was closed by any fact of how a thing works, and 22 of
// the 39 stories of 19 to 23 December 2026 went out with no reason. A
// sentence the page lacks, one that says no reason is known and a fact the
// plan takes for the answer give none. What led up to it is kept as that,
// and answers nothing.
func TestEveryPageIsAskedWhyTheStoryHappened(t *testing.T) {
	t.Parallel()
	const devnet, call = "https://news.example/devnet", "https://github.com/ethereum/pm/issues/1"
	notes := map[string]string{
		devnet: `{"facts":[{"quote":"started devnet 3 on Monday","answers":[1]}],"links":[],"note":"the item"}`,
		call:   `{"facts":[{"quote":"devnet 2 split on Friday","answers":[1]}],"links":[],"note":"the call"}`,
	}
	whys := map[string]string{
		devnet: `{"why":[{"quote":"The teams wanted to lift the gas limit","kind":"reason"},{"quote":"no reason was given","kind":"none"}]}`,
		call:   `{"why":[{"quote":"Devnet 3 follows after devnet 2 split on Friday","kind":"led"},{"quote":"to test the fix of that split","kind":"reason"}]}`,
	}
	of := func(user string, answers map[string]string, none string) string {
		for link, answer := range answers {
			if strings.Contains(user, "Page: "+link+"\n") {
				return answer
			}
		}
		return none
	}
	for _, c := range []struct {
		name, text string
		state      string
		joins      map[string]string
	}{
		{"a page says why", "Devnet 3 follows after devnet 2 split on Friday. It starts now to test the fix of that split.", store.QuestionAnswered,
			map[string]string{"Client teams started devnet 3 on Monday with every change of the fork.": "", "Devnet 3 follows after devnet 2 split on Friday.": store.JoinsLed, "It starts now to test the fix of that split.": store.JoinsReason}},
		{"a page says what led to it", "Devnet 3 follows after devnet 2 split on Friday.", store.QuestionOpen,
			map[string]string{"Client teams started devnet 3 on Monday with every change of the fork.": "", "Devnet 3 follows after devnet 2 split on Friday.": store.JoinsLed}},
	} {
		s, items := story()
		var noted []string
		asked := 0
		m := &model{narrow: keepAll, note: func(user string) string {
			noted = append(noted, user)
			return of(user, notes, `{"facts":[],"links":[],"note":"nothing"}`)
		}, why: func(user string) string {
			// It goes on from what the note read, so the server reads no
			// page twice.
			if strings.HasPrefix(user, noted[len(noted)-1]) && strings.Contains(user, "What happened: Devnet 3 starts\nThe question: Why did this happen, and why now?\n") {
				asked++
			}
			return of(user, whys, `{"why":[]}`)
		}, tied: tiedBy("test the fix", "a split", "Devnet 3 starts because the fix of the split of devnet 2 needs a test."), plan: func(string) string {
			// The plan takes the first fact for the answer to everything.
			return `{"open":[{"question":1,"says":"yes","facts":[1]},{"question":2,"says":"yes","facts":[1]}],"own":[]}`
		}}
		run := Run{Model: m.ask, Read: pages{call: {Text: c.text}}.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }}
		res, got, err := run.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if asked != len(noted) || asked < 2 {
			t.Errorf("%s: %d of %d pages were asked why", c.name, asked, len(noted))
		}
		joins := map[string]string{}
		for _, f := range res.Facts {
			joins[f.Quote] = f.Joins
			if f.Joins == store.JoinsReason && f.Before != "Devnet 3 follows after devnet 2 split on Friday." {
				t.Errorf("%s: kept %q before the reason, want the sentence its page has there", c.name, f.Before)
			}
		}
		if !maps.Equal(joins, c.joins) {
			t.Errorf("%s: the facts join the news as %q, want %q", c.name, joins, c.joins)
		}
		i := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Reason })
		if i < 0 || res.Questions[i].State != c.state {
			t.Errorf("%s: questions %+v, want the one for the reason %s", c.name, res.Questions, c.state)
		}
		if reasons := len(c.joins) - 2; got.Reasons != reasons || got.Led != 1 {
			t.Errorf("%s: counted %d reasons and %d that led to it, want %d and 1", c.name, got.Reasons, got.Led, reasons)
		}
	}
}

// A reason is held to the story as every fact is: a page that tells of the
// Starknet upgrade and then of a lender's hack on Solana gives why the
// upgrade came, by the sentence before it that names it, and what the model
// takes from the hack is other news, kept under the page's sentence on
// Starknet and answering nothing, review of 24 December 2026.
func TestAReasonOfOtherNewsOnThePageIsNoReasonOfTheStory(t *testing.T) {
	t.Parallel()
	const post, wire = "https://news.example/upgrade", "https://wire.example/week"
	const own, other = "Its fees had tripled in a month.", "The lender on Solana lost the funds because a key had leaked."
	filler := strings.Repeat("The rest of the week was quiet for the market. ", 40)
	text := "Starknet moved its upgrade forward to Monday. " + own + " " + filler + "A lender was hacked on Tuesday. The team stopped it. " + other + " " + filler + "Starknet starts it on Monday."
	items := []store.Item{{ID: "p", Kind: "feed", URL: post, Title: "The upgrade of Starknet comes earlier", At: day, Text: "The upgrade of Starknet comes earlier."}}
	m := &model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[{"n":1,"for":[1]}],"note":"a page"}` },
		why: func(string) string {
			return `{"why":[{"quote":"` + own + `","kind":"reason"},{"quote":"` + other + `","kind":"reason"}]}`
		}, tied: tiedBy(own, "fees", "The upgrade of Starknet comes earlier because its fees had tripled in a month.")}
	run := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day },
		Read: pages{post: {Text: "The upgrade of Starknet comes earlier.", Links: []string{wire}}, wire: {Title: "The week", Text: text}}.read}
	res, got, err := run.Research(context.Background(), store.Story{ID: "s", Items: []string{"p"}, Headline: "The upgrade of Starknet comes earlier"}, items)
	if err != nil {
		t.Fatal(err)
	}
	joins := map[string]string{}
	for _, f := range res.Facts {
		joins[f.Quote] = f.Joins + "|" + f.Beside
	}
	if want := map[string]string{own: store.JoinsReason + "|Starknet moved its upgrade forward to Monday.", other: "|Starknet moved its upgrade forward to Monday."}; !maps.Equal(joins, want) || got.Reasons != 1 || got.Elsewhere != 1 {
		t.Errorf("kept %q, %d reasons and %d of other news, want %q", joins, got.Reasons, got.Elsewhere, want)
	}
	i := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Reason })
	if why, ok := res.Why(); !ok || why.Quote != own || len(res.OwnNews().Facts) != 1 || len(res.Questions[i].Answer) != 1 {
		t.Errorf("the reason is %q, answering %v, want the one on Starknet as the story's own", why.Quote, res.Questions[i].Answer)
	}
}

// A story that names nothing of its own takes its reason only from a page
// it leads to itself: every page is about such a story, and one on the
// fall of Bitcoin gave why that fell for the costs on layer 2, tried on
// 24 December 2026. One that names something asks the page too.
func TestAStoryThatNamesNothingTakesNoReasonFromAnotherPage(t *testing.T) {
	t.Parallel()
	const post, other = "https://news.example/costs", "https://wire.example/market"
	for _, c := range []struct {
		headline string
		asked    []string
	}{
		{"Median costs of transactions dropped to a new low", []string{post}},
		{"Median costs on Starknet dropped to a new low", []string{post, other}},
	} {
		items := []store.Item{{ID: "p", Kind: "feed", URL: post, Title: c.headline, At: day, Text: c.headline + "."}}
		var asked []string
		m := &model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[{"n":1,"for":[1]}],"note":"a page"}` },
			why: func(user string) string {
				for _, link := range []string{post, other} {
					if strings.Contains(user, "Page: "+link+"\n") {
						asked = append(asked, link)
					}
				}
				return `{"why":[]}`
			}}
		run := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day },
			Read: pages{
				post:  {Title: c.headline, Text: c.headline + ".", Links: []string{other}},
				other: {Title: "The market falls", Text: "The market fell because buyers left. Starknet fell too.", Links: []string{post}},
			}.read}
		res, _, err := run.Research(context.Background(), store.Story{ID: "s", Items: []string{"p"}, Headline: c.headline}, items)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(asked, c.asked) || !slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == other && !r.Other }) {
			t.Errorf("%s: asked %q why, want %q, with both read, %+v", c.headline, asked, c.asked, res.Trail)
		}
	}
}

// A data story is asked what moved its number on the day that did it, and
// its dashboards are never asked: they tell what moved beside what. The
// news beside them is. The web is searched for the reason only where there is a
// day to look at.
func TestADataStoryIsAskedWhatMovedItsNumber(t *testing.T) {
	t.Parallel()
	const told, page, apps, post = "Fees paid to Titan Builder up 236 % in a week", "https://defillama.com/protocol/titan-builder", "https://defillama.com/chain/Ethereum", "https://news.example/post"
	items := []store.Item{{ID: "f", Kind: "finding", Place: "protocol-fees/titan-builder", URL: page, Title: told, At: day, Text: "Fees paid to Titan Builder rose."}}
	s := store.Story{ID: "d", Items: []string{"f"}, Headline: told}
	archive := Join(ItemsOf(store.Brief{Items: []store.Item{{ID: "p", URL: post, Title: "Fees paid to Titan Builder for a rescue", At: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC), Text: "The rescue team paid the builder 2,000 ETH."}}}))
	for _, c := range []struct {
		course data.Course
		asks   string
		// news is how many pages of news are read and asked, and wanted
		// whether the web is searched for the reason.
		news   int
		wanted bool
	}{
		{data.Course{Shape: data.CourseDay, Day: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), Text: "One day made it."}, "What moved the number so much on 18 December 2026?", 1, true},
		{data.Course{Shape: data.CourseSpread, Text: "No one day made it."}, "What moved the number?", 0, false},
	} {
		asked, wanted := 0, false
		m := &model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[],"note":"numbers"}` },
			why: func(user string) string {
				if strings.Contains(user, "Page: "+post+"\n") && strings.Contains(user, "What happened: "+told+". "+c.course.Text+"\nThe question: "+c.asks+"\n") {
					asked++
				}
				return `{"why":[{"quote":"Uniswap paid the most","kind":"reason"},{"quote":"Fees paid to Titan Builder rose","kind":"reason"}]}`
			}}
		run := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Archive: archive,
			Numbers: func(context.Context, store.Item) data.Behind {
				return data.Behind{Course: c.course, Pages: []store.Linked{{URL: apps, Title: "The apps", Text: "Uniswap paid the most."}}}
			},
			Read: func(_ context.Context, link string) (Page, error) {
				return Page{Link: link, Text: "Fees paid to Titan Builder rose."}, nil
			},
			Seek: func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
				wanted = len(open) > 0 && open[0].Reason
				return nil
			}}
		res, got, err := run.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if asked != c.news || m.asks["why"] != c.news || !slices.ContainsFunc(res.Questions, func(q store.Question) bool { return q.Reason && q.Text == c.asks }) || got.Reasons != 0 || len(res.Facts) != 0 {
			t.Errorf("%s: %d of %d asks are of the post, %d reasons, facts %+v, questions %+v, want %d asks of the post alone, %q, and nothing taken that it does not say", c.course.Shape, asked, m.asks["why"], got.Reasons, res.Facts, res.Questions, c.news, c.asks)
		}
		if wanted != c.wanted {
			t.Errorf("%s: the web was asked for the reason %v, want %v", c.course.Shape, wanted, c.wanted)
		}
	}
}

// A button that shares a page, or a stock photo, is never a lead: of
// 676 pages research read from 16 to 19 December 2026, 42 were such and
// none gave a fact, issue 345. A channel on t.me, a post on X and a
// page that names a share are still read. Neither is a page to sign up
// or log in, or a link with a referral code, issue 395, or a page of X
// that is no post, issue 595.
func TestShareButtonsAndStockPhotosAreNeverRead(t *testing.T) {
	t.Parallel()
	for _, link := range []string{
		"https://twitter.com/intent/tweet?text=hi&url=https://a.example",
		"https://x.com/intent/post?url=a",
		"https://www.facebook.com/sharer/sharer.php?u=https://a.example",
		"https://www.linkedin.com/shareArticle?mini=true&url=a",
		"https://t.me/share/url?url=a",
		"https://wa.me/?text=a",
		"https://vk.com/share.php?url=a",
		"https://pixabay.com/photos/ethereum-1234/",
		"https://cdn.pixabay.com/photo/2021/ethereum.jpg",
		"https://www.reddit.com/submit?url=a",
		"https://www.weex.com/en/register?vipCode=basecampm",
		"https://weex.com/login",
		"https://exchange.example/trade?referralCode=abc",
		"https://x.com/pendle_fi",
		"https://x.com/i/article/2135495018236227584",
		"https://x.com/_SEAL_Org/article/2135500405282922915/media/2135492557144473600",
		"https://twitter.com/safe",
	} {
		if !shareLink(clean(link)) {
			t.Errorf("%s is read", link)
		}
	}
	for _, link := range []string{
		"https://t.me/ethereumnews",
		"https://x.com/VitalikButerin/status/1",
		// The address the app gives a post whose author it does not know.
		"https://x.com/i/status/2135375604316881087",
		"https://blog.example/share-of-staking",
		"https://www.reddit.com/r/ethereum/comments/1",
		"https://facebook.com/ethereumproject",
		"https://docs.example/how-to-register-a-validator",
		"https://ens.domains/register/guide",
	} {
		if shareLink(clean(link)) {
			t.Errorf("%s is never read", link)
		}
	}
	st := newState(&store.Research{}, store.Story{}, []store.Item{{ID: "a", URL: "https://news.example/a", Links: []string{"https://twitter.com/intent/tweet?url=x", "https://report.example/b"}}}, nil, nil)
	var leads []string
	for _, l := range st.res.Frontier {
		leads = append(leads, l.Link)
	}
	if strings.Join(leads, " ") != "https://news.example/a https://report.example/b" {
		t.Errorf("the frontier is %v, want the item and the report, not the share button", leads)
	}
}

// A list of headlines, a tag's or a category's, is read only when
// nothing else is left, so a turn reads the news a page links to before
// the lists it links to: 29 of 230 pages were a wire's tag lists, report
// of 21 December 2026, issue 396. One the user's note links is read
// first, and a release's tag on GitHub is no list.
func TestAListOfHeadlinesIsReadLast(t *testing.T) {
	t.Parallel()
	list, other, news := "https://wire.example/tags/uniswap", "https://wire.example/category/ethereum", "https://wire.example/about-the-hack"
	items := []store.Item{{ID: "a", URL: "https://wire.example/a", Links: []string{list, other, news}}}
	st := newState(&store.Research{}, store.Story{}, items, []string{"What exactly happened?"}, nil)
	st.drop("https://wire.example/a")
	st.forLead(list, 1)
	links := func(picks []pick) string {
		var out []string
		for _, p := range picks {
			out = append(out, p.lead.Link)
		}
		return strings.Join(out, " ")
	}
	for _, explore := range []bool{false, true} {
		if got, want := links(st.pick(3, explore)), news+" "+list+" "+other; got != want {
			t.Errorf("exploring %v it reads %s, want %s", explore, got, want)
		}
	}
	// The archive is asked for a question only a list is left for, and
	// the question stays open for the list.
	if n := st.search(ArchiveFrom(slices.Values(briefs([]store.Item{{URL: "https://other.example/1", Title: "Nothing of it"}})), nil)); n != 0 || !st.searched[1] {
		t.Errorf("the archive was asked: %v, and gave %d leads", st.searched[1], n)
	}
	if st.settle(2); st.question(1).State != store.QuestionOpen {
		t.Errorf("the question is %s with a list left to read", st.question(1).State)
	}

	// Nor is a list read, or shown to the plan, before articles that lie
	// farther from the story, all for one question.
	far := newState(&store.Research{}, store.Story{}, nil, []string{"What exactly happened?"}, nil)
	far.lead(store.Lead{Link: list, Step: 1, For: []int{1}})
	for i := range 3 {
		far.lead(store.Lead{Link: fmt.Sprintf("https://wire.example/news-%d", i), Step: 2, For: []int{1}})
	}
	for _, p := range far.pick(3, false) {
		if p.lead.Link == list {
			t.Error("the list was read before an article two links away")
		}
	}

	st.setNote("See "+list, nil)
	if got, want := links(st.pick(2, false)), list+" "+news; got != want {
		t.Errorf("with the list in the note it reads %s, want %s", got, want)
	}
	for link, want := range map[string]bool{
		"https://basecamp.example/tag/staking":                            true,
		"https://blog.uniswap.org/category/unichain":                      true,
		"https://wire.example/en/tags/defi/page/2":                        true,
		"https://wire.example/authors/somebody":                           true,
		"https://github.com/ethereum/consensus-specs/releases/tag/v1.7.0": false,
		"https://wire.example/news/tags":                                  false,
		"https://wire.example/price-tag-of-a-bridge":                      false,
		"https://wire.example":                                            false,
		"https://wire.example/":                                           false,
	} {
		if got := listPage(link); got != want {
			t.Errorf("%s is a list: %v, want %v", link, got, want)
		}
	}
}

// A note gives each fact only the page's own words and each link only
// the questions it may answer, as the user chose on 19 December 2026,
// since writing them out again took most of the model's time. The plan
// reads those questions in place of a reason.
func TestANotePointsAtLinesAndThePlanSeesWhatALinkMayAnswer(t *testing.T) {
	t.Parallel()
	s, items := story()
	var plans, narrows []string
	m := &model{narrow: func(user string) string {
		narrows = append(narrows, user)
		return keepAll(user)
	}, plan: func(user string) string {
		plans = append(plans, user)
		return noPlan(user)
	}, note: func(user string) string {
		if strings.Contains(user, "Page: https://github.com/ethereum/pm/issues/1") {
			return `{"facts":[{"quote":"devnet 3 runs the fork","answers":[1]}],"links":[{"n":1,"for":[1]}],"note":"the call"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	read := pages{"https://github.com/ethereum/pm/issues/1": {Text: "On the call: devnet 3 runs the fork.", Links: []string{"https://eips.example/7928"}}}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }}
	if _, _, err := run.Research(context.Background(), s, items); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(noteSchema(12), "says") {
		t.Errorf("the note's schema still asks for a retelling: %s", noteSchema(12))
	}
	seen := false
	for _, p := range plans {
		if strings.Contains(p, "https://eips.example/7928 (may answer 1)") {
			seen = true
		}
	}
	if !seen {
		t.Errorf("no plan was shown the link with the question it may answer: %q", plans)
	}
	// A fact with no retelling is sorted and planned by its quote, never
	// as an empty line.
	for name, users := range map[string][]string{"narrowing": narrows, "plan": plans} {
		if len(users) == 0 || !strings.Contains(users[len(users)-1], ". On the call: devnet 3 runs the fork.\n") {
			t.Errorf("the %s was not shown the fact's quote: %q", name, users)
		}
	}
}

// A protocol's finding links the protocol's page on DefiLlama, which is
// the breakdown's own link too: the page is read with the finding's
// numbers first, then what the protocol is, then the dashboard, never
// the breakdown in place of them.
func TestAProtocolsBreakdownJoinsItsFindingsPage(t *testing.T) {
	t.Parallel()
	link := "https://defillama.com/protocol/bopamm"
	items := []store.Item{{ID: "f", Kind: "finding", Place: "protocol-volume/bopamm", URL: link, Title: "bopAMM up 40 % in a week", At: day, Text: "bopAMM traded $1.2 million in a week, +40 %."}}
	s := store.Story{ID: "d", Items: []string{"f"}, Headline: "bopAMM up 40 % in a week"}
	st := newState(&store.Research{}, s, items, nil, nil)
	st.numbers(context.Background(), func(context.Context, store.Item) data.Behind {
		return data.Behind{Pages: []store.Linked{{URL: link, Title: "What bopAMM is, on DefiLlama", Text: "bopAMM: a proprietary AMM on Ethereum."}}}
	}, nil, s, items)
	got, err := st.page(context.Background(), func(_ context.Context, l string) (Page, error) {
		return Page{Link: l, Text: "The dashboard as it stands today."}, nil
	}, link)
	want := "bopAMM traded $1.2 million in a week, +40 %."
	if err != nil || !strings.HasPrefix(got.Text, want) || !strings.Contains(got.Text, "What bopAMM is, on DefiLlama: bopAMM: a proprietary AMM on Ethereum.") || !strings.HasSuffix(got.Text, "The dashboard as it stands today.") {
		t.Errorf("the finding's page reads %q, %v, want its numbers, what it is, then the dashboard", got.Text, err)
	}
}

// Research kept before share buttons were left out drops them from its
// frontier when it runs again.
func TestShareButtonsKeptBeforeAreLeftOut(t *testing.T) {
	t.Parallel()
	res := &store.Research{Frontier: []store.Lead{{Link: "https://twitter.com/intent/tweet?url=a"}, {Link: "https://report.example/b"}}}
	newState(res, store.Story{}, nil, nil, nil)
	if len(res.Frontier) != 1 || res.Frontier[0].Link != "https://report.example/b" {
		t.Errorf("the frontier is %+v, want the report alone", res.Frontier)
	}
}

// KeepPages is given every page as the model was given it, the text it
// read, and never a page that could not be read or one read before
// under another link, so the pages kept are the pages a way of asking
// can be tried again on.
func TestKeepPagesIsGivenEveryPageTheModelIsGiven(t *testing.T) {
	t.Parallel()
	s, items := story()
	text := strings.Repeat("The fork moves the gas limit and the blob count for every client team. ", 5)
	items[0].Links = []string{"https://blog.example/fork", "https://copy.example/fork", "https://gone.example/"}
	read := pages{"https://blog.example/fork": {Title: "The fork", Text: text, Links: []string{"https://eips.example/1"}}, "https://copy.example/fork": {Text: text}}
	var noted []string
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		noted = append(noted, strings.SplitN(strings.SplitN(user, "Page: ", 2)[1], "\n", 2)[0])
		return `{"facts":[],"links":[],"note":"x"}`
	}}
	var kept []store.ResearchPage
	calls := 0
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?", "Why this way?"}, Now: func() time.Time { return day },
		KeepPages: func(p []store.ResearchPage) { calls++; kept = append(kept, p...) }}
	_, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	var links []string
	for _, p := range kept {
		links = append(links, p.Link)
	}
	if !slices.Equal(links, noted) || calls > c.Turns {
		t.Errorf("kept %v in %d calls over %d turns, want the pages the model was given %v, once a turn at most", links, calls, c.Turns, noted)
	}
	i := slices.Index(links, "https://blog.example/fork")
	if i < 0 || kept[i].Title != "The fork" || kept[i].Text != text || !slices.Equal(kept[i].Links, []string{"https://eips.example/1"}) || !kept[i].At.Equal(day) {
		t.Errorf("kept %+v, want the fork's page as it was read", kept)
	}
	if slices.Contains(links, "https://copy.example/fork") || slices.Contains(links, "https://gone.example/") {
		t.Errorf("kept %v, a copy or a page that could not be read", links)
	}
}

// A page research took a fact from keeps the accounts it links to on the
// trail, for Tags to suggest, and a page that gave none keeps none: it
// was not about the story, and neither are its accounts.
func TestAPageWithAFactKeepsTheAccountsItLinksTo(t *testing.T) {
	t.Parallel()
	const one, two, three = "https://a.example/one", "https://b.example/two", "https://c.example/three"
	items := []store.Item{{ID: "i", Kind: "article", URL: one, Title: "A fork", At: day, Text: "A fork is coming."}}
	s := store.Story{ID: "s", Items: []string{"i"}, Headline: "A fork is coming"}
	m := &model{plan: noPlan, narrow: keepAll, note: func(user string) string {
		if strings.Contains(user, "Page: "+one) {
			return `{"facts":[{"quote":"The fork ships on 3 March.","answers":[1]}],"links":[{"n":1,"for":[2]}],"note":"the date"}`
		}
		if strings.Contains(user, "Page: "+two) {
			return `{"facts":[],"links":[{"n":1,"for":[2]}],"note":"nothing"}`
		}
		// A fact lost on its way ties the page to the story no more than none.
		return `{"facts":[{"line":99,"answers":[2]}],"links":[],"note":"lost"}`
	}}
	run := Run{Model: m.ask, Questions: []string{"When?", "Who?"}, Now: func() time.Time { return day },
		Read: func(_ context.Context, link string) (Page, error) {
			if link == one {
				return Page{Link: one, Text: "The fork ships on 3 March. It is a long page about the fork and when it ships.", Links: []string{two}, Profiles: []string{"https://x.com/forkteam"}}, nil
			}
			return Page{Link: link, Text: "Something else entirely, on another page.", Links: []string{three}, Profiles: []string{"https://x.com/publisher"}}, nil
		}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	kept := map[string][]string{}
	for _, r := range res.Trail {
		kept[r.Link] = r.Profiles
	}
	for _, link := range []string{two, three} {
		if _, ok := kept[link]; !ok {
			t.Fatalf("%s was not read: %+v", link, res.Trail)
		}
	}
	if !slices.Equal(kept[one], []string{"https://x.com/forkteam"}) || kept[two] != nil || kept[three] != nil {
		t.Errorf("the trail keeps the accounts %q, want only the page with a fact's", kept)
	}
}

// The account DefiLlama gives a protocol reaches the trail with the
// page its numbers are read on, whether that is the finding's own page
// or a page of its own, review finding 6.
func TestTheAccountOfADataStorysProtocolIsKept(t *testing.T) {
	t.Parallel()
	const own, other = "https://defillama.com/protocol/compound-v3", "https://defillama.com/chain/Fraxtal"
	for _, link := range []string{own, other} {
		items := []store.Item{{ID: "f", Kind: "finding", Place: "protocol-fees/compound-v3", URL: own, Title: "Compound's fees up", At: day, Text: "Fees of Compound V3: $1.2 million, +61 %."}}
		s := store.Story{ID: "d", Items: []string{"f"}, Headline: "Compound's fees up"}
		numbers := func(context.Context, store.Item) data.Behind {
			return data.Behind{Pages: []store.Linked{{URL: link, Title: "What Compound V3 is, on DefiLlama", Text: "Compound V3 lends.", Profiles: []string{"https://x.com/Compound_xyz"}}}}
		}
		m := &model{plan: noPlan, narrow: keepAll, note: func(user string) string {
			return `{"facts":[{"quote":"Compound V3 lends.","answers":[1]}],"links":[],"note":"what it is"}`
		}}
		run := Run{Model: m.ask, Questions: []string{"What is it?"}, Now: func() time.Time { return day }, Numbers: numbers,
			Read: func(_ context.Context, l string) (Page, error) { return Page{Link: l, Text: "A dashboard."}, nil }}
		res, _, err := run.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(res.Trail, func(r store.Read) bool { return r.Link == link })
		if i < 0 || !slices.Equal(res.Trail[i].Profiles, []string{"https://x.com/Compound_xyz"}) {
			t.Errorf("read on %s, the trail is %+v, want Compound's account on its page", link, res.Trail)
		}
	}
}

// What a story names is asked of the chain once a run, beside its pages, with
// the user's note, and kept for the drafting. A run whose chain could not be read
// keeps what an earlier one was told, and one that read it and found nothing
// takes it away.
func TestWhatAStoryNamesIsAskedOfTheChain(t *testing.T) {
	t.Parallel()
	const before, now = "The address 0xa507…86b1 received 1 million DAI.", "The address 0xa507…86b1 received 2.62 million DAI."
	for _, c := range []struct {
		name, text, said, how, want string
		asked                       []string
	}{
		{"read", "It went to 0xa5074bb1a0e3c3e64a5a6eb1a0e3c3e64a5a86b1.", now, data.OnChainRead, now, []string{"a Who got it?"}},
		{"nothing worth telling", "It went to 0xa5074bb1a0e3c3e64a5a6eb1a0e3c3e64a5a86b1.", "", data.OnChainRead, "", []string{"a Who got it?"}},
		{"names nothing now", "It went away.", "", "", "", nil},
		{"not read", "It went to 0xa5074bb1a0e3c3e64a5a6eb1a0e3c3e64a5a86b1.", "", "the node gave no answer", before, []string{"a Who got it?"}},
	} {
		s, items := story()
		items[0].Text += " " + c.text
		s.Note, s.Research = "Who got it?", &store.Research{OnChain: before}
		var asked []string
		run := Run{Model: (&model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` }}).ask, Questions: []string{"Why?"}, Now: func() time.Time { return day }, Read: pages{}.read,
			OnChain: func(_ context.Context, of []store.Item, note string) (string, string) {
				asked = append(asked, of[0].ID+" "+note)
				return c.said, c.how
			}}
		res, counts, err := run.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if res.OnChain != c.want || counts.OnChain != c.how || !slices.Equal(asked, c.asked) {
			t.Errorf("%s: kept %q, ended %q, asked %q, want %q kept", c.name, res.OnChain, counts.OnChain, asked, c.want)
		}
	}
}
