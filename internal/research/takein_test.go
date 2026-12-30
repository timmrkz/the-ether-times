package research

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/engine/reader"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// alikeByWords stands in for the embedding model: two texts lie as close as the words
// they share.
func alikeByWords(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		p, sum := make([]float32, 512), 0.0
		for _, w := range stories.Terms(t) {
			h := fnv.New32a()
			_, _ = h.Write([]byte(w))
			p[h.Sum32()%512]++
		}
		for _, v := range p {
			sum += float64(v * v)
		}
		for j := range p {
			p[j] /= float32(math.Max(1, math.Sqrt(sum)))
		}
		out[i] = p
	}
	return out, nil
}

// pointsAt stands in for the reading model, which points at the answer to each question it
// knows and at nothing else.
func pointsAt(answers map[string]string) func(context.Context, string, []string) ([]reader.Mark, error) {
	return func(_ context.Context, question string, sentences []string) ([]reader.Mark, error) {
		out := make([]reader.Mark, len(sentences))
		for i, s := range sentences {
			out[i] = reader.Mark{To: 1, Sure: 0.001}
			for asks, answer := range answers {
				if at := strings.Index(s, answer); at >= 0 && strings.Contains(question, asks) {
					out[i] = reader.Mark{From: at, To: at + len(answer), Sure: 0.9}
				}
			}
		}
		return out, nil
	}
}

// drained is a story whose pages answer it one after the other: the why stands on the
// page its item links, and who froze the funds two pages further.
func drained() (store.Story, []store.Item, pages) {
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: "An attacker drained Truebit's contract"}
	items := []store.Item{{ID: "a", URL: "https://news.example/truebit", Title: "An attacker drained Truebit's contract",
		Text: "An attacker drained Truebit's contract on Monday.", Links: []string{"https://first.example/p"}}}
	return s, items, pages{
		"https://first.example/p":  {Title: "Truebit", Text: truebitWhy + " Its token TRU fell 99%.", Links: []string{"https://second.example/p"}},
		"https://second.example/p": {Title: "Truebit", Text: "Truebit has a new audit. " + truebitMaker, Links: []string{"https://third.example/p"}},
		"https://third.example/p":  {Title: "Truebit", Text: truebitWho},
	}
}

// The names of the asks a run that takes pages in makes while it reads.
const (
	picksAnswer     = "what answers a question" // for a letter, see stories.AnswerAsk
	raisesQuestions = "the questions a story raises"
)

const (
	truebitWhy   = "An attacker drained Truebit's contract because a check for overflow was missing."
	truebitMaker = "Truebit was built by the firm Acme Labs."
	items0       = "An attacker drained Truebit's contract on Monday."
	truebitWho   = "The attacker of Truebit's contract was the group Lazarus."
)

// letterOf stands in for the language model where it says by a letter which sentence
// answers a question: the one with the answer it knows, and none of the others.
func letterOf(user string, answers map[string]string) string {
	_, asks, _ := strings.Cut(user, "The question: ")
	asks, _, _ = strings.Cut(asks, "\n")
	for about, answer := range answers {
		if strings.Contains(asks, about) {
			return picked(user, answer)
		}
	}
	return picked(user, "")
}

// standsIn is what the stand-ins of takingIn know.
func standsIn() map[string]string {
	return map[string]string{"Why did": "a check for overflow was missing", "Which attacker": "the group Lazarus", "Who built": "the firm Acme Labs"}
}

// lineWith is the number of the sentence of an ask that has words, 0 for none.
func lineWith(user, words string) int {
	for l := range strings.Lines(user) {
		if n, said, ok := strings.Cut(l, ". "); ok && strings.Contains(said, words) {
			i, _ := strconv.Atoi(n)
			return i
		}
	}
	return 0
}

// whyTied stands in for the language model where it says which sentence tells why.
func whyTied(user string) string {
	n := lineWith(user, "a check for overflow was missing")
	if n == 0 {
		return `{"fact":0,"cause":"","says":"","short":""}`
	}
	return fmt.Sprintf(`{"fact":%d,"cause":"a check for overflow was missing","says":%q,"short":%[2]q}`, n, truebitWhy)
}

// takingIn is a run that takes pages into memory, with a language model that keeps the
// names of what else it was asked and says nothing but which sentence answers.
func takingIn(read Read, asked *[]string) Run {
	return Run{Read: read, Embed: alikeByWords, Now: func() time.Time { return day },
		Mark: pointsAt(standsIn()),
		Model: func(_ context.Context, a stories.Ask) (string, error) {
			if a.Name == picksAnswer {
				return letterOf(a.User, standsIn()), nil
			}
			*asked = append(*asked, a.Name)
			switch {
			case a.Schema == tiedSchema:
				return whyTied(a.User), nil
			case a.Schema == sortSchema:
				return fmt.Sprintf(`{"why":[%d],"add":[%d]}`, lineWith(a.User, "a check for overflow was missing"), lineWith(a.User, truebitMaker)), nil
			case a.Name == "the check of the reason":
				return "[[1,0,0,0],[1,0,0,0]]", nil
			case a.System == stories.WhoseAsk("", nil).System:
				return `{"whose":["` + strings.Repeat(`","`, strings.Count(a.User, "Whose is")-1) + `"]}`, nil
			}
			if a.Name == raisesQuestions {
				return `{"own":[{"from":2,"lacks":"the maker","text":"Who built Truebit?","serves":1,"guess":"","links":[]}]}`, nil
			}
			if a.Name == "the questions of the note" {
				return `{"questions":[{"words":"Who audits Truebit","question":"Who audits Truebit?","subject":["Truebit"],"asks":"other"}],"part":"none"}`, nil
			}
			return "", nil // nothing that fits, so the run goes on without it
		}}
}

// With the reading model there, pages are read whole, their links followed and the
// story's questions answered from them, and the language model is asked about none of it.
func TestResearchAsksMemoryAndNoLanguageModelReadsAPage(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	var asked []string
	var kept []store.ResearchPage
	run := takingIn(read.read, &asked)
	run.KeepPages = func(p []store.ResearchPage) { kept = append(kept, p...) }
	atPages := -1
	run.Told = func(Turn) { atPages = len(asked) }
	res, c, _ := run.Research(t.Context(), s, items)
	if got := asked[:max(0, atPages)]; !slices.Equal(got, []string{raisesQuestions}) {
		t.Errorf("the language model was asked %q while pages were read, want the story's questions alone, once", got)
	}
	if c.Pages != 4 || c.Taken != 4 || len(kept) != 4 {
		t.Errorf("read %d pages and kept %d, want the item's and the three linked one from the other", c.Pages, len(kept))
	}
	answer := func(asks string) string {
		for _, q := range res.Questions {
			i := slices.IndexFunc(res.Facts, func(f store.Fact) bool { return f.ID == q.Best })
			if strings.HasPrefix(q.Text, asks) && i >= 0 {
				return res.Facts[i].Quote
			}
		}
		return ""
	}
	if why, _ := res.Why(); why.Quote != truebitWhy {
		t.Errorf("why it happened is answered by %q, want %q", why.Quote, truebitWhy)
	}
	if got := answer("Which attacker"); got != truebitWho {
		t.Errorf("who it was is answered by %q, want %q", got, truebitWho)
	}
	if got := answer("Who built"); got != truebitMaker {
		t.Errorf("the question the language model raised is answered by %q, want %q", got, truebitMaker)
	}
	if !slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return f.Quote == truebitWhy && f.Joins == store.JoinsReason }) {
		t.Errorf("facts %+v, want the one that says why as the reason to look at", res.Facts)
	}
}

// A sentence the language model did not pick answers nothing, however close it lies and
// however sure the reading model is of its words.
func TestNothingAnswersThatTheLanguageModelDidNotPick(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	var asked []string
	run := takingIn(read.read, &asked)
	run.Model = func(_ context.Context, a stories.Ask) (string, error) {
		if a.Name == picksAnswer {
			return letterOf(a.User, nil), nil
		}
		return "", errors.New("this model answers nothing else")
	}
	res, _, _ := run.Research(t.Context(), s, items)
	for _, q := range res.Questions {
		if q.Best > 0 || q.State == store.QuestionAnswered {
			t.Errorf("%q counts as answered", q.Text)
		}
	}
}

// The questions of Settings name no story, so a run that asks memory asks none of them.
func TestAskingMemoryAsksNoQuestionOfSettings(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	var asked []string
	run := takingIn(read.read, &asked)
	run.Questions = []string{"Compared to what?"}
	res, _, _ := run.Research(t.Context(), s, items)
	if slices.ContainsFunc(res.Questions, func(q store.Question) bool { return q.Text == "Compared to what?" }) {
		t.Errorf("questions %+v", res.Questions)
	}
}

// A page is kept to its end for memory, though research shows its start alone.
func TestAPageTakenInIsKeptToItsEnd(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	const start = "Truebit checks long computations for contracts that can't run them on their own."
	read["https://first.example/p"] = Page{Title: "Truebit", Text: start, Whole: start + "\n" + truebitWhy}
	var asked []string
	var kept []store.ResearchPage
	run := takingIn(read.read, &asked)
	run.KeepPages = func(p []store.ResearchPage) { kept = append(kept, p...) }
	res, _, _ := run.Research(t.Context(), s, items)
	i := slices.IndexFunc(kept, func(p store.ResearchPage) bool { return p.Link == "https://first.example/p" })
	if i < 0 || !strings.HasSuffix(kept[i].Whole, truebitWhy) {
		t.Fatalf("kept %+v, want the page to its end", kept)
	}
	if !slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return f.Quote == truebitWhy }) {
		t.Errorf("facts %+v, want the one from the end of the page", res.Facts)
	}
}

// One source alone gives a likely answer, handed on and still looked for. A second one that
// knows it by itself closes the question, and one that copies the first does not.
func TestOnlyASecondSourceClosesAQuestion(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		second string
		closes bool
	}{
		"nobody else":   {"Truebit has a new audit.", false},
		"its copy":      {truebitWho, false},
		"another alone": {"On Monday the group Lazarus drained Truebit's contract, Chainalysis found.", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items, read := drained()
			read["https://second.example/p"] = Page{Title: "Truebit", Text: c.second, Links: []string{"https://third.example/p"}}
			var asked []string
			res, _, _ := takingIn(read.read, &asked).Research(t.Context(), s, items)
			i := slices.IndexFunc(res.Questions, func(q store.Question) bool { return strings.HasPrefix(q.Text, "Which attacker") })
			if i < 0 {
				t.Fatalf("questions %+v, want who it was", res.Questions)
			}
			if q := res.Questions[i]; q.Best == 0 || q.Likely == c.closes || (q.State == store.QuestionAnswered) != c.closes {
				t.Errorf("best %d, likely %v, state %s, want it closed: %v", q.Best, q.Likely, q.State, c.closes)
			}
		})
	}
}

// The web is paid for, so it is asked for nothing a page likely answered.
func TestNothingLikelyAnsweredIsSearchedFor(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	read["https://first.example/p"] = Page{Title: "Truebit", Text: truebitWhy + " " + truebitWho}
	var asked []string
	run := takingIn(read.read, &asked)
	var sought []string
	run.Seek = func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
		for _, q := range open {
			sought = append(sought, q.Text)
		}
		return nil
	}
	_, _, _ = run.Research(t.Context(), s, items)
	if slices.ContainsFunc(sought, func(q string) bool { return strings.HasPrefix(q, "Which attacker") || strings.HasPrefix(q, "Why did") }) {
		t.Errorf("searched for %q", sought)
	}
}

// What the note asks and why the news happened go to the web too where no page answers
// them, though memory holds pages and every link read is a lead for them.
func TestTheNoteAndTheReasonReachTheWebBesideAnArchive(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	read["https://first.example/p"] = Page{Title: "Truebit", Text: "Truebit is a protocol.", Links: []string{"https://second.example/p"}}
	read["https://second.example/p"] = Page{Title: "Truebit", Text: "Truebit has a new audit."}
	var asked []string
	run := takingIn(read.read, &asked)
	run.Note = func() string { return "Who audits Truebit?" }
	run.Archive = ArchiveFrom(slices.Values([]store.Brief{{ID: "2026-12-18", Items: []store.Item{{ID: "old", URL: "https://old.example/p", Title: "Kraken", Text: "Kraken lists a coin."}}}}), nil)
	var sought []store.Question
	run.Seek = func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
		sought = open
		return nil
	}
	_, _, _ = run.Research(t.Context(), s, items)
	if !slices.ContainsFunc(sought, func(q store.Question) bool { return q.Note }) || !slices.ContainsFunc(sought, func(q store.Question) bool { return q.Reason }) {
		t.Errorf("the web is offered %+v, want what the note asks and the reason too", sought)
	}
}

// A model that is down costs the marks and no reason, and the counts say so.
func TestWithoutAMarkTheReasonIsStillLookedAt(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	var asked []string
	run := takingIn(read.read, &asked)
	run.Mark = func(context.Context, string, []string) ([]reader.Mark, error) { return nil, errors.New("down") }
	res, c, _ := run.Research(t.Context(), s, items)
	if !c.Unread || !slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return f.Quote == truebitWhy && f.Joins == store.JoinsReason }) {
		t.Errorf("unread %v, facts %+v, want the sentence picked as a reason to look at", c.Unread, res.Facts)
	}
}

// The language model says once of the same sentences which answers a question.
func TestTheSameSentencesAreAskedOfOnce(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	var asked []string
	run := takingIn(read.read, &asked)
	model, times := run.Model, map[string]int{}
	run.Model = func(ctx context.Context, a stories.Ask) (string, error) {
		if a.Name == picksAnswer {
			times[a.User]++
		}
		return model(ctx, a)
	}
	_, _, _ = run.Research(t.Context(), s, items)
	for user, n := range times {
		if n > 1 {
			t.Errorf("asked %d times:\n%s", n, user)
		}
	}
	if len(times) == 0 {
		t.Error("nothing was asked")
	}
}

// Where the news gives no question why, the reason is looked for all the same.
func TestAStoryWithNoWhyOfItsOwnIsLookedThroughForOne(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	s.Headline, items[0].Title, items[0].Text = "Truebit: the $26 million hack", "Truebit: the $26 million hack", "Truebit: the $26 million hack."
	var asked []string
	res, _, err := takingIn(read.read, &asked).Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(res.Questions, func(q store.Question) bool { return q.Reason }) {
		t.Fatalf("questions %+v, want none why", res.Questions)
	}
	if why, _ := res.Why(); why.Quote != truebitWhy {
		t.Errorf("the reason is %q, want the sentence that says it", why.Quote)
	}
}

// The reason may stand far from the news in words, past the few sentences that tell the
// news again, and is found by what the reading model marks.
func TestTheReasonIsFoundBehindTheNewsToldAgain(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	var again strings.Builder
	for i := range 3 * whyNews {
		fmt.Fprintf(&again, "Truebit's contract was drained by an attacker, outlet %d says. ", i)
	}
	const why = "The code let anybody mint TRU since a check for overflow was missing."
	read["https://first.example/p"] = Page{Title: "Truebit", Text: again.String() + why}
	var asked []string
	res, _, err := takingIn(read.read, &asked).Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := res.Why(); got.Quote != why {
		t.Errorf("the reason is %q, want %q", got.Quote, why)
	}
}

// Where the story's own page says why and the sentence picked does not, the sentence that
// has the cause is the reason.
func TestAReasonTheItemsSayIsTheirsWhateverWasPicked(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	const why = "Truebit's contract let anybody in because a check for overflow was missing."
	items[0].Text += " " + why
	read["https://first.example/p"] = Page{Title: "Truebit", Text: truebitMaker}
	var asked []string
	run := takingIn(read.read, &asked)
	model := run.Model
	run.Model = func(ctx context.Context, a stories.Ask) (string, error) {
		switch a.Schema {
		case sortSchema:
			return fmt.Sprintf(`{"why":[%d],"add":[]}`, lineWith(a.User, truebitMaker)), nil
		case tiedSchema:
			return fmt.Sprintf(`{"fact":1,"cause":"a check for overflow was missing","says":%q,"short":%[1]q}`, truebitWhy), nil
		}
		return model(ctx, a)
	}
	res, _, err := run.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := res.Why(); got.Quote != why {
		t.Errorf("the reason is %q, want %q", got.Quote, why)
	}
}

// What the pages say beyond the news is picked for Write beside it, and a sentence the
// story's own items have is none of it.
func TestWhatAddsToTheNewsIsPickedForWrite(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		pick string
		want int
	}{"new": {truebitMaker, 1}, "said already": {items0, 0}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items, read := drained()
			var asked []string
			run := takingIn(read.read, &asked)
			model := run.Model
			run.Model = func(ctx context.Context, a stories.Ask) (string, error) {
				if a.Schema == sortSchema {
					return fmt.Sprintf(`{"why":[],"add":[%d]}`, lineWith(a.User, c.pick)), nil
				}
				return model(ctx, a)
			}
			res, counts, err := run.Research(t.Context(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, f := range res.Facts {
				if f.Joins == store.JoinsAdds {
					n++
				}
			}
			if n != c.want || counts.Adds != c.want {
				t.Errorf("%d sentences are picked and %d counted, want %d", n, counts.Adds, c.want)
			}
		})
	}
}

// A site is asked for two pages at once and no more, however many of its links stand open.
func TestASiteIsAskedForTwoPagesAtOnce(t *testing.T) {
	t.Parallel()
	const links = 12
	open, most := 0, 0
	var mu sync.Mutex
	together := make(chan struct{})
	run := Run{Read: func(context.Context, string) (Page, error) {
		mu.Lock()
		open++
		if most = max(most, open); open == siteAtOnce {
			select {
			case <-together:
			default:
				close(together)
			}
		}
		mu.Unlock()
		<-together
		mu.Lock()
		open--
		mu.Unlock()
		return Page{Text: "Truebit is a protocol."}, nil
	}}
	res := store.Research{}
	st := newState(&res, store.Story{ID: "s"}, nil, nil, nil)
	var picks []pick
	for i := range links {
		picks = append(picks, pick{lead: store.Lead{Link: fmt.Sprintf("https://one.example/%d", i)}})
	}
	read, stop := run.ahead(t.Context(), st, picks)
	for _, p := range picks {
		_, _ = read(t.Context(), p.lead.Link)
	}
	stop()
	if most != siteAtOnce {
		t.Errorf("%d pages of one site were read at once, want %d", most, siteAtOnce)
	}
}

// A question an earlier run closed with no sentence for it, once it has one source, is no
// answer for the next story, and is one for the search that brought it.
func TestAnAnswerFromOneSourceIsNoneForAnotherStory(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	s.Research = &store.Research{Questions: []store.Question{{ID: 1, Text: "Which attacker drained Truebit's contract?", Own: true, State: store.QuestionAnswered}}}
	var asked []string
	res, _, _ := takingIn(read.read, &asked).Research(t.Context(), s, items)
	i := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.ID == 1 })
	q := res.Questions[i]
	if !q.Likely || q.State == store.QuestionAnswered {
		t.Fatalf("likely %v, state %s, want it open with a likely answer", q.Likely, q.State)
	}
	s.Research = &res
	for _, a := range AnsweredOf(store.Brief{Stories: []store.Story{s}}) {
		if a.Text == q.Text && a.Words != "" {
			t.Errorf("another story is given %q", a.Words)
		}
	}
	if got := AnswerFrom(res, q, []string{"https://third.example/p"}); len(got) != 1 {
		t.Errorf("the search that brought it is given %+v, want its answer", got)
	}
}

// A sentence the check found no reason in is not taken for one again, and the next run
// looks for another, on the web too.
func TestAReasonTheCheckRefusedIsLookedForAgain(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	var asked []string
	run := takingIn(read.read, &asked)
	model := run.Model
	run.Model = func(ctx context.Context, a stories.Ask) (string, error) {
		if a.Schema == tiedSchema {
			return `{"fact":0,"says":""}`, nil
		}
		return model(ctx, a)
	}
	var sought []store.Question
	run.Seek = func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
		sought = open
		return nil
	}
	why := func(res store.Research) store.Question {
		return res.Questions[slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Reason })]
	}
	for n := range 2 {
		sought = nil
		res, _, err := run.Research(t.Context(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if q := why(res); q.Likely || q.Best != 0 || q.State == store.QuestionAnswered {
			t.Errorf("run %d: likely %v, best %d, state %s, want none", n+1, q.Likely, q.Best, q.State)
		}
		s.Research = &res
	}
	if !slices.ContainsFunc(sought, func(q store.Question) bool { return q.Reason }) {
		t.Errorf("the second run offers the web %+v, want the reason too", sought)
	}
}

// The questions are raised of what the pages say beside the story's own items: raised of
// the items alone, their answers mostly said again what the items say.
func TestTheStorysQuestionsAreRaisedOfWhatThePagesSay(t *testing.T) {
	t.Parallel()
	s, items, read := drained()
	var asked []string
	run := takingIn(read.read, &asked)
	model, shown := run.Model, ""
	run.Model = func(ctx context.Context, a stories.Ask) (string, error) {
		if a.Name == raisesQuestions {
			shown = a.User
		}
		return model(ctx, a)
	}
	if _, _, err := run.Research(t.Context(), s, items); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(shown, truebitWhy) {
		t.Errorf("the questions were raised of\n%s\nwant what the page said beside the items in it", shown)
	}
}

// A sentence the story's own items say already answers nothing they left open.
func TestWhatTheItemsSayIsNoAnswer(t *testing.T) {
	t.Parallel()
	st := &state{headline: "Spark burned 203.8 million SPK", said: "Spark burned 203.8 million SPK, cutting supply to 9.79 billion tokens."}
	for words, want := range map[string]bool{
		"Spark has burned 203.8 million SPK tokens.":                     true,
		"Spark burned 203.8 million SPK after a vote of its holders.":    false,
		"Spark burned 101.2 million SPK, cutting supply to 9.79 billion": false,
	} {
		if got := st.saidAlready(words); got != want {
			t.Errorf("%q said already: %v, want %v", words, got, want)
		}
	}
}
