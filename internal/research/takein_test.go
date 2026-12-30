package research

import (
	"context"
	"errors"
	"hash/fnv"
	"math"
	"slices"
	"strings"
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
			if a.Name == raisesQuestions {
				return `{"own":[{"from":2,"lacks":"the maker","text":"Who built Truebit?","serves":1,"guess":"","links":[]}]}`, nil
			}
			return "", errors.New("this model answers nothing else")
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
	if got := answer("Why did"); got != truebitWhy {
		t.Errorf("why it happened is answered by %q, want %q", got, truebitWhy)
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
