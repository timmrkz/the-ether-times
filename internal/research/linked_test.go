package research

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/engine/reader"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

const (
	knownAsk   = "Who runs Ink?"
	knownPage  = "https://kraken.example"
	knownWords = "Kraken operates it."
	unnamedAsk = "Who runs the rollup?"
	ceo        = "Who is the CEO of Consensys?"
	bought     = "How much ETH did BitMine buy?"
	boughtThen = "How much ETH did BitMine buy in November 2026?"
	leads      = "Who leads the Ethereum Foundation?"
	laterAsk   = "Which firm is behind Ink's rollup?"
)

// briefWithAnswer is a brief with one story that had knownAsk answered by knownWords,
// which share no word with laterAsk and which the user called right.
func briefWithAnswer(change func(*store.Question)) store.Brief {
	q := store.Question{ID: 1, Text: knownAsk, Own: true, State: store.QuestionAnswered, Best: 2, Answer: []int{1, 2}, Sure: 1, Was: &store.Guided{}}
	if change != nil {
		change(&q)
	}
	return store.Brief{ID: "2026-12-01", Window: store.Window{To: day}, Stories: []store.Story{{ID: "before", Research: &store.Research{
		Questions: []store.Question{q},
		Trail:     []store.Read{{Link: knownPage, Title: "Kraken in 2026", Day: day}},
		Facts: []store.Fact{
			{ID: 1, Page: "https://ink.example", Quote: "Ink went live in December."},
			{ID: 2, Page: knownPage, Quote: knownWords},
		},
	}}}}
}

// placedAt is an embedding model that has each question so far from laterAsk as lies
// says, in degrees, by what it is about and by what it asks for alike, and every
// other text at one place of its own.
func placedAt(lies map[string]float64) stories.Embed {
	return func(_ context.Context, texts []string) ([][]float32, error) {
		out := make([][]float32, len(texts))
		for i, t := range texts {
			out[i] = []float32{0, 0, 1}
			t = strings.TrimPrefix(t, sameAsk)
			if far, is := lies[t]; is || t == laterAsk {
				out[i] = []float32{float32(math.Cos(far * math.Pi / 180)), float32(math.Sin(far * math.Pi / 180)), 0}
			}
		}
		return out, nil
	}
}

// remembers is what memory says to asked, a question of a later story, and how often
// the language model was asked.
func remembers(t *testing.T, r Run, st *state, asked string) (remembering, int) {
	t.Helper()
	calls := 0
	r.Model = func(_ context.Context, a stories.Ask) (string, error) {
		calls++
		return picked(a.User, ""), nil
	}
	known, stop := r.placeKnown(t.Context(), st.id)
	defer stop()
	st.answered = known
	all := r.toRemember(t.Context(), st, &Counts{}, []store.Question{{ID: 9, Text: asked, Own: true, State: store.QuestionOpen}}, 1)
	if len(all) == 0 {
		return remembering{}, 0
	}
	return r.recalling(t.Context(), all[0]), calls
}

// A question asked before gives the answer it had, and nobody searches or asks the
// language model again. That needs an answer somebody picked and nobody called wrong.
func TestAKnownQuestionGivesItsAnswerWithNoModelAsked(t *testing.T) {
	t.Parallel()
	about := store.AskedOf("before", store.Question{ID: 1, Text: knownAsk})
	sentence := store.Sentence{Page: knownPage, Words: knownWords}.ID()
	fact := func(words string, at time.Time) store.Brief {
		return store.Brief{ID: "2026-12-02", Stories: []store.Story{{ID: "later", Research: &store.Research{
			Trail: []store.Read{{Link: "https://news.example/ink", Day: at}}, Facts: []store.Fact{{ID: 1, Page: "https://news.example/ink", Quote: words}}}}}}
	}
	// One that took the answer over from the first. The user took it away there since.
	copied := store.Brief{ID: "2026-12-02", Stories: []store.Story{{ID: "copy", Research: &store.Research{
		Questions: []store.Question{{ID: 4, Text: laterAsk, Own: true, State: store.QuestionOpen, Same: about}}}}}}
	// One that has the answer still, with words from the page of the first.
	took := func(words string) store.Brief {
		return store.Brief{ID: "2026-12-02", Stories: []store.Story{{ID: "copy", Research: &store.Research{
			Questions: []store.Question{{ID: 4, Text: laterAsk, Own: true, State: store.QuestionAnswered, Best: 1, Same: about, Sure: 1, Was: &store.Guided{}}},
			Trail:     []store.Read{{Link: knownPage, Title: "Kraken in 2026", Day: day}},
			Facts:     []store.Fact{{ID: 1, Page: knownPage, Quote: words}}}}}}
	}
	for name, c := range map[string]struct {
		change func(*store.Question)
		words  string
		asked  string
		far    float64
		story  string
		graded map[string]map[string]int
		other  *store.Brief
		after  int // days
		want   bool
	}{
		"in other words":                          {want: true},
		"in the same words":                       {asked: knownAsk, want: true},
		"not a guess of the model":                {change: guess},
		"but one the user called right":           {change: guess, graded: map[string]map[string]int{about: {sentence: store.GradeRight}}, want: true},
		"or called right where it was taken over": {change: guess, other: new(copied), graded: map[string]map[string]int{store.AskedOf("copy", store.Question{ID: 4, Text: laterAsk}): {sentence: store.GradeRight}}, want: true},
		"one of the user's note":                  {change: func(q *store.Question) { q.Own, q.Note = false, true }, want: true},
		"not one that lies far":                   {far: 40},
		"not of another number":                   {asked: "Which firm is behind Ink's rollup since 2024?"},
		"not where none was picked":               {change: func(q *store.Question) { q.Best = 0 }},
		"not where it stayed open":                {change: func(q *store.Question) { q.State = store.QuestionOpen }},
		"not where nobody knew":                   {change: func(q *store.Question) { q.Unsaid = true }},
		"not why a story happened":                {change: func(q *store.Question) { q.Reason = true }},
		"not one of Settings":                     {change: func(q *store.Question) { q.Own = false }},
		"not when it happened":                    {change: func(q *store.Question) { q.Text = stories.WhenQuestion }, asked: stories.WhenQuestion},
		"not where the two name nobody":           {change: func(q *store.Question) { q.Text = unnamedAsk }, asked: unnamedAsk},
		"not where only it names whom":            {change: func(q *store.Question) { q.Text = unnamedAsk }},
		"not where only the known one does":       {asked: unnamedAsk},
		"not once a copy was said wrong":          {other: new(copied), graded: map[string]map[string]int{store.AskedOf("copy", store.Question{ID: 4, Text: laterAsk}): {sentence: store.GradeWrong}}},
		"not once the first was said wrong and opened again": {
			change: func(q *store.Question) { q.State, q.Best = store.QuestionOpen, 0 }, other: new(took(knownWords)), graded: map[string]map[string]int{about: {sentence: store.GradeWrong}}},
		"not by a copy the first no longer agrees with": {words: "Coinbase runs it.", asked: knownAsk, other: new(took(knownWords)), graded: map[string]map[string]int{about: {store.Sentence{Page: knownPage, Words: "Coinbase runs it."}.ID(): store.GradeWrong}}},
		"but by a copy whose first one is gone":         {change: func(q *store.Question) { q.State, q.Best = store.QuestionOpen, 0 }, other: new(took(knownWords)), want: true},
		"not when it goes live":                         {change: func(q *store.Question) { q.Text = "When will Ink go live?" }, asked: "When will Ink go live?", words: "Ink goes live on 3 March 2027."},
		"but when it was launched":                      {change: func(q *store.Question) { q.Text = "When was Ink launched?" }, asked: "When was Ink launched?", words: "Ink was launched on 3 March 2026.", want: true},
		"not a total up to now":                         {change: func(q *store.Question) { q.Text = "How much has Ink paid out?" }, asked: "How much has Ink paid out?", words: "Ink paid out $40 million."},
		"not one of last week":                          {change: func(q *store.Question) { q.Text = "Who drained Ink last week?" }, asked: "Who drained Ink last week?", words: "Lazarus drained Ink last week."},
		"not one of the week before":                    {change: func(q *store.Question) { q.Text = "Who drained Ink the week before?" }, asked: "Who drained Ink the week before?", words: "Lazarus drained Ink."},
		"not who comes first":                           {change: func(q *store.Question) { q.Text = "Who holds the most tokens of Ink?" }, asked: "Who holds the most tokens of Ink?", words: "Kraken holds the most tokens of Ink."},
		"not an amount told in no number":               {change: func(q *store.Question) { q.Text = "How many clients does Ink have?" }, asked: "How many clients does Ink have?", words: "Ink has hardly any clients."},
		"not how something stands":                      {change: func(q *store.Question) { q.Text = "What is the status of the Izar fork?" }, asked: "What is the status of the Izar fork?", words: "The Izar fork is delayed."},
		"not one of a kind of thing":                    {change: func(q *store.Question) { q.Text = "Who audits the L2?" }, asked: "Who audits the L2?", words: "Kraken audits the L2.", other: new(fact("Many L2s are cheap.", day.AddDate(0, 0, -3)))},
		"but with a copy nobody minded":                 {other: new(copied), want: true},
		"not an amount as it is now":                    {change: func(q *store.Question) { q.Text = "What is Ink's TVL?" }, asked: "What is Ink's TVL?", words: "Ink holds $40 million."},
		"but an amount that was taken":                  {change: func(q *store.Question) { q.Text = "How much was stolen from Ink?" }, asked: "How much was stolen from Ink?", words: "Thieves took $40 million from Ink.", want: true},
		"not whether something is so":                   {change: func(q *store.Question) { q.Text = "Is Ink live?" }, asked: "Is Ink live?"},
		"not of the story itself":                       {story: "before"},
		"not one said wrong then":                       {graded: map[string]map[string]int{about: {sentence: store.GradeWrong}}},
		"not of a bad question":                         {graded: map[string]map[string]int{about: {"": store.GradeWrong}}},
		"not one said wrong for this":                   {graded: map[string]map[string]int{store.AskedOf("s", store.Question{ID: 9, Text: laterAsk}): {sentence: store.GradeWrong}}},
		"not once a later fact differs":                 {asked: knownAsk, other: new(fact("Coinbase runs Ink.", day.AddDate(0, 0, 3)))},
		"nor where it differs by the known one":         {other: new(fact("Coinbase runs Ink.", day.AddDate(0, 0, 3)))},
		"nor where that is only likely": {
			change: func(q *store.Question) { q.Text = leads }, asked: leads, words: "Sam Roe leads the Ethereum Foundation.", other: new(fact("Jane Doe leads the Ethereum Foundation.", day.AddDate(0, 0, 3)))},
		"nor for who has a post": {
			change: func(q *store.Question) { q.Text = ceo }, asked: ceo, words: "Joe Lubin is the CEO of Consensys.", other: new(fact("Jane Doe is the CEO of Consensys.", day.AddDate(0, 0, 3)))},
		"but where that is of another post": {
			change: func(q *store.Question) { q.Text = ceo }, asked: ceo, words: "Joe Lubin is the CEO of Consensys.", other: new(fact("Jane Doe is the counsel of Consensys.", day.AddDate(0, 0, 3))), want: true},
		"not what may have been done again":    {change: func(q *store.Question) { q.Text = bought }, asked: bought, words: "BitMine bought 30,000 ETH.", after: 30},
		"but what was done these days":         {change: func(q *store.Question) { q.Text = bought }, asked: bought, words: "BitMine bought 30,000 ETH.", want: true},
		"and what was done on a day it names":  {change: func(q *store.Question) { q.Text = boughtThen }, asked: boughtThen, words: "BitMine bought 30,000 ETH.", after: 30, want: true},
		"and long after what is so":            {after: 30, want: true},
		"not where another sentence was right": {graded: map[string]map[string]int{about: {"another": store.GradeRight}}},
		"but with nothing later":               {change: func(q *store.Question) { q.Text = leads }, asked: leads, words: "Sam Roe leads the Ethereum Foundation.", want: true},
		"but an earlier one may differ":        {asked: knownAsk, other: new(fact("Coinbase runs Ink.", day.AddDate(0, 0, -3))), want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			asked := c.asked
			if asked == "" {
				asked = laterAsk
			}
			s, items := story()
			if c.story != "" {
				s.ID = c.story
			}
			embed := placedAt(map[string]float64{knownAsk: c.far, unnamedAsk: 0, asked: 0})
			kept := &shelfBriefs{briefs: map[string]store.Brief{}, writes: map[string]uint64{}, read: map[string]int{}}
			before, words := briefWithAnswer(c.change), knownWords
			if c.words != "" {
				words = c.words
				before.Stories[0].Research.Facts[1].Quote = words
			}
			kept.write(before)
			if c.other != nil {
				kept.write(*c.other)
			}
			_, archive, _, err := new(Shelf).For(kept, "2026-12-09", day)
			if err != nil {
				t.Fatal(err)
			}
			now := day.AddDate(0, 0, max(4, c.after))
			run := Run{Now: func() time.Time { return now }, Embed: embed, Known: embed, Archive: archive, Graded: func(about string) map[string]int { return c.graded[about] }}
			got, calls := remembers(t, run, newState(&store.Research{}, s, items, nil, nil), asked)
			if (got.same != nil) != c.want {
				t.Fatalf("it was asked before: %+v, want %v, %+v", got.same, c.want, got.of)
			}
			if c.want && (calls != 0 || got.same.About == "" || len(got.of) != 1 || got.pick != 0 || got.of[0].words != words || got.sure < sameSure || !got.of[0].day.Equal(day)) {
				t.Errorf("after %d asks of the model it is %+v", calls, got)
			}
		})
	}
}

// guess is an answer the language model picked and the user said nothing of.
func guess(q *store.Question) { q.Sure, q.Was = 0.5, nil }

// A guess of the language model from an earlier story is no answer to the same question in
// the next one, however surely the two are one, until somebody else tells the same. Then
// it is taken, and is no surer than it was.
func TestAKeptGuessNeedsAnotherVoice(t *testing.T) {
	t.Parallel()
	const words = "Kraken runs Ink, it said."
	for name, c := range map[string]struct {
		page, says string
		want       bool
	}{
		"nobody else":           {page: "https://other.example", says: "Ink went live."},
		"another site":          {page: "https://other.example", says: "The rollup Ink is slow since Kraken runs Ink alone.", want: true},
		"the same site":         {page: knownPage + "/more", says: "The rollup Ink is slow since Kraken runs Ink alone."},
		"its words copied":      {page: "https://other.example", says: words},
		"of another thing":      {page: "https://other.example", says: "Kraken runs Tentacle."},
		"another says it isn't": {page: "https://other.example", says: "Kraken never ran Ink."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			before := briefWithAnswer(guess)
			before.Stories[0].Research.Facts[1].Quote = words
			embed := placedAt(map[string]float64{knownAsk: 0})
			s, items := story()
			r := Run{Now: func() time.Time { return day.AddDate(0, 0, 4) }, Embed: embed, Known: embed,
				Archive: ArchiveFrom(slices.Values([]store.Brief{before, {Items: []store.Item{{URL: c.page, Text: c.says}}}}), nil),
				Mark: func(_ context.Context, _ string, sentences []string) ([]reader.Mark, error) {
					out := make([]reader.Mark, len(sentences))
					for i, s := range sentences {
						if at := strings.Index(s, "Kraken"); at >= 0 {
							out[i] = reader.Mark{From: at, To: at + len("Kraken"), Sure: 0.9}
						}
					}
					return out, nil
				}}
			got, _ := remembers(t, r, newState(&store.Research{}, s, items, nil, nil), knownAsk)
			if (got.same != nil) != c.want || c.want && got.sure != 0.5 {
				t.Errorf("it was asked before: %+v, for %v sure", got.same, got.sure)
			}
		})
	}
}

// The answers of the known questions that are only like it stand beside the four of the
// search of all the app kept, the likest first, and take no place of theirs.
func TestAnswersOfQuestionsLikeItStandBesideTheSearch(t *testing.T) {
	t.Parallel()
	found := store.Brief{Items: []store.Item{
		{URL: "https://a.example", Text: "The firm Offchain Labs is behind the rollup Arbitrum."},
		{URL: "https://b.example", Text: "A firm said it is behind the rollup named Base."},
		{URL: "https://c.example", Text: "Matter Labs is the firm behind another rollup."},
		{URL: "https://e.example", Text: "Behind the rollup Linea is the firm Consensys."},
		{URL: "https://f.example", Text: "The firm Sony is behind the rollup Soneium."},
	}}
	before := store.Brief{Stories: []store.Story{{ID: "before", Research: &store.Research{}}}}
	lies := map[string]float64{}
	for i, name := range []string{"Farthest", "Nearest", "Second", "Third", "Fourth", "Fifth"} {
		far, ask := []float64{80, 40, 45, 50, 55, 60}[i], "Who built "+name+"?"
		lies[ask] = far
		r := before.Stories[0].Research
		r.Questions = append(r.Questions, store.Question{ID: i + 1, Text: ask, Own: true, State: store.QuestionAnswered, Best: i + 1})
		r.Facts = append(r.Facts, store.Fact{ID: i + 1, Page: "https://" + strings.ToLower(name) + ".example", Quote: name + " Labs made it."})
	}
	for name, c := range map[string]struct {
		known func(context.Context, []string) ([][]float32, error)
		read  string
		want  []string
	}{
		"the two likest":             {known: placedAt(lies), want: []string{"Nearest Labs made it.", "Second Labs made it."}},
		"not of a page it read":      {known: placedAt(lies), read: "https://nearest.example", want: []string{"Second Labs made it.", "Third Labs made it."}},
		"none without the model":     {},
		"none where the model fails": {known: func(context.Context, []string) ([][]float32, error) { return nil, errors.New("gone") }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			st := newState(&store.Research{Trail: []store.Read{{Link: c.read}}}, s, items, nil, nil)
			run := Run{Embed: placedAt(lies), Known: c.known, Archive: ArchiveFrom(slices.Values([]store.Brief{found, before}), nil)}
			got, calls := remembers(t, run, st, laterAsk)
			var known, other []string
			for _, f := range got.of {
				if f.linked {
					known = append(known, f.words)
				} else {
					other = append(other, f.words)
				}
			}
			if got.same != nil || calls == 0 || !slices.Equal(known, c.want) || len(other) != stories.AnswerMost {
				t.Errorf("after %d asks of the model the known are %q, want %q, beside %q", calls, known, c.want, other)
			}
		})
	}
}

// The reading model marks the answer in what a known question brings too: in the kept
// answer that is taken as it is, and in those shown beside the search, whose order stays.
func TestWhatAKnownQuestionBringsIsRead(t *testing.T) {
	t.Parallel()
	for name, far := range map[string]float64{"taken": 0, "beside": 40} {
		s, items := story()
		st := newState(&store.Research{}, s, items, nil, nil)
		embed := placedAt(map[string]float64{knownAsk: far})
		r := Run{Embed: embed, Known: embed, Archive: ArchiveFrom(slices.Values([]store.Brief{briefWithAnswer(nil), {Items: []store.Item{{URL: "https://a.example", Text: "A firm is behind another rollup."}}}}), nil),
			Mark: func(_ context.Context, _ string, sentences []string) ([]reader.Mark, error) {
				out := make([]reader.Mark, len(sentences))
				for i := range out {
					out[i] = reader.Mark{To: len("Kraken"), Sure: 0.9}
				}
				return out, nil
			}}
		got, _ := remembers(t, r, st, laterAsk)
		at := slices.IndexFunc(got.of, func(f found) bool { return f.words == knownWords })
		if at < 0 {
			t.Fatalf("%s: the kept answer is not among %+v", name, got.of)
		}
		if words, ok := got.of[at].answer(); !ok || words != "Kraken" || got.of[at].hints[hintRead] != 0.9 {
			t.Errorf("%s: its answer is %q, %v, with the hints %v", name, words, ok, got.of[at].hints)
		}
	}
}

// A sentence both the search and a known question lead to stands there once, as the
// search has it: its page read whole says that it is about the story.
func TestWhatBothFindIsTheSearchs(t *testing.T) {
	t.Parallel()
	sought := found{again: again{page: "p", words: "w", title: "The page", story: true}, hints: make([]float64, answerHints)}
	linked := found{again: again{page: "p", words: "w"}, hints: make([]float64, answerHints), linked: true}
	linked.hints[hintLinked] = 0.6
	got := withLinked([]led{{found: linked}}, []found{sought})
	if len(got) != 1 || !got[0].story || got[0].title != "The page" || got[0].beside || got[0].hints[hintLinked] != 0.6 {
		t.Errorf("it is %+v", got)
	}
}

// The story gets the answer a known question had, Write is handed it, and what was
// chosen is kept as the app's own pick, for the user to say it is wrong.
func TestTheKnownAnswerReachesWrite(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: laterAsk, Own: true, State: store.QuestionOpen}}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` }}
	embed := placedAt(map[string]float64{knownAsk: 0})
	run := Run{Model: m.ask, Read: pages{}.read, Embed: embed, Known: embed, Archive: ArchiveFrom(slices.Values([]store.Brief{briefWithAnswer(nil)}), nil)}
	var chose []store.Choice
	run.Chose = func(c []store.Choice) { chose = append(chose, c...) }
	res, c, err := run.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	q := res.Questions[0]
	if q.State != store.QuestionAnswered || c.Before != 1 || c.Offered != 0 || c.Doubted != 0 {
		t.Fatalf("after %+v the question is %+v", c, q)
	}
	if want := store.AskedOf("before", store.Question{ID: 1, Text: knownAsk}); q.Same != want {
		t.Errorf("its answer came from %q, want %q", q.Same, want)
	}
	if len(chose) != 1 || chose[0].By != store.ChosenByWeights || chose[0].Doubted || chose[0].Best != 1 {
		t.Errorf("what was chosen is %+v", chose)
	}
	s.Research = &res
	if given := stories.DraftAsk(s, "", "", "", stories.Angles[:1], 60, day, map[string]store.Item{items[0].ID: items[0]}, nil, "", nil); !strings.Contains(given.User, knownWords) {
		t.Errorf("Write was not given it:\n%s", given.User)
	}
}

// Only the four nearest known questions are held against a new one, and none of a page
// that may not answer it: code, a page of the story itself, a sentence that is a
// question, and what an earlier brief told, which is no page.
func TestWhichKnownQuestionsAreLookedAt(t *testing.T) {
	t.Parallel()
	const own = "https://news.example/devnet"
	b := store.Brief{Items: []store.Item{{URL: "https://code.example", Code: true, Text: "Kraken wrote it."}}}
	r := &store.Research{}
	lies := map[string]float64{}
	add := func(far float64, page, words string) {
		id := len(r.Questions) + 1
		ask := fmt.Sprintf("Who built part %d of Ink?", id)
		lies[ask] = far
		r.Questions = append(r.Questions, store.Question{ID: id, Text: ask, Own: true, State: store.QuestionAnswered, Best: id})
		r.Facts = append(r.Facts, store.Fact{ID: id, Page: page, Quote: words})
	}
	add(1, "https://code.example", "Kraken wrote it.")
	add(2, own, "Kraken built it.")
	add(3, "https://asks.example", "Did Kraken build it?")
	add(4, earlierScheme+"x", "Kraken made it.")
	for i := range 6 {
		add(float64(40-i), fmt.Sprintf("https://page%d.example", i), fmt.Sprintf("Kraken built part %d.", i))
	}
	b.Stories = []store.Story{{ID: "before", Research: r}}
	s, items := story()
	st := newState(&store.Research{}, s, items, nil, nil)
	run := Run{Embed: placedAt(lies), Known: placedAt(lies), Archive: ArchiveFrom(slices.Values([]store.Brief{b}), nil)}
	known, stop := run.placeKnown(t.Context(), s.ID)
	defer stop()
	st.answered = known
	near, err := run.nearest(t.Context(), st, store.Question{ID: 9, Text: laterAsk, Own: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range near {
		got = append(got, l.words)
	}
	slices.Sort(got)
	if want := []string{"Kraken built part 2.", "Kraken built part 3.", "Kraken built part 4.", "Kraken built part 5."}; !slices.Equal(got, want) {
		t.Errorf("looked at %q, want %q", got, want)
	}
}

// What the run itself read since stands over an answer from before.
func TestWhatTheRunFoundStandsOverAnAnswerFromBefore(t *testing.T) {
	t.Parallel()
	for fact, want := range map[string]bool{"Coinbase runs Ink.": true, "Kraken no longer runs Ink.": true, "Coinbase does not run Ink.": false, "Ink went live in December.": false} {
		s, items := story()
		st := newState(&store.Research{Facts: []store.Fact{{ID: 1, Page: "https://today.example", Quote: fact}, {ID: 2, Page: knownPage, Quote: "Payward runs Ink."}}}, s, items, nil, nil)
		a := remembering{q: store.Question{Text: knownAsk}, same: &Answered{Text: knownAsk}, of: []found{{again: again{page: knownPage, title: "Kraken in 2026", words: "Kraken runs Ink."}}}}
		if got := (Run{}).overtaken(st, a); got != want {
			t.Errorf("after %q it is overtaken: %v, want %v", fact, got, want)
		}
	}
}

// Every choice kept is read, those from before a sign was there with nothing for it.
func TestAChoiceOfAnOlderWayStillTeaches(t *testing.T) {
	t.Parallel()
	for way, hints := range map[int][]float64{3: {1, 2, 3, 4, 5, 6, 7}, 4: {1, 2, 3, 4, 5, 6, 7, unread}} {
		c := store.Choice{Kind: store.ChoiceAnswers, Of: []string{"a"}, Way: way, Hints: [][]float64{hints}}
		if got, want := AnswerHints(c, 0), []float64{1, 2, 3, 4, 5, 6, 7, unread, 0}; !slices.Equal(got, want) {
			t.Errorf("the hints of way %d are %v, want %v", way, got, want)
		}
	}
}

// So a run whose story says who runs it now does not take the kept answer over.
func TestAKeptAnswerIsLeftWhereTheRunKnowsBetter(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: laterAsk, Own: true, State: store.QuestionOpen}},
		Facts: []store.Fact{{ID: 1, Page: "https://today.example", Quote: "Coinbase runs Ink."}}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` }}
	embed := placedAt(map[string]float64{knownAsk: 0})
	res, c, err := Run{Model: m.ask, Read: pages{}.read, Embed: embed, Known: embed, Archive: ArchiveFrom(slices.Values([]store.Brief{briefWithAnswer(nil)}), nil)}.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if c.Before != 0 || res.Questions[0].Same != "" {
		t.Errorf("after %+v the question is %+v", c, res.Questions[0])
	}
}

// An answer that is the very sentence its question was made of tells nobody else anything,
// unless the user called it right.
func TestAnAnswerThatOnlySaysItsQuestionIsNoKnownOne(t *testing.T) {
	t.Parallel()
	const made = "The 17 accounts sent the transactions."
	for name, c := range map[string]struct {
		answer string
		sure   float64
		known  bool
	}{
		"the sentence again": {answer: "17 accounts sent the transactions."},
		"called right":       {answer: "17 accounts sent the transactions.", sure: 1, known: true},
		"one that says more": {answer: "17 accounts of Acme Labs sent the transactions.", known: true},
	} {
		q := store.Question{ID: 1, Text: "Which 17 accounts sent the transactions?", Own: true, State: store.QuestionAnswered, Best: 1, Sure: 0.9, Grew: store.Sentence{Words: made}}
		if c.sure == 1 {
			q.Was, q.Sure = &store.Guided{}, 1
		}
		got := AnsweredOf(store.Brief{ID: "2026-12-29", Stories: []store.Story{{ID: "s", Research: &store.Research{Questions: []store.Question{q},
			Facts: []store.Fact{{ID: 1, Page: knownPage, Quote: c.answer}}}}}})
		if (len(got) == 1) != c.known {
			t.Errorf("%s: known are %+v, want one: %v", name, got, c.known)
		}
	}
}

// Two stories that took their answer from one whose brief is gone stand as one, so
// Wrong on either is Wrong for both.
func TestCopiesOfALostQuestionStandTogether(t *testing.T) {
	t.Parallel()
	copied := func(brief, id string) []Answered {
		return AnsweredOf(store.Brief{ID: brief, Stories: []store.Story{{ID: id, Research: &store.Research{
			Questions: []store.Question{{ID: 1, Text: knownAsk, Own: true, State: store.QuestionAnswered, Best: 1, Same: "lost?1"}},
			Facts:     []store.Fact{{ID: 1, Page: knownPage, Quote: knownWords}}}}}})
	}
	one, other := copied("2026-12-02", "one"), copied("2026-12-01", "other")
	known := (&Archive{asked: [][]Answered{one, other}}).answered("s")
	if len(known) != 1 {
		t.Fatalf("they are %+v", known)
	}
	for _, about := range []string{one[0].About, other[0].About, "lost?1"} {
		run := Run{Graded: func(of string) map[string]int {
			if of == about {
				return map[string]int{known[0].id(): store.GradeWrong}
			}
			return nil
		}}
		if !run.wrong(known[0]) {
			t.Errorf("wrong on %s reaches it not", about)
		}
	}
}

// A question that finds an answer of its own no longer names the one it took it from,
// and one that takes it over again does.
func TestAnAnswerOfItsOwnComesFromNobody(t *testing.T) {
	t.Parallel()
	s, items := story()
	q := store.Question{ID: 1, Text: laterAsk, Own: true, State: store.QuestionOpen, Same: "before?1"}
	st := newState(&store.Research{Questions: []store.Question{q}}, s, items, nil, nil)
	of := []found{{again: again{page: "https://today.example", words: "Coinbase runs Ink.", story: true}, hints: make([]float64, answerHints)}}
	of[0].hints[hintStory] = 1
	(Run{}).remembered(st, &Counts{}, remembering{q: q, of: of, sure: 0.9})
	if got := st.question(1); got.State != store.QuestionAnswered || got.Same != "" {
		t.Errorf("it is %+v", got)
	}
}
