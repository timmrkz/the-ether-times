package data

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A core is how the places of a site that matter most, the ones its map
// marks, store.Place.Core, are read at every collection, beside the ones
// a walk draws: from one answer that holds the last days of all of them,
// put after the history kept of each on the map. So a jump on a large
// chain is seen on the day it is news, whatever the walk draws, as the
// user asked on 22 December 2026, and the walk goes on through the rest.
// A core with no such answer, recent empty, is read from the chart of
// each of its places, for a site whose charts are small: coreAtOnce at a
// time, each about once a day and kept on the map between, see keep. See
// the decision record 2026-12-22-a-core-read-at-every-collect.md.
type core struct {
	// kinds is the kinds of place of the core, in the order their
	// history is read.
	kinds []coreKind
	// recent is the address of the last days of every place, and history
	// that of every day of every place of a kind, of at most most bytes.
	recent  string
	history func(kind string) string
	most    int64
	// read is the values of places in either answer, by their key.
	read func(doc []byte, places []store.Place) (map[string][]point, error)
	// chart is how the chart of each place is kept, where there is no
	// recent.
	chart keep
}

// A coreKind is a kind of place of a core, by its key, and what a
// failure to read its history names it.
type coreKind struct{ key, name string }

// coreLeast is how strongly a finding in the core must stand out to be
// told, a score of 3, see stories.standsFor. A walk tells what stands
// out in the few places it drew. The core is read whole every time, so
// its weaker findings would fill every collection.
const coreLeast = 1.2

// coreAtOnce is how many charts of a core are asked for at the same time.
const coreAtOnce = 8

// coreRecent is what a failure to read the last days of the core names
// them.
const coreRecent = "The numbers read at every Collect"

// inCore says p is a place of its site's core.
func inCore(p store.Place) bool { return p.Core }

// coreLost says the map m marks no place of st's core: which places it
// holds could not be read, or a build from before the core wrote the map,
// one the user went back to for a while, which keeps the version and
// drops the marks.
func (st site) coreLost(m store.Map) bool {
	return st.core != nil && !slices.ContainsFunc(m.Places, inCore)
}

// paged are the kinds of place whose page the map keeps, see
// store.Place.Page.
var paged = map[string]bool{"project-tvs": true, "project-activity": true, "price": true, "cross": true, "gap": true}

// pagesLost says the map m has a place with no page that should have
// one: a build from before the page was kept wrote it, one the user went
// back to for a while, which drops the field and keeps the version.
func pagesLost(m store.Map) bool {
	return slices.ContainsFunc(m.Places, func(p store.Place) bool { return p.Page == "" && paged[p.Kind] })
}

// coreCharts is the places of st's core on the map m, by their index,
// where each is read from its own chart, see core.
func (st site) coreCharts(m store.Map) []int {
	var out []int
	if st.core == nil || st.core.recent != "" {
		return nil
	}
	for i, p := range m.Places {
		if inCore(p) && st.kinds[p.Kind].chart() {
			out = append(out, i)
		}
	}
	return out
}

// keeping is st with the charts of its core on the map m among the
// answers it keeps, see site.kept, and m without the answers st keeps no
// more, like the chart of a place that left the core.
func (st site) keeping(m *store.Map) site {
	if charts := st.coreCharts(*m); len(charts) > 0 {
		kept := map[string]keep{}
		maps.Copy(kept, st.kept)
		st.kept = kept
		for _, i := range charts {
			p := m.Places[i]
			st.kept[st.kinds[p.Kind].address(p.Subject)] = st.core.chart
		}
	}
	maps.DeleteFunc(m.Kept, func(address string, _ store.Kept) bool {
		_, ok := st.kept[address]
		return !ok
	})
	return st
}

// byStands is all, what stands out most first.
func byStands(all []found) []found {
	slices.SortStableFunc(all, func(a, b found) int { return cmp.Compare(b.item.Stands, a.item.Stands) })
	return all
}

// readCore reads the core of st's map m and gives what stands out in it,
// the strongest first, and the places it read, by their index and as the
// log says them. fetch asks for the last days, and fill for a history,
// which is work that can wait: it is read in room, a kind of place at a
// time, those of which a place has none yet first. A place with nothing
// kept is not read, and neither is any when the last days cannot
// be, so the walk may draw them as it draws every other place.
func (st site) readCore(fetch, fill func(address string) ([]byte, error), m *store.Map, room *sources.Room, briefs int, from, now time.Time) (told []found, read []int, visits []sources.Visit) {
	var at []int
	var places []store.Place
	for i, p := range m.Places {
		if inCore(p) {
			at, places = append(at, i), append(places, p)
		}
	}
	if st.core == nil || st.core.recent == "" || len(places) == 0 {
		return nil, nil, nil
	}
	c := st.core
	failed := func(place, name string, err error) {
		visits = append(visits, sources.Visit{Place: place, Name: name, Failed: short(err.Error())})
	}
	doc, err := fetch(c.recent)
	if err != nil {
		failed("core", coreRecent, err)
		return nil, nil, visits
	}
	recent, err := c.values(doc, places, now)
	if err != nil {
		failed("core", coreRecent, err)
		return nil, nil, visits
	}
	kept := map[string]store.Series{}
	for _, p := range places {
		if s, ok := grown(m.Series[p.Key()], recent[p.Key()]); ok {
			kept[p.Key()] = s
		}
	}
	room.Fill(func() {
		for _, k := range c.missing(places, kept) {
			if !room.Take() {
				return
			}
			var history map[string][]point
			doc, err := fill(c.history(k.key))
			if err == nil {
				history, err = c.values(doc, places, now)
			}
			if err != nil {
				failed("core/"+k.key, "The history of "+k.name, err)
				continue
			}
			for _, p := range places {
				if p.Kind == k.key {
					// A place its history does not hold is kept as
					// new, with its last days alone.
					s := Daily(append(history[p.Key()], recent[p.Key()]...), st.kinds[p.Kind].unit)
					s.Whole = true
					kept[p.Key()] = s
				}
			}
		}
	})
	m.Series = kept
	for j, p := range places {
		s := kept[p.Key()]
		if len(s.Values) == 0 {
			continue
		}
		read = append(read, at[j])
		v := sources.Visit{Place: p.Key(), Name: p.Name}
		got, _, err := st.chart(p, pointsOf(s), from, now)
		if err != nil {
			v.Failed = short(err.Error())
		}
		for _, f := range got {
			if f.item.Stands >= coreLeast {
				v.Findings++
				f.item.Place, f.item.Section = p.Key(), st.Section
				told = append(told, f)
			}
		}
		on := &m.Places[at[j]]
		on.Seen, on.Visited, on.Failed = briefs, true, v.Failed
		visits = append(visits, v)
	}
	return byStands(told), read, visits
}

// values is what c.read reads of places in doc, but for a value no day
// up to now can have, see checked, which is left out like one the site
// does not give: kept, it would stand in the history for good.
func (c core) values(doc []byte, places []store.Place, now time.Time) (map[string][]point, error) {
	all, err := c.read(doc, places)
	if err != nil {
		return nil, err
	}
	latest := now.Add(ahead)
	for key, points := range all {
		all[key] = slices.DeleteFunc(points, func(p point) bool {
			_, err := checked([]point{p})
			return err != nil || p.At.After(latest)
		})
	}
	return all, nil
}

// missing is the kinds of place whose history is to be read: first those
// of which a place has none kept, then those kept from before the map
// was last read, see store.Series.Whole.
func (c core) missing(places []store.Place, kept map[string]store.Series) []coreKind {
	var none, old []coreKind
	for _, k := range c.kinds {
		has, whole := true, true
		for _, p := range places {
			if p.Kind == k.key {
				s, ok := kept[p.Key()]
				has, whole = has && ok, whole && s.Whole
			}
		}
		switch {
		case !has:
			none = append(none, k)
		case !whole:
			old = append(old, k)
		}
	}
	return append(none, old...)
}

// grown is s, a history kept, with its last days as the site gives them
// now, recent, and whether they reach back to its end. Where they do
// not, after more days without a collection than recent holds, the
// history is to be read again. A whole history that holds nothing, of a
// place the site gives no number of yet, begins with recent.
func grown(s store.Series, recent []point) (store.Series, bool) {
	if len(s.Values) == 0 {
		out := Daily(recent, s.Unit)
		out.Whole = s.Whole
		return out, s.Whole
	}
	if len(recent) == 0 {
		return s, true
	}
	first := slices.MinFunc(recent, func(a, b point) int { return a.At.Compare(b.At) })
	if day(first.At).After(s.Day(len(s.Values))) {
		return store.Series{}, false
	}
	out := Daily(append(pointsOf(s), recent...), s.Unit)
	out.Whole = s.Whole
	return out, true
}

// pointsOf is the values of s, a series of days, as points.
func pointsOf(s store.Series) []point {
	out := make([]point, len(s.Values))
	for i, v := range s.Values {
		out[i] = point{At: s.Day(i), Value: v}
	}
	return out
}

// taken is what a walk and the core found, as the collection is to take
// them, the first few of those it has not: the strongest of the core,
// then of the walk, and so on by turns, so neither crowds the other out.
func taken(fromCore, walked []found, known func(found) bool) []found {
	if len(fromCore) == 0 {
		return walked
	}
	var out, old []found
	split := func(all []found) (fresh []found) {
		for _, f := range all {
			if known(f) {
				old = append(old, f)
			} else {
				fresh = append(fresh, f)
			}
		}
		return fresh
	}
	a, b := split(fromCore), split(walked)
	for i := range max(len(a), len(b)) {
		if i < len(a) {
			out = append(out, a[i])
		}
		if i < len(b) {
			out = append(out, b[i])
		}
	}
	return append(out, old...)
}
