package stories

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// Whether a story can wait a day, as Tim asked on 16 December 2026:
// news that happened that day breaks that day, and a plan, a goal, a
// proposal, research or an opinion reads the same tomorrow, so it can
// fill the queue. Two checks decide it, both with no language model,
// see the decision record 2026-12-16-stories-that-can-wait.md: the
// story's headline, embedded with canWaitTask, lies nearer the examples
// that can wait than those of the day, by more than waitMargin, and the
// words of its items, wordsLean, do not lean toward the day by
// waitWords or more. On 235 stories of Tim's briefs, labelled by
// Claude and with these limits chosen on them, the two together marked
// 70, of which 69 could wait. Both checks of meaning in this package
// share poles.go.

// waitScore is the judge's score from which a story is looked at: one
// scored lower is no story Tim would queue.
const waitScore = 3

// canWaitTask is what the embedding model is asked of a headline and
// of the examples.
const canWaitTask = "Instruct: Decide whether this news reports something that happened today, or a plan, goal, analysis or opinion that can wait\nQuery:"

// waitMargin is how much nearer the examples that can wait than those
// of the day a headline's point must be, in cosine. waitWords is the
// lean of the words toward the day from which a story does not wait.
const (
	waitMargin = 0.02
	waitWords  = 2
)

// todayExamples and laterExamples are the two kinds, written by hand so
// they name no story of Tim's. A headline is compared with the centre of
// each kind's points.
var (
	todayExamples = []string{
		"Protocol drained of $12 million in an exploit hours ago, attacker funds moving through Tornado Cash",
		"Mainnet upgrade activated today at epoch 412,000, all clients in sync",
		"Exchange halts withdrawals after hot wallet breach, investigation under way",
		"Version 2.4.0 released today with a fix for a critical consensus bug, node operators urged to update now",
		"Governance vote passed: the DAO approved the fee switch, which takes effect immediately",
		"Core developers agreed on today's call to delay the upgrade by two weeks",
		"Network outage: block production stopped for three hours this morning and has now resumed",
		"The new lending market is now live on mainnet, deposits open",
		"Security researcher discloses a wallet vulnerability with working exploit code, patch shipped today",
		"SEC sues token issuer, charges filed in federal court on Monday",
		"Testnet devnet launched this morning with the new signature scheme",
		"Stablecoin depegs to 0.92 as liquidations cascade across lending markets",
	}
	laterExamples = []string{
		"The foundation plans to ship post-quantum signatures by the third quarter of 2027",
		"A proposal to change the fee market is open for comments until next month",
		"Why rollups need shared sequencing: an analysis of the trade-offs",
		"Draft EIP: a new precompile for hash-based signatures, motivation and specification",
		"The company targets a mainnet launch next year after a two-year roadmap",
		"Research post: benchmarks of three proof systems and notes on their security",
		"Opinion: the industry should adopt account abstraction before regulators force it",
		"Tokenized treasuries have grown fivefold in 2026, a look at the trend",
		"An explainer on how restaking works and the risks it carries",
		"The team is hiring and gathering contributors for a ceremony that starts in January",
		"Interview: the founder argues institutions will move onchain within five years",
		"Weekly newsletter: a roundup of papers, articles and resources from the past week",
	}
	// waitExamples are what a headline's point is held against, see
	// poles.go: it leans toward later when it can wait.
	waitExamples = examples{task: canWaitTask, yes: laterExamples, no: todayExamples}
)

// todayWords and laterWords are the words that tell news of the day and
// news that can wait apart, each counted once for every time it is said.
var (
	todayWords = patterns(`\btoday\b`, `\btonight\b`, `\bthis morning\b`, `\bjust (?:launched|released|shipped|went)`,
		`\bis (?:now )?live\b`, `\bgoes live\b`, `\bwent live\b`, `\bnow live\b`, `\blive on\b`, `\bnow available\b`,
		`\blaunch(?:es|ed)\b`, `\breleas(?:es|ed)\b`, `\bship(?:s|ped)\b`, `\bdropped\b`,
		`\bexploit(?:s|ed)?\b`, `\bhack(?:s|ed)?\b`, `\bdrain(?:s|ed)\b`, `\bbreach(?:ed|es)?\b`, `\bstolen\b`,
		`\bcompromised?\b`, `\boutage\b`, `\boffline\b`, `\bhalt(?:s|ed)\b`, `\bpaused?\b`, `\bsuspend(?:s|ed)\b`,
		`\bfreez(?:es|ing)\b`, `\bfroze\b`, `\bshut(?:s)? down\b`, `\bcollaps(?:es|ed)\b`, `\bliquidat(?:ed|ion)\b`,
		`\bapprov(?:es|ed)\b`, `\bpass(?:es|ed)\b`, `\bagreed\b`, `\bconfirm(?:s|ed)\b`, `\bannounc(?:es|ed)\b`,
		`\bdisclos(?:es|ed)\b`, `\bpatch(?:es|ed)\b`, `\bcve-\d`, `\bvulnerabilit(?:y|ies)\b`, `\bwarns?\b`,
		`\bfine[sd]\b`, `\bsues?\b`, `\bcharged\b`, `\barrested\b`, `\bcompletes?\b`, `\bcompleted\b`, `\bopens\b`,
		`\bstarts?\b`, `\bbegins?\b`, `\bv?\d+\.\d+\.\d+\b`)
	laterWords = patterns(`\bwill\b`, `\bplans? to\b`, `\baims? to\b`, `\btarget(?:s|ed|ing)?\b`, `\broadmap\b`,
		`\bpropos(?:al|als|es|ed)\b`, `\bdraft\b`, `\brfc\b`, `\beip-\d+`, `\berc-\d+`, `\bshould\b`, `\bcould\b`,
		`\bmight\b`, `\bargues?\b`, `\bwhy\b`, `\bhow\b`, `\banalysis\b`, `\bopinion\b`, `\bresearch\b`, `\bpaper\b`,
		`\bbenchmarks?\b`, `\bcomparison\b`, `\bnotes? on\b`, `\bdeadline\b`, `\bin a week\b`, `\bin \d+ days\b`,
		`\bnext year\b`, `\bnext week\b`, `\bupcoming\b`, `\bfuture\b`, `\blong[- ]term\b`,
		`\brecord\b`, `\bmilestone\b`, `\bgrant\b`, `\bdiscussion\b`, `\bthread\b`, `\bmotivation\b`, `\btl;?dr\b`)
)

func patterns(rx ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(rx))
	for i, r := range rx {
		out[i] = regexp.MustCompile(r)
	}
	return out
}

// monthName is a month by its name or its short form and nothing longer,
// so 10 markets and 30 decentralized exchanges are no dates.
const monthName = `(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`

// A day and month, 14 December or Dec. 14, with or without the year,
// and a quarter, a half or a part of a year, Q1 2027 or by 2028.
var (
	dayMonth = regexp.MustCompile(`\b(?:(\d{1,2})\s+` + monthName + `\.?,?\s*(20\d\d)?|` + monthName + `\.?\s+(\d{1,2})(?:st|nd|rd|th)?,?\s*(20\d\d)?)\b`)
	partYear = regexp.MustCompile(`\b(?:q[1-4]|h[12]|early|mid|late|end of|by|in)\s+(20\d\d)\b`)
	inYear   = regexp.MustCompile(`\bin (20\d\d)\b`)
	months   = "janfebmaraprmayjunjulaugsepoctnovdec"
)

// dateIn is the day, the month and the year of a match of dayMonth, the
// year "" where none is named.
func dateIn(m []string) (day string, month time.Month, year string) {
	day, mon, year := m[1], m[2], m[3]
	if mon == "" {
		day, mon, year = m[5], m[4], m[6]
	}
	return day, time.Month(strings.Index(months, mon[:3])/3 + 1), year
}

// waitText is what wordsLean reads of a story: its headline, and each
// item's title and the start of its text, where what happened is said.
func waitText(s store.Story, items map[string]store.Item) string {
	parts := []string{s.Headline}
	for _, id := range s.Told() {
		it := items[id]
		parts = append(parts, it.Title, runes.Prefix(it.OneLine(), 600))
	}
	return strings.ToLower(strings.Join(parts, "\n"))
}

// wordsLean is how far the words of s lean toward news of the day,
// below zero toward news that can wait. A word of either kind counts
// once for each time it is said, twice more in the headline, a date
// within two days of the day counts twice for the day and one further
// ahead twice for later. A release or a security advisory leans toward the day, a change on
// GitHub or a forum topic toward later. day is the brief's window's end.
func wordsLean(s store.Story, items map[string]store.Item, day time.Time) int {
	text := waitText(s, items)
	head := strings.ToLower(s.Headline)
	lean := 0
	for _, r := range todayWords {
		lean += len(r.FindAllStringIndex(text, -1))
		if r.MatchString(head) {
			lean += 2
		}
	}
	for _, r := range laterWords {
		lean -= len(r.FindAllStringIndex(text, -1))
		if r.MatchString(head) {
			lean -= 2
		}
	}
	lean -= thisYear(text, day)
	if thisYear(head, day) > 0 {
		lean -= 2
	}
	same, ahead := dates(text, day)
	lean += 2*same - 2*ahead
	kinds := map[string]bool{}
	for _, id := range s.Told() {
		kinds[items[id].Kind] = true
	}
	if kinds["release"] || kinds["advisory"] {
		lean += 3
	}
	if kinds["merged"] || kinds["issue"] || kinds["topic"] {
		lean -= 3
	}
	return lean
}

// dates counts the dates text names within two days of day, and those
// further ahead. A date with no year is the nearest one to day, so on 28
// December 14 January is ahead, and on 1 January 31 December was yesterday.
func dates(text string, day time.Time) (same, ahead int) {
	today := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	for _, m := range dayMonth.FindAllStringSubmatch(text, -1) {
		dd, month, yr := dateIn(m)
		years := []int{atoi(yr)}
		if yr == "" {
			years = []int{day.Year(), day.Year() - 1, day.Year() + 1}
		}
		diff, found := 0, false
		for _, year := range years {
			at := time.Date(year, month, atoi(dd), 0, 0, 0, 0, time.UTC)
			// The 31st of a month without one, or 29 February, is no
			// date of that year.
			if at.Month() != month || at.Day() != atoi(dd) {
				continue
			}
			if off := int(at.Sub(today) / (24 * time.Hour)); !found || max(off, -off) < max(diff, -diff) {
				diff, found = off, true
			}
		}
		switch {
		case !found:
		case diff > 2:
			ahead++
		case diff >= -2:
			same++
		}
	}
	for _, m := range partYear.FindAllStringSubmatch(text, -1) {
		if atoi(m[1]) > day.Year() {
			ahead++
		}
	}
	return same, ahead
}

// thisYear counts how often text says "in" and the year of day: a look
// over the year, or ahead within it, leans toward later like a word of
// later. The year is the day's, so the rule reads the same in every year.
func thisYear(text string, day time.Time) int {
	n := 0
	for _, m := range inYear.FindAllStringSubmatch(text, -1) {
		if atoi(m[1]) == day.Year() {
			n++
		}
	}
	return n
}

// atoi reads the digits the patterns above matched, 0 for none.
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// waits finds, for every story of the brief id that has none of its
// judgement yet, whether it could wait a day, and keeps it on the
// story, Story.Wait. It looks only at stories scored waitScore or more
// that Tim has not touched, and never at a story of his own or of a
// dashboard's numbers. It moves nothing itself: after the Collect the
// app queues the best story marked, see WaitsToQueue. With no
// embedding model it marks nothing, since both checks must agree.
func (e *Editor) waits(ctx context.Context, id string, r *Result) error {
	if e.Embed == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		return err
	}
	items := make(map[string]store.Item, len(b.Items))
	for _, it := range b.Items {
		items[it.ID] = it
	}
	var todo []store.Story
	for _, s := range b.Stories {
		if looksAt(&b, s, items) {
			todo = append(todo, s)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	texts := waitExamples.texts()
	for _, s := range todo {
		texts = append(texts, Meant(canWaitTask, s.Headline))
	}
	points, err := e.Embed(ctx, texts)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		r.NoWaits = err.Error()
		return nil
	case len(points) != len(texts):
		r.NoWaits = fmt.Sprintf("the embedding model gave %d points for %d texts", len(points), len(texts))
		return nil
	}
	m := len(laterExamples) + len(todayExamples)
	p := waitExamples.poles(points[:m])
	found := make(map[string]store.Wait, len(todo))
	for i, s := range todo {
		w := store.Wait{Of: s.Judged, Meaning: p.lean(points[m+i]), Words: wordsLean(s, items, b.Window.To)}
		w.Would = w.Meaning > waitMargin && w.Words < waitWords
		found[s.ID] = w
	}
	return e.update(ctx, id, func(b *store.Brief) error {
		for i := range b.Stories {
			s := &b.Stories[i]
			w, ok := found[s.ID]
			// A story judged again or touched meanwhile is looked at
			// again by the next run, or not at all.
			if !ok || s.Judged != w.Of || b.Touched(s.ID) {
				continue
			}
			s.Wait = &w
			r.Looked++
			if w.Would {
				r.Waits++
			}
		}
		return nil
	})
}

// looksAt says whether waits looks at s of b: a story judged waitScore
// or more, about Ethereum, untouched, not Tim's own and of no
// dashboard's numbers, with no Wait of its judgement yet.
func looksAt(b *store.Brief, s store.Story, items map[string]store.Item) bool {
	if s.Own() || s.Judged == "" || s.Score < waitScore || s.Elsewhere || b.Touched(s.ID) {
		return false
	}
	if s.Wait != nil && s.Wait.Of == s.Judged {
		return false
	}
	return !slices.ContainsFunc(s.Told(), func(id string) bool { return items[id].Kind == "finding" })
}

// WaitsToQueue is the stories of b that can wait that the app queues by
// itself after a Collect, the best first, as Tim chose on 16 December
// 2026: the queue fills with news that need not run on a given day. Of
// the stories nobody acted on in b whose mark, Story.Wait, says of their
// latest judgement that they could wait, with no item in acted, the
// items of stories Tim or the app acted on before, they are those the
// judge scored highest, and of two scored the same the one whose
// headline leans further toward later first. They are as many as fill
// Queued up to queuedMost of the stories that can wait the app queued,
// byApp, the hacks it queued not counted, see ToTakeIn. A data story is never one, see NumbersToQueue, nor one whose
// news is past, store.Brief.Aged, nor one whose items hold no words, see
// Wordless. The queueing itself is
// review.AutoQueue.
func WaitsToQueue(b *store.Brief, acted, byApp map[string]bool) []string {
	items := Items(b)
	queued := 0
	for _, s := range b.Stories {
		if s.State == store.StateQueued && byApp[s.ID] && !DataStory(s, items) && !forward(s, items) {
			queued++
		}
	}
	if queued >= queuedMost {
		return nil
	}
	old := b.Aged()
	var can []*store.Story
	for i := range b.Stories {
		s := &b.Stories[i]
		if !CanWait(*s) || s.Score < waitScore || !untouched(b, s, acted) || DataStory(*s, items) || old[s.ID] || Wordless(*s, items) {
			continue
		}
		can = append(can, s)
	}
	slices.SortFunc(can, func(a, b *store.Story) int {
		switch {
		case a.Score != b.Score:
			return b.Score - a.Score
		case a.Wait.Meaning != b.Wait.Meaning:
			return cmp.Compare(b.Wait.Meaning, a.Wait.Meaning)
		}
		return strings.Compare(a.ID, b.ID)
	})
	out := make([]string, 0, min(len(can), queuedMost-queued))
	for _, s := range can[:min(len(can), queuedMost-queued)] {
		out = append(out, s.ID)
	}
	return out
}
