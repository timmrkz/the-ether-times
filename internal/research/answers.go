package research

import (
	"cmp"
	"context"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/reader"
	"ethertimes/engine/trace"
	"ethertimes/internal/graph"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Every question a story leaves open is answered one way. The app looks in what the
// run read where the answer is likeliest first, the pages of the story itself, then
// what a tool looked up for it, then every other page it read, and last what it has kept, see
// remember. In each it holds the question against the four sentences closest to it,
// and the language model says which of them answers it, or none, see
// stories.AnswerOf. What it said is kept as a store.Choice, so the app can learn from
// it and the user can say it was wrong.
//
// Of 45 questions research had left open on 25 to 28 December 2026, 8 had their
// answer among the four closest sentences of the story's own pages, and all else
// the app had read added 2.

// answersWay counts the ways the hints of a store.ChoiceAnswers were worked out:
// how close the sentence behind its page's title lies to the question, how much of
// the question's words the two have, the rare ones above all, whether it stands on
// the story's own pages, whether it is about the story at all, how much of what
// the question says it has, part by part, see graph.Says.Fit, how many others give
// the same short answer, see voices, how old it is, see oldOf, how sure the reading
// model is that words of it answer, see read, and how sure it is that it answered this
// same question before, see Run.nearest. Way 1 had the first three, of the sentence
// alone, and only of sentences about the story, way 3 all but the last two, and way 4 all
// but the last.
//
// Which of them comes first goes by the first two and what the reading model says. Fit
// and agreement put no more answers first on 26 questions with a known one, 13 of 26
// without them and 11 to 13 with either, so with the age they are there for what the
// user says to teach what they are worth.
const answersWay = 5

const (
	hintClose = iota
	hintWords
	hintOwn
	hintStory
	hintFit
	hintVoices
	hintOld
	hintRead
	hintLinked
	answerHints
)

const (
	// answersRead is how many sentences are held against a question by meaning,
	// those that share its rarest words. By words alone the right one was among
	// the first four for 22 of 76 questions with an answer in the app, by
	// closeness alone for 24, and by both for 28, with 40 as with all 70,048.
	answersRead = 40
	// markedMost is how many of those the reading model reads, the closest first. On
	// 159 questions with an answer in the app the right words were among 20 for 154.
	markedMost = 20
	// answersKept is how many pages of the archive its sentences are taken from.
	answersKept = 12
	// confirmMost is how many questions the plan closed are held against
	// sentences as a run ends.
	confirmMost = 6
)

// found is a passage that may answer a question, with what speaks for it.
type found struct {
	again
	hints []float64
	// linked says it answered a question like this one before, see Run.nearest, and
	// beside that no search found it.
	linked, beside bool
	// mark is the words of it that the reading model says answer the question, and read
	// that it was asked.
	mark reader.Mark
	read bool
}

// answer is the words of f that answer the question it was read for, and ok false where the
// reading model marked none or was not asked.
func (f found) answer() (words string, ok bool) {
	from, to, ok := f.marked()
	return f.words[from:to], ok
}

// marked is where the reading model found the answer in f, and ok false where it was not
// asked or found none.
func (f found) marked() (from, to int, ok bool) {
	if !f.read {
		return 0, 0, false
	}
	return Marked(f.mark, f.words)
}

// Marked is where m says the answer stands in words, and ok false where the reading model is
// too unsure of it to be taken for one.
func Marked(m reader.Mark, words string) (from, to int, ok bool) {
	if m.Sure < marks || m.Words(words) == "" {
		return 0, 0, false
	}
	return m.From, m.To, true
}

const (
	// marks is how sure the reading model is at least of words that are taken for the
	// answer. Of 159 sentences with one it is for 149, as the grammar cuts one out of
	// 149, and right for 123 where the grammar is for 94. Of as many without one it is
	// for 1.
	marks = 0.1
	// unread is its hint where it was not asked, which speaks neither way.
	unread = 0.5
)

// fact is what f says, for the graph.
func (f found) fact() graph.Fact {
	return graph.Fact{Words: f.words, Page: f.page, Title: f.title, Day: f.day}
}

// foundOf is p, which has share of the question's words.
func foundOf(p again, share float64) found {
	f := found{again: p, hints: make([]float64, answerHints)}
	f.hints[hintWords], f.hints[hintRead] = share, unread
	if p.story {
		f.hints[hintStory] = 1
	}
	return f
}

// lookAgain looks for the answer to each question still wanted in what the
// run has read, the facts of its file and the whole text of its pages, before
// anybody else is asked. Of the 46
// questions the stories of 24 and 25 December 2026 left open six had theirs in
// what was read: how much Upshift manages stood on the page its story came from.
// Each page is noted once, for the questions open then and from its first 3,000
// letters, so a question raised later never saw it. Each question is held against
// everything once, and then only against the pages read since. A look that fails
// costs the run nothing.
//
// What memory said of a question while the pages loaded is its answer only where none
// of these has one: they say how a thing stands now, and memory how it stood. Every
// question memory or a tool has something for is looked at, most of them beside those.
// Only one that was answered before is answered without a look, see Run.settles.
func (r Run) lookAgain(ctx context.Context, st *state, c *Counts, most int) {
	all := st.passages()
	asked := 0
	for _, q := range st.toLookFor() {
		if q.Reason && !st.takes || asked >= most && !st.waits(q) || ctx.Err() != nil {
			continue
		}
		// One answered before needs no page, unless one of this run says otherwise.
		if a, is := st.recalled[q.ID]; is && a.same != nil {
			delete(st.recalled, q.ID)
			if !r.overtaken(st, a) {
				r.remembered(st, c, a)
				continue
			}
		}
		may := st.mayAnswer(q)
		since := st.looked[q.ID]
		fresh := slices.DeleteFunc(slices.Clone(all), func(p again) bool { return p.at < since || !may(p) || q.Reason && st.refused(p.words) })
		// What the story's own items say already is no answer to what they left open, but
		// the user's note may ask for just that.
		if st.takes && !q.Note && !q.Reason {
			fresh = slices.DeleteFunc(fresh, func(p again) bool { return st.saidAlready(p.words) })
		}
		// A second source is one beside the first, so a likely answer is held against all
		// again, but only once there is something new.
		if q.Likely && len(fresh) > 0 {
			fresh = slices.DeleteFunc(slices.Clone(all), func(p again) bool {
				return !may(p) || q.Reason && st.refused(p.words) || st.takes && !q.Note && !q.Reason && st.saidAlready(p.words)
			})
		}
		st.looked[q.ID] = len(st.had) + 1
		own := func(p again) bool { return st.near[p.page] }
		var tools []again
		for _, t := range st.untold(q.Text) {
			tools = append(tools, again{page: clean(t.URL), words: t.Text, title: st.titles[clean(t.URL)], looked: true, story: true})
		}
		fresh = slices.DeleteFunc(fresh, func(p again) bool {
			return slices.ContainsFunc(tools, func(t again) bool { return strings.Contains(t.words, p.words) })
		})
		places := [][]again{slices.DeleteFunc(slices.Clone(fresh), func(p again) bool { return !own(p) }), tools, slices.DeleteFunc(fresh, own)}
		looked, answered := false, false
		for _, place := range places {
			of := r.nearQuestion(ctx, st, c, q, place)
			if len(of) == 0 {
				continue
			}
			looked = true
			if answered = r.answered(ctx, st, c, q, of); answered {
				break
			}
		}
		if a, is := st.recalled[q.ID]; is && ctx.Err() == nil {
			delete(st.recalled, q.ID)
			if !answered {
				r.remembered(st, c, a)
			}
		}
		if looked {
			asked++
		}
	}
}

// nearQuestion is what of place lies closest to q. Where the news gave its why no words of
// its own, whyAtAll, they are those closest to the news.
func (r Run) nearQuestion(ctx context.Context, st *state, c *Counts, q store.Question, place []again) []found {
	by := q
	if q.Reason && q.Text == whyAtAll {
		by.Text = st.news()
	}
	of := r.closest(ctx, st, by, place)
	if by.Text != q.Text {
		r.mark(ctx, q.Text, of)
	}
	if r.Mark != nil && ctx.Err() == nil && len(of) > 0 && !slices.ContainsFunc(of, func(f found) bool { return f.read }) {
		c.Unread = true
	}
	return of
}

// confirm holds the questions that count as answered against the sentences
// closest to them, as every other is, confirmMost at most: the plan that named
// their answer was right for 22 of 51. What the model picks is their Best. One it
// finds none for stays closed, so nobody searches on for it, and Write is handed
// nothing for it.
func (r Run) confirm(ctx context.Context, st *state, c *Counts) {
	all := st.passages()
	asked := 0
	for _, q := range slices.Clone(st.res.Questions) {
		if q.State != store.QuestionAnswered || q.Best > 0 || q.Reason || !q.Own && !q.Note || asked == confirmMost || ctx.Err() != nil {
			continue
		}
		may := st.mayAnswer(q)
		if of := r.closest(ctx, st, q, slices.DeleteFunc(slices.Clone(all), func(p again) bool { return !may(p) })); len(of) > 0 {
			asked++
			r.answered(ctx, st, c, q, of)
		}
	}
}

// choiceOf is the choice of pick among of for q, how sure whoever picked was, with the
// sentences it was among.
func (st *state) choiceOf(q store.Question, of []found, pick int, sure float64, now time.Time) (store.Choice, []store.Sentence) {
	choice := store.Choice{Kind: store.ChoiceAnswers, About: store.AskedOf(st.id, q), Way: answersWay, By: store.ChosenByModel, Best: pick + 1, Sure: sure, At: now}
	var held []store.Sentence
	for _, f := range of {
		if st.near[f.page] {
			f.hints[hintOwn] = 1
		}
		f.hints[hintOld] = oldOf(st.published(f.page), now)
		said := store.Sentence{Words: f.words, Page: f.page, Title: oneLine(f.title, 160), Day: st.published(f.page), Kind: KindOf(f.page), Unnamed: st.unnamed[f.page], Given: store.GivenIn(f.words, st.counted[f.page])}
		// What the grammar cuts out is found again whenever it is shown, so it isn't kept.
		if from, to, ok := f.marked(); ok {
			said.Answer = store.LettersOf(f.words, from, to)
		}
		held = append(held, said)
		choice.Of, choice.Hints = append(choice.Of, held[len(held)-1].ID()), append(choice.Hints, f.hints)
	}
	return choice, held
}

// pickOf has the model say which of what was found answers q, as stories.AnswerOf
// does, news being what the story tells. It reads nothing of the run's state.
func (r Run) pickOf(ctx context.Context, news string, q store.Question, of []found) (pick int, sure float64, err error) {
	var said []string
	for _, f := range of {
		said = append(said, f.titled()+f.words)
	}
	at, looking := trace.Start(ctx, "hold a question against sentences", trace.Int("sentences", len(of)))
	pick, sure, err = stories.AnswerOf(at, r.Model, news, q.Text, said)
	looking.End(err)
	return pick, sure, err
}

// answered has the model say which of what was found answers q, and keeps what it
// said, see take.
func (r Run) answered(ctx context.Context, st *state, c *Counts, q store.Question, of []found) bool {
	// The very same sentences were held against it before, and nothing was said since.
	key := q.Text
	for _, f := range of {
		key += "\n" + f.page + " " + f.words
	}
	if pick, had := st.picked[key]; had && (pick < 0 || q.Likely && !settled(of[pick], store.Choice{})) {
		return pick >= 0
	}
	r.doing(StepPlanning, "")
	pick, sure, err := r.pickOf(ctx, st.news(), q, of)
	if err != nil {
		c.AgainFailed = c.AgainFailed || !errors.Is(err, context.Canceled)
		return false
	}
	if st.picked == nil {
		st.picked = map[string]int{}
	}
	st.picked[key] = pick
	choice, held := st.choiceOf(q, of, pick, sure, r.now())
	return r.take(st, c, q, of, choice, held, pick)
}

// take keeps choice, what the model said of which of what was found answers q, and
// closes q by the sentence it picked. One that says nobody knows it yet
// closes q too and is no answer, so nobody is asked for it again in this run and
// no draft is told that somebody knew. One that nobody should go by, see Run.Doubts,
// answers nothing, unless the user moved it closer: of the 15 they did that to by 29
// December 2026, 13 held the answer. One the app goes by is handed to Write wherever it
// stood, see store.Question.Goes.
func (r Run) take(st *state, c *Counts, q store.Question, of []found, choice store.Choice, held []store.Sentence, pick int) bool {
	doubts := r.Doubts
	if doubts == nil {
		doubts = Unproven
	}
	if choice.Doubted = pick >= 0 && of[pick].pressed <= store.GradeLeft && doubts(choice); choice.Doubted {
		c.Doubted++
		pick = stories.Unsure
	}
	st.chose = append(st.chose, choice)
	c.Held++
	now := st.question(q.ID)
	now.Held = held
	if of[0].looked {
		switch {
		case pick == stories.Unsure:
			st.toolsShown(q.Text)
		case pick < 0:
			st.toolAnswered(q.Text, "")
		default:
			st.toolAnswered(q.Text, of[pick].words)
		}
	}
	if pick < 0 {
		return false
	}
	if unsaidOf(q.Text, of[pick].words) {
		now.Unsaid = true
		c.Unsaid++
		return true
	}
	if st.takes && !settled(of[pick], choice) {
		c.Likely += st.likely(now, of[pick], choice)
		if q.Reason {
			st.reasonsFrom(of, pick)
		}
		return true
	}
	now.Likely = false
	if now.State != store.QuestionAnswered {
		c.Again++
	}
	now.Same = ""
	now.Best, now.Sure, now.Day = st.answeredBy(q.ID, of[pick].again), choice.Sure, st.published(of[pick].page)
	now.Goes = OfAnother(choice)
	if q.Reason {
		st.reasonsFrom(of, pick)
	}
	return true
}

// oldOf is how old a sentence of day is at now, 0 on its day or where nobody knows it, a
// half after 30 days and never quite 1.
func oldOf(day, now time.Time) float64 {
	if day.IsZero() || !now.After(day) {
		return 0
	}
	days := now.Sub(day).Hours() / 24
	return days / (days + 30)
}

// published is when the page at link was, as it says itself or the archive has
// it, zero where neither does.
func (st *state) published(link string) time.Time {
	for _, p := range st.had {
		if p.Link == link {
			return p.At
		}
	}
	return st.days[link]
}

// unsaid is how a page says that nobody knows a thing yet, or that whoever does
// did not tell. An unknown attacker is somebody nobody knows, and no word on how much
// they took.
var unsaid = regexp.MustCompile(`(?i)\b(?:(?:has|have|had|did|does|do|was|were|is|are)(?: not|n[’']t) (?:yet |been |yet been |publicly )*(?:disclosed?|revealed?|announced?|said|say|named?|specified|specify|shared?|known|clear|confirmed?|released?|published)|(?:is|are|was|were|remains?|remained|stays?|stayed) (?:still |yet |currently |as yet )*(?:undisclosed|unknown|unclear)|undisclosed (?:sum|amount|price|fee|figure|terms|number)|declined to|no (?:date|timeline|timetable|details|figure|amount|reason)s? (?:has|have|had|was|were|is|are))\b`)

// unsaidOf says words tell that nobody knows what question asks. A sentence may say
// that of one thing and give another: "It is not known who paid, but Acme refunded
// $4 million". Then the part of it that shares the most words with the question
// decides.
func unsaidOf(question, words string) bool {
	if !unsaid.MatchString(words) {
		return false
	}
	asked := stories.Terms(question)
	most, says := -1, false
	for _, part := range partsOf.Split(words, -1) {
		in := stories.Terms(part)
		shares := 0
		for _, t := range asked {
			if slices.Contains(in, t) {
				shares++
			}
		}
		// Of two that share as many, the one that tells something counts.
		if is := unsaid.MatchString(part); shares > most || shares == most && !is {
			most, says = shares, is
		}
	}
	return says
}

// partsOf parts a sentence where another thing begins.
var partsOf = regexp.MustCompile(`(?i)[,;:] (?:but |while |though |and |although |yet )?| (?:but|while|though|although) `)

// archived is the sentences about the story of the pages of the archive that may
// answer q.
func (st *state) archived(a *Archive, q store.Question) []again {
	if a.Len() == 0 {
		return nil
	}
	var out []again
	lead := store.Lead{For: []int{q.ID}}
	for _, page := range st.fromArchive(a, st.query(q), answersKept, lead.For) {
		st.titles[page.Link], st.unnamed[page.Link], st.days[page.Link] = page.Title, st.neverNamed(page.Link, page), page.At
		st.count(page.Link, page.Given)
		lead.Link = page.Link
		for _, l := range linesOf(page.Title, page.Text) {
			if words := factOf(cmp.Or(l.fact, l.text)); words != "" && !store.Tabled(l.text) && st.tells(lead, page, words) {
				out = append(out, again{page: page.Link, words: words, title: page.Title, story: true})
			}
		}
	}
	return out
}

// closest is the passages of all that lie closest to q, the best first,
// stories.AnswerMost at most and no words twice: of the answersRead that share the
// rarest words with it, those that are closest by meaning and by those words
// together. Without the embedding model the words decide. One the user said is
// wrong for q is out, and one they moved closer or farther counts that much more
// or less.
func (r Run) closest(ctx context.Context, st *state, q store.Question, all []again) []found {
	return r.theNearest(ctx, st.news(), store.AskedOf(st.id, q), q, byWords(r.pressed(st, q, all), q.Text, answersRead), func(ctx context.Context, texts []string) ([][]float32, error) {
		if err := st.point(ctx, r.Embed, texts); err != nil {
			return nil, err
		}
		points := make([][]float32, len(texts))
		for i, t := range texts {
			points[i] = st.points[t]
		}
		return points, nil
	})
}

// pressed is all without those the user said are wrong for q, each of the others
// with how near they said it comes.
func (r Run) pressed(st *state, q store.Question, all []again) []again {
	if r.Graded == nil {
		return all
	}
	graded := r.Graded(store.AskedOf(st.id, q))
	if len(graded) == 0 {
		return all
	}
	pressed := func(p again) int { return graded[store.Sentence{Words: p.words, Page: p.page}.ID()] }
	all = slices.DeleteFunc(slices.Clone(all), func(p again) bool { return pressed(p) == store.GradeWrong })
	for i := range all {
		all[i].pressed = pressed(all[i])
	}
	return all
}

// theNearest is the stories.AnswerMost of best that lie closest to q, see closest,
// each placed by itself behind its page's title, and beside them linkedShown at most of
// the answers of known questions, see Run.nearest, whose order they come in. One of those
// no search found takes no place of the others, since its question may be another one.
// points gives the embedding model's point of each text, and about names the question for
// what the user pressed. It reads nothing of the run's state.
func (r Run) theNearest(ctx context.Context, news, about string, q store.Question, best []found, points func(context.Context, []string) ([][]float32, error)) []found {
	texts := make([]string, 0, len(best)+1)
	texts = append(texts, stories.PagesThatAnswer(oneLine(news, 120)+". "+oneLine(q.Text, 300)))
	for _, f := range best {
		if f.title != "" {
			texts = append(texts, f.title+" | "+f.words)
		} else {
			texts = append(texts, f.words)
		}
	}
	placed := false
	// A lone one is placed too, since the reading model reads only what was.
	if len(best) > 1 || len(best) == 1 && r.takesIn() {
		if at, err := points(ctx, texts); err == nil {
			placed = true
			for i := range best {
				best[i].hints[hintClose] = float64(stories.Dot(at[0], at[i+1]))
			}
		}
	}
	var beside, sought []found
	for _, f := range best {
		if f.beside {
			beside = append(beside, f)
		} else {
			sought = append(sought, f)
		}
	}
	if placed {
		near, words := spreadOf(sought, hintClose), spreadOf(sought, hintWords)
		slices.SortStableFunc(sought, func(a, b found) int {
			return cmp.Compare(near(b)+words(b)/2+float64(b.pressed), near(a)+words(a)/2+float64(a.pressed))
		})
		r.read(ctx, q.Text, sought[:min(len(sought), markedMost)])
		r.mark(ctx, q.Text, beside)
	}
	var out []found
	add := func(all []found, most int) {
		for _, f := range all {
			if len(out) == most {
				return
			}
			if !slices.ContainsFunc(out, func(o found) bool { return strings.Contains(o.words, f.words) || strings.Contains(f.words, o.words) }) {
				out = append(out, f)
			}
		}
	}
	add(sought, stories.AnswerMost)
	add(beside, len(out)+linkedShown)
	facts := make([]graph.Fact, len(out))
	for i, f := range out {
		facts[i] = f.fact()
	}
	asks := graph.Ask("", q.Text, r.now())
	facts = graph.TakeAll(facts)
	// Without a point a verb is held against another by the dictionary alone.
	_ = r.Verbs.Place(ctx, points, append(slices.Clone(facts), asks)...)
	voices := r.voices(ctx, q, asks, about, out, slices.Concat(sought[:min(len(sought), answersRead)], beside))
	for i := range out {
		out[i].hints[hintVoices] = voices[i]
		out[i].hints[hintFit] = graph.Compare(asks, facts[i], r.Verbs).Fit
	}
	return out
}

// read has the reading model mark the answer to question in each of near, which have
// their closeness, and puts those first that have it likeliest: by how sure it is, how
// close they lie and how much of the question they have, weighed as 97 questions taught.
// On 159 others, among 4,094 facts of December 2026, that put the sentence with the answer
// first for 138 and the order without it for 122, 120 of them the same, and among the four
// the language model is shown for 154 and 149. It says no more than which comes first.
// Where the model can't be asked the order stays.
func (r Run) read(ctx context.Context, question string, near []found) {
	if !r.mark(ctx, question, near) {
		return
	}
	worth := func(f found) float64 {
		const sure, close, words = 0.7, 9.8, 3.4
		odds := min(max(f.hints[hintRead], 1e-6), 1-1e-6)
		return sure*math.Log(odds/(1-odds)) + close*f.hints[hintClose] + words*f.hints[hintWords] + 2*float64(f.pressed)
	}
	slices.SortStableFunc(near, func(a, b found) int { return cmp.Compare(worth(b), worth(a)) })
}

// mark has the reading model mark the answer to question in each of near and leaves their
// order. It says whether the model could be asked.
func (r Run) mark(ctx context.Context, question string, near []found) bool {
	if r.Mark == nil || len(near) == 0 {
		return false
	}
	said := make([]string, len(near))
	for i, f := range near {
		said[i] = f.words
	}
	marks, err := r.Mark(ctx, question, said)
	if err != nil || len(marks) != len(near) {
		return false
	}
	for i, m := range marks {
		near[i].mark, near[i].read, near[i].hints[hintRead] = m, true, m.Sure
	}
	return true
}

// spreadOf is how far a hint of one of all lies over their mean, in how far they
// lie apart, so two hints of different size can be added.
func spreadOf(all []found, hint int) func(found) float64 {
	mean, wide := 0.0, 0.0
	for _, f := range all {
		mean += f.hints[hint] / float64(len(all))
	}
	for _, f := range all {
		wide += (f.hints[hint] - mean) * (f.hints[hint] - mean) / float64(len(all))
	}
	return func(f found) float64 { return (f.hints[hint] - mean) / (math.Sqrt(wide) + 1e-9) }
}

// byWords is the most of all that share the rarest words with question, the best
// first, none that shares no word with it but one looked up for it. Its second
// hint is the share of the question's words it has, each counted by how rare it is.
func byWords(all []again, question string, most int) []found {
	in := map[string]int{}
	terms := make([]map[string]bool, len(all))
	for i, p := range all {
		terms[i] = map[string]bool{}
		for _, w := range stories.Terms(p.words) {
			if !terms[i][w] {
				terms[i][w] = true
				in[w]++
			}
		}
	}
	asked, whole := map[string]float64{}, 0.0
	for _, w := range stories.Terms(question) {
		if _, had := asked[w]; !had {
			asked[w] = math.Log(1 + float64(len(all))/float64(max(in[w], 1)))
			whole += asked[w]
		}
	}
	var out []found
	for i, p := range all {
		worth := 0.0
		for w, rare := range asked {
			if terms[i][w] {
				worth += rare
			}
		}
		if worth > 0 || p.looked {
			out = append(out, foundOf(p, worth/max(whole, 1e-9)))
		}
	}
	slices.SortStableFunc(out, func(a, b found) int { return cmp.Compare(b.hints[hintWords], a.hints[hintWords]) })
	return out[:min(most, len(out))]
}
