package stories

import (
	"errors"
	"slices"
	"strings"

	"ethertimes/internal/store"
)

// News of a recent brief that comes back, as Tim asked in his notes of
// 20 December 2026. The Gala Bridge hack his brief of 19 December ran
// came back the next day as a new story, from a page and an article
// found since, and the app took it into the brief by itself. A story he
// rejected on 18 December stood at the top of Rejected again on the
// 20th. Grouping reads only its own brief, so neither knew.
//
// So grouping holds the brief's new stories against the stories the
// briefs of the last store.ToldDays ran and those Tim rejected there,
// by the ties it groups with, and marks one that tells their news again,
// store.Story.Again. The app takes no such story into the brief or
// Queued by itself, and it stands under the day's other news in
// Rejected, where Tim still finds it. No model guesses and nothing on
// Today says so: Tim had such marks taken out on 14 December 2026, when
// the judge made them and was wrong every time he looked. See
// docs/decisions/2026-12-22-news-of-a-recent-brief-comes-back.md.
//
// A story is held against what its brief told of it too, the headline and the
// blurb it had there, since a brief tells more than its posts say: a story on how
// much is bet in prediction markets told that Congress had passed the DEATH BETS
// Act, and a post on the act came into the next brief by the app itself, report of
// 29 December 2026. Its headline there was, word for word, the one the new story's
// first draft got.
//
// The next post of a series is never old news. The notes on the
// developers' call of 22 December 2026 stood under the day's news for
// being written like those on the call of the 17th, one of 162 items of
// a story Tim had rejected for its first one.

// A key is no tie here. Two items share a pull request's EIP, a
// repository or a page of prices for weeks, whatever is new about it:
// held against the briefs of 16 to 21 December 2026, keys tied each new
// post on EIP-8141 to the first story that named it.
//
// Two items that are near in meaning and in words, though neither
// reaches its own bar, sameNews and wordTie, are the same news too: the
// notice of the SEC's staff on lending pools, told in other words two
// days later, was 0.78 in meaning and 0.28 in words.
const (
	againMeaning = 0.75
	againWords   = 0.20
)

// tellsAgain says two items whose words and meaning are that near tell the
// same news.
func tellsAgain(words float64, meaning float32) bool {
	return words >= wordTie || meaning >= sameNews || words >= againWords && meaning >= againMeaning
}

// sameNewsAs says one of items tells the news of one of told, see
// tellNewsOf.
func sameNewsAs(items, told []store.Item, points map[string][]float32) bool {
	return slices.Contains(tellNewsOf(items, told, points), true)
}

// tellNewsOf says of each of items, by its place, whether it tells the
// news of one of told, by tellsAgain. points is the point of each item by
// its ID, empty when nothing measured meaning.
func tellNewsOf(items, told []store.Item, points map[string][]float32) []bool {
	n := len(items)
	out := make([]bool, n)
	vecs := weighed(slices.Concat(items, told))
	tells, were := happenings(items), happenings(told)
	for i, it := range items {
		for j, t := range told {
			if tells[i].apartFrom(were[j]) {
				continue
			}
			if tellsAgain(cosine(vecs[i], vecs[n+j]), Dot(points[it.ID], points[t.ID])) {
				out[i] = true
				break
			}
		}
	}
	return out
}

// earlier is a story an earlier brief ran, or that Tim rejected in it, its
// items of news, and last, where it had a draft, what the brief told of it, as
// an item, see toldThere.
type earlier struct {
	by    store.Again
	items []store.Item
}

// toldThere is what the brief told of s as an item, its headline and its blurb,
// none without a draft and none of a story the brief did not have, whose draft no
// reader saw. It is an event where the story is of one, so another hack of a list
// is no old news, see retold, and of a post on a hack see hitIn.
func toldThere(brief string, s *store.Story, items []store.Item) (store.Item, bool) {
	d, ok := s.Chosen()
	if !ok || s.State != store.StateAccept && s.State != store.StateBrief || strings.TrimSpace(d.Headline+d.Blurb) == "" {
		return store.Item{}, false
	}
	it := store.Item{ID: toldID + brief + "/" + s.ID, Title: d.Headline, Text: d.Blurb}
	if slices.ContainsFunc(items, func(it store.Item) bool { return it.Kind == "event" }) {
		it.Kind = "event"
	}
	return it, true
}

// hitIn says t, what a brief told, may tell of the incident h: one that took
// something names in its headline what was hit, and t has to name it too. One theft
// is written like the next, and a hack held back as old news is the worst that a mark
// could do.
func (h incident) hitIn(t store.Item) bool {
	if h.kinds&taken == 0 {
		return true
	}
	for w := range wordsOfHead(t.Title + " " + t.Text) {
		if slices.Contains(h.names, strings.ToLower(w)) {
			return true
		}
	}
	return false
}

// toldID begins the ID of an item made of what a brief told, which no source gives.
const toldID = "told:"

// earlierNews is every story told in the briefs before b whose day is
// not store.ToldDays past, see store.Brief.Used, the newest brief
// first. Numbers of a dashboard and changes to code are left out: they
// come back by rules of their own, see store.RanPlaces and Code, and so
// is an item whose words are gone, see store.Forget.
func earlierNews(st *store.Store, b *store.Brief) ([]earlier, error) {
	ids, err := st.Briefs()
	if err != nil {
		return nil, err
	}
	var out []earlier
	for i := slices.Index(ids, b.ID) - 1; i >= 0; i-- {
		p, err := st.Brief(ids[i])
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if store.DateOf(p.Day()).Before(store.DateOf(b.Day()).AddDate(0, 0, 1-store.ToldDays)) {
			break
		}
		used := p.Used()
		items := make(map[string]store.Item, len(used))
		for _, it := range p.Items {
			if used[it.ID] && newsItem(it) && !it.Forgotten() {
				items[it.ID] = it
			}
		}
		for _, s := range p.Stories {
			t := earlier{by: store.Again{Brief: p.ID, Story: s.ID}}
			for _, id := range s.Told() {
				if it, ok := items[id]; ok {
					t.items = append(t.items, it)
				}
			}
			if len(t.items) == 0 {
				continue
			}
			if it, ok := toldThere(p.ID, &s, t.items); ok {
				t.items = append(t.items, it)
			}
			out = append(out, t)
		}
	}
	return out, nil
}

// seriesWords is how many words two titles of a series begin with alike,
// before the first number in them.
const seriesWords = 3

// seriesName is the words a title of a series would begin with, "" for
// one with no number or too few words before it, and the numbers in it.
func seriesName(it store.Item) (string, []string) {
	at := figure.FindStringIndex(it.Title)
	if at == nil {
		return "", nil
	}
	w := Words(it.Title[:at[0]])
	if len(w) < seriesWords {
		return "", nil
	}
	return strings.Join(w[:seriesWords], " "), figure.FindAllString(it.Title, -1)
}

// goesOn says a title with the numbers now is the next post of the
// series one with the numbers was is in: read side by side, two of them
// differ. The same title told once more is no next post, whatever it
// leaves out or adds behind.
func goesOn(was, now []string) bool {
	for i := range min(len(was), len(now)) {
		if was[i] != now[i] {
			return true
		}
	}
	return false
}

// newsItem says it is something somebody told, not a number of a
// dashboard nor a change to code.
func newsItem(it store.Item) bool { return it.Kind != "finding" && !it.Code }

// lookBack is what holding a brief's items of news against earlier news
// found, by the items' IDs: by, the stories before one of whose items
// ties it to them, by their place, next, that it is the next post of
// a series they told, see seriesName, and told, those of by that only what
// their brief told ties it to.
type lookBack struct {
	by   map[string][]int
	next map[string]bool
	told map[string][]int
}

// retold holds each item of b against the stories of before. points is
// the point of each item by its ID, of b and of before, empty when
// nothing measures meaning. It reads no more than Plan does and changes
// nothing, so it is worked out before the brief is held.
func retold(b *store.Brief, before []earlier, points map[string][]float32) lookBack {
	if len(before) == 0 {
		return lookBack{}
	}
	var items []store.Item
	var of []int
	for k, t := range before {
		for _, it := range t.items {
			items, of = append(items, it), append(of, k)
		}
	}
	// The words are weighed over both, so what is rare is rare in all of
	// them, and one item in both says nothing twice.
	n := len(items)
	for _, it := range b.Items {
		if newsItem(it) {
			items = append(items, it)
		}
	}
	vecs := weighed(items)
	at := make([][]float32, len(items))
	for i, it := range items {
		at[i] = points[it.ID]
	}
	// The posts of one source alone make a series, by the name it gives.
	type series struct {
		source int64
		name   string
	}
	ran := map[series][][]string{}
	for _, it := range items[:n] {
		if name, numbers := seriesName(it); name != "" {
			k := series{it.Source, name}
			ran[k] = append(ran[k], numbers)
		}
	}
	hacks := incidentsOf(items)
	out, next, told := map[string][]int{}, map[string]bool{}, map[string][]int{}
	for i := n; i < len(items); i++ {
		if name, numbers := seriesName(items[i]); name != "" {
			posts := ran[series{items[i].Source, name}]
			next[items[i].ID] = len(posts) > 0 && !slices.ContainsFunc(posts, func(was []string) bool { return !goesOn(was, numbers) })
		}
		for j := range n {
			// Two events are two things that happened, see ties. Two posts on a
			// whale that share no amount may be of one still at it, and a mark
			// joins nothing, so they are asked by their words alone.
			if items[i].Kind == "event" && items[j].Kind == "event" || slices.Contains(out[items[i].ID], of[j]) {
				continue
			}
			if strings.HasPrefix(items[j].ID, toldID) && !hacks[i].hitIn(items[j]) {
				continue
			}
			if tellsAgain(cosine(vecs[i], vecs[j]), Dot(at[i], at[j])) {
				out[items[i].ID] = append(out[items[i].ID], of[j])
				if strings.HasPrefix(items[j].ID, toldID) {
					told[items[i].ID] = append(told[items[i].ID], of[j])
				}
			}
		}
	}
	return lookBack{by: out, next: next, told: told}
}

// markAgain marks each story of b nobody touched that tells the news of
// one story of before again: more than half of its items do, see
// retold, so a story whose news is new keeps its place though one of
// its items looks back. A story with the next post of a series is never
// one: the week's call or the day's liquidations are written as the last
// were, so they tie to them, but what they tell is new. One is enough,
// since the story's other items tell of the same call or day. Marked afresh
// each time, so a story that new items joined is news of its own again,
// one Tim touched too, which is never marked anew. With measured false
// nothing measured meaning, and a mark found by it stays. It gives those
// marked, for the log.
func markAgain(b *store.Brief, before []earlier, back lookBack, named map[string]bool, measured bool) []Retold {
	var out []Retold
	for i := range b.Stories {
		s := &b.Stories[i]
		touched := named[s.ID] || b.Touched(s.ID)
		if s.Aside || touched && s.Again == nil {
			continue
		}
		if slices.ContainsFunc(s.Told(), func(id string) bool { return back.next[id] }) {
			s.Again = nil
			continue
		}
		was := s.Again
		if s.Again = nil; !measured {
			s.Again = was
		}
		count := make([]int, len(before))
		for _, id := range s.Told() {
			for _, k := range back.by[id] {
				count[k]++
			}
		}
		for k, n := range count {
			if 2*n > len(s.Told()) {
				a := before[k].by
				s.Again = &a
				byTold := slices.ContainsFunc(s.Told(), func(id string) bool { return slices.Contains(back.told[id], k) })
				out = append(out, Retold{Story: s.ID, Again: a, Told: byTold})
				break
			}
		}
	}
	return out
}

// Retold is a story that tells the news of a recent brief's again, for
// the log, by its IDs, so a wrong one can be traced in a report. Told says one
// of its items is tied to it by what that brief told alone, none of its posts.
type Retold struct {
	Story string      `json:"story"`
	Again store.Again `json:"again"`
	Told  bool        `json:"told,omitempty"`
}
