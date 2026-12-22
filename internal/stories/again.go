package stories

import (
	"slices"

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
// briefs of the last store.FreshDays ran and those Tim rejected there,
// by the ties it groups with, and marks one that tells their news again,
// store.Story.Again. The app takes no such story into the brief or
// Queued by itself, and it stands under the day's other news in
// Rejected, where Tim still finds it. No model guesses and nothing on
// Today says so: Tim had such marks taken out on 14 December 2026, when
// the judge made them and was wrong every time he looked. See
// docs/decisions/2026-12-22-news-of-a-recent-brief-comes-back.md.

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

// earlier is a story an earlier brief ran, or that Tim rejected in it, and
// its items of news.
type earlier struct {
	by    store.Again
	items []store.Item
}

// earlierNews is every story told in the briefs before b whose day is
// not store.FreshDays past, see store.Brief.Used, the newest brief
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
		if err != nil {
			return nil, err
		}
		if b.Old(p.Day()) {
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
			for _, id := range s.Items {
				if it, ok := items[id]; ok {
					t.items = append(t.items, it)
				}
			}
			if len(t.items) > 0 {
				out = append(out, t)
			}
		}
	}
	return out, nil
}

// newsItem says it is something somebody told, not a number of a
// dashboard nor a change to code.
func newsItem(it store.Item) bool { return it.Kind != "finding" && !it.Code }

// retold is, for each item of b, by its ID, the stories of before that
// one of their items ties it to, by their place in before. points is
// the point of each item by its ID, of b and of before, empty when
// nothing measures meaning. It reads no more than Plan does and changes
// nothing, so it is worked out before the brief is held.
func retold(b *store.Brief, before []earlier, points map[string][]float32) map[string][]int {
	if len(before) == 0 {
		return nil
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
	out := map[string][]int{}
	for i := n; i < len(items); i++ {
		for j := range n {
			// Two events are two things that happened, see ties.
			if items[i].Kind == "event" && items[j].Kind == "event" || slices.Contains(out[items[i].ID], of[j]) {
				continue
			}
			words, meaning := cosine(vecs[i], vecs[j]), Dot(at[i], at[j])
			if words >= wordTie || meaning >= sameNews || words >= againWords && meaning >= againMeaning {
				out[items[i].ID] = append(out[items[i].ID], of[j])
			}
		}
	}
	return out
}

// markAgain marks each story of b nobody touched that tells the news of
// one story of before again: more than half of its items do, see
// retold, so a story whose news is new keeps its place though one of
// its items looks back. Marked afresh each time, so a story that new
// items joined is news of its own again, one Tim touched too, which is
// never marked anew. With measured false nothing measured meaning, and a
// mark found by it stays. It gives those marked, for the log.
func markAgain(b *store.Brief, before []earlier, by map[string][]int, named map[string]bool, measured bool) []Retold {
	var out []Retold
	for i := range b.Stories {
		s := &b.Stories[i]
		touched := named[s.ID] || b.Touched(s.ID)
		if s.Aside || touched && s.Again == nil {
			continue
		}
		was := s.Again
		if s.Again = nil; !measured {
			s.Again = was
		}
		count := make([]int, len(before))
		for _, id := range s.Items {
			for _, k := range by[id] {
				count[k]++
			}
		}
		for k, n := range count {
			if 2*n > len(s.Items) {
				a := before[k].by
				s.Again = &a
				out = append(out, Retold{Story: s.ID, Again: a})
				break
			}
		}
	}
	return out
}

// Retold is a story that tells the news of a recent brief's again, for
// the log, by its IDs, so a wrong one can be traced in a report.
type Retold struct {
	Story string      `json:"story"`
	Again store.Again `json:"again"`
}
