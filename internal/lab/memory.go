package lab

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/engine/runes"
	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A memory is every sentence the app read, kept as a fact or sent, each with
// its point, so that a question finds the few sentences closest to it in
// meaning, and by its words. The app's archive has one page for each article
// and searches it by words alone. On 53 questions asked by hand over the briefs
// of 10 to 24 December 2026, of which 29 had an answer in them, that way had
// the answer among its first five for 18 and sentences by meaning for 26.
type memory struct {
	said   []sentence
	points [][]float32
	// took is how long the points took to make.
	took time.Duration
}

// sentence is one of the memory. head is the title it stood under, which it is
// read with, since "It lost $1.6 million" alone says of nobody what they lost.
type sentence struct {
	words, head, page, kind string
	// brief is the brief it came with, and day the day of that.
	brief string
	day   time.Time
	// story is the story whose research kept it or whose blurb it is, and
	// items is the item it stands in.
	story, item string
}

func (s sentence) read() string {
	if s.head == "" || strings.HasPrefix(s.words, runes.Prefix(s.head, 40)) {
		return s.words
	}
	return s.head + " | " + s.words
}

const (
	// sentencesOf is the most sentences of one item, its first ones, which say
	// what it is about.
	sentencesOf = 12
	// headLong and sentenceLong are the most letters of a title and of a
	// sentence read with it.
	headLong     = 90
	sentenceLong = 500
	// pointsAt is how many sentences the embedding model is asked at once.
	pointsAt = 256
	// byMeaning and byWords are how many finds of each way are read, and
	// ofPage the most of one page by meaning, so one article does not fill
	// them. Together they had the answer to 28 of the 29 questions.
	byMeaning = 5
	byWords   = 3
	ofPage    = 2
)

// sentenceTask is the instruction a question gets for its point. A sentence of
// the memory gets none, as the model's maker asks.
const sentenceTask = "Instruct: Given a question, find the sentences that answer it\nQuery: "

// remembered is every sentence of briefs, each once. GitHub's own pages are
// left out: on long files of repositories meaning found no more than words.
func remembered(briefs []store.Brief) []sentence {
	var out []sentence
	seen := map[string]bool{}
	add := func(s sentence) {
		s.words = runes.Prefix(strings.Join(strings.Fields(s.words), " "), sentenceLong)
		if len(strings.Fields(s.words)) < 4 || seen[s.read()] {
			return
		}
		seen[s.read()] = true
		out = append(out, s)
	}
	for _, b := range briefs {
		day := b.Window.To
		for _, it := range b.Items {
			if strings.HasPrefix(it.URL, "https://github.com/") {
				continue
			}
			from := sentence{head: runes.Prefix(it.Title, headLong), page: it.URL, kind: "news", brief: b.ID, day: day, item: it.ID}
			for _, w := range firstOf(append([]string{it.Title}, stories.Sentences(it.Text)...), sentencesOf) {
				from.words = w
				add(from)
			}
		}
		for _, s := range b.Stories {
			if f := s.Found(); f != nil {
				for _, f := range f.Facts {
					add(sentence{words: f.Words(), page: f.Page, kind: f.Kind, brief: b.ID, day: day, story: s.ID})
				}
			}
			if d, ok := s.Chosen(); ok && b.Out() && slices.Contains(b.Order, s.ID) {
				for _, w := range stories.Sentences(d.Blurb) {
					add(sentence{words: w, head: runes.Prefix(d.Headline, headLong), page: "brief " + b.ID, kind: "brief", brief: b.ID, day: day, story: s.ID})
				}
			}
		}
	}
	return out
}

func firstOf[T any](s []T, n int) []T { return s[:min(len(s), n)] }

// memorise makes the memory of the briefs of the store, once a run.
func (l *Lab) memorise(ctx context.Context) (*memory, error) {
	if l.memory != nil {
		return l.memory, nil
	}
	if l.Embed == nil {
		return nil, errors.New("this test needs the embedding model, which Settings fetches")
	}
	ids, err := l.Store.Briefs()
	if err != nil {
		return nil, err
	}
	var briefs []store.Brief
	for _, id := range ids {
		b, err := l.Store.Brief(id)
		if err != nil {
			return nil, err
		}
		briefs = append(briefs, b)
	}
	m := &memory{said: remembered(briefs)}
	began := l.Store.Now()
	for part := range slices.Chunk(m.said, pointsAt) {
		texts := make([]string, len(part))
		for i, s := range part {
			texts[i] = s.read()
		}
		points, err := l.Embed(ctx, texts)
		if err != nil {
			return nil, err
		}
		if len(points) != len(texts) {
			return nil, fmt.Errorf("the embedding model gave %d points for %d sentences", len(points), len(texts))
		}
		m.points = append(m.points, points...)
	}
	m.took = l.Store.Now().Sub(began)
	l.memory = m
	return m, nil
}

// A recall is the part of a memory there was before a brief, searched by words
// too. It leaves out what came later rather than passing over it, since a
// search by words looks at no more than its best hundred.
type recall struct {
	memory
	words *research.Archive
}

// before is what m had before the brief id began.
func (m *memory) before(id string) *recall {
	r := &recall{}
	for i, s := range m.said {
		if s.brief < id {
			r.said, r.points = append(r.said, s), append(r.points, m.points[i])
		}
	}
	r.words = research.Join(research.PartOf(func(yield func(research.Page) bool) {
		for i, s := range r.said {
			// A sentence is a page of its own here, known by its number.
			if !yield(research.Page{Link: strconv.Itoa(i), Title: s.head, Text: s.words}) {
				return
			}
		}
	}))
	return r
}

// find is the sentences closest to question, whose point is at: byMeaning of
// them by meaning, the closest first, and then byWords by words. own says a
// sentence is the story's, which it has already.
func (r *recall) find(question string, at []float32, own func(sentence) bool) []sentence {
	type near struct {
		i     int
		close float32
	}
	all := make([]near, 0, len(r.points))
	for i, p := range r.points {
		var sum float32
		for j := range min(len(p), len(at)) {
			sum += p[j] * at[j]
		}
		all = append(all, near{i, sum})
	}
	slices.SortStableFunc(all, func(a, b near) int { return cmp.Compare(b.close, a.close) })
	var out []int
	from := map[string]int{}
	for _, n := range all {
		if len(out) == byMeaning {
			break
		}
		if s := r.said[n.i]; from[s.page] < ofPage && !own(s) {
			from[s.page]++
			out = append(out, n.i)
		}
	}
	for _, p := range r.words.Search(question, byWords, func(p research.Page) bool {
		i, err := strconv.Atoi(p.Link)
		return err != nil || own(r.said[i])
	}) {
		if i, err := strconv.Atoi(p.Link); err == nil && !slices.Contains(out, i) {
			out = append(out, i)
		}
	}
	found := make([]sentence, len(out))
	for k, i := range out {
		found[k] = r.said[i]
	}
	return found
}
