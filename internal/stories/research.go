package stories

import (
	"cmp"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// ResearchFile is the research file of res, see internal/research, as
// drafting, the fact check and research itself read it: the core, the
// background, what answers the user's note, why it happened, the facts each
// with the kind of page behind it, and the sides. Empty when it has no fact and the chain
// says nothing of what the story names. The model's own words in it are read
// without the fact ids research once wrote into them, which the drafts
// copied as footnotes, report of 16 December 2026, and without the links
// of the facts, which they copied too, into a core cut off within one. The
// kind stands before a fact, where a draft no longer takes it along. A
// quote is the page's and stays as it is.
func ResearchFile(res *store.Research) string {
	if res == nil || len(given(res)) == 0 && res.OnChain == "" {
		return ""
	}
	var w strings.Builder
	if res.Core != "" {
		fmt.Fprintf(&w, "Core: %s\n", Uncited(res.Core))
	}
	if res.Background != "" {
		fmt.Fprintf(&w, "Background: %s\n", Uncited(res.Background))
	}
	if is := res.Is; is != nil {
		fmt.Fprintf(&w, "What %s is, as %s: %q\n", is.Name, isFrom(is), is.Words)
	}
	w.WriteString(onChainText(res))
	// What answers the user's note stands first, under the question it
	// answers: the drafts read their note at the end and the facts in one
	// list, and nothing said which of 30 belonged together.
	facts, taken := given(res), map[int]bool{}
	for _, q := range res.Questions {
		if !noteAsks(q) {
			continue
		}
		var answer []store.Fact
		for _, f := range facts {
			if toldFor(q, f) && !taken[f.ID] {
				answer, taken[f.ID] = append(answer, f), true
			}
		}
		if len(answer) > 0 {
			fmt.Fprintf(&w, "%s. It asks: %s\n", noteHead, q.Text)
			writeByBeside(&w, answer)
		}
	}
	facts = slices.DeleteFunc(facts, func(f store.Fact) bool { return taken[f.ID] })
	// Why it happened stands before the rest, as its page says it: among 20
	// facts a draft passed it over. What a page says led up to it is a fact
	// like any other, since nothing checked that it did.
	if why, ok := res.Why(); ok && !taken[why.ID] {
		fmt.Fprintf(&w, "%s:\n", whyHead)
		writeFacts(&w, []store.Fact{why})
		facts = slices.DeleteFunc(facts, func(f store.Fact) bool { return f.ID == why.ID })
	}
	if len(facts) > 0 {
		w.WriteString("Facts:\n")
		writeByBeside(&w, facts)
	}
	for _, s := range res.Sides {
		fmt.Fprintf(&w, "Side of %s: %s\n", s.Who, Uncited(s.Says))
	}
	for _, q := range res.Questions {
		// That no page says why it happened, or answers Tim's note, is not
		// said here: the drafts told it to the readers. The list of what
		// research did says it to Tim, see NoteSteps.
		// Nor is it of a question a page's note gave a fact for: the plan
		// may have passed over an answer the facts above state.
		if !q.Reason && !q.Note && len(q.Answer) == 0 && (q.State == store.QuestionUnfound || q.State == store.QuestionDead) {
			fmt.Fprintf(&w, "Not found: %s\n", q.Text)
		}
	}
	return w.String()
}

// isFrom says who says what a thing is: DefiLlama's list gives a project's
// own account of itself, which is praise at times.
func isFrom(is *store.Is) string {
	switch is.From {
	case store.IsNoted:
		return "Tim wrote it"
	case store.IsNamed:
		return "its own makers say it"
	}
	return "its page says it"
}

// whyHead heads the fact that says why the news happened in a research
// file. The drafts tell it by the first of the story's bridges, see
// store.Research.Bridges.
const whyHead = "Why it happened, as its pages say it"

// noteHead heads what the sources say on what Tim's note asks. The drafts
// tell it one each, see noted.
const noteHead = "What answers Tim's note"

// noteAsks says q is a question of the note with facts of its own to answer
// it. The one for the story's reason has whyHead.
func noteAsks(q store.Question) bool { return q.Asked() && !q.Reason }

// noteRead is the most of Tim's note, in runes, that research splits into
// its questions.
const noteRead = 2000

// NoteKey is the note text as research keeps the one it read.
func NoteKey(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > noteRead {
		return string(r[:noteRead])
	}
	return text
}

// heeded is what research found on s, the questions of a note set aside
// that is not the one Tim wrote now: Write runs no research, and the
// drafts asked to tell what his old note asked, and nothing in its place,
// went against his new one.
func heeded(s store.Story) *store.Research {
	r := s.Found()
	if r == nil || r.Note != "" && r.Note == NoteKey(s.Note) || !slices.ContainsFunc(r.Questions, store.Question.Asked) {
		return r
	}
	now := *r
	now.Questions = slices.Clone(r.Questions)
	for i := range now.Questions {
		// The one for the story's reason is every story's.
		if q := &now.Questions[i]; q.Reason {
			q.Note = false
		} else if q.Note {
			q.State = store.QuestionAside
		}
	}
	return &now
}

// answered says the sources hold something on question q of the note: a
// fact, or Ethereum's share it asks for.
func answered(r *store.Research, q store.Question) bool { return q.Share != nil || hasFact(r, q) }

// hasFact says a fact research found answers question q of the note.
func hasFact(r *store.Research, q store.Question) bool {
	return slices.ContainsFunc(r.Facts, func(f store.Fact) bool { return answeredBy(r, q, f) })
}

// answeredBy says the fact f of r answers question q of the note. The one
// for the story's reason is answered by that alone, see store.Research.Why, and
// none by a fact the drafts do without.
func answeredBy(r *store.Research, q store.Question, f store.Fact) bool {
	if q.Reason {
		why, ok := r.Why()
		return ok && why.ID == f.ID
	}
	return toldFor(q, f) && !r.LeftOut(f)
}

// Answering is the facts of r that answer question q of the note.
func Answering(r *store.Research, q store.Question) []store.Fact {
	var out []store.Fact
	for _, f := range r.Facts {
		if answeredBy(r, q, f) {
			out = append(out, f)
		}
	}
	return out
}

// toldFor says the fact f answers question q of the note, and is not only
// tied to it, see store.Question.Beside.
func toldFor(q store.Question, f store.Fact) bool {
	return slices.Contains(q.Answer, f.ID) && !slices.Contains(q.Beside, f.ID)
}

// NoteSteps is what became of each question of the note in the run of
// research r that ends at at, for the list of what the run did: the
// question, and what answers it, the fact its answer in brief is of, or else
// that of the page closest to the source, by closeness, or Ethereum's share.
// The drafts leave out what no source says, and nothing told Tim that his
// note was heard and has no answer. A question a stopped run left open is
// not in it, since nobody looked to the end, and neither is a reason one
// read of and did not check.
// failed says the look for the reason itself went wrong.
func NoteSteps(r *store.Research, at time.Time, closeness func(kind string) int, failed bool) []store.Step {
	var out []store.Step
	for _, q := range r.Questions {
		step := store.Step{What: store.StepAnswer, Words: q.Text, Note: q.Words, Found: answered(r, q), At: at}
		step.Failed = q.Reason && failed && !step.Found
		unchecked := q.State == store.QuestionOpen || q.Reason && q.State == store.QuestionAnswered && !step.Failed
		if !q.Asked() || !step.Found && unchecked {
			continue
		}
		best := 0
		for _, f := range Answering(r, q) {
			if f.ID == q.Short.Fact {
				step.Asked, step.Short, step.Answer, step.Link = q.Short.Asked, q.Short.Answer, f.Words(), f.Page
				break
			}
			if near := closeness(f.Kind); near > best {
				best, step.Answer, step.Link = near, f.Words(), f.Page
			}
		}
		if step.Answer == "" && q.Share != nil {
			step.Short = standing(*q.Share) + " of " + subjectName(q.Share.Subject)
			step.Answer, step.Link = shareSaid(*q.Share), q.Share.Page
		}
		out = append(out, step)
	}
	return out
}

// onlyHeadline says the fact f says no more than the story's headline, as
// the first post of a story does. Told as an answer it ended all four
// drafts on Swarm: "It is official: Swarm is coming home to Ethereum."
func onlyHeadline(f store.Fact, headline string) bool {
	words := f.Words()
	return len(runsOf(words)) <= len(runsOf(headline)) && alike(words, headline) >= copyShare
}

// notedLong is how many letters an answer to a note has at most as a draft
// is given it, those a bridge may have.
const notedLong = 260

// noted is what the sources say on what the note of s asks, for its drafts
// to tell in place of the story's bridges, one each: a fact that answers
// it, the reason research tied to the news where the note asks why it
// happened, and Ethereum's share where no fact answers. His note is the
// condition he put on the story. Each question gives one in turn, so no
// draft is left to a question with many facts, and at most bridgesTold in
// all, each no longer than a bridge, so the ask fits. Nil where no source answers.
func noted(s store.Story) []store.Bridge {
	r := s.Found()
	if r == nil {
		return nil
	}
	var by [][]store.Bridge
	taken := map[int]bool{}
	for _, q := range r.Questions {
		if !q.Asked() {
			continue
		}
		var says []store.Bridge
		if q.Reason {
			if i := slices.IndexFunc(r.Bridges, func(b store.Bridge) bool { return b.Reason }); i >= 0 && hasFact(r, q) {
				says = r.Bridges[i : i+1]
			}
			by = append(by, says)
			continue
		}
		for _, f := range r.Facts {
			if !answeredBy(r, q, f) || taken[f.ID] || onlyHeadline(f, s.Headline) {
				continue
			}
			taken[f.ID] = true
			words := strings.TrimSpace(f.Before + " " + f.Words())
			if runes.Len(words) > notedLong {
				words = cut(f.Words(), notedLong)
			}
			says = append(says, store.Bridge{Words: words, Page: f.Page})
		}
		if len(says) == 0 && q.Share != nil && q.Share.Counted() {
			says = []store.Bridge{{Words: shareSaid(*q.Share), Page: q.Share.Page}}
		}
		by = append(by, says)
	}
	var out []store.Bridge
	for i := 0; ; i++ {
		n := len(out)
		for _, says := range by {
			if i < len(says) {
				out = append(out, says[i])
			}
		}
		if len(out) == n || len(out) >= bridgesTold {
			return out[:min(len(out), bridgesTold)]
		}
	}
}

// writeFacts writes facts one a line. Each carries the page's own words
// that state it, so a draft and the fact check hold to what the page said,
// not to the model's retelling of it. A fact noted since the user's choice
// of 19 December 2026 is only those words.
func writeFacts(w *strings.Builder, facts []store.Fact) {
	for _, f := range facts {
		if f.Says == "" {
			fmt.Fprintf(w, "- (%s) %q\n", f.Kind, f.Quote)
		} else {
			fmt.Fprintf(w, "- (%s) %s\n", f.Kind, Uncited(f.Says))
			if f.Quote != "" {
				fmt.Fprintf(w, "  The page: %q\n", f.Quote)
			}
		}
		if f.Before != "" {
			fmt.Fprintf(w, "  Right before it the page says: %q\n", f.Before)
		}
	}
}

// writeByBeside writes facts, those of other news under the sentence that
// names the story, see ByBeside.
func writeByBeside(w *strings.Builder, facts []store.Fact) {
	for beside, facts := range ByBeside(facts) {
		if beside != "" {
			fmt.Fprintf(w, "Of other news, joined to the story by this: %q\n", beside)
		}
		writeFacts(w, facts)
	}
}

// given is the facts of res its readers get, without those whose page is about
// something else, see store.Research.LeftOut: the story's own, and of those of
// other news the ones on a page a bridge between facts goes to and the ones that answer a
// question other than why the story happened, see store.Research.Why. The rest stay in the file for the next run, which may find what
// joins them: a sentence that names the story, like "Read next", joins
// nothing by itself.
func given(res *store.Research) []store.Fact {
	return slices.DeleteFunc(slices.Clone(res.Facts), func(f store.Fact) bool {
		return res.LeftOut(f) || f.Beside != "" &&
			!slices.ContainsFunc(res.Bridges, func(b store.Bridge) bool { return !b.Reason && b.Page == f.Page }) &&
			!slices.ContainsFunc(res.Questions, func(q store.Question) bool { return !q.Reason && toldFor(q, f) })
	})
}

// ByBeside is facts in groups, the story's own first, then those of other
// news, each under the sentence of its page that names the story, see
// store.Fact.Beside. Every reader of a file reads them so:
// a fact of HINC alone says nothing of Securitize, and a draft set the two
// side by side.
func ByBeside(facts []store.Fact) iter.Seq2[string, []store.Fact] {
	sentences, by := []string{""}, map[string][]store.Fact{}
	for _, f := range facts {
		if !slices.Contains(sentences, f.Beside) {
			sentences = append(sentences, f.Beside)
		}
		by[f.Beside] = append(by[f.Beside], f)
	}
	return func(yield func(string, []store.Fact) bool) {
		for _, s := range sentences {
			if len(by[s]) > 0 && !yield(s, by[s]) {
				return
			}
		}
	}
}

// unheardMost is the most items whose own words stand beside a research
// file, see unheardText.
const unheardMost = 4

// unheardText is the items of s no fact of its research is from, in their own
// words, the newest first, for its drafts to read beside the research file.
// The file stands in for the items it was made of, and a story goes on
// growing after its research: an item that joined it since, or one the run
// left unread, reached no draft at all. Launchnodes' drafts of 26 December
// 2026 were a day old, and none had the 185,305 ETH its newest articles gave.
// Of 54 stories sent from 17 to 26 December, 11 had such items. Every item
// beside every research made drafts no better, issue 607, so an item a fact is
// from stays out. Empty for a data story, whose items are read before its
// research, see numbersText.
func unheardText(s store.Story, items map[string]store.Item, names map[int64]Source) string {
	r := s.Found()
	if ResearchFile(r) == "" || DataStory(s, items) {
		return ""
	}
	var unheard []string
	for _, id := range s.Told() {
		if it, ok := items[id]; ok && it.Kind != "finding" && !it.Forgotten() && !r.Heard(it.URL) {
			unheard = append(unheard, id)
		}
	}
	if len(unheard) == 0 {
		return ""
	}
	slices.SortStableFunc(unheard, func(a, b string) int { return items[b].At.Compare(items[a].At) })
	unheard = unheard[:min(len(unheard), unheardMost)]
	return "\nItems of the story the research has nothing from, the newest first, whose words are as good:\n\n" +
		storyText(store.Story{Items: unheard}, items, names, reach{item: drafted(len(s.Told())).item, linked: linkedWords, dated: true})
}

// grownLeast is the fewest items new to its research that make a story one
// that moved on, see Outgrown.
const grownLeast = 3

// Outgrown says the story s of the brief moved on after its research: at least
// as many of its items are new to it as it came across, and grownLeast at
// least. item is the item of an ID, nil for one the brief lost. Its drafts
// tell what was known before, so the app researches it again, unless Tim is
// done with it or chose its words, see Tended. From 17 to 26
// December 2026 that was so of three stories in a brief, Butter Network,
// Coinbase and Launchnodes, and Tim put each right by hand: he opened its
// sources, gave it another main item and typed what the drafts did not have.
func Outgrown(s *store.Story, item func(id string) *store.Item) bool {
	r := s.Found()
	if !InBrief(*s) || s.Done || s.Own() || len(s.Drafts) == 0 || Tended(s) || ResearchFile(r) == "" {
		return false
	}
	met, grown := 0, 0
	for _, id := range s.Told() {
		switch it := item(id); {
		case it == nil || it.Kind == "finding":
		case r.Met(it.URL):
			met++
		default:
			grown++
		}
	}
	return grown >= grownLeast && grown >= met
}

// Tended says Tim chose the words of s: he typed into a card, or picked
// another than the one shown first.
func Tended(s *store.Story) bool {
	shown := s.Shown()
	return len(s.Worded()) > 0 || len(shown) > 0 && s.Picked != shown[0]
}

// ownText is what a story of Tim's own is written from and checked
// against: said, that it has no items, and the story's research file
// once research found a fact, as Tim asked on 17 December 2026, when
// Research on a story of his own drafted nothing from it.
func ownText(s store.Story, items map[string]store.Item, names map[int64]Source, said string) string {
	if ResearchFile(s.Found()) == "" {
		return said
	}
	text, _ := sourcesText(s, items, names)
	return said + "\n" + text
}

// sourcesText is what a draft is written from and checked against: the
// story's research file once research found a fact, which holds what
// its items say and the pages behind them, or else its items. What an item
// says that no fact is from is not in it: DraftAsk adds that, see
// unheardText, and the fact check reads every item by itself. A story's
// findings, the numbers a dashboard shows, are read before the research,
// and in place of the items of a data story, see numbersText, which
// says what of them gives way beside a research file so the ask fits. A
// hack's end on the chains its items name, see hackText, and those of news
// of a part of the industry on Ethereum's share of it, see shareText.
func sourcesText(s store.Story, items map[string]store.Item, names map[int64]Source) (string, []yield) {
	found := s.Found()
	data := DataStory(s, items)
	if found != nil && data {
		// A data story is told from its findings, not from the core
		// research wrote: the core research wrote for Weighted Pool
		// AMM's rise of 235 % was the whole chain's fall of 48 %, and 3
		// of its 4 drafts told other numbers, report of 18 December
		// 2026, issue 264. Which of its findings tells it is the
		// model's to choose, see numbersRule, so no core names one.
		told := *found
		told.Core = ""
		found = &told
	}
	if found != nil && found.Is != nil && isOf(s) == nil {
		told := *found
		told.Is = nil
		found = &told
	}
	if file := ResearchFile(found); file != "" {
		numbers, rest := numbersText(s, items, names, true)
		return numbers + "The story's research, each fact with the kind of page that states it. Write only what it states, and never the kind. " +
			"A fact from an earlier brief is what readers were told already: lead with what is new, and use it only as background:\n\n" + file + hackText(s, items) + shareText(s) + latestText(s), rest
	}
	if data {
		numbers, _ := numbersText(s, items, names, false)
		return numbers, nil
	}
	return "The story's items:\n\n" + storyText(s, items, names, drafted(len(s.Told()))) + hackText(s, items) + shareText(s) + latestText(s), nil
}

// numbersRule is what the drafting of a data story, every item a
// finding, is told: its drafts tell the change one of its findings
// about the thing the story is about states, with that finding's
// numbers. Told to say the dashboard's numbers, the drafts could take
// another number of the same page, BOB's fall of 7.47 % in a day, for
// the finding's 83 % in a week. Told only to say the change first, 3 of
// Weighted Pool AMM's 4 drafts headed with Uniswap, Frax or the whole
// chain from its research, report of 18 December 2026, issue 264, so a
// number about something else, a finding of another place or the
// research's, comes after it, named. Which of its findings tells the
// story, the most noteworthy or a newer one, the model chooses case by
// case, as Tim asked on 19 December 2026. Each draft still opens on what
// its angle puts first, see draftFormat, after it said what the thing is.
// Of the 71 drafts of ten such stories on the briefs of 16 to 21 December
// 2026 only 7 did, and he wrote of Goliath AMM's that all of them
// should lead with it being a prop AMM, issue 381. The finding's list
// names the kind, "Prop AMM volume on Ethereum", so it is there to be
// said, and the words that say it are the one thing drafts may share, see
// echoed. A draft that leaves it out is kept, never asked for again. A
// story of news with a finding grouped into it is told nothing, so the
// news leads. Only the drafting
// reads it: the fact check says nothing of what a draft leaves out.
const numbersRule = "\nThis is a data story, told from its findings above. Every draft is about the thing the first finding is about. " +
	"Each blurb's first sentence says what that thing is before any number: its name, kind and chain, as the finding's list or the research has them. " +
	"Then the change of it that tells the story best, the most noteworthy or a newer one, with that finding's numbers and day. " +
	"Say plainly what such a kind does. " +
	"A number about anything else comes after, named for what it counts, never in the headline.\n"

// numbersText is the findings of s, the numbers a dashboard shows, as a
// story is drafted and checked from them, each with its day: those of
// the place its headline names first, see Finding, then the rest, each
// the one that stands out most first, see store.Item.Stands, and the
// newest of two that stand out alike. The judge reads at most judgeItems
// of them, so a finding cut is one that stood out less. Empty for a
// story with none. Given only the newest, a draft could not weigh the
// move that ranked the story against the days since, and the fact check
// could not back an older one a draft told, so the model chooses among
// them all, as Tim asked on 19 December 2026. Research once read the
// dashboard only as it stood that day, so from the research file alone
// none of BOB's 8 drafts had its 83 % fall in a week and none of
// Convex's 12 its 48 % rise, report of 17 December 2026. Beside a
// research file each finding is read as the judge reads it, and what
// gives way, so research at its caps still fits, is the findings but the
// first, the last first, and then the first from its end, the page it
// links to before the change it states. Alone they are read as a story's
// items are, see drafted, and nothing gives way.
func numbersText(s store.Story, items map[string]store.Item, names map[int64]Source, researched bool) (string, []yield) {
	place := Finding(s, items).Place
	var found []store.Item
	for _, id := range s.Told() {
		if it, ok := items[id]; ok && it.Kind == "finding" {
			found = append(found, it)
		}
	}
	if len(found) == 0 {
		return "", nil
	}
	slices.SortStableFunc(found, func(a, b store.Item) int {
		if (a.Place == place) != (b.Place == place) {
			if a.Place == place {
				return -1
			}
			return 1
		}
		if a.Stands != b.Stands {
			return cmp.Compare(b.Stands, a.Stands)
		}
		return b.At.Compare(a.At)
	})
	told := store.Story{Items: make([]string, len(found))}
	for i, it := range found {
		told.Items[i] = it.ID
	}
	r := drafted(len(found))
	if researched {
		r = judged
	}
	r.dated = true
	lines := storyText(told, items, names, r)
	var give []yield
	if first, rest, ok := strings.Cut(lines, "\n"); ok && researched {
		give = []yield{{text: rest, lines: true}, {text: first}}
	}
	return "The story's numbers, its findings of dashboards, each with its day:\n\n" + lines + "\n" + courseText(s) + whoText(s), give
}

// courseText is how the number of s moved day by day, worked out by the
// app from the dashboard's own days, see store.Research.Course, empty when
// research did not read them. The drafting and the fact check both read
// it. Of the 62 moves of the briefs of 9 to 23 December 2026 with days to
// read, 21 were made by one day, 11 were a step and 10 a return to usual,
// and no draft could say so: ZKsync Era's 78 % more active addresses in a
// week was told as growth, and was one day.
func courseText(s store.Story) string {
	if found := s.Found(); found != nil && found.Course != "" {
		return "How the number moved, worked out from its daily values, so it is as sure as the number itself:\n" + found.Course + "\n\n"
	}
	return ""
}

// whoText is who made the number of s move, see store.Research.Who, read by
// the drafting and the fact check as courseText is. The chain's own page said
// it of ZKsync Era on 27 December 2026, and of its four drafts one said "One
// account completed 12,000 transactions": the page was read into facts, and
// 30 of all the facts went to the drafts.
func whoText(s store.Story) string {
	if found := s.Found(); found != nil && found.Who != "" {
		return "Who was behind the change of the number and how much of it they made, worked out by the app from the source of the number itself. A count with about is worked out from a part of the blocks. What a contract is called is what somebody named it. Addresses are cut short:\n" + found.Who + "\n\n"
	}
	return ""
}

// onChainText is what the chain says of what the story names, see
// store.Research.OnChain, for the drafting and the fact check: a post of 28
// December 2026 had $16 million go to an address that got $2.6 million. It says
// what it leaves out too, since the thief of $85 million used 40 addresses and
// a story names one.
func onChainText(res *store.Research) string {
	if res.OnChain == "" {
		return ""
	}
	return "What the chain itself says of what the story names, read there by the app. It is only of that one address or transaction: a larger sum in the news may be of others beside it, and stays as the news has it. Of an address it tells the largest coins that came and went on the days it says, so at least those, and no trades and not ETH itself. What an address is called is what somebody named it. Addresses are cut short, and days are of UTC:\n" + res.OnChain + "\n"
}

// onChainMost is how many of the lines of onChainText are given to the drafts to
// tell, each to one of them.
const onChainMost = 2

// withOnChain is bridges with those of onChainText among them, a draft each to
// tell, after the reason, which every draft is asked for first. They take turns
// with the story's own, so a story that names four addresses is not told as
// four addresses.
func withOnChain(s store.Story, bridges []store.Bridge) []store.Bridge {
	found := s.Found()
	if found == nil {
		return bridges
	}
	lines := linesOf(found.OnChain)
	lines = lines[:min(len(lines), onChainMost)]
	at := 0
	if len(bridges) > 0 && bridges[0].Reason {
		at = 1
	}
	out := slices.Clone(bridges)
	for i, l := range lines {
		out = slices.Insert(out, min(at+2*i, len(out)), l)
	}
	return out
}

// linesOf is each line of text as a bridge.
func linesOf(text string) []store.Bridge {
	var out []store.Bridge
	for line := range strings.Lines(text) {
		out = append(out, store.Bridge{Words: strings.TrimSpace(line)})
	}
	return out
}

// movers is whoText as bridges, one for each who moved the number, so a draft
// is given one to tell, see moverRule.
func movers(s store.Story) []store.Bridge {
	found := s.Found()
	if found == nil {
		return nil
	}
	return linesOf(found.Who)
}

// whoRule is how the drafts of a data story name who moved its number, see
// moverRule, as the user asked on 27 December 2026: a number alone
// means nothing. Why they did it is told only where a source says so.
const whoRule = "Every draft names who was behind the change: the name, or the address cut short exactly as it stands there, with what it did and how much of the change it made. Who made a part of it is told as that, never as what caused or drove the whole. " +
	"What says about says about in the draft too. Why they did it is told only where a source's own words say so"

// NoStoryYet says research on s, a story told from numbers alone, looked for
// who moved its number and found nobody worth naming, and no page says why it
// moved, so no drafts are written by themselves, as the user chose on 27
// December 2026: "the numbers themselves by themselves are meaningless". His
// note is a story of its own where it says something, or asks something the
// sources answer. Write still writes, since he then asks for it.
func NoStoryYet(s store.Story, items map[string]store.Item) bool {
	found := heeded(s)
	if found == nil || found.Nobody == "" || !DataStory(s, items) {
		return false
	}
	if _, ok := found.Why(); ok {
		return false
	}
	// A look of the last run that failed may have missed the reason.
	if n := len(found.Ran); n > 0 && slices.ContainsFunc(found.Ran[n-1].Steps, func(st store.Step) bool { return st.Failed }) {
		return false
	}
	asks := false
	for _, q := range found.Questions {
		if !q.Asked() {
			continue
		}
		if asks = true; answered(found, q) {
			return false
		}
	}
	return asks || strings.TrimSpace(s.Note) == ""
}

// courseRule is what the drafting of a data story whose course is known
// is told beside numbersRule. No reason is made of what only happened at
// the same time: news of the same days was not the reason more often than
// it was, ZKsync's upgrade vote and Starknet's unlock among them.
const courseRule = "Every draft tells how the number moved, right after the change itself: the day or the days that made it, and what moved with it. " +
	"One day's jump is told as one day's jump, never as growth or a trend. " +
	"A draft tells a reason only where a source's own words say it is one: never put news or a number beside the move as if it explained it.\n"
