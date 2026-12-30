package lab

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ethertimes/internal/research"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// links opens the links of stories research read for, those it read, those it left
// and an even draw of those their pages lead to, and keeps the pages whole. The user
// asked on 30 December 2026: "Why aren't we just like reading it, process it, and
// then throw away or ignore the stuff that's like irrelevant or redundant based on
// the memory already accumulated". What of a page is new, which questions it answers,
// when a run could have stopped and which links it could have left are counted from
// the report, as often as the ways of counting change, so the user runs it once.
var links = Test{
	Key: "links", Tab: "Every link",
	Name:    "What would research find if it opened every link?",
	Does:    "Opens every link the research of these stories had, those it read and those it left, and up to 60 more that their pages lead to. It keeps the pages for the report and changes no story.",
	Costs:   "Costs nothing.",
	Seconds: linksSeconds, Cases: linksCases,
	Says: Words{Told: "Opened"}, Head: "Pages",
	Means: "Opened means at least one page could be read. What the pages say about the story is counted from the report, so send one with Report a Problem once the test ended.",
	Try:   tryLinks,
}

const (
	// linksSeconds is reckoned: about 30 links on the longest site of a story, one
	// after the other at 0.4 s as research timed them, and pageApart between.
	linksSeconds = 28
	// sitesAtOnce is how many sites are asked at a time, each for one page at a time.
	sitesAtOnce = 6
	// pageApart is how long a site is left between two pages, and limitedFor how
	// long one that takes no more requests is, once, before it is asked again.
	pageApart  = 500 * time.Millisecond
	limitedFor = 30 * time.Second
	// troubleMost is after how many pages in a row that a site refused, or took
	// slowFrom to give none, it is left alone for the rest of a story. One still
	// limited after limitedFor is at once.
	troubleMost = 3
	slowFrom    = 8 * time.Second
	// readsMost and leftsMost are how many of the links on the pages of roundRead
	// and of roundLeft are opened.
	readsMost = 40
	leftsMost = 20
)

// The rounds a link is opened in.
const (
	// roundRead are those today's research read, roundLeft those the language model
	// noted and it left.
	roundRead = "read"
	roundLeft = "left"
	// roundOfRead is a draw of all others on the pages of roundRead, which the
	// model saw or not and never noted, and roundOfLeft one of those on the pages of
	// roundLeft.
	roundOfRead = "of read"
	roundOfLeft = "of left"
)

// tried is one link of a story and what came of it.
type tried struct {
	Link  string `json:"link"`
	Round string `json:"round"`
	// From is the page that led to it, and Around what that page says there.
	From   string `json:"from,omitempty"`
	Around string `json:"around,omitempty"`
	// Page is the name of the file that holds its page, empty where none opened,
	// Failed is why, and Left that its site was not asked any more.
	Page   string `json:"page,omitempty"`
	Failed string `json:"failed,omitempty"`
	Left   bool   `json:"left,omitempty"`
}

// page is what was read, as research is given it.
type page struct {
	Link  string    `json:"link"`
	At    time.Time `json:"at"`
	Ms    int64     `json:"ms"`
	Title string    `json:"title,omitempty"`
	// Text is what research reads of it now, and Whole all the reader has. Where Text
	// is the start of Whole it is left out, and Start is how many letters it has.
	Text    string    `json:"text,omitempty"`
	Start   int       `json:"start,omitempty"`
	Whole   string    `json:"whole,omitempty"`
	Links   []string  `json:"links,omitempty"`
	Said    []string  `json:"said,omitempty"`
	Day     time.Time `json:"day,omitzero"`
	Paywall bool      `json:"paywall,omitempty"`
}

// linksOf is the file of a case: the story's research as it stood, what became of its
// links, and of how many the two draws were made.
type linksOf struct {
	Brief    string          `json:"brief"`
	Story    string          `json:"story"`
	Research *store.Research `json:"research"`
	Links    []tried         `json:"links"`
	Drawn    map[string]int  `json:"drawn"`
}

func tryLinks(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
	if l.Read == nil {
		return Outcome{}, errors.New("this build reads no pages")
	}
	if l.failed == nil {
		l.failed = map[string]string{}
	}
	is := linksOf{Brief: a.Brief, Story: a.Story.ID, Research: a.Story.Found(), Drawn: map[string]int{}}
	seen := map[string]bool{}
	// fresh are those of all that are a page's and not asked for yet, each once.
	fresh := func(all []tried) []tried {
		var out []tried
		for _, o := range all {
			if o.Link = research.LinkToRead(o.Link); o.Link != "" && !seen[o.Link] {
				seen[o.Link] = true
				out = append(out, o)
			}
		}
		return out
	}
	var ask []tried
	for _, r := range is.Research.Trail {
		o := tried{Link: r.Link, Round: roundRead}
		if r.Lead != nil {
			o.From = r.Lead.From
		}
		ask = append(ask, o)
	}
	for _, f := range is.Research.Frontier {
		ask = append(ask, tried{Link: f.Link, Round: roundLeft, From: f.From})
	}
	trouble := map[string]int{}
	on, err := l.open(ctx, fresh(ask), trouble)
	if err != nil {
		return Outcome{}, err
	}
	is.Links = on.all
	ask = nil
	for _, draw := range []struct {
		of, as string
		most   int
	}{{roundRead, roundOfRead, readsMost}, {roundLeft, roundOfLeft, leftsMost}} {
		// Drawn by nothing a link says, so any rule for choosing among links can be
		// tried on them later.
		further := fresh(on.further[draw.of])
		slices.SortStableFunc(further, func(x, y tried) int { return cmp.Compare(hashed(x.Link), hashed(y.Link)) })
		is.Drawn[draw.as] = len(further)
		for _, o := range further[:min(len(further), draw.most)] {
			o.Round = draw.as
			ask = append(ask, o)
		}
	}
	if on, err = l.open(ctx, ask, trouble); err != nil {
		return Outcome{}, err
	}
	is.Links = append(is.Links, on.all...)
	body, err := json.Marshal(is)
	if err != nil {
		return Outcome{}, err
	}
	if err := l.Store.KeepLabFile(fmt.Sprintf("story-%d", a.Case.No), body); err != nil {
		return Outcome{}, fmt.Errorf("its links could not be kept: %w", err)
	}
	read := 0
	for _, o := range is.Links {
		if o.Page != "" {
			read++
		}
	}
	out := Outcome{Came: Told, Said: fmt.Sprintf("%d of %d", read, len(is.Links))}
	if read == 0 {
		return out, errors.New("none of its pages could be read")
	}
	return out, nil
}

// hashed is the place of a link in an even draw, the same at every run, and the name
// of its page's file.
func hashed(link string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(link))
	return fmt.Sprintf("%016x", h.Sum64())
}

// tries is links tried, in their order, and where the pages of each round lead to.
type tries struct {
	all     []tried
	further map[string][]tried
}

// open opens ask, sitesAtOnce sites at a time and one page at a time of each. trouble
// is how many pages in a row a site refused, see troubleMost.
func (l *Lab) open(ctx context.Context, ask []tried, trouble map[string]int) (tries, error) {
	out := tries{slices.Clone(ask), map[string][]tried{}}
	var sites []string
	of := map[string][]int{}
	for i, o := range ask {
		site := siteOf(o.Link)
		if of[site] == nil {
			sites = append(sites, site)
		}
		of[site] = append(of[site], i)
	}
	// The sites with the most links go first, so none is left alone at the end.
	slices.SortStableFunc(sites, func(a, b string) int { return cmp.Compare(len(of[b]), len(of[a])) })
	type got struct {
		all     []tried
		leads   [][]tried
		trouble int
	}
	return out, stories.SideBySide(ctx, sitesAtOnce, func(i int) (func(context.Context) got, bool) {
		if i >= len(sites) {
			return nil, false
		}
		g := got{trouble: trouble[sites[i]]}
		var failed []string
		for _, at := range of[sites[i]] {
			g.all, failed = append(g.all, ask[at]), append(failed, l.failed[ask[at].Link])
		}
		return func(ctx context.Context) got {
			for j := range g.all {
				var leads []tried
				if failed[j] != "" {
					g.all[j].Failed = failed[j]
				} else if ctx.Err() == nil {
					leads = l.openOne(ctx, &g.all[j], &g.trouble)
				}
				g.leads = append(g.leads, leads)
			}
			return g
		}, true
	}, func(i int, g got) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		trouble[sites[i]] = g.trouble
		for j, at := range of[sites[i]] {
			o := g.all[j]
			out.all[at] = o
			out.further[o.Round] = append(out.further[o.Round], g.leads[j]...)
			if o.Failed != "" {
				l.failed[o.Link] = o.Failed
			}
		}
		return nil
	})
}

// openOne opens o, or takes its page from an earlier case or run, and gives where it
// leads to. trouble is how many pages in a row its site refused.
func (l *Lab) openOne(ctx context.Context, o *tried, trouble *int) []tried {
	name := "page-" + hashed(o.Link)
	var p page
	if body, err := l.Store.LabFile(name); err != nil || json.Unmarshal(body, &p) != nil || p.Link != o.Link {
		if *trouble >= troubleMost {
			o.Left = true
			return nil
		}
		began := l.Store.Now()
		p, err = l.read(ctx, o.Link)
		if errors.Is(err, sources.ErrLimited) && l.wait(ctx, limitedFor) == nil {
			p, err = l.read(ctx, o.Link)
		}
		if err != nil {
			o.Failed = err.Error()
			switch {
			case errors.Is(err, sources.ErrLimited):
				*trouble = troubleMost
			case errors.Is(err, sources.ErrRefused) || l.Store.Now().Sub(began) >= slowFrom:
				*trouble++
			default:
				// It answered, if with nothing to read.
				*trouble = 0
			}
			_ = l.wait(ctx, pageApart)
			return nil
		}
		_ = l.wait(ctx, pageApart)
		*trouble = 0
		body, err := json.Marshal(p)
		if err == nil {
			err = l.Store.KeepLabFile(name, body)
		}
		if err != nil {
			o.Failed = "it could not be kept: " + err.Error()
			return nil
		}
	}
	o.Page = name
	var leads []tried
	for i, link := range p.Links {
		lead := tried{Link: link, From: o.Link}
		if i < len(p.Said) {
			lead.Around = p.Said[i]
		}
		leads = append(leads, lead)
	}
	return leads
}

// read reads the page at link. A fault in a reader costs that page alone.
func (l *Lab) read(ctx context.Context, link string) (is page, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("the page could not be taken apart: %v", v)
		}
	}()
	began := l.Store.Now()
	p, err := l.Read(ctx, link)
	if err != nil {
		return page{}, err
	}
	is = page{Link: link, At: began, Ms: l.Store.Now().Sub(began).Milliseconds(), Title: p.Title, Text: p.Text, Whole: p.Whole, Links: p.Links, Said: p.Said, Day: p.At, Paywall: p.Paywall}
	if strings.HasPrefix(is.Whole, is.Text) && is.Whole != "" {
		is.Start, is.Text = utf8.RuneCountInString(is.Text), ""
	}
	return is, nil
}

func (l *Lab) wait(ctx context.Context, d time.Duration) error {
	if l.Wait != nil {
		return l.Wait(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func siteOf(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return link
	}
	return u.Host
}
