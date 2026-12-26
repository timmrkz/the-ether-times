package prompts

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"ethertimes/internal/store"
)

// Row is one thing counted for two versions of a prompt.
type Row struct {
	What string
	// Before and After are the two numbers, Before NaN when only one version
	// was run.
	Before, After float64
	// Low and High are how far After may really be from Before: of a
	// thousand draws of as many days and stories from the set, 95 in 100
	// changed by something between them.
	Low, High float64
	// Percent says the numbers are shares.
	Percent bool
	// Good is 1 where more is better and -1 where less is, for a row the
	// verdict looks at, 0 for one that is only told.
	Good int
}

// story is what one version made of one story of the set.
type story struct {
	Story
	// day is the day it stands on, and a draw may hold one day twice.
	day     int
	answers []Answer
}

// measure is one row's number over some stories, NaN when they do not say.
type measure struct {
	what    string
	percent bool
	good    int
	of      func([]story) float64
}

// Compare counts before and after, the answers of two versions to the same
// set, side by side. before nil counts after alone.
//
// The change is drawn a thousand times over: each draw takes as many days from
// the set, some twice and some not at all, and as many stories from each, the
// same ones for both versions, and counts again. A change that is the prompt's
// keeps its side in nearly every draw, and one that hangs on a day or on a
// story or two does not.
func Compare(set Set, before, after []Answer) []Row {
	was, now := told(set, before), told(set, after)
	draws := drawn(set)
	var rows []Row
	for _, m := range measures[set.Prompt] {
		row := Row{What: m.what, Percent: m.percent, Good: m.good, Before: math.NaN(), After: m.of(now), Low: math.NaN(), High: math.NaN()}
		if before != nil {
			row.Before = m.of(was)
			var changes []float64
			for _, d := range draws {
				if c := m.of(d.of(now)) - m.of(d.of(was)); !math.IsNaN(c) {
					changes = append(changes, c)
				}
			}
			if slices.Sort(changes); len(changes) > 0 {
				row.Low, row.High = changes[len(changes)*25/1000], changes[(len(changes)*975-1)/1000]
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// told is the set with the answers to each story.
func told(set Set, answers []Answer) []story {
	out := make([]story, len(set.Stories))
	days := map[string]int{}
	for i, s := range set.Stories {
		if _, ok := days[s.Brief]; !ok {
			days[s.Brief] = len(days)
		}
		out[i].Story, out[i].day = s, days[s.Brief]
		for _, a := range answers {
			if a.Brief == s.Brief && a.ID == s.ID {
				out[i].answers = append(out[i].answers, a)
			}
		}
	}
	return out
}

// draw is one draw of Compare, each story by its place in the set and the day
// it stands on in the draw.
type draw []struct{ place, day int }

// of is the draw of all.
func (d draw) of(all []story) []story {
	out := make([]story, len(d))
	for i, x := range d {
		out[i] = all[x.place]
		out[i].day = x.day
	}
	return out
}

// drawn is the draws of Compare, the same for every run. Of a day a story sent
// is drawn from those sent and one left out from those like it, since every
// draw has to hold both to compare them.
func drawn(set Set) []draw {
	var days []string
	of := map[string][]int{}
	like := map[string][]int{}
	kind := func(s Story) string { return fmt.Sprint(s.Brief, s.Sent, s.Good && !s.Sent) }
	for i, s := range set.Stories {
		if of[s.Brief] == nil {
			days = append(days, s.Brief)
		}
		of[s.Brief] = append(of[s.Brief], i)
		like[kind(s)] = append(like[kind(s)], i)
	}
	r := rand.New(rand.NewPCG(1, 2))
	out := make([]draw, 1000)
	for d := range out {
		for day := range days {
			for _, i := range of[days[r.IntN(len(days))]] {
				from := like[kind(set.Stories[i])]
				out[d] = append(out[d], struct{ place, day int }{from[r.IntN(len(from))], day})
			}
		}
	}
	return out
}

// measures is what is counted for each prompt, the first the one that says
// which version is better.
var measures = map[string][]measure{
	Judge: {
		{"A story you sent stands above one you left out", true, 1, above(every, every)},
		{"The same, for those you took in yourself", true, 1, above(func(s Story) bool { return s.Hand }, every)},
		{"The same, against those proposed that day", true, 1, above(every, func(s Story) bool { return s.Good })},
		{"Proposed now: stories you sent", true, 0, proposed(func(s Story) bool { return s.Sent })},
		{"Proposed now: left out, proposed that day", true, 0, proposed(func(s Story) bool { return !s.Sent && s.Good })},
		{"Proposed now: left out, not proposed that day", true, 0, proposed(func(s Story) bool { return !s.Sent && !s.Good })},
		{"Scores another ask would change", true, 0, unsure},
		{reads, false, 0, letters},
		{"Questions with no answer", true, -1, failed},
	},
	Write: {
		{"How near a draft comes to what you sent", true, 1, tells(near, mean)},
		{"The same, for the best draft of a round", true, 0, tells(near, slices.Max[[]float64])},
		{"What you sent that a draft tells", true, 0, tells(has, mean)},
		{"Drafts with something red", true, -1, red},
		{"Drafts a round", false, 1, drafts},
		{"Words a blurb", false, 0, words},
		{reads, false, 0, letters},
		{"Rounds with no draft", true, -1, failed},
	},
	Plan: {
		{"Questions a later page answered", true, 1, raised(func(q Raised) bool { return q.Found })},
		{"Questions whose answer it had read already", true, -1, raised(func(q Raised) bool { return q.Known })},
		{"Questions a story", false, 0, asks},
		{reads, false, 0, letters},
		{"Plans with no answer", true, -1, failed},
	},
}

// reads is the row of how long a prompt is.
const reads = "Letters it reads for an answer"

func every(Story) bool { return true }

// above is how many of those of its day the user left out one of these they
// sent stands above on Today, by the judge alone, one beside it counted as
// half. A story left out counts for as many as it stands for.
func above(these, those func(Story) bool) func([]story) float64 {
	return func(all []story) float64 {
		var shares []float64
		for _, a := range all {
			if !a.Sent || !these(a.Story) {
				continue
			}
			var sum, n float64
			for _, b := range all {
				if b.Sent || a.day != b.day || !those(b.Story) {
					continue
				}
				for _, x := range a.answers {
					for _, y := range b.answers {
						if x.Time == y.Time && x.Odds != nil && y.Odds != nil {
							sum += b.For * over(x, y)
							n += b.For
						}
					}
				}
			}
			if n > 0 {
				shares = append(shares, sum/n)
			}
		}
		return mean(shares)
	}
}

// over is how likely a stands above b, an even place counted as half, in the
// order of stories.Better: a hack put forward first, then what happened before
// what only talks, then how many people it touches, then the score. News of
// another chain stands under all of it.
func over(a, b Answer) float64 {
	sum := 0.0
	for i, p := range a.Odds {
		for j, q := range b.Odds {
			switch x, y := a.place(i+1), b.place(j+1); slices.Compare(x[:], y[:]) {
			case 1:
				sum += p * q
			case 0:
				sum += p * q / 2
			}
		}
	}
	return sum
}

// place is where the story stands with the score, the most important first. A
// story the judge scored lower was not asked for its event and reach, so in
// the odds that it scored higher it stands last among those.
func (a Answer) place(score int) [5]int {
	ours := int(one(!a.Elsewhere))
	if score < 4 {
		return [5]int{ours, 0, 0, 0, score}
	}
	return [5]int{ours, int(one(a.Hack)), 1 + int(one(a.Event)), a.Reach, score}
}

// proposed is how many of those stories the judge proposes, see
// stories.Proposed.
func proposed(those func(Story) bool) func([]story) float64 {
	return each(func(s Story, a Answer) []float64 {
		if !those(s) || a.Odds == nil {
			return nil
		}
		return []float64{(a.Odds[3] + a.Odds[4]) * one(!a.Elsewhere)}
	})
}

// unsure is how often the judge, asked twice, gives two scores.
var unsure = each(func(_ Story, a Answer) []float64 {
	if a.Odds == nil {
		return nil
	}
	same := 0.0
	for _, p := range a.Odds {
		same += p * p
	}
	return []float64{1 - same}
})

var letters = each(func(_ Story, a Answer) []float64 { return []float64{float64(a.Letters)} })

var failed = each(func(_ Story, a Answer) []float64 { return []float64{one(a.Failed != "")} })

// tells is what how counts of each draft against what the user sent, of
// counting a round's drafts as one. A round with no draft tells nothing.
func tells(how func(sent, draft map[string]bool) float64, of func([]float64) float64) func([]story) float64 {
	return each(func(s Story, a Answer) []float64 {
		if len(a.Drafts) == 0 {
			return []float64{0}
		}
		sent, all := facts(s.Words), []float64(nil)
		for _, d := range a.Drafts {
			all = append(all, how(sent, facts(d.Words)))
		}
		return []float64{of(all)}
	})
}

// has is how much of what was sent the draft tells.
func has(sent, draft map[string]bool) float64 {
	return shared(sent, draft) / float64(max(len(sent), 1))
}

// near is twice what both tell as a share of what each tells, so a draft that
// leaves something out and one that tells too much are both further away.
func near(sent, draft map[string]bool) float64 {
	return 2 * shared(sent, draft) / float64(max(len(sent)+len(draft), 1))
}

func shared(a, b map[string]bool) float64 {
	n := 0.0
	for f := range a {
		n += one(b[f])
	}
	return n
}

var red = each(func(_ Story, a Answer) []float64 {
	var out []float64
	for _, d := range a.Drafts {
		out = append(out, one(d.Red != ""))
	}
	return out
})

var drafts = each(func(_ Story, a Answer) []float64 { return []float64{float64(len(a.Drafts))} })

var words = each(func(_ Story, a Answer) []float64 {
	var out []float64
	for _, d := range a.Drafts {
		out = append(out, float64(len(strings.Fields(d.Blurb))))
	}
	return out
})

// raised is how many of a plan's questions are those.
func raised(those func(Raised) bool) func([]story) float64 {
	return each(func(_ Story, a Answer) []float64 {
		var out []float64
		for _, q := range a.Raised {
			out = append(out, one(those(q)))
		}
		return out
	})
}

var asks = each(func(_ Story, a Answer) []float64 {
	if a.Failed != "" {
		return nil
	}
	return []float64{float64(len(a.Raised))}
})

// each is the mean of what of gives for every answer, a story counted once
// however many it gave.
func each(of func(Story, Answer) []float64) func([]story) float64 {
	return func(all []story) float64 {
		var means []float64
		for _, s := range all {
			var got []float64
			for _, a := range s.answers {
				got = append(got, of(s.Story, a)...)
			}
			if len(got) > 0 {
				means = append(means, mean(got))
			}
		}
		return mean(means)
	}
}

func mean(all []float64) float64 {
	sum := 0.0
	for _, x := range all {
		sum += x
	}
	return sum / float64(len(all))
}

func one(yes bool) float64 {
	if yes {
		return 1
	}
	return 0
}

// facts is what w says, for a count that needs no model: its numbers, its
// names and its longer words, each cut to five letters so launch, launched
// and launches are one. Two texts that say the same in other words share
// fewer of them than they should, so this compares versions and is no mark of
// one draft.
func facts(w store.Words) map[string]bool {
	out := map[string]bool{}
	for _, m := range word.FindAllString(w.Headline+". "+w.Blurb, -1) {
		m = strings.ReplaceAll(strings.Trim(m, ".,'’"), ",", "")
		switch letters := []rune(strings.ToLower(m)); {
		case strings.ContainsFunc(m, unicode.IsDigit):
			out[string(letters)] = true
		case len(letters) >= 5:
			out[string(letters[:5])] = true
		case len(letters) > 1 && strings.ToUpper(m) == m:
			// ETH, DAO: a name however short.
			out[string(letters)] = true
		}
	}
	return out
}

var word = regexp.MustCompile(`[\p{L}\p{N}][\p{L}\p{N}.,'’]*`)

// Table is rows as a terminal shows them and a pull request can hold them. It
// has no word of a story in it.
func Table(rows []Row) string {
	head := []string{"", "Before", "After", "Change", "Could be"}
	if len(rows) > 0 && math.IsNaN(rows[0].Before) {
		head = []string{"", "Now"}
	}
	lines := [][]string{head}
	for _, r := range rows {
		if len(head) == 2 {
			lines = append(lines, []string{r.What, r.number(r.After)})
			continue
		}
		lines = append(lines, []string{r.What, r.number(r.Before), r.number(r.After), change(r.Before, r.After), r.between()})
	}
	return inColumns(lines)
}

// inColumns is lines as a table, the first its head and the first cell of each
// what it is about.
func inColumns(lines [][]string) string {
	wide := make([]int, len(lines[0]))
	for _, l := range lines {
		for i, cell := range l {
			wide[i] = max(wide[i], len([]rune(cell)))
		}
	}
	var b strings.Builder
	for at, l := range lines {
		b.WriteString("|")
		for i, cell := range l {
			room := strings.Repeat(" ", wide[i]-len([]rune(cell)))
			if i == 0 {
				b.WriteString(" " + cell + room + " |")
			} else {
				b.WriteString(" " + room + cell + " |")
			}
		}
		b.WriteString("\n")
		if at == 0 {
			b.WriteString("|")
			for i := range l {
				if i == 0 {
					b.WriteString(" " + strings.Repeat("-", max(wide[i], 3)) + " |")
				} else {
					b.WriteString(" " + strings.Repeat("-", wide[i]-1) + ": |")
				}
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (r Row) number(x float64) string {
	switch {
	case math.IsNaN(x):
		return "none"
	case r.Percent:
		return fmt.Sprintf("%.0f %%", 100*x)
	case x < 100:
		return fmt.Sprintf("%.1f", x)
	}
	return fmt.Sprintf("%.0f", x)
}

// change is after as a share of before, in the words of a comparison.
func change(before, after float64) string {
	by := 100 * (after - before) / before
	switch {
	case math.IsNaN(before) || math.IsNaN(after) || before == 0:
		return ""
	case math.Round(by) < 0:
		return fmt.Sprintf("%.0f %% less", -by)
	}
	return fmt.Sprintf("%.0f %% more", math.Abs(by))
}

func (r Row) between() string {
	if math.IsNaN(r.Low) || math.IsNaN(r.High) || r.Before == 0 {
		return ""
	}
	return fmt.Sprintf("%+.0f to %+.0f %%", 100*r.Low/r.Before, 100*r.High/r.Before)
}

// proven is 1 for a row that got better by more than chance, -1 for one that
// got worse and 0 for any other.
func (r Row) proven() int {
	switch {
	case r.Low > 0:
		return r.Good
	case r.High < 0:
		return -r.Good
	}
	return 0
}

// Verdict says in a sentence or two what the rows prove.
func Verdict(rows []Row, before, after []Answer) string {
	if before == nil {
		return "Only this version was run, so this says how it stands and not whether it is better."
	}
	if reflect.DeepEqual(before, after) {
		return "Both versions ask the same questions word for word and make the same of the answers, so nothing changed."
	}
	var worse []string
	for _, r := range rows[1:] {
		if r.proven() < 0 {
			worse = append(worse, r.What)
		}
	}
	if len(worse) > 0 && rows[0].proven() >= 0 {
		return "Not better: this got worse by more than chance: " + strings.Join(worse, ", ") + "."
	}
	switch rows[0].proven() {
	case 1:
		return "Better: the first row rose by more than chance, and nothing else that counts got worse."
	case -1:
		return "Worse: the first row fell by more than chance."
	}
	// A prompt can only be shorter and as good, which no row can prove.
	if at := slices.IndexFunc(rows, func(r Row) bool { return r.What == reads }); at >= 0 && rows[at].High < 0 && rows[0].Before > 0 {
		return fmt.Sprintf("Shorter, and neither better nor worse by more than chance: it reads %.0f %% less, and the first row could really be up to %.0f %% worse.",
			100*(1-rows[at].After/rows[at].Before), max(0, -100*rows[0].Low/rows[0].Before))
	}
	return "Not proven: the first row could have moved this much by chance. A small change needs more stories to show, see -stories."
}
