package prompts

import (
	"fmt"
	"math"
	"math/rand/v2"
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
	// Low and High are how far the change may really be, as a share of
	// Before: of a thousand draws of as many stories from the set, 95 in 100
	// changed by something between them.
	Low, High float64
	// Percent says the numbers are shares.
	Percent bool
}

// story is what one version made of one story of the set.
type story struct {
	Story
	answers []Answer
}

// measure is one row's number over some stories, NaN when they do not say.
type measure struct {
	what    string
	percent bool
	of      func([]story) float64
}

// Compare counts before and after, the answers of two versions to the same
// set, side by side. before nil counts after alone.
//
// The change is drawn a thousand times over: each draw takes as many stories
// from the set, some twice and some not at all, the same ones for both
// versions, and counts again. A change that is the prompt's keeps its side in
// nearly every draw, and one that hangs on a story or two does not.
func Compare(set Set, before, after []Answer) []Row {
	was, now := told(set, before), told(set, after)
	draws := drawn(set)
	var rows []Row
	for _, m := range measures[set.Prompt] {
		row := Row{What: m.what, Percent: m.percent, Before: math.NaN(), After: m.of(now), Low: math.NaN(), High: math.NaN()}
		if before != nil {
			row.Before = m.of(was)
			var changes []float64
			for _, places := range draws {
				b, a := m.of(at(was, places)), m.of(at(now, places))
				if c := (a - b) / b; !math.IsNaN(c) && !math.IsInf(c, 0) {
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
	for i, s := range set.Stories {
		out[i].Story = s
		for _, a := range answers {
			if a.Brief == s.Brief && a.ID == s.ID {
				out[i].answers = append(out[i].answers, a)
			}
		}
	}
	return out
}

func at(all []story, places []int) []story {
	out := make([]story, len(places))
	for i, p := range places {
		out[i] = all[p]
	}
	return out
}

// drawn is the draws of Compare, the same for every run. A story is drawn from
// those like it, sent or left out, on its day, since every draw has to hold
// both to compare them.
func drawn(set Set) [][]int {
	like := map[string][]int{}
	kind := func(s Story) string { return fmt.Sprint(s.Brief, s.Sent) }
	for i, s := range set.Stories {
		like[kind(s)] = append(like[kind(s)], i)
	}
	r := rand.New(rand.NewPCG(1, 2))
	out := make([][]int, 1000)
	for d := range out {
		for _, s := range set.Stories {
			from := like[kind(s)]
			if set.Prompt == Write {
				out[d] = append(out[d], r.IntN(len(set.Stories)))
				continue
			}
			out[d] = append(out[d], from[r.IntN(len(from))])
		}
	}
	return out
}

// measures is what is counted for each prompt, the first the one that says
// which version is better.
var measures = map[string][]measure{
	Judge: {
		{"A story you sent above one you left out", true, above},
		{"Scored 4 or 5: stories you sent", true, high(func(s Story) bool { return s.Sent })},
		{"Scored 4 or 5: left out, scored so that day", true, high(func(s Story) bool { return !s.Sent && s.Good })},
		{"Scored 4 or 5: left out, scored lower that day", true, high(func(s Story) bool { return !s.Sent && !s.Good })},
		{"Scores another ask would change", true, unsure},
		{"Letters it reads for a story", false, letters},
		{"Questions with no answer", true, failed},
	},
	Write: {
		{"What you sent that a draft tells", true, tells(mean)},
		{"The same, in the best draft of a round", true, tells(slices.Max[[]float64])},
		{"Drafts with something red", true, red},
		{"Drafts a round", false, drafts},
		{"Words a blurb", false, words},
		{"Letters it reads for a round", false, letters},
		{"Rounds with no draft", true, failed},
	},
}

// above is how often a story the user sent scores over one of its day they
// left out, two alike counted as half.
func above(all []story) float64 {
	var sum, n float64
	for _, a := range all {
		for _, b := range all {
			if !a.Sent || b.Sent || a.Brief != b.Brief {
				continue
			}
			for _, x := range a.answers {
				for _, y := range b.answers {
					if x.Time != y.Time || x.Odds == nil || y.Odds == nil {
						continue
					}
					n++
					for i, p := range x.Odds {
						for j, q := range y.Odds {
							switch {
							case i > j:
								sum += p * q
							case i == j:
								sum += p * q / 2
							}
						}
					}
				}
			}
		}
	}
	return sum / n
}

// high is how many of those stories are scored 4 or 5.
func high(those func(Story) bool) func([]story) float64 {
	return each(func(s Story, a Answer) []float64 {
		if !those(s) || a.Odds == nil {
			return nil
		}
		return []float64{a.Odds[3] + a.Odds[4]}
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

// tells is how much of what the user sent a draft tells, of counting a
// round's drafts as one. A round with no draft tells nothing.
func tells(of func([]float64) float64) func([]story) float64 {
	return each(func(s Story, a Answer) []float64 {
		sent, all := facts(s.Words), []float64{0}
		for i, d := range a.Drafts {
			if i == 0 {
				all = nil
			}
			has, n := facts(d.Words), 0.0
			for f := range sent {
				n += one(has[f])
			}
			all = append(all, n/float64(max(len(sent), 1)))
		}
		return []float64{of(all)}
	})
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
		lines = append(lines, []string{r.What, r.number(r.Before), r.number(r.After), change(r.Before, r.After), between(r.Low, r.High)})
	}
	wide := make([]int, len(head))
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

func between(low, high float64) string {
	if math.IsNaN(low) || math.IsNaN(high) {
		return ""
	}
	return fmt.Sprintf("%+.0f to %+.0f %%", 100*low, 100*high)
}

// Verdict says what the first row proves, in one sentence.
func Verdict(rows []Row, before, after []Answer) string {
	if before == nil {
		return "Only this version was run, so this says how it stands and not whether it is better."
	}
	same := 0
	asked := map[string]string{}
	for _, a := range before {
		asked[fmt.Sprint(a.Brief, a.ID, a.Time)] = a.Asked
	}
	for _, a := range after {
		same += int(one(a.Asked != "" && asked[fmt.Sprint(a.Brief, a.ID, a.Time)] == a.Asked))
	}
	if first := rows[0]; same < len(after) {
		switch {
		case first.Low > 0:
			return "Better: the first row rose, and by more than these stories could do by chance."
		case first.High < 0:
			return "Worse: the first row fell, and by more than these stories could do by chance."
		}
		return "Not proven: the first row could have moved this much by chance. A small change needs more stories to show, see -stories."
	}
	return "Both versions ask the same questions word for word, so nothing changed."
}
