package stories

import (
	"context"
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
// briefs of the last store.ToldDays ran and those Tim rejected there, and
// marks one that tells their news again, store.Story.Again. Whether a post
// tells what was told is the same choice as whether two posts of a day tell
// one event, see toldPairs, so the app gets better at both at once. No story is
// marked but by the language model's word, see Editor.agreed. The app takes no such
// story into the brief or Queued by itself, and it stands under the day's other news in
// Rejected, where Tim still finds it. Nothing on Today says so: Tim had
// such marks taken out on 14 December 2026, when the judge made them and was
// wrong every time he looked. See
// docs/decisions/2026-12-22-news-of-a-recent-brief-comes-back.md.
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
// Two items of one brief that are near in meaning and in words, though neither
// reaches its own bar, sameNews and wordTie, are the same news too: the
// notice of the SEC's staff on lending pools, told in other words two
// days later, was 0.78 in meaning and 0.28 in words.
const (
	againMeaning = 0.75
	againWords   = 0.20
)

// tellsAgain says two items of one brief whose words and meaning are that near
// tell the same news. What an earlier brief told is not asked here, see retold.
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

// earlier is a story an earlier brief ran, or that Tim rejected in it, and
// its items of news. What the brief itself said of it, its headline and blurb,
// is the last of them: its posts may lie beside what the reader was told.
type earlier struct {
	by    store.Again
	items []store.Item
}

// saidIn is what the brief b told its readers of s, as one more post, and
// false for a story it did not run.
func saidIn(b *store.Brief, s *store.Story) (store.Item, bool) {
	if !slices.Contains(b.Order, s.ID) {
		return store.Item{}, false
	}
	d, ok := s.Chosen()
	return store.Item{ID: store.Again{Brief: b.ID, Story: s.ID}.ID(), Title: d.Headline, Text: d.Blurb, At: b.Day()}, ok
}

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
			// The user's own story and one of a dashboard's number have no post of
			// news, and the reader was told them all the same.
			if said, ok := saidIn(&p, &s); ok {
				t.items = append(t.items, said)
			}
			if len(t.items) > 0 {
				out = append(out, t)
			}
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
// ties it to them, by their place, and next, that it is the next post of
// a series they told, see seriesName. at is the nearest of those that tie an item to
// a story before.
type lookBack struct {
	by   map[string][]int
	next map[string]bool
	at   map[besideTold]toldAt
}

// besideTold is an item of a brief and the place of a story before, and toldAt the item of
// that story it ties to, by its ID, and how close the two lie.
type besideTold struct {
	item string
	of   int
}

type toldAt struct {
	id   string
	near float32
}

// beside is the posts the stories of before tell and then those of b, which it
// is held against, how many come first, and the story each of these is of. The
// words are weighed over both, so what is rare is rare in all of them.
func beside(b *store.Brief, before []earlier) (items []store.Item, told int, of []int) {
	for k, t := range before {
		for _, it := range t.items {
			items, of = append(items, it), append(of, k)
		}
	}
	told = len(items)
	for _, it := range b.Items {
		if newsItem(it) {
			items = append(items, it)
		}
	}
	return items, told, of
}

// nearIn is how close two of items lie by their points, nil where there are none.
func nearIn(items []store.Item, points map[string][]float32) func(i, j int) float32 {
	if len(points) == 0 {
		return nil
	}
	return func(i, j int) float32 { return Dot(points[items[i].ID], points[items[j].ID]) }
}

// toldPairs is the pairs in doubt of a post of b and one an earlier brief told, see
// doubted: whether both tell one event is the same question there, so it is settled
// with those of the day and by what was learned of them. asked says which posts of
// b may be marked, see markAgain. A key keeps none out: two posts share a
// repository or an EIP for weeks, whatever is new about it.
func toldPairs(b *store.Brief, before []earlier, points map[string][]float32, asked func(id string) bool) []Pair {
	items, told, _ := beside(b, before)
	pairs := doubted(items, nearIn(items, points), func(i, j int) bool {
		return i < told && j >= told && asked(items[j].ID)
	})
	was := map[string]bool{}
	for _, it := range items[:told] {
		was[it.ID] = true
	}
	for i := range pairs {
		pairs[i].toldFirst(was)
	}
	// A post two briefs told is one post.
	seen := map[[2]string]bool{}
	return slices.DeleteFunc(pairs, func(p Pair) bool {
		had := seen[p.Key()]
		seen[p.Key()] = true
		return had
	})
}

// toldFirst says of p that a brief before told one of it, one of was. What was told
// stands first, though a post found late is the older one.
func (p *Pair) toldFirst(was map[string]bool) {
	if !was[p.A.ID] {
		p.A, p.B = p.B, p.A
	}
	p.Told = true
	p.Hints[hintTold] = 1
}

// markPairs is what each story of b that markAgain would mark is marked by: of all the
// pairs that tie it to a story of before more than half of it ties to, the nearest one
// alone, so a matter told in many stories asks no more than one told once. By the
// pair's key it says which stories of b hang on it.
func markPairs(b *store.Brief, before []earlier, back lookBack, named map[string]bool) ([]Pair, map[[2]string][]hang) {
	items, told, _ := beside(b, before)
	at, was := map[string]int{}, map[string]bool{}
	for i, it := range items {
		at[it.ID] = i
		was[it.ID] = was[it.ID] || i < told
	}
	pair := hinted(items)
	var pairs []Pair
	hangs := map[[2]string][]hang{}
	for i := range b.Stories {
		s := &b.Stories[i]
		if !markable(b, s, named) {
			continue
		}
		h := hang{story: s, most: back.mostOf(s, len(before))}
		var post string
		var best toldAt
		for _, k := range h.most {
			for _, id := range s.Told() {
				if x, there := back.at[besideTold{id, k}]; there && (post == "" || x.near > best.near) {
					post, best, h.of = id, x, k
				}
			}
		}
		if post == "" {
			continue
		}
		p := pair(at[best.id], at[post], best.near)
		p.toldFirst(was)
		p.Marks = true
		if hangs[p.Key()] == nil {
			pairs = append(pairs, p)
		}
		hangs[p.Key()] = append(hangs[p.Key()], h)
	}
	return pairs, hangs
}

// hang is a story that is marked by a pair, see markPairs, the place in before of the
// one it would tell again, and those of all it ties to.
type hang struct {
	story *store.Story
	of    int
	most  []int
}

// marks is the place in before of the story h is marked by, where one is what was said
// of its pair and there that anybody said it, and false for none. Unsaid, it keeps the
// mark it had, whichever of those it ties to that is.
func (h hang) marks(before []earlier, one, there bool) (int, bool) {
	if there || h.story.Again == nil {
		return h.of, one
	}
	i := slices.IndexFunc(h.most, func(k int) bool { return before[k].by == *h.story.Again })
	if i < 0 {
		return 0, false
	}
	return h.most[i], true
}

// agreed is back with nothing in it but what whoever e.Same is said yes to: each story
// of b it would mark is asked about once, by its nearest pair with all that was told, see
// markPairs. Closeness and the weights propose a mark and never make one, since
// what comes next in a matter lies as close to what was told as the same news does: on
// 30 December 2026 the weights alone hid that a law was signed, since a brief had told
// that it passed. Nobody there to answer, a mark made before stays and none is new.
func (e *Editor) agreed(ctx context.Context, b *store.Brief, before []earlier, back lookBack, named map[string]bool) (lookBack, error) {
	if e.Same == nil || len(back.by) == 0 {
		return back, nil
	}
	pairs, hangs := markPairs(b, before, back, named)
	var said map[[2]string]bool
	var err error
	if len(pairs) > 0 {
		said, err = e.Same(ctx, b.ID, pairs)
	}
	out := lookBack{by: map[string][]int{}, next: back.next}
	for _, p := range pairs {
		one, there := said[p.Key()]
		for _, h := range hangs[p.Key()] {
			k, marked := h.marks(before, one, there)
			if !marked {
				continue
			}
			for _, id := range h.story.Told() {
				if slices.Contains(back.by[id], k) && !slices.Contains(out.by[id], k) {
					out.by[id] = append(out.by[id], k)
				}
			}
		}
	}
	return out, err
}

// both is what l and m both found, by m's look at whether a post is the next of a series.
func (l lookBack) both(m lookBack) lookBack {
	out := lookBack{by: map[string][]int{}, next: m.next}
	for id, ks := range m.by {
		for _, k := range ks {
			if slices.Contains(l.by[id], k) {
				out.by[id] = append(out.by[id], k)
			}
		}
	}
	return out
}

// mostOf is the stories before, n of them, that more than half of what s tells ties to,
// by their place, and none for one with the next post of a series.
func (l lookBack) mostOf(s *store.Story, n int) []int {
	told := s.Told()
	if slices.ContainsFunc(told, func(id string) bool { return l.next[id] }) {
		return nil
	}
	count := make([]int, n)
	for _, id := range told {
		for _, k := range l.by[id] {
			count[k]++
		}
	}
	var out []int
	for k, n := range count {
		if 2*n > len(told) {
			out = append(out, k)
		}
	}
	return out
}

// retold holds each item of b against the stories of before, by what said settled,
// see toldPairs, and for a pair nobody was in doubt of the way grouping does.
// points is the point of each item by its ID, of b and of before, empty when
// nothing measures meaning. It reads no more than Plan does and changes
// nothing, so it is worked out before the brief is held.
func retold(b *store.Brief, before []earlier, points map[string][]float32, said map[[2]string]bool) lookBack {
	if len(before) == 0 {
		return lookBack{}
	}
	items, n, of := beside(b, before)
	vecs := weighed(items)
	at := make([][]float32, len(items))
	for i, it := range items {
		at[i] = points[it.ID]
	}
	// same is the closeness two posts tell one event from, where nobody settled it.
	same := float32(surelySame)
	if said == nil {
		same = sameNews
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
	out, next, nearest := map[string][]int{}, map[string]bool{}, map[besideTold]toldAt{}
	for i := n; i < len(items); i++ {
		if name, numbers := seriesName(items[i]); name != "" {
			told := ran[series{items[i].Source, name}]
			next[items[i].ID] = len(told) > 0 && !slices.ContainsFunc(told, func(was []string) bool { return !goesOn(was, numbers) })
		}
		for j := range n {
			// Two events are two things that happened, see ties. Two posts on a
			// whale that share no amount may be of one still at it, and a mark
			// joins nothing, so nobody is asked and their words and closeness say it.
			if items[i].Kind == "event" && items[j].Kind == "event" {
				continue
			}
			near := Dot(at[i], at[j])
			one, there := settledOf(said, items[j].ID, items[i].ID)
			if !there {
				one = near >= same || cosine(vecs[i], vecs[j]) >= wordTie
			}
			if !one {
				continue
			}
			k := besideTold{items[i].ID, of[j]}
			was, there := nearest[k]
			if !there {
				out[k.item] = append(out[k.item], k.of)
			}
			if !there || near > was.near {
				nearest[k] = toldAt{items[j].ID, near}
			}
		}
	}
	return lookBack{by: out, next: next, at: nearest}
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
		if !markable(b, s, named) {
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
		if of := back.mostOf(s, len(before)); len(of) > 0 {
			a := before[of[0]].by
			s.Again = &a
			out = append(out, Retold{Story: s.ID, Again: a})
		}
	}
	return out
}

// markable says s of b may be marked, see markAgain: nobody touched it, or it is
// marked and may lose its mark.
func markable(b *store.Brief, s *store.Story, named map[string]bool) bool {
	return !s.Aside && (s.Again != nil || !named[s.ID] && !b.Touched(s.ID))
}

// Retold is a story that tells the news of a recent brief's again, for
// the log, by its IDs, so a wrong one can be traced in a report.
type Retold struct {
	Story string      `json:"story"`
	Again store.Again `json:"again"`
}
