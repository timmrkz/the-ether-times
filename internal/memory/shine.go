package memory

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/bubbles"
	"ethertimes/internal/lens"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Shone is a story told by its light: what it told, line by line, the first blurb made of that, and
// how the light went through both spaces.
type Shone struct {
	// Headline is the name of the page the lens lights the most.
	Headline string `json:"headline"`
	Steps    []Lit  `json:"steps"`
	// Blurb is the first blurb, no language model asked.
	Blurb string `json:"blurb"`
	// Written is the writer's paragraph of it, and Sent the user's own of the story.
	Written     string       `json:"written,omitempty"`
	Sent        string       `json:"sent,omitempty"`
	Information lens.Picture `json:"information"`
	Behavior    lens.Picture `json:"behavior"`
	// Learned is from how many stories the user sent and how many pages the light learned.
	Stories int `json:"stories"`
	Pages   int `json:"pages"`
}

// Lit is one line the light told: as it was written, by whom, how sure the light was of it, and how
// much light there was still to tell, both from 0 to 1.
type Lit struct {
	Line string  `json:"line"`
	From string  `json:"from"`
	Sure float64 `json:"sure"`
	Left float64 `json:"left"`
}

// Lenses tells stories by their light. What it learned it learned from briefs before the story's own,
// so a story is never told by what was learned from it. Its zero value with an Information is ready.
type Lenses struct {
	*Information
	mu sync.Mutex
	// of is the web and what was learned, for the brief told last.
	of   string
	web  *lens.Web
	by   lens.Weights
	sent int
	read int
}

// pagesRead is how many pages the light learns from, out of all, as far apart as they come.
const pagesRead = 120

// readCounts is how much a step of a page counts beside one the user sent.
const readCounts = .2

// Shine tells the story of brief. It reads what the app keeps and writes nothing.
func (x *Lenses) Shine(ctx context.Context, st Kept, brief, story string) (Shone, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if _, err := x.Pour(ctx, st); err != nil {
		return Shone{}, err
	}
	b, err := st.Brief(brief)
	if err != nil {
		return Shone{}, err
	}
	i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == story })
	if i < 0 {
		return Shone{}, errors.New("the brief has no such story any more")
	}
	if x.of != brief || x.web == nil {
		if err := x.learn(ctx, st, b); err != nil {
			return Shone{}, err
		}
	}
	own := ownLines(b, b.Stories[i])
	if len(own) == 0 {
		return Shone{}, errors.New("the story has no words left to make a lens of")
	}
	_, step := trace.Start(ctx, "shine a light")
	defer step.End(nil)
	l := x.web.Grind(own)
	written := x.reader(st)
	steps := x.web.Shine(l, x.by)
	out := Shone{Information: x.web.Draw(l, steps), Behavior: x.by.Draw(x.web, steps), Stories: x.sent, Pages: x.read, Steps: []Lit{}}
	for _, s := range steps {
		out.Steps = append(out.Steps, Lit{Line: written(s.Telling), From: s.Of, Sure: s.Chance, Left: s.Left})
	}
	out.Blurb = strings.Join(x.web.Blurb(l, steps, x.by, written), " ")
	if t, ok := x.web.Headline(steps); ok {
		out.Headline = written(t)
	}
	out.Headline = cmp.Or(out.Headline, b.Stories[i].Headline)
	if slices.Contains(b.Order, story) {
		out.Sent = store.ToldAs(brief, &b.Stories[i]).Blurb
	}
	return out, nil
}

// reader gives a line as it was written, and keeps the texts it read.
func (x *Lenses) reader(st Kept) func(bubbles.Telling) string {
	texts := map[string][]string{}
	return func(t bubbles.Telling) string {
		lines, ok := texts[t.Of]
		if !ok {
			lines = x.Written(st, t.Of)[t.Of]
			texts[t.Of] = lines
		}
		if t.Line >= len(lines) {
			return ""
		}
		return lines[t.Line]
	}
}

// learn makes the web as it stood when b was collected, and has the light learn from the briefs sent
// before and the pages that had come in.
func (x *Lenses) learn(ctx context.Context, st Kept, b store.Brief) (err error) {
	ctx, step := trace.Start(ctx, "learn how stories are told")
	defer func() { step.End(err) }()
	web := lens.See(x.Space(), b.Window.To)
	ids, err := st.Briefs()
	if err != nil {
		return err
	}
	var from []lens.Example
	for i := 0; i < web.Pages(); i += max(1, web.Pages()/pagesRead) {
		if e, ok := web.Page(i, readCounts); ok {
			from = append(from, e)
		}
	}
	read := len(from)
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		if id >= b.ID {
			break
		}
		was, err := st.Brief(id)
		if err != nil {
			// A damaged brief teaches nothing.
			continue
		}
		for _, s := range was.Ran() {
			e, ok := web.Sent(lens.Story{Own: ownLines(was, s), Sent: stories.Sentences(store.ToldAs(id, &s).Blurb)})
			if ok {
				from = append(from, e)
			}
		}
	}
	by := web.Learn(from)
	web.LearnCuts(&by, from[read:], x.reader(st))
	x.of, x.web, x.by, x.sent, x.read = b.ID, web, by, len(from)-read, read
	return nil
}

// ownLines is the lines s is made of, those of its items in their order and of what they link to.
func ownLines(b store.Brief, s store.Story) []string {
	var out []string
	for _, id := range s.Items {
		i := slices.IndexFunc(b.Items, func(it store.Item) bool { return it.ID == id })
		if i < 0 {
			continue
		}
		out = append(out, written(keptText{b.Items[i].Title, b.Items[i].Text, b.Items[i].At})...)
		for _, l := range b.Items[i].Linked {
			out = append(out, written(keptText{l.Title, l.Text, time.Time{}})...)
		}
	}
	return out
}
