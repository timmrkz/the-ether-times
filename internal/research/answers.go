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

	"ethertimes/engine/trace"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Every question a story leaves open is answered one way. The app looks where the
// answer is likeliest first: the pages of the story itself, then what a tool looked
// up for it, every other page the run read, and all the app has kept. In each it holds the question against
// the four sentences closest to it, and the language model says which of them
// answers it, or none, see stories.AnswerOf. One still open as the run ends is asked
// of every sentence the app holds, for the user to say what that is worth, see
// askEverywhere. What it said is kept as a
// store.Choice, so the app can learn from it and the user can say it was wrong.
//
// Of 45 questions research had left open on 25 to 28 December 2026, 8 had their
// answer among the four closest sentences of the story's own pages, and all else
// the app had read added 2.

// answersWay counts the ways the hints of a store.ChoiceAnswers were worked out:
// how close the sentence lies to the question, how much of the question's words,
// the rare ones above all, it has, and whether it stands on the story's own
// pages.
const answersWay = 1

const (
	// answersRead is how many sentences are held against a question by meaning,
	// those that share its rarest words. By words alone the right one was among
	// the first four for 22 of 76 questions with an answer in the app, by
	// closeness alone for 24, and by both for 28, with 40 as with all 70,048.
	answersRead = 40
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
}

// lookAgain looks for the answer to each question still wanted in what the
// run has read, the facts of its file and the whole text of its pages, before
// anybody else is asked, and with kept in what the app has kept too. Of the 46
// questions the stories of 24 and 25 December 2026 left open six had theirs in
// what was read: how much Upshift manages stood on the page its story came from.
// Each page is noted once, for the questions open then and from its first 3,000
// letters, so a question raised later never saw it. Each question is held against
// everything once, and then only against the pages read since. A look that fails
// costs the run nothing.
func (r Run) lookAgain(ctx context.Context, st *state, c *Counts, most int, kept bool) {
	all := st.passages()
	asked := 0
	for _, q := range st.wanted() {
		if q.Reason || asked == most || ctx.Err() != nil {
			continue
		}
		may := st.mayAnswer(q)
		fresh := slices.DeleteFunc(slices.Clone(all), func(p again) bool { return p.at < st.looked[q.ID] || !may(p) })
		st.looked[q.ID] = len(st.had) + 1
		own := func(p again) bool { return st.near[p.page] }
		var tools []again
		for _, t := range st.untold(q.Text) {
			tools = append(tools, again{page: clean(t.URL), words: t.Text, looked: true})
		}
		fresh = slices.DeleteFunc(fresh, func(p again) bool {
			return slices.ContainsFunc(tools, func(t again) bool { return strings.Contains(t.words, p.words) })
		})
		places := [][]again{slices.DeleteFunc(slices.Clone(fresh), func(p again) bool { return !own(p) }), tools, slices.DeleteFunc(fresh, own)}
		if kept {
			places = append(places, slices.DeleteFunc(st.archived(r.Archive, q), func(p again) bool { return !may(p) }))
		}
		looked := false
		for _, place := range places {
			of := r.closest(ctx, st, q, place)
			if len(of) == 0 {
				continue
			}
			looked = true
			if r.answered(ctx, st, c, q, of) {
				break
			}
		}
		if looked {
			asked++
		}
	}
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

// holds has the model say which of what was found answers q, as stories.AnswerOf
// does, and gives that with the choice it makes and the sentences it was among.
// It is false where the model gave no answer.
func (r Run) holds(ctx context.Context, st *state, c *Counts, q store.Question, of []found, way int) (choice store.Choice, held []store.Sentence, pick int, _ bool) {
	r.doing(StepPlanning, "")
	choice = store.Choice{Kind: store.ChoiceAnswers, About: store.AskedOf(st.id, q), Way: way, By: store.ChosenByModel}
	var said []string
	for _, f := range of {
		said = append(said, st.titled(f.page)+f.words)
		held = append(held, store.Sentence{Words: f.words, Page: f.page, Title: oneLine(st.titles[f.page], 160), Day: st.published(f.page), Kind: KindOf(f.page), Unnamed: st.unnamed[f.page], Numbers: store.NumbersIn(f.words, st.counted[f.page])})
		choice.Of, choice.Hints = append(choice.Of, held[len(held)-1].ID()), append(choice.Hints, f.hints)
	}
	at, looking := trace.Start(ctx, "hold a question against sentences", trace.Int("sentences", len(of)))
	pick, sure, err := stories.AnswerOf(at, r.Model, st.news(), q.Text, said)
	looking.End(err)
	if err != nil {
		c.AgainFailed = c.AgainFailed || !errors.Is(err, context.Canceled)
		return choice, held, pick, false
	}
	choice.Best, choice.Sure, choice.At = pick+1, sure, r.now()
	return choice, held, pick, true
}

// answered has the model say which of what was found answers q, keeps what it
// said, and closes q by the sentence it chose. One that says nobody knows it yet
// closes q too and is no answer, so nobody is asked for it again in this run and
// no draft is told that somebody knew.
func (r Run) answered(ctx context.Context, st *state, c *Counts, q store.Question, of []found) bool {
	choice, held, pick, ok := r.holds(ctx, st, c, q, of, answersWay)
	if !ok {
		return false
	}
	if choice.Doubted = pick >= 0 && of[pick].pressed <= store.GradeLeft && r.Doubts != nil && r.Doubts(choice); choice.Doubted {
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
	if now.State != store.QuestionAnswered {
		c.Again++
	}
	now.Best, now.Sure, now.Day = st.answeredBy(q.ID, of[pick].again), choice.Sure, st.published(of[pick].page)
	return true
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
		st.counted[page.Link] = page.Numbers
		lead.Link = page.Link
		for _, l := range linesOf(page.Title, page.Text) {
			if words := factOf(cmp.Or(l.fact, l.text)); words != "" && !store.Tabled(l.text) && st.tells(lead, page, words) {
				out = append(out, again{page: page.Link, words: words})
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
	return r.nearest(ctx, st, q, byWords(r.pressed(st, q, all), q.Text, answersRead), func(p again) string { return p.words })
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

// nearest is the stories.AnswerMost of best that lie closest to q, see closest,
// each placed by what text makes of it.
func (r Run) nearest(ctx context.Context, st *state, q store.Question, best []found, text func(again) string) []found {
	texts := make([]string, 0, len(best)+1)
	texts = append(texts, stories.PagesThatAnswer(oneLine(st.news(), 120)+". "+oneLine(q.Text, 300)))
	for _, f := range best {
		texts = append(texts, text(f.again))
	}
	if len(best) > 1 && st.point(ctx, r.Embed, texts) == nil {
		for i := range best {
			best[i].hints[0] = float64(stories.Dot(st.points[texts[0]], st.points[texts[i+1]]))
		}
		near, words := spreadOf(best, 0), spreadOf(best, 1)
		slices.SortStableFunc(best, func(a, b found) int {
			return cmp.Compare(near(b)+words(b)/2+float64(b.pressed), near(a)+words(a)/2+float64(a.pressed))
		})
	}
	for i := range best {
		if st.near[best[i].page] {
			best[i].hints[2] = 1
		}
	}
	var out []found
	for _, f := range best {
		if !slices.ContainsFunc(out, func(o found) bool { return strings.Contains(o.words, f.words) || strings.Contains(f.words, o.words) }) {
			out = append(out, f)
		}
		if len(out) == stories.AnswerMost {
			break
		}
	}
	return out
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
			out = append(out, found{p, []float64{0, worth / max(whole, 1e-9), 0}})
		}
	}
	slices.SortStableFunc(out, func(a, b found) int { return cmp.Compare(b.hints[1], a.hints[1]) })
	return out[:min(most, len(out))]
}
