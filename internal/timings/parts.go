package timings

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"ethertimes/engine/trace"
)

// Spent is what a stretch of a run's time went into, in the words of a person who
// uses the app and not of a step of it: reading pages, writing the drafts.
type Spent struct {
	Name string `json:"name"`
	MS   int64  `json:"ms"`
}

// The parts a run's time is split into. What is none of them is everythingElse.
const (
	readingSources = "reading the sources"
	groupingPosts  = "grouping the posts"
	judgingStories = "judging the stories"
	readingPages   = "reading pages"
	sortingFacts   = "sorting the facts"
	seekingAnswers = "looking for answers"
	seekingReason  = "looking for the reason"
	planning       = "planning the next pages"
	searchingWeb   = "searching the web"
	writingDrafts  = "writing the drafts"
	wordingCard    = "wording the card"
	checkingFacts  = "checking the facts"
	followingNews  = "following news to its start"
	askingSites    = "looking at new sites"
	loadingModel   = "loading the language model"
	waitingTurn    = "waiting for the language model"
	everythingElse = "everything else"
)

// partOf is the part of each step, and of each ask of the language model that
// is about something else than the step it is in. What is not named here is of the
// part of the step it is in, so a new ask mostly needs no word here.
var partOf = map[string]string{
	readSources: readingSources, grouping: groupingPosts, judging: judgingStories,

	notePage: readingPages, "read a page": readingPages, "read the numbers": readingPages, "look for the place that would know": readingPages,

	"why the story happened": seekingReason, "find the reason": seekingReason, "ask the tools why": seekingReason,

	"the questions of the note": seekingAnswers, "the questions the facts answer": seekingAnswers, "the short answers of the research": seekingAnswers, "what the archive answers": seekingAnswers,
	"hold a question against sentences": seekingAnswers, "ask the tools": seekingAnswers,

	"the plan of the next pages": planning, "the gap to search for": planning,
	"search for an open question": searchingWeb, "search the web": searchingWeb,

	"the sorting of the facts": sortingFacts, "whose work the news is": sortingFacts, "the day the news of a story happened": sortingFacts,
	"pick the pages to write from": sortingFacts, "find what the story goes on from": sortingFacts, "find what came before": sortingFacts,

	"write the drafts": writingDrafts, "the polish of a card": wordingCard,
	"check the facts": checkingFacts, "the fact check": checkingFacts, "the numbers of the fact check": checkingFacts, "the owners of the fact check": checkingFacts, "the mending of the fact check": checkingFacts,

	"follow the trails": followingNews, "search where stories started": followingNews,
	"ask the sites": askingSites, "read what was found": askingSites,

	loading: loadingModel, waitForLoad: loadingModel, waitForSlot: waitingTurn,
}

// timed is a stretch of a run in which step ran, of part. An ask is one of the
// language model, held one in which the step it is in could not go on, and deep
// how many steps it is in, so the innermost of those that run says what the run
// does.
type timed struct {
	span
	step, in, part string
	ask, held      bool
	deep           int
}

// partsOf splits the time of a run of ms into parts, the longest first and what
// is none last. Every moment is counted once: where asks ran beside each other each
// has its share of it, and it was waited for the language model only where no ask
// went on. What the run stood in line behind others is no time of it.
func partsOf(ms int64, steps []line) []Spent {
	in := make(map[string]*line, len(steps))
	for i := range steps {
		in[steps[i].Span] = &steps[i]
	}
	all := make([]timed, 0, len(steps))
	var inLine []span
	edges := make([]int64, 0, 2*len(steps))
	for i := range steps {
		s := &steps[i]
		// A step with no part of its own says no more than the one it is in.
		if s.MS <= 0 || s.Name != asking && s.Name != waitInLine && partOf[s.Name] == "" {
			continue
		}
		t := timed{span: spanOf(*s), step: s.Span, in: s.In, ask: s.Name == asking}
		if s.Name == waitInLine {
			inLine = append(inLine, t.span)
		} else {
			t.part, t.deep = partIn(s, in)
			t.held = t.part == waitingTurn || t.part == loadingModel
			all = append(all, t)
		}
		edges = append(edges, t.from, t.to)
	}
	slices.Sort(edges)
	edges = slices.Compact(edges)
	slices.SortFunc(all, func(a, b timed) int { return cmp.Compare(a.from, b.from) })
	slices.SortFunc(inLine, func(a, b span) int { return cmp.Compare(a.from, b.from) })
	took := map[string]float64{}
	var on []timed
	for i, next := 0, 0; i+1 < len(edges); i++ {
		at, to := edges[i], edges[i+1]
		for ; next < len(all) && all[next].from <= at; next++ {
			on = append(on, all[next])
		}
		on = slices.DeleteFunc(on, func(t timed) bool { return t.to <= at })
		if slices.ContainsFunc(inLine, func(s span) bool { return s.from <= at && s.to >= to }) {
			continue
		}
		does := doing(on)
		for _, part := range does {
			took[part] += float64(to-at) / float64(len(does))
		}
	}
	// An ask nobody has a part for.
	delete(took, "")
	out := make([]Spent, 0, len(took)+1)
	left := ms
	for _, part := range slices.Sorted(maps.Keys(took)) {
		if n := int64(took[part] + 0.5); n > 0 {
			out = append(out, Spent{part, n})
			left -= n
		}
	}
	slices.SortStableFunc(out, func(a, b Spent) int { return cmp.Compare(b.MS, a.MS) })
	if left > 0 {
		out = append(out, Spent{everythingElse, left})
	}
	return out
}

// partIn is the part of s, by its own name or that of the nearest step it is in,
// "" for none, and in how many steps it is.
func partIn(s *line, in map[string]*line) (string, int) {
	part, deep := partOf[s.Name], 0
	if s.Name == asking {
		part = partOf[s.Ask]
	}
	for up, ok := in[s.In]; ok && deep < len(in); up, ok = in[up.In] {
		deep++
		if part == "" {
			part = partOf[up.Name]
		}
	}
	return part, deep
}

// doing is what the run did while on ran: the parts of the asks that went on,
// else what they waited for, else the innermost step.
func doing(on []timed) []string {
	var asks []string
	held, inner := -1, -1
	for i, t := range on {
		switch {
		case t.held:
			held = i
		case t.ask:
			if !slices.ContainsFunc(on, func(h timed) bool { return h.held && h.in == t.step }) {
				asks = append(asks, t.part)
			}
		case inner < 0 || t.deep > on[inner].deep:
			inner = i
		}
	}
	switch {
	case len(asks) > 0:
		return asks
	case held >= 0:
		return []string{on[held].part}
	case inner >= 0:
		return []string{on[inner].part}
	}
	return nil
}

// Kind is all the runs of one kind, a Research or a Collect, in the days the page
// looks at.
type Kind struct {
	// Key is the name of its runs, or batch for the batch of Find
	// after a Collect, which does a part of what a press does.
	Key string `json:"key"`
	// Usual is the time in the middle of all of them but the last that were done
	// to their end, over every line there is, 0 until there are enough to say. Parts
	// are the same of what it went into. Research of a story researched before is
	// in neither, see Run.Before.
	Usual int64   `json:"usual"`
	Parts []Spent `json:"parts"`
}

// batch is the key of the batch of Find after a Collect.
const batch = "batch"

// Cause is one part of why a run took longer than usual.
type Cause struct {
	Part  string `json:"part"`
	MS    int64  `json:"ms"`
	Usual int64  `json:"usual"`
	// Of is how many there were of what the part works on, the stories judged or
	// the pages read, where that is why, and UsualOf how many there usually are.
	Of      int `json:"of"`
	UsualOf int `json:"usual_of"`
}

const (
	// slowerFrom is how much longer than usual a run took to have a cause named,
	// causePart how much of that a part has to be, one part in causePart, and
	// causes how many of them are named.
	slowerFrom = 1.25
	causePart  = 6
	causes     = 2
	// moreOf is how many times as many as usual there have to be to be why.
	moreOf = 1.25
)

// kinds works out the kinds, and what each run has against its own, and each
// day of a kind whose card has a day a point.
func (r *Reading) kinds() []Kind {
	of := map[string][]*Run{}
	for i := range r.runs {
		of[r.runs[i].Kind] = append(of[r.runs[i].Kind], &r.runs[i])
	}
	out := make([]Kind, 0, len(of))
	for _, key := range slices.Sorted(maps.Keys(of)) {
		k, shown := Kind{Key: key, Parts: []Spent{}}, false
		runs := of[key]
		slices.SortStableFunc(runs, func(a, b *Run) int { return cmp.Compare(a.Began, b.Began) })
		var done, first []*Run
		var times, usual []Point
		for i, run := range runs {
			shown = shown || !run.at.Before(r.from)
			switch run.End {
			case trace.Failed:
				run.Stuck = true
			case trace.Done:
				// What failed before it has gone through.
				for _, b := range slices.Backward(runs[:i]) {
					if b.End == trace.Done {
						break
					}
					b.Stuck = false
				}
				done = append(done, run)
				times = append(times, Point{Value: float64(run.Took)})
				if !run.Before {
					first = append(first, run)
					usual = append(usual, times[len(times)-1])
				}
			}
		}
		if !shown {
			continue
		}
		m := Measure{Unit: Millis}
		m.judge(times)
		k.Usual = int64(m.judge(usual))
		if k.Usual > 0 {
			before := first[:len(first)-1]
			k.Parts = usualParts(before)
			for i, run := range done {
				run.Far = times[i].Far
				run.Why = whySlow(k, before, run)
			}
			r.whyDays(k, before, first)
		}
		out = append(out, k)
	}
	return out
}

// whyDays keeps why the days of k were slow, each told by a run of it as they all
// were together: the time, the parts and the counts in the middle.
func (r *Reading) whyDays(k Kind, before, first []*Run) {
	days := map[string][]*Run{}
	for _, run := range first {
		day := run.at.Format(time.DateOnly)
		days[day] = append(days[day], run)
	}
	for day, runs := range days {
		mid := func(of func(*Run) int64) int64 {
			all := make([]int64, len(runs))
			for i, run := range runs {
				all[i] = of(run)
			}
			slices.Sort(all)
			return middle(all)
		}
		one := Run{Took: mid(func(r *Run) int64 { return r.Took }), Parts: usualParts(runs), Pages: int(mid(func(r *Run) int64 { return int64(r.Pages) }))}
		if why := whySlow(k, before, &one); len(why) > 0 {
			r.why[k.Key+day] = why
		}
	}
}

// usualParts is how long the runs spent on each part, the one in the middle, the
// longest first and what is none last. One that most runs have none of is left out.
func usualParts(runs []*Run) []Spent {
	took := map[string][]int64{}
	for _, run := range runs {
		for _, p := range run.Parts {
			took[p.Name] = append(took[p.Name], p.MS)
		}
	}
	out := []Spent{}
	for name, ms := range took {
		ms = append(ms, make([]int64, len(runs)-len(ms))...)
		slices.Sort(ms)
		if usual := middle(ms); usual > 0 {
			out = append(out, Spent{name, usual})
		}
	}
	last := func(p Spent) int {
		if p.Name == everythingElse {
			return 1
		}
		return 0
	}
	slices.SortFunc(out, func(a, b Spent) int {
		return cmp.Or(cmp.Compare(last(a), last(b)), cmp.Compare(b.MS, a.MS), cmp.Compare(a.Name, b.Name))
	})
	return out
}

// whySlow is why run took longer than the runs of k usually do, what cost the most
// first.
func whySlow(k Kind, runs []*Run, run *Run) []Cause {
	more := run.Took - k.Usual
	if more < farMillis || float64(run.Took) < slowerFrom*float64(k.Usual) {
		return []Cause{}
	}
	out := []Cause{}
	for _, p := range run.Parts {
		c := Cause{Part: p.Name, MS: p.MS}
		if i := slices.IndexFunc(k.Parts, func(u Spent) bool { return u.Name == p.Name }); i >= 0 {
			c.Usual = k.Parts[i].MS
		}
		if p.Name == everythingElse || (c.MS-c.Usual)*causePart < more {
			continue
		}
		if n := run.worked(p.Name); n > 0 {
			usually := make([]int, 0, len(runs))
			for _, u := range runs {
				usually = append(usually, u.worked(p.Name))
			}
			slices.Sort(usually)
			// As many more as it took longer, or nearly, is what it was. With no
			// more of them than usual each took longer.
			if u := middle(usually); u > 0 && float64(n) >= moreOf*float64(u) && c.MS*int64(u) <= c.Usual*int64(n)*5/4 {
				c.Of, c.UsualOf = n, u
			}
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b Cause) int { return cmp.Compare(b.MS-b.Usual, a.MS-a.Usual) })
	return out[:min(len(out), causes)]
}

// worked is how many the run worked on in part, 0 for a part that counts none.
func (r *Run) worked(part string) int {
	switch part {
	case readingSources:
		return r.Sources
	case judgingStories:
		return r.Judged
	case readingPages:
		return r.Pages
	}
	return 0
}
