package stories

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"ethertimes/engine/reader"
	"ethertimes/engine/runes"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Grouping by meaning, beside the ties of keys and words, as Tim asked
// on 15 December 2026: two items that tell one piece of news in their
// own words share few words, and the embedding model puts them close
// together. The two kinds of tie feed one clustering, see Plan's near.

// Embed gives each text its point, of unit length, see engine.Embed.
// Each text carries its instruction, see Meant.
type Embed func(ctx context.Context, texts []string) ([][]float32, error)

// Read marks in each of sentences the words that fit question best and says how sure it is
// that they answer it, in the order given, see engine.Reading. It puts a sentence forward
// and never settles a question.
type Read func(ctx context.Context, question string, sentences []string) ([]reader.Mark, error)

// The instructions the embedding model is given, as its maker asks:
// Instruct, the task, then Query and the text. eventTask is grouping's,
// and both texts of a pair get it, since neither is the question.
// topicTask is the one that asks what a text is about, see aside.go.
// pagesTask and answerTask are research's, given to the story's news and to
// a question alone: what is known of a page is their answer, and gets none.
const (
	eventTask  = "Instruct: Find the news items that report the same event\nQuery:"
	topicTask  = "Instruct: Decide whether this news is about cryptocurrency, blockchains or Ethereum\nQuery:"
	pagesTask  = "Instruct: Given a news story, find the web pages that tell more about it\nQuery: "
	answerTask = "Instruct: Given a question, find the web pages that answer it\nQuery: "
)

// meaningRunes is the most of a text that is embedded, about 600
// tokens: what an item is about is said at its start.
const meaningRunes = 2400

// Meant is text as the embedding model is asked about it for task: the
// instruction, then the text's start.
func Meant(task, text string) string { return task + runes.Prefix(text, meaningRunes) }

// SameEvent is text as it is asked about when what matters is whether
// two texts tell the same news, as grouping asks.
func SameEvent(text string) string { return Meant(eventTask, text) }

// PagesOn is a story's news as it is asked about when what matters is which
// pages tell more about it, as research asks before it opens one.
func PagesOn(news string) string { return Meant(pagesTask, news) }

// PagesThatAnswer is a question as it is asked about when what matters is
// which pages answer it.
func PagesThatAnswer(question string) string { return Meant(answerTask, question) }

// meaningTie is the cosine of two items' points from which they are
// tied. Measured on the first runs on the Mac, 15 December 2026: pairs
// at 0.75 and more were the same news retold, and pairs from 0.70 news
// of one theme, like Bitcoin's exposed coins or Ethereum's move to
// post-quantum keys. Tim chose themes, since stories may rather be too
// wide than too narrow and he splits them by hand. The log names the
// pairs of items around it, see Result.Pairs.
const meaningTie = 0.70

// sameNews is the cosine from which two items' points are the same news
// retold, and tie the way a key or their words do, in a chain. Below it,
// from meaningTie, a theme ties only to the first item of a story, see
// Plan, but for two items of one incident, see oneIncident. Measured on 20 December 2026 by grouping again the briefs of 18
// and 19 December with the cosines their log named: chained from 0.80 on,
// as few pairs of 0.80 or more stood in two stories as when every
// meaning tie chained, 11 of 360 and 2 of 159, and the largest story was
// 57 and 30 items, not 138 and 145. Chained from 0.75 on, Coinbase's
// tokenized ETFs and Hegotá's post-quantum accounts still made one story
// of 59.
const sameNews = 0.80

// nearSteps are the cosines Result.Near counts the pairs of items from.
var nearSteps = [...]float32{0.70, 0.75, 0.80, 0.85, 0.90}

// meaningText is what an item is embedded from: its title and its text, on one
// line, as every cosine here was measured.
func meaningText(it store.Item) string {
	if it.Title == "" {
		return it.OneLine()
	}
	return it.Title + "\n" + it.OneLine()
}

// asksOf is what the embedding model is asked about it: its text for
// grouping, event, and for an item that names nothing of crypto its
// text for what it is about, topic, each "" when it is asked none. A
// regulator's item is about what its words say, see silent. A
// finding is asked nothing: it is numbers of a dashboard, told by its
// place. Grouping asks these, and so does Ahead while the sources are
// read, so the two ask the same texts and the points of one are the
// other's.
func asksOf(it store.Item) (event, topic string) {
	if it.Kind == "finding" {
		return "", ""
	}
	text := meaningText(it)
	if CryptoWords(it) || sources.Official(it.URL) {
		return SameEvent(text), ""
	}
	return SameEvent(text), Meant(topicTask, text)
}

// meanings is what the embedding model said of a brief's items: the
// point of each for grouping, event, and of those that name nothing of
// crypto for what they are about, topic, by item ID, and the centres of
// the examples, nil when no item needed them. Kept is how many of the
// points were kept from before rather than asked, and Unkept why the
// points kept could not be read, or the points could not be kept for the
// next time, for the log.
type meanings struct {
	event, topic map[string][]float32
	centres      *poles
	kept         int
	unkept       string
}

// meaningsOf gives the points of every item of b that has one. The
// points are kept in b's folder, store.Points, each by the hash of the
// text as the model was asked it, so an item whose text changed is asked
// again, and a restart, which comes between nearly every two Collects,
// loses none, as Tim asked on 15 December 2026. It asks embed, in one
// call, of the texts with no point kept by embedder, and keeps the points
// of b's texts again, and none of the texts b no longer has: each item's
// point for grouping, and for an item that names nothing of crypto its
// point for what it is about, with the examples it is held against, see
// aside.go. before is the stories of recent briefs b's are held against,
// whose items need a point too, see retold. A brief starts with the
// points of the one before it, so those are asked once, in their own.
func meaningsOf(ctx context.Context, st *store.Store, b *store.Brief, before []earlier, embed Embed, embedder string) (meanings, error) {
	// Each text asked is told where its point goes, the item's ID in
	// into, or nil for an example.
	type place struct {
		into map[string][]float32
		id   string
	}
	m := meanings{event: map[string][]float32{}, topic: map[string][]float32{}}
	var all []place
	var texts []string
	add := func(into map[string][]float32, id, text string) {
		texts = append(texts, text)
		all = append(all, place{into, id})
	}
	unworded := false
	for _, it := range b.Items {
		event, topic := asksOf(it)
		if event == "" {
			continue
		}
		add(m.event, it.ID, event)
		if topic == "" {
			continue
		}
		unworded = true
		add(m.topic, it.ID, topic)
	}
	if unworded {
		for _, text := range topicExamples.texts() {
			add(nil, "", text)
		}
	}
	for _, t := range before {
		for _, it := range t.items {
			if event, _ := asksOf(it); event != "" {
				add(m.event, it.ID, event)
			}
		}
	}
	kept, err := st.Points(b.ID)
	if err != nil {
		// Points that cannot be read are asked again.
		m.unkept = "the points kept could not be read: " + err.Error()
	}
	if err != nil || kept.Model != embedder || kept.Of == nil {
		// Another embedder's points mean nothing to this one.
		kept = store.Points{Model: embedder, Of: map[[32]byte][]float32{}}
	}
	points, keep, held, err := known(ctx, embed, texts, kept.Of)
	if err != nil {
		return meanings{}, err
	}
	m.kept = held
	asked := len(keep) - held
	gone := len(kept.Of) - held
	var examples [][]float32
	for i, a := range all {
		if a.into == nil {
			examples = append(examples, points[i])
			continue
		}
		a.into[a.id] = points[i]
	}
	if unworded {
		m.centres = topicExamples.poles(examples)
	}
	if asked > 0 || gone > 0 {
		// A brief that went out meanwhile is grouped no more, and keeps
		// no points.
		kept.Of = keep
		err := st.WritePoints(b.ID, kept)
		if err != nil && !errors.Is(err, store.ErrOut) && !errors.Is(err, store.ErrEarlier) {
			m.unkept = "the points could not be kept: " + err.Error()
		}
	}
	return m, nil
}

// meantFor is Plan's meant over the items of b, by their points: the
// cosine of two items' points, which ties them from meaningTie on, see
// Plan. nil when no item has a point.
func meantFor(b *store.Brief, points map[string][]float32) func(i, j int) float32 {
	if len(points) == 0 {
		return nil
	}
	of := make([][]float32, len(b.Items))
	for i, it := range b.Items {
		of[i] = points[it.ID]
	}
	return func(i, j int) float32 { return Dot(of[i], of[j]) }
}

// nearCounts counts the pairs of items of b at each of nearSteps, and
// names those at the first step or closer, each as the IDs of its items
// and their cosine, the closest first.
func nearCounts(b *store.Brief, points map[string][]float32) ([]int, []string) {
	counts := make([]int, len(nearSteps))
	var ids []string
	var ps [][]float32
	for _, it := range b.Items {
		if p := points[it.ID]; p != nil {
			ids, ps = append(ids, it.ID), append(ps, p)
		}
	}
	type pair struct {
		name string
		c    float32
	}
	var pairs []pair
	for i := range ps {
		for j := i + 1; j < len(ps); j++ {
			c := Dot(ps[i], ps[j])
			for k, step := range nearSteps {
				if c >= step {
					counts[k]++
				}
			}
			if c >= nearSteps[0] && len(pairs) < maxPairs {
				pairs = append(pairs, pair{fmt.Sprintf("%s %s %.2f", ids[i], ids[j], c), c})
			}
		}
	}
	slices.SortStableFunc(pairs, func(x, y pair) int { return cmp.Compare(y.c, x.c) })
	names := make([]string, len(pairs))
	for i, p := range pairs {
		names[i] = p.name
	}
	return counts, names
}

// maxPairs is the most pairs one log line names, so a day of near
// copies cannot make it huge: about 40 KB.
const maxPairs = 1000

// Dot is the cosine of two points of unit length, 0 when either is
// missing or they differ in length.
func Dot(a, b []float32) float32 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
