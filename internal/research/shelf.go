package research

import (
	"slices"
	"sync"

	"ethertimes/internal/store"
)

// Briefs is where a Shelf reads the briefs: the store.
type Briefs interface {
	// Briefs is the IDs of every brief, oldest first.
	Briefs() ([]string, error)
	Brief(id string) (store.Brief, error)
	// Writes is how often the brief was written since the app started.
	Writes(id string) uint64
}

// A Shelf keeps the parts of the archive of each brief between runs of
// research, its items and the stories it ran, so a run reads and indexes
// only its own brief, issue 400. Each run read every brief from disk
// twice and indexed all of their items again, a cost that grew with
// every brief. A brief written since its parts were made, by Forget
// above all, is read again, and only that one. The first run after the
// app starts reads them all once. Its zero value is ready to use, and
// it is safe for runs at once.
type Shelf struct {
	mu   sync.Mutex
	kept map[string]shelved
}

// shelved is what a Shelf keeps of one brief, as it was at its writes.
type shelved struct {
	writes  uint64
	ran     []Earlier
	stories *Part
	items   *Part
}

// For is the earlier stories research of a story of brief reads, see
// EarlierFrom, and the archive it searches, see ArchiveFrom: the same
// as those made from every brief read again, with brief itself read
// again and the others as kept.
func (sh *Shelf) For(st Briefs, brief string) ([]Earlier, *Archive, error) {
	ids, err := st.Briefs()
	if err != nil {
		return nil, nil, err
	}
	at := slices.Index(ids, brief)
	if at < 0 {
		at = len(ids)
	}
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if sh.kept == nil {
		sh.kept = map[string]shelved{}
	}
	for id := range sh.kept {
		if !slices.Contains(ids, id) || id == brief {
			delete(sh.kept, id)
		}
	}
	// part is the brief id as kept, or read and kept again when it was
	// written since. The run's own brief is read every run, since it is
	// written all the time, and not kept. A brief that cannot be read is
	// left out, as it always was.
	part := func(id string) (shelved, bool) {
		writes := st.Writes(id)
		if k, ok := sh.kept[id]; ok && k.writes == writes && id != brief {
			return k, true
		}
		b, err := st.Brief(id)
		if err != nil {
			return shelved{}, false
		}
		ran := StoriesRan(b)
		k := shelved{writes: writes, ran: ran, stories: StoriesOf(ran), items: ItemsOf(b)}
		if id != brief {
			sh.kept[id] = k
		}
		return k, true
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
	for i := len(ids) - 1; i >= 0; i-- {
		if k, ok := part(ids[i]); ok {
			parts = append(parts, k.items)
		}
	}
	return earlier, Join(parts...), nil
}
