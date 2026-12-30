package stories

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"

	"ethertimes/internal/store"
)

// wordTie is the cosine of two items' words, weighed by how rare each
// word is among the day's items, from which they are tied. Two items
// that tell one piece of news in their own words share its rare words:
// the project, the number, the name of the thing.
const wordTie = 0.35

// A key that more than hubShare of the items share, and at least
// hubLeast, ties nothing: etherscan.io or one big repository would tie
// the whole day into one story.
const (
	hubShare = 0.05
	hubLeast = 4
)

// Grouping is what Plan works out: where each item in no story goes, and
// which stories join another. Moved is the items that leave a story for where
// their joining puts them, see planAgain.
type Grouping struct {
	Joinings []Joining
	Joins    []Joined
	Moved    []Moved
}

// Plan works out how the items of b make stories, by the ties between
// them, see the package's Stories. named is every story a line of the
// log names, see store.Log.Named, which with the brief says which
// stories Tim touched, see Join. meant is the cosine of two items'
// meaning, by their index in b.Items, nil when nothing measures meaning.
// It changes nothing: Apply and Join do, under the brief's hold.
func Plan(b *store.Brief, named map[string]bool, meant func(i, j int) float32) Grouping {
	n := len(b.Items)
	meant = cosines(n, meant)
	tells := happenings(b.Items)
	tied, keyed := ties(b.Items, tells, meant)
	// A unit is a story, or an item in no story, and moves whole. The
	// first units are the brief's stories, in its order.
	units := make([][]int, 0, len(b.Stories)+n)
	unitOf := make([]int, n)
	for i := range unitOf {
		unitOf[i] = -1
	}
	at := map[string]int{}
	for i, it := range b.Items {
		at[it.ID] = i
	}
	for _, s := range b.Stories {
		var members []int
		for _, id := range s.Items {
			if i, ok := at[id]; ok && unitOf[i] < 0 {
				unitOf[i] = len(units)
				members = append(members, i)
			}
		}
		units = append(units, members)
	}
	stories := len(units)
	for i := range b.Items {
		if unitOf[i] < 0 {
			unitOf[i] = len(units)
			units = append(units, []int{i})
		}
	}
	// A unit's place is its first item, by time: clusters start from the
	// earliest, so the same items give the same stories in whatever
	// order the brief holds its stories, and a story kept apart from
	// another stays with the earlier of the two.
	earlier := func(x, y int) int {
		return cmp.Or(b.Items[x].At.Compare(b.Items[y].At), cmp.Compare(b.Items[x].ID, b.Items[y].ID))
	}
	first := make([]int, len(units))
	for u, members := range units {
		first[u] = -1
		for _, i := range members {
			if first[u] < 0 || earlier(i, first[u]) < 0 {
				first[u] = i
			}
		}
	}
	byFirst := make([]int, 0, len(units))
	for u := range units {
		if first[u] >= 0 {
			byFirst = append(byFirst, u)
		}
	}
	slices.SortStableFunc(byFirst, func(x, y int) int { return earlier(first[x], first[y]) })
	// A unit is of code when every item of it is, see Code. A story that
	// holds code and news, grouped before 17 December 2026, takes no more
	// of either: its changes to code would tie new ones to its news.
	code := make([]bool, len(units))
	for u, members := range units {
		code[u] = len(members) > 0
		for _, i := range members {
			code[u] = code[u] && b.Items[i].Code
		}
	}

	// The ties join the units, the surest first: those a key makes, then those of
	// the posts whose points lie closest. Two groups become one story where enough
	// of their posts are tied, see tiedEnough, and not where one tie of many pairs
	// reaches from one to the other. Until 29 December 2026 any chain of ties
	// joined them. That day a digest of the day's news, tied to two of the events
	// it named, made one story of 19 posts on three, and the user turned down the
	// Ethereum upgrade of 7 January with it, under the name of a plan of
	// Lido's. 13 of the pairs in it had been settled as two events. A story kept
	// apart from another, see store.Story.Apart and Parted, joins none that has it.
	//
	// A theme is the one tie that joins no groups, but between two items of
	// one incident, see oneIncident. Meaning from sameNews
	// on is the same news retold and joins like any tie, see ties. Below
	// it, from meaningTie, a theme, Tim's choice of 15 December 2026, ties
	// the items near the cluster's first item, by time, to it, and goes
	// no further. Chained item to item, every post-quantum piece of news
	// of five days, Circle's, Solana's and Bitcoin's, made one story of
	// 147 items on 19 December 2026, issue 331. A story kept from an
	// earlier Collect is measured by its first item too, so it does not
	// grow by a theme of its later items every day it is kept. Themes
	// come last, once every group is made, and take only an item no
	// tie joined, alone in its cluster: an item a theme took joins
	// nothing further. A theme of 0.71 from a Dogecoin hack's first item
	// to a new article on TAC's bridge, whose same news reached TAC's
	// story, joined the hack's story to TAC's in the brief on 21
	// December 2026, issue 394. Stories join by a key, their words,
	// the same news or one incident.
	//
	// A story whose news began store.FreshDays before the brief is past
	// news, store.Brief.Aged, as Tim asked on 21 December 2026, issue
	// 368: it takes no new item and joins no story, by any tie to any of
	// its items, and the new news starts a story of its own. Kept from
	// day to day, the post-quantum story of 147 items still took 15 on
	// 20 December, by ties to its later items.
	old := b.Aged()
	aged := make([]bool, len(units))
	for u, s := range b.Stories {
		aged[u] = old[s.ID]
	}
	// A story told of one stranger takes nothing of another, see happening,
	// through whatever item that is like both, a post on whales at large. Only
	// a key the two share proves them one, so a reply that is like the one post
	// and answers the other brings neither to the other. strange is the items of
	// each unit that tell of one.
	strange := make([][]int, len(units))
	for u, members := range units {
		for _, i := range members {
			if tells[i].who != nil {
				strange[u] = append(strange[u], i)
			}
		}
	}
	apart := map[[2]int]bool{}
	index := map[string]int{}
	for u, s := range b.Stories {
		index[s.ID] = u
	}
	for u, s := range b.Stories {
		for _, id := range slices.Concat(s.Apart, s.Parted) {
			if v, ok := index[id]; ok {
				apart[[2]int{u, v}], apart[[2]int{v, u}] = true, true
			}
		}
	}
	cluster := make([]int, len(units))
	clusters := make([][]int, 0, len(units))
	for _, u := range byFirst {
		cluster[u] = len(clusters)
		clusters = append(clusters, []int{u})
	}
	held := func(x, y []int) bool {
		return slices.ContainsFunc(x, func(u int) bool {
			return slices.ContainsFunc(y, func(v int) bool { return apart[[2]int{u, v}] })
		})
	}
	itemsOf := func(of [][]int, c int) []int {
		var out []int
		for _, u := range clusters[c] {
			out = append(out, of[u]...)
		}
		return out
	}
	says := make([]bool, n)
	for i, w := range itemWords(b.Items) {
		says[i] = len(w) >= minWords
	}
	// A tie that joined nothing is tried again once its groups have grown, so
	// grouping the same items again finds nothing more to join.
	sure := surest(b.Items, tied, keyed, meant)
	for joined := true; joined; {
		joined = false
		for _, t := range sure {
			x, y := cluster[unitOf[t[0]]], cluster[unitOf[t[1]]]
			if x == y {
				continue
			}
			u, v := clusters[x][0], clusters[y][0]
			if aged[u] || aged[v] || code[u] != code[v] || held(clusters[x], clusters[y]) ||
				twoIn(tells, keyed, itemsOf(strange, x), itemsOf(strange, y)) || !tiedEnough(itemsOf(units, x), itemsOf(units, y), tied, keyed, says) {
				continue
			}
			// The earlier cluster takes the later one in.
			x, y = min(x, y), max(x, y)
			for _, v := range clusters[y] {
				cluster[v] = x
			}
			clusters[x], clusters[y] = append(clusters[x], clusters[y]...), nil
			joined = true
		}
	}
	// Themes, from each cluster's first item, the earliest cluster first,
	// to items alone in theirs, see above.
	if meant != nil {
		alone := func(c int) bool { return len(clusters[c]) == 1 && clusters[c][0] >= stories }
		for c := range clusters {
			if len(clusters[c]) == 0 {
				continue
			}
			u := clusters[c][0]
			if aged[u] {
				continue
			}
			var strangers []int
			for _, v := range clusters[c] {
				strangers = append(strangers, strange[v]...)
			}
			for j := range n {
				v := unitOf[j]
				if cluster[v] == c || !alone(cluster[v]) || code[v] != code[u] ||
					tells[j].apartFrom(tells[first[u]]) || meant(first[u], j) < meaningTie || twoIn(tells, keyed, strangers, strange[v]) {
					continue
				}
				strangers = append(strangers, strange[v]...)
				clusters[cluster[v]] = nil
				cluster[v] = c
				clusters[c] = append(clusters[c], v)
			}
		}
	}

	var out Grouping
	taken := map[string]bool{}
	for _, s := range b.Stories {
		taken[s.ID] = true
	}
	for _, members := range clusters {
		if len(members) == 0 {
			continue
		}
		var ids []string
		var loose []int
		for _, u := range members {
			if u < stories {
				ids = append(ids, b.Stories[u].ID)
			} else {
				loose = append(loose, units[u][0])
			}
		}
		slices.SortStableFunc(loose, func(x, y int) int {
			return cmp.Or(b.Items[x].At.Compare(b.Items[y].At), cmp.Compare(b.Items[x].ID, b.Items[y].ID))
		})
		into, isNew := "", false
		if k := keeper(b, ids, named); k >= 0 {
			into = b.Stories[k].ID
			for _, id := range ids {
				if id != into {
					out.Joins = append(out.Joins, Joined{Story: id, Into: into})
				}
			}
		} else {
			into, isNew = freeID(taken, b.Items[loose[0]]), true
		}
		for k, i := range loose {
			out.Joinings = append(out.Joinings, Joining{Item: b.Items[i].ID, Story: into, New: isNew && k == 0})
		}
	}
	return out
}

// surest is every tie, by both its items, the surest first: those a key makes,
// then those of the points that lie closest, and those of words alone last.
func surest(items []store.Item, tied [][]int, keyed []map[int]bool, meant func(i, j int) float32) [][2]int {
	near := func(t [2]int) float32 {
		switch {
		case keyed[t[0]][t[1]]:
			return 2
		case meant == nil:
			return 0
		}
		return meant(t[0], t[1])
	}
	var out [][2]int
	for i, js := range tied {
		for _, j := range js {
			if i < j {
				out = append(out, [2]int{i, j})
			}
		}
	}
	earliest := func(t [2]int) store.Item {
		a, b := items[t[0]], items[t[1]]
		if b.At.Before(a.At) {
			return b
		}
		return a
	}
	slices.SortStableFunc(out, func(x, y [2]int) int {
		a, b := earliest(x), earliest(y)
		return cmp.Or(cmp.Compare(near(y), near(x)), a.At.Compare(b.At), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// tiedShare is how many pairs of two groups there may be to each that is tied,
// for the two to be one story. A third kept the posts of each event of eight days
// of December 2026 together and the events apart. A half split one event, and a
// quarter let posts on two in.
const tiedShare = 3

// tiedEnough says the items of x and those of y are one story: a key ties one of
// each, or enough of their pairs are tied, see tiedShare. A post with hardly a
// word of its own, says, is no pair: it speaks neither for nor against.
func tiedEnough(x, y []int, tied [][]int, keyed []map[int]bool, says []bool) bool {
	ties, pairs := 0, 0
	for _, i := range x {
		for _, j := range y {
			if keyed[i][j] {
				return true
			}
			if !says[i] || !says[j] {
				continue
			}
			pairs++
			if _, is := slices.BinarySearch(tied[i], j); is {
				ties++
			}
		}
	}
	return ties*tiedShare >= pairs
}

// cosines asks meant once for each pair of the n items, and gives the
// answers kept, so ties and a cluster's first item, see Plan, read one
// answer without asking twice: a point's cosine is 1,024 products. About
// 2 MB for a day of 1,000 items. nil when meant is.
func cosines(n int, meant func(i, j int) float32) func(i, j int) float32 {
	if meant == nil {
		return nil
	}
	kept := make([]float32, n*(n-1)/2)
	k := 0
	for i := range n {
		for j := i + 1; j < n; j++ {
			kept[k] = meant(i, j)
			k++
		}
	}
	return func(i, j int) float32 {
		if i > j {
			i, j = j, i
		}
		if i == j {
			return 1
		}
		return kept[i*(2*n-i-1)/2+j-i-1]
	}
}

// FreeID is the ID of a new story of b that starts with the item it:
// StoryID, with a number after it when b has a story of that ID.
func FreeID(b *store.Brief, it store.Item) string {
	taken := map[string]bool{}
	for _, s := range b.Stories {
		taken[s.ID] = true
	}
	return freeID(taken, it)
}

// freeID is FreeID among the IDs taken, which it adds to.
func freeID(taken map[string]bool, it store.Item) string {
	id := StoryID(it)
	for k := 2; taken[id]; k++ {
		id = fmt.Sprintf("%s-%d", StoryID(it), k)
	}
	taken[id] = true
	return id
}

// ties is, for each item, the items it is tied to: by a key both have,
// by their words, or by meaning that is the same news, from sameNews on.
// A theme ties only to a story's first item, see Plan, but for two items of
// one incident, see oneIncident. A change to
// code ties only to another, see store.Item.Code: a day's merged pull
// requests are alike in words and meaning, and with the news they
// chained one heap of 79 items on 16 December 2026, which hid a thread
// Tim wanted inside it. Two that tell of two things that happened, by tells,
// are tied by a key alone, see happening. keyed is the ties a key makes, by
// both their items.
func ties(items []store.Item, tells []happening, meant func(i, j int) float32) (tied [][]int, keyed []map[int]bool) {
	n := len(items)
	keyed = keyTies(items)
	pairs := make([]map[int]bool, n)
	for i, p := range keyed {
		pairs[i] = maps.Clone(p)
	}
	vecs := weighed(items)
	var told []incident
	if meant != nil {
		told = incidentsOf(items)
	}
	for i := range n {
		for j := i + 1; j < n; j++ {
			if tells[i].apartFrom(tells[j]) || meant != nil && meant(i, j) == apartNews {
				continue
			}
			if cosine(vecs[i], vecs[j]) >= wordTie || meant != nil && (meant(i, j) >= sameNews || meant(i, j) >= meaningTie && oneIncident(told, i, j)) {
				tie(items, pairs, i, j)
			}
		}
	}
	out := make([][]int, n)
	for i, p := range pairs {
		for j := range p {
			out[i] = append(out[i], j)
		}
		slices.Sort(out[i])
	}
	return out, keyed
}

// tie ties items i and j in pairs, but never code to news, see ties.
func tie(items []store.Item, pairs []map[int]bool, i, j int) {
	if i == j || items[i].Code != items[j].Code {
		return
	}
	for _, p := range [][2]int{{i, j}, {j, i}} {
		if pairs[p[0]] == nil {
			pairs[p[0]] = map[int]bool{}
		}
		pairs[p[0]][p[1]] = true
	}
}

// keyTies is the ties a key both items have makes, by both, see ties and, for an
// EIP one of them names in passing, inPassing.
func keyTies(items []store.Item) []map[int]bool {
	n := len(items)
	pairs := make([]map[int]bool, n)
	hub := max(hubLeast, int(math.Ceil(hubShare*float64(n))))
	byKey, passing := map[string][]int{}, map[string][]int{}
	lists := listPages(items)
	for i, it := range roundupThreads(items) {
		for _, k := range keys(it, lists) {
			byKey[k] = append(byKey[k], i)
		}
		if k := inPassing(it); k != "" {
			passing[k] = append(passing[k], i)
		}
	}
	for k, at := range byKey {
		if len(at)+len(passing[k]) > hub {
			continue
		}
		for _, x := range at {
			for _, y := range passing[k] {
				tie(items, pairs, x, y)
			}
		}
		for x := range at {
			for y := x + 1; y < len(at); y++ {
				tie(items, pairs, at[x], at[y])
			}
		}
	}
	return pairs
}

// weighed is each item's words, each weighed by how rare it is among the
// items, and the whole of unit length, nil for an item too short to
// tell or a finding, see itemWords, and without the runs its source
// repeats.
func weighed(items []store.Item) []map[string]float64 {
	words := itemWords(items)
	df := map[string]int{}
	for i, w := range words {
		if len(w) < minWords {
			words[i] = nil
			continue
		}
		for k := range w {
			df[k]++
		}
	}
	out := make([]map[string]float64, len(items))
	for i, w := range words {
		if w == nil {
			continue
		}
		v := make(map[string]float64, len(w))
		sum := 0.0
		for k := range w {
			// Smoothed, so a word every item has still counts a little,
			// and two items alone can be compared.
			idf := 1 + math.Log(float64(len(items)+1)/float64(df[k]+1))
			v[k] = idf
			sum += idf * idf
		}
		if sum == 0 {
			continue
		}
		norm := math.Sqrt(sum)
		for k := range v {
			v[k] /= norm
		}
		out[i] = v
	}
	return out
}

// cosine is the cosine of two vectors of unit length, 0 when either is
// nil.
func cosine(a, b map[string]float64) float64 {
	if len(a) > len(b) {
		a, b = b, a
	}
	dot := 0.0
	for k, x := range a {
		dot += x * b[k]
	}
	return dot
}

// threadPages is the most pages a thread's posts can link between them
// and still be one piece of news: the report, the release, the post.
const threadPages = 1

// roundupThreads is items with Continues taken off the posts of every
// thread that links more than threadPages pages, a recap of several
// pieces of news in one thread. Tied post to post, it would chain every
// story it links into one, the way a roundup article would. A thread of
// one piece of news, its first post and the reply with the link, stays
// one, and a recap's posts stand apart as they did before threads were
// tied. A post Tim bookmarked stays with the one it answers, whatever the
// two link. items itself is not changed.
func roundupThreads(items []store.Item) []store.Item {
	byPost := map[string]int{}
	for i, it := range items {
		if k := PageKey(it.URL); k != "" {
			byPost[k] = i
		}
	}
	// first is the first post of the thread item i is in, within the
	// items, as far as Continues leads, at most len(items) steps.
	first := func(i int) int {
		for range items {
			j, ok := byPost[PageKey(items[i].Continues)]
			if !ok || j == i {
				break
			}
			i = j
		}
		return i
	}
	threads := map[int][]int{}
	for i, it := range items {
		if it.Continues != "" {
			threads[first(i)] = append(threads[first(i)], i)
		}
	}
	out, cloned := items, false
	for head, posts := range threads {
		pages := map[string]bool{}
		for _, i := range append([]int{head}, posts...) {
			for _, l := range items[i].Links {
				if k := PageKey(l); k != "" && k != PageKey(items[i].URL) {
					pages[k] = true
				}
			}
		}
		if len(pages) <= threadPages {
			continue
		}
		if !cloned {
			out, cloned = slices.Clone(items), true
		}
		for _, i := range posts {
			if j, ok := byPost[PageKey(items[i].Continues)]; !ok || !items[j].Answered {
				out[i].Continues = ""
			}
		}
	}
	return out
}
