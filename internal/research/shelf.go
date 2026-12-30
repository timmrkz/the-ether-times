package research

import (
	"slices"
	"sync"
	"time"

	"ethertimes/internal/graph"
	"ethertimes/internal/store"
)

// Briefs is where a Shelf reads the briefs: the store.
type Briefs interface {
	store.BriefReader
	// Briefs is the IDs of every brief, oldest first.
	Briefs() ([]string, error)
}

// Kept is the briefs with the pages kept beside them: the store.
type Kept interface {
	Briefs
	// Pages is the pages research read for a story of brief.
	Pages(brief, story string) []store.ResearchPage
}

// A Shelf keeps the parts of the archive of each brief between runs of
// research, its items, the stories it ran and the facts found for every
// story, so a run reads and indexes only its own brief, issue 400. Each run read every brief from disk
// twice and indexed all of their items again, a cost that grew with
// every brief. A brief written since its parts were made, by Forget
// above all, is read again, and only that one, see store.PerBrief. The
// first run after the app starts reads them all once. Its zero value is
// ready to use, and it is safe for runs at once.
type Shelf struct {
	kept store.PerBrief[shelved]
	// placed is where the number space has the questions known, see linked.
	placed places
}

// shelved is what a Shelf keeps of one brief.
type shelved struct {
	ran     []Earlier
	stories *Part
	items   *Part
	teaches lesson
	facts   *Part
	notes   []Noted
	// known is what of b goes into the graph, made when it is first asked for.
	known func() []graph.Fact
	asked []Answered
}

// shelve makes what a Shelf keeps of b, a brief of st.
func shelve(st Kept, b store.Brief) shelved {
	b = withTitles(st, b)
	ran := StoriesRan(b)
	return shelved{ran: ran, stories: StoriesOf(ran), items: ItemsOf(b), facts: FactsOf(b), notes: NotesOf(b), teaches: lessonOf(b), known: KnownOf(b), asked: AnsweredOf(b)}
}

// For is the earlier stories research of a story of brief reads, see
// EarlierFrom, and the archive it searches, see ArchiveFrom: the same
// as those made from every brief read again, with brief itself read
// again and the others as kept. With them comes what the briefs before it
// teach of where to look, as of now, see Learned.
func (sh *Shelf) For(st Kept, brief string, now time.Time) ([]Earlier, *Archive, *Learned, error) {
	ids, err := st.Briefs()
	if err != nil {
		return nil, nil, nil, err
	}
	at := slices.Index(ids, brief)
	if at < 0 {
		at = len(ids)
	}
	sh.kept.Keep(slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id == brief }))
	own := sync.OnceValues(func() (shelved, error) {
		b, err := st.Brief(brief)
		if err != nil {
			return shelved{}, err
		}
		return shelve(st, b), nil
	})
	// part is the brief id as kept. The run's own brief is read every
	// run, since it is written all the time, and not kept. A brief that
	// cannot be read is left out, as it always was.
	part := func(id string) (shelved, bool) {
		if id != brief {
			k, err := sh.kept.Of(st, id, func(b store.Brief) shelved { return shelve(st, b) })
			return k, err == nil
		}
		k, err := own()
		return k, err == nil
	}
	var earlier []Earlier
	var parts []*Part
	read := 0
	for i := at - 1; i >= 0 && read < EarlierBriefs; i-- {
		k, ok := part(ids[i])
		if !ok || len(k.ran) == 0 {
			continue
		}
		read++
		earlier = append(earlier, k.ran...)
		parts = append(parts, k.stories)
	}
	var facts []*Part
	var notes []Noted
	var known []func() []graph.Fact
	var asked [][]Answered
	for i := len(ids) - 1; i >= 0; i-- {
		if k, ok := part(ids[i]); ok {
			parts = append(parts, k.items)
			facts = append(facts, k.facts)
			notes = append(notes, k.notes...)
			known = append(known, k.known)
			asked = append(asked, k.asked)
		}
	}
	var lessons []lesson
	for i := at - 1; i >= max(0, at-store.ProbationBriefs); i-- {
		if k, ok := part(ids[i]); ok {
			lessons = append(lessons, k.teaches)
		}
	}
	open := lesson{}
	if at < len(ids) {
		if k, ok := part(brief); ok {
			open = k.teaches
		}
	}
	archive := Join(append(parts, facts...)...)
	archive.notes, archive.asked, archive.placed = notes, asked, &sh.placed
	archive.know(known)
	return earlier, archive, learnedOf(lessons, open, now), nil
}
