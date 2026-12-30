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
	Seconds: linksSeconds, Cases: linksCases, Reads: true,
	Says: Words{Told: "Opened"}, Head: "Pages",
	Means: "Opened means at least one page could be read. What the pages say about the story is counted from the report, so send one with Report a Problem once the test ended, before you update to another build. Run again asks only for the pages that are missing. Gone is a place kept for a story of 30 December that was not needed.",
	Try:   tryLinks,
}

const (
	// linksSeconds is reckoned on the 33 stories of 28 and 29 December with each page
	// at 0.4 s, as research timed them: 36 s a story, 46 with GitHub's limit spent.
	linksSeconds = 40
	// sitesAtOnce is how many sites are asked at a time, each for one page at a time.
	sitesAtOnce = 6
	// pageApart is how long a site is left between two pages, and limitedFor how
	// long one that takes no more requests is, once, before it is asked again.
	// Limited still, no story asks it for limitedRest: the user's own Collect lives on
	// the same requests.
	pageApart   = 500 * time.Millisecond
	limitedFor  = 30 * time.Second
	limitedRest = 10 * time.Minute
	// troubleMost is after how many pages in a row that a site refused, or took
	// slowFrom to give none, it is left alone for the rest of a story.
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
		l.failed, l.limited = map[string]string{}, map[string]time.Time{}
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
	refused := map[string]int{}
	on, err := l.open(ctx, fresh(ask), refused)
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
	if on, err = l.open(ctx, ask, refused); err != nil {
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

// open opens ask, sitesAtOnce sites at a time and one page at a time of each. refused
// is how many pages in a row a site refused, see troubleMost.
func (l *Lab) open(ctx context.Context, ask []tried, refused map[string]int) (tries, error) {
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
	// The sites with the most links go first, so the longest begins at once.
	slices.SortStableFunc(sites, func(a, b string) int { return cmp.Compare(len(of[b]), len(of[a])) })
	type got struct {
		all     []tried
		leads   [][]tried
		trouble trouble
	}
	return out, stories.SideBySide(ctx, sitesAtOnce, func(i int) (func(context.Context) got, bool) {
		if i >= len(sites) {
			return nil, false
		}
		g := got{trouble: trouble{refused: refused[sites[i]], limited: l.Store.Now().Before(l.limited[sites[i]])}}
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
		refused[sites[i]] = g.trouble.refused
		if g.trouble.limited && !l.Store.Now().Before(l.limited[sites[i]]) {
			l.limited[sites[i]] = l.Store.Now().Add(limitedRest)
		}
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

// trouble is what a site gave of late: how many pages in a row it refused, and whether
// it takes no more requests.
type trouble struct {
	refused int
	limited bool
}

// openOne opens o, or takes its page from an earlier case or run, and gives where it
// leads to. site is the trouble with its site.
func (l *Lab) openOne(ctx context.Context, o *tried, site *trouble) []tried {
	name := "page-" + hashed(o.Link)
	var p page
	if body, err := l.Store.LabFile(name); err != nil || json.Unmarshal(body, &p) != nil || p.Link != o.Link {
		if site.limited || site.refused >= troubleMost {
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
				site.limited = true
			case errors.Is(err, sources.ErrRefused) || l.Store.Now().Sub(began) >= slowFrom:
				site.refused++
			default:
				// It answered, if with nothing to read.
				site.refused = 0
			}
			_ = l.wait(ctx, pageApart)
			return nil
		}
		_ = l.wait(ctx, pageApart)
		site.refused = 0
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

// place is where a story is found.
type place struct{ Brief, Story string }

// nth is the story c means by its place alone, among those of its day no case of t
// names. The list is kept and only ever added to, so research that ends while the
// test runs moves no story, and one that ended since is there at the next press.
func (l *Lab) nth(t Test, c Case) (place, error) {
	name := "day-" + c.Brief
	var all []place
	body, err := l.Store.LabFile(name)
	if err != nil {
		return place{}, err
	}
	if json.Unmarshal(body, &all) != nil {
		all = nil
	}
	now, err := l.researched(t, c.Brief)
	if err != nil {
		return place{}, err
	}
	had := len(all)
	for _, p := range now {
		if !slices.ContainsFunc(all, func(o place) bool { return o.Story == p.Story }) {
			all = append(all, p)
		}
	}
	if len(all) > had {
		if body, err = json.Marshal(all); err != nil {
			return place{}, err
		}
		if err := l.Store.KeepLabFile(name, body); err != nil {
			return place{}, err
		}
	}
	if c.Nth < 1 || c.Nth > len(all) {
		return place{}, errors.New("that day has no more researched stories")
	}
	return all[c.Nth-1], nil
}

// researched are the stories research read pages for in the briefs of day, one of
// which may have a number after it, by their IDs.
func (l *Lab) researched(t Test, day string) ([]place, error) {
	briefs, err := l.Store.Briefs()
	if err != nil {
		return nil, err
	}
	var all []place
	for _, id := range briefs {
		if id != day && !strings.HasPrefix(id, day+"-") {
			continue
		}
		b, err := l.Store.Brief(id)
		if err != nil {
			return nil, err
		}
		for _, s := range b.Stories {
			had := func(o string) bool { return o == s.ID }
			if f := s.Found(); f != nil && len(f.Trail) > 0 &&
				!slices.ContainsFunc(t.Cases, func(o Case) bool { return had(o.Story) }) &&
				!slices.ContainsFunc(all, func(o place) bool { return had(o.Story) }) {
				all = append(all, place{id, s.ID})
			}
		}
	}
	slices.SortFunc(all, func(a, b place) int { return cmp.Compare(a.Story, b.Story) })
	return all, nil
}
