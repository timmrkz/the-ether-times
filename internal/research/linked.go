package research

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/grammar"
	"ethertimes/internal/graph"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A question research answered leads to its answer. When a later story asks it again,
// in the same words or in others, the answer kept is taken as it is: nothing kept is
// searched and no language model asked. The number space finds the known questions
// nearest to it, same.go says how sure it is that one of them is the same, Run.settles
// whether its answer still is one, and Run.stands that it ever was more than a guess of
// the language model. Where any of that is not sure, the
// sentences of the nearest are shown to the language model beside what a search of
// everything kept finds. See
// docs/decisions/2026-12-30-a-question-leads-to-its-answer.md.

const (
	// linkedAsks is how many of the nearest known questions are looked at, and
	// linkedShown how many of their answers are shown beside the search's own.
	linkedAsks, linkedShown = 4, 2

	// doubtFit is how well a later fact has to fit a question to speak against the answer
	// kept, as a share of the best fit there can be: whom it is about, the kind of thing
	// asked for, two thirds, and something of what is done. It is a guess, no measured bar.
	doubtFit = 0.7

	// happensAgain is after how long what was done may have been done once more.
	happensAgain = 5 * 24 * time.Hour
)

// Answered is one question a story had answered, and the sentence picked as its answer.
type Answered struct {
	// Story raised it, and About names it, see store.AskedOf.
	Story, About, Text string
	// Page and Words are the sentence, both empty for one whose answer the user took
	// away since, and Short what answers it in a few words, empty where nobody cut it.
	Page, Words, Short string
	Given              []store.Given
	// Sure is how sure whoever picked it was, and Right that the user said it is right.
	Sure  float64
	Right bool
	// On is until when the news of its brief runs.
	On time.Time
	// Same names the question this one took its answer from, see store.Question.Same,
	// and copies those that took theirs from it.
	Same   string
	copies []string
}

// someDay is a day to try whether a question hangs on the day it is asked: one on which last week,
// last month and last year are others than they are forty days later.
var someDay = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

var (
	// soFar is what makes an amount one that grows: "How much has Lido paid out?"
	soFar = regexp.MustCompile(`(?i)\b(?:has|have)\b`)
	// fromAnother is a time told from another one that stands in the story alone.
	fromAnother = regexp.MustCompile(`(?i)\bthe (?:day|week|month|quarter|year) (?:before|earlier|after|since)\b`)
	// ranks is a word that puts one before all others, as it is today, or asks how it
	// stands today.
	ranks = regexp.MustCompile(`(?i)\b(?:most|least|current|currently|now|status|\w{3,}est)\b`)
)

// moves says that what asks asks for may be another by now, by its words alone: an
// amount or a day of something that isn't over, a total up to now, who comes first, and
// anything of last week. short is the answer it had.
func moves(asks graph.Fact, short string) bool {
	over, gap := asks.Asks.Act.Time == grammar.Done, gapOf(asks)
	amount := stories.Counts(short) || gap.Kinds.Amount > 0.5
	if !over && (amount || gap.Kinds.Day > 0.5 || ranks.MatchString(asks.Words)) || amount && soFar.MatchString(asks.Words) || fromAnother.MatchString(asks.Words) {
		return true
	}
	on := func(day time.Time) []stories.Span {
		var out []stories.Span
		for _, t := range stories.TimesIn(asks.Words, day, asks.Asks.Act.Time) {
			out = append(out, t.Span)
		}
		return out
	}
	return !slices.Equal(on(someDay), on(someDay.AddDate(0, 0, 40)))
}

// AnsweredOf is the questions of the stories of b that have an answer, those a story
// raised and those of the user's notes. One closed without a pick has none anybody
// stands for, and one whose answer is the very sentence it was made of has none, see
// madeOf, unless the user called it right. Why and when a story happened are questions of that one alone, and one of
// Settings is asked of every story in the same words.
func AnsweredOf(b store.Brief) []Answered {
	var out []Answered
	for _, s := range b.Stories {
		found := s.Found()
		if found == nil {
			continue
		}
		for _, q := range found.Questions {
			if q.Reason || !q.Own && !q.Note || q.Text == stories.WhenQuestion {
				continue
			}
			a := Answered{Story: s.ID, About: store.AskedOf(s.ID, q), Text: q.Text, Same: q.Same, On: b.Window.To}
			at := slices.IndexFunc(found.Facts, func(f store.Fact) bool { return f.ID == q.Best })
			if q.State == store.QuestionAnswered && q.Best > 0 && !q.Unsaid && at >= 0 {
				if f := found.Facts[at]; f.Page != "" && !strings.HasPrefix(f.Page, earlierScheme) && (q.Confirmed() || !madeOf(q, f.Words())) {
					a.Page, a.Words, a.Given, a.Sure, a.Right = f.Page, f.Quote, f.Given, q.Sure, q.Confirmed()
					if q.Short.Fact == q.Best {
						a.Short = q.Short.Answer
					}
				}
			}
			if a.Words != "" || a.Same != "" {
				out = append(out, a)
			}
		}
	}
	return out
}

// answered is the known questions of every story but one. One that took its answer from
// another says nothing new, so it only stands behind that one.
func (a *Archive) answered(but string) []Answered {
	if a == nil {
		return nil
	}
	var out []Answered
	at := map[string]int{}
	var copies []Answered
	for _, all := range a.asked {
		for _, q := range all {
			if _, had := at[q.About]; had || q.Story == but {
				continue
			}
			if q.Same != "" {
				copies = append(copies, q)
				continue
			}
			at[q.About] = len(out)
			out = append(out, q)
		}
	}
	// Where the first one is gone, the first of those that took its answer has its place.
	for _, q := range copies {
		if i, is := at[q.Same]; is {
			out[i].copies = append(out[i].copies, q.About)
		} else if q.Words != "" {
			at[q.Same] = len(out)
			out = append(out, q)
		}
	}
	return out
}

// id names the sentence that answers a.
func (a Answered) id() string { return store.Sentence{Words: a.Words, Page: a.Page}.ID() }

// wrong says that the user called the answer of a wrong, there, where it came from or where
// it was taken over, or one of these a bad question. Of a brief that went out nothing else says so, since that
// one stays as it was sent.
func (r Run) wrong(a Answered) bool {
	if r.Graded == nil {
		return false
	}
	return slices.ContainsFunc(append([]string{a.About, a.Same}, a.copies...), func(about string) bool {
		if about == "" {
			return false
		}
		graded := r.Graded(about)
		if graded[""] == store.GradeWrong || graded[a.id()] == store.GradeWrong {
			return true
		}
		for of, grade := range graded {
			if of != "" && grade == store.GradeRight && graded[a.id()] != store.GradeRight {
				return true // Another sentence is.
			}
		}
		return false
	})
}

// right says that the user called the answer of a right, where it came from or where it
// was taken over.
func (r Run) right(a Answered) bool {
	return a.Right || r.Graded != nil && slices.ContainsFunc(append([]string{a.About, a.Same}, a.copies...), func(about string) bool {
		return about != "" && r.Graded(about)[a.id()] == store.GradeRight
	})
}

// placed is a known question with its point.
type placed struct {
	Answered

	at []float32
}

// placeKnown has the known questions placed while the run does other work, all of them at
// once, so the app asks the embedding model about each once while it is open. known waits
// for them and says why where that failed. stop ends it, and the run waits for that.
func (r Run) placeKnown(ctx context.Context, story string) (known func() ([]placed, error), stop func()) {
	none := func() ([]placed, error) { return nil, nil }
	if r.Known == nil || r.Embed == nil {
		return none, func() {}
	}
	all := r.Archive.answered(story)
	if len(all) == 0 {
		return none, func() {}
	}
	texts := make([]string, len(all))
	for i, a := range all {
		texts[i] = posedText(a.Text)
	}
	ctx, cancel := context.WithCancel(ctx)
	var out []placed
	var failed error
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { // Research goes on without them.
			if p := recover(); p != nil {
				out, failed = nil, fmt.Errorf("panic: %v", p)
			}
		}()
		points, err := pointsOf(ctx, r.Known, texts)
		if err != nil {
			failed = err
			return
		}
		for i, a := range all {
			out = append(out, placed{a, points[i]})
		}
	}()
	return func() ([]placed, error) { <-done; return out, failed }, func() { cancel(); <-done }
}

// led is a known question and its answer as something that may answer another, how sure
// it is that they are the same as its hint.
type led struct {
	placed
	found
}

// nearest is the linkedAsks known questions that lie nearest to q, the surest to be the
// same one first. Not among them is one of a page the run has read, which was asked
// already, nor one whose answer the user said is wrong, for q or for itself.
func (r Run) nearest(ctx context.Context, st *state, q store.Question) ([]led, error) {
	known, err := st.answered()
	if err != nil || len(known) == 0 {
		return nil, err
	}
	asked := poseOf(q.Text)
	its, err := pointsOf(ctx, r.Embed, []string{asked.text})
	if err != nil {
		return nil, err
	}
	asked.about = its[0]
	lies := make([]float32, len(known))
	order := make([]int, len(known))
	for i, k := range known {
		lies[i], order[i] = stories.Dot(asked.about, k.at), i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(lies[b], lies[a]) })
	graded := map[string]int{}
	if r.Graded != nil {
		graded = r.Graded(store.AskedOf(st.id, q))
	}
	may, words := st.mayAnswer(q), r.Archive.asks(q.Text)
	var out []led
	var poses []posed
	for _, i := range order {
		if len(out) == linkedAsks {
			break
		}
		k := known[i]
		page := r.Archive.page(k.Page)
		if grade := graded[k.id()]; page.Code || st.own[k.Page] || st.read(k.Page) || grade == store.GradeWrong || r.wrong(k.Answered) {
			continue
		}
		page.Given = k.Given
		p := st.keptAt(page, k.Words, q)
		if p.pressed = graded[k.id()]; !may(p) {
			continue
		}
		f := foundOf(p, words.share(p.title, p.words))
		f.linked = true
		pose := poseOf(k.Text)
		pose.about = k.at
		out, poses = append(out, led{k, f}), append(poses, pose)
	}
	same, err := likeness(ctx, r.Embed, asked, poses)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].hints[hintLinked] = same[i]
	}
	slices.SortStableFunc(out, func(a, b led) int { return cmp.Compare(b.hints[hintLinked], a.hints[hintLinked]) })
	return out, nil
}

// settles says that the answer of l is q's, with nobody asked. The two have to be surely
// the same question, and both have to say whom they are about, see graph.Whom: "How much
// was stolen?" is another question in every story. What it asks for has to be a place of a
// fact, since whether something is so may be otherwise tomorrow, and one that stays as it
// was, see moves. What was stolen stays stolen. And nothing kept since says otherwise.
//
// The answer kept is a pick of the language model, wrong about as often as right, so
// that the question is the same says nothing of it. It has to be known otherwise that it
// is one, see stands. Else the language model sees it beside the others.
func (r Run) settles(ctx context.Context, st *state, l led, q store.Question) bool {
	if l.hints[hintLinked] < sameSure {
		return false
	}
	asks, known := graph.Ask("", q.Text, r.now()), graph.Ask("", l.Text, r.now())
	kept := r.Archive.Knows()
	if gapOf(asks) == nil || !kept.Whom(asks) || !kept.Whom(known) {
		return false
	}
	short := l.Short
	if short == "" {
		short = l.words
		if answer, ok := l.found.answer(); ok {
			short = answer
		}
	}
	if moves(asks, short) {
		return false
	}
	// "How much ETH did BitMine buy?" is of the last time it did, unless it says when.
	if asks.Asks.Act.Time == grammar.Done && r.now().Sub(l.On) > happensAgain &&
		len(stories.TimesIn(q.Text, r.now(), grammar.Done)) == 0 {
		return false
	}
	for _, a := range []graph.Fact{asks, known} {
		var later []graph.Fact
		for _, n := range kept.Find(a, rememberNamed) {
			if n.Fact.Day.After(l.day) {
				later = append(later, n.Fact)
			}
		}
		if r.otherwise(a, l.found, later) {
			return false
		}
	}
	return r.stands(ctx, st, l, q)
}

// stands says that the answer of l is no guess: the user called it right, or somebody else
// than its page gives the same one in a sentence that fits q as well as one that would
// speak against it has to, see voices and doubtFit. What the user called right for some
// other question does not count here, since it may be true and no answer to this one.
func (r Run) stands(ctx context.Context, st *state, l led, q store.Question) bool {
	if r.right(l.Answered) {
		return true
	}
	r.Right = nil
	says := r.voices(ctx, q, graph.Ask("", q.Text, r.now()), store.AskedOf(st.id, q), []found{l.found}, nil)
	return says[0] >= doubtFit/(1+doubtFit)
}

// sureOf is how sure it is that the answer of l is one to the question it was found for: no
// surer than that the two are one question, nor than the answer itself was.
func (r Run) sureOf(l led) float64 {
	if r.right(l.Answered) {
		return l.hints[hintLinked]
	}
	return min(l.hints[hintLinked], l.Sure)
}

// otherwise says that one of facts seems to fill the place asks asks for with something
// else than the answer f does, or says that the answer is none. In doubt it does, since all that costs is the look the app
// takes anyway where no question was asked before.
func (r Run) otherwise(asks graph.Fact, f found, facts []graph.Fact) bool {
	kept := graph.Compare(asks, graph.Take(graph.Fact{Words: f.words, Title: f.title}), r.Verbs).Filled
	return slices.ContainsFunc(facts, func(o graph.Fact) bool {
		says := graph.Compare(asks, o, r.Verbs)
		if says.Denied != "" && (kept == "" || graph.OneAnswer(says.Denied, kept)) {
			return true
		}
		return says.Fit >= doubtFit*says.Most && !graph.OneAnswer(says.Filled, kept)
	})
}

// overtaken says that what the run itself found says otherwise than a, an answer from
// before. The two questions are one, so a fact that fills either says so: "Coinbase runs
// Ink" fills "Who runs Ink?" and not "Which firm is behind Ink?".
func (r Run) overtaken(st *state, a remembering) bool {
	facts := make([]graph.Fact, 0, len(st.res.Facts))
	for _, f := range st.res.Facts {
		if f.Page != a.of[0].page {
			facts = append(facts, graph.Fact{Words: f.Words(), Title: st.titles[f.Page], Given: f.Given})
		}
	}
	took := graph.TakeAll(facts)
	return r.otherwise(graph.Ask("", a.q.Text, r.now()), a.of[0], took) || r.otherwise(graph.Ask("", a.same.Text, r.now()), a.of[0], took)
}
