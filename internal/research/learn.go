package research

import (
	"cmp"
	"net/url"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// What the runs before teach a run about where to look. Of the 961 pages
// research chose for the stories of the briefs until 24 December 2026, 430
// gave nothing and 114 a fact the wording that ran told, and no run knew of
// the ones before it. What pays is read from the briefs themselves, how
// each page was found and what the story went out with, so nothing is kept
// beside them and it is learned again after every brief. See
// docs/decisions/2026-12-25-research-learns-which-pages-pay-off.md.

// Learned is what the briefs of the last store.ProbationBriefs teach
// research. Its zero value and nil know nothing yet.
type Learned struct {
	// Briefs is how the pages research chose did in each of the briefs, the
	// newest first, and Forms the same by form of page, see formOf.
	Briefs []Paid
	Forms  []Paid
	// Left are the sites left alone, see siteAsk, in the order of their names.
	Left []string
	// Weights is what the briefs teach of what each thing known of a page
	// before it is read is worth, see train, and Trial how it chose on pages
	// it was not trained on. Research uses it only where that was better.
	// Usual is how often a page pays off beside Weights, see state.chance.
	Weights Weights
	Usual   float64
	Trial   Trial
	// Questions are what stories asked, the newest first, no question twice:
	// what a question usually lies near to, see Toolbox.
	Questions []string
}

// usualQuestions is how many of them are kept. Twenty say what is usual about
// as well as four hundred did.
const usualQuestions = 60

// Paid is how many of Pages pages research chose to read paid off: the
// wording that ran tells a fact of theirs that neither the story's headline
// nor its items state, see stories.Brought. Of is the brief, or the form of
// page.
type Paid struct {
	Of          string
	Pages, Paid int
}

// learnedSmooth is how many pages of the usual sort each form is counted
// with, so a form seen three times is no better or worse than any other for
// what one of them gave. Six let the first briefs, with
// a few pages of each form, put a page behind worse ones.
const learnedSmooth = 20

// rate is how often a page of form pays off, never 0, the usual rate for a
// form not seen yet.
func (l *Learned) rate(form string) float64 {
	var all, of Paid
	if l != nil {
		for _, p := range l.Forms {
			all.Pages, all.Paid = all.Pages+p.Pages, all.Paid+p.Paid
			if p.Of == form {
				of = p
			}
		}
	}
	usual := float64(all.Paid+1) / float64(all.Pages+10)
	return (float64(of.Paid) + learnedSmooth*usual) / float64(of.Pages+learnedSmooth)
}

// leaves says the site of link is left alone.
func (l *Learned) leaves(link string) bool { return l != nil && slices.Contains(l.Left, host(link)) }

// leftFor is how long a site that refused twice is left alone after the
// last time, as the user chose on 25 December 2026 over 20 briefs, which was
// too long.
const leftFor = 5 * 24 * time.Hour

// siteAsk is one time a site was asked for a page, and whether it let the
// app in to nothing. A site whose last two asks were refused is left alone
// for leftFor: of the 22 such asks up to 24 December 2026, 21 failed again.
// Then it is asked again, and one more no leaves it alone as long.
type siteAsk struct {
	link    string
	at      time.Time
	refused bool
}

// lesson is what one brief teaches.
type lesson struct {
	brief string
	forms map[string]Paid
	asks  []siteAsk
	// chosen are the pages research chose by meaning, by story.
	chosen [][]example
	// asked are the questions its stories raised.
	asked []string
}

// lessonOf reads what b teaches: of the stories the user took in how the
// pages research chose did, and of every story which sites let it in.
func lessonOf(b store.Brief) lesson {
	out := lesson{brief: b.ID, forms: map[string]Paid{}}
	byID := make(map[string]store.Item, len(b.Items))
	for _, it := range b.Items {
		byID[it.ID] = it
	}
	for i := range b.Stories {
		s := &b.Stories[i]
		found := s.Found()
		if found == nil {
			continue
		}
		for _, q := range found.Questions {
			if q.Own && q.Text != "" {
				out.asked = append(out.asked, q.Text)
			}
		}
		for _, r := range found.Trail {
			if h := host(r.Link); h != "" && !r.At.IsZero() {
				out.asks = append(out.asks, siteAsk{link: r.Link, at: r.At, refused: wasRefused(r)})
			}
		}
		if !slices.Contains(b.Order, s.ID) || !b.Out() && s.State != store.StateAccept {
			continue
		}
		var items []store.Item
		for _, id := range s.Told() {
			if it, ok := byID[id]; ok {
				items = append(items, it)
			}
		}
		brought := stories.Brought(*s, items)
		paid := map[string]bool{}
		for _, f := range found.Facts {
			if brought(f.Words()) {
				for _, link := range append([]string{f.Page}, f.Also...) {
					paid[link] = true
				}
			}
		}
		var chosen []example
		for _, r := range found.Trail {
			// A page nobody could read, a paywall or one that is gone, says
			// nothing of what its like are worth, and the next link takes its
			// place in the turn, see Run.turn.
			if r.Failed != "" || !wasChosen(r, *s, items) {
				continue
			}
			if r.Weighed != nil && r.Weighed.Way == weighedWay && r.Lead != nil {
				chosen = append(chosen, example{known: knownOf(*r.Weighed, r.Lead.Step), paid: paid[r.Link]})
			}
			form := formOf(r.Link)
			p := out.forms[form]
			p.Of = form
			p.Pages++
			if paid[r.Link] {
				p.Paid++
			}
			out.forms[form] = p
		}
		if len(chosen) > 0 {
			out.chosen = append(out.chosen, chosen)
		}
	}
	return out
}

// wasRefused says the site did not let the app in to r's page. A page read
// before 25 December 2026 says so only in the words it failed with.
// One of a repository, a specification or a post is left out there: it was
// asked of an API, whose no is about a key, a limit or that one post.
func wasRefused(r store.Read) bool {
	if r.Refused {
		return true
	}
	asked := slices.Contains([]string{KindCode, KindSpec, KindPost}, KindOf(r.Link))
	return !asked && slices.Contains([]string{"the site answered 403 Forbidden", "the site answered 401 Unauthorized", "the site answered 202 Accepted"}, r.Failed)
}

// wasChosen says research chose r's page itself, among the links it saw or
// from the archive: it is none of the story's own items, no earlier brief,
// nothing the user's note links and nothing it was handed. Before 25
// December 2026 a page does not say how it was found, see store.Read.Lead.
func wasChosen(r store.Read, s store.Story, items []store.Item) bool {
	if r.Lead != nil {
		return r.Lead.Step > 0 && slices.Contains([]string{"", whyLinked, FromArchive}, r.Lead.Why)
	}
	is := func(link string) bool { return clean(link) == r.Link }
	return KindOf(r.Link) != KindBrief && !slices.ContainsFunc(items, func(it store.Item) bool { return is(it.URL) }) &&
		!slices.ContainsFunc(stories.NoteLinks(s.Note), is)
}

// learnedOf is what the lessons teach together, the newest brief first. The
// brief researched, open, teaches only which sites let research in: its
// wordings are still changing. now is when the run starts, for leftFor.
func learnedOf(lessons []lesson, open lesson, now time.Time) *Learned {
	out := &Learned{}
	var asks []siteAsk
	forms := map[string]Paid{}
	for _, l := range lessons {
		of := Paid{Of: l.brief}
		for form, p := range l.forms {
			sum := forms[form]
			forms[form] = Paid{Of: form, Pages: sum.Pages + p.Pages, Paid: sum.Paid + p.Paid}
			of.Pages, of.Paid = of.Pages+p.Pages, of.Paid+p.Paid
		}
		if of.Pages > 0 {
			out.Briefs = append(out.Briefs, of)
		}
		asks = append(asks, l.asks...)
		for _, q := range l.asked {
			if len(out.Questions) < usualQuestions && !slices.Contains(out.Questions, q) {
				out.Questions = append(out.Questions, q)
			}
		}
	}
	for _, p := range forms {
		out.Forms = append(out.Forms, p)
	}
	slices.SortFunc(out.Forms, func(a, b Paid) int { return cmp.Or(cmp.Compare(b.Pages, a.Pages), cmp.Compare(a.Of, b.Of)) })
	asks = append(asks, open.asks...)
	slices.SortFunc(asks, func(a, b siteAsk) int { return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.link, b.link)) })
	// A story queued takes its research into the next brief, so two briefs
	// may tell of one ask.
	asks = slices.CompactFunc(asks, func(a, b siteAsk) bool { return a.link == b.link && a.at.Equal(b.at) })
	refused, last := map[string]int{}, map[string]time.Time{}
	for _, a := range asks {
		site := host(a.link)
		last[site] = a.at
		if a.refused {
			refused[site]++
		} else {
			refused[site] = 0
		}
	}
	for site, n := range refused {
		if n >= 2 && now.Sub(last[site]) < leftFor {
			out.Left = append(out.Left, site)
		}
	}
	slices.Sort(out.Left)
	out.Weights, out.Usual, out.Trial = taught(lessons)
	return out
}

// saidOf is what is known of the page of l before it is read: the words of
// its address and its title when the app has the page, or without one, where
// the address says little, what the page that links it says there. Of the
// story's own item the title alone, which its news was told from.
func (st *state) saidOf(l store.Lead) string {
	title := oneLine(st.items[l.Link].Title, 300)
	switch {
	case title != "" && st.own[l.Link]:
		return title
	case title != "":
		return strings.TrimSpace(addressWords(l.Link) + " " + title)
	case saysLittle(l.Link):
		return strings.TrimSpace(addressWords(l.Link) + " " + l.Said)
	}
	return addressWords(l.Link)
}

// addressWords is the words of a cleaned link's address, its site first.
func addressWords(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return u.Host + " " + strings.Join(strings.FieldsFunc(u.Path, func(r rune) bool { return strings.ContainsRune("-_/%+.", r) }), " ")
}

// saysLittle says the address of a cleaned link does not say what its page
// is about: a post's or an issue's is a number, and others have a word or
// two.
func saysLittle(link string) bool {
	switch formOf(link) {
	case formPost, formIssue:
		return true
	}
	_, path, _ := strings.Cut(addressWords(link), " ")
	return len(stories.Terms(path)) < 3
}

// The forms of page research tells apart as it learns which pay off: what a
// page is, read off its address alone, more closely than KindOf, since an
// article and a list of headlines are both news.
const (
	formRepository = "repository"
	formIssue      = "pull request or issue"
	formFile       = "file of a repository"
	formPost       = "post"
	formProfile    = "profile"
	formThing      = "page of a dashboard"
	formDashboard  = "list of a dashboard"
	formDocs       = "documentation"
	formHome       = "home of a site"
	formList       = "list of headlines"
	formSite       = "page of a site"
	formArticle    = "article"
)

// headings are the parts of a path the name of a list, a coin or a term
// follows, beside those of listPaths.
var headings = []string{"topic", "topics", "glossary", "news-tag", "section", "coin", "coins", "price"}

// formOf is the form of the page at a cleaned link, see formArticle and its
// like. A specification, a forum and a blog are each one form, their kind.
func formOf(link string) string {
	kind := KindOf(link)
	u, err := url.Parse(link)
	if err != nil {
		return kind
	}
	parts := strings.FieldsFunc(strings.ToLower(u.Path), func(r rune) bool { return r == '/' })
	switch kind {
	case KindCode:
		switch {
		case len(parts) <= 2:
			return formRepository
		case slices.Contains([]string{"pull", "pulls", "issues", "commit", "commits"}, parts[2]):
			return formIssue
		}
		return formFile
	case KindPost:
		onX := u.Host == "x.com" || u.Host == "twitter.com"
		if slices.Contains(parts, "status") || !onX && len(parts) >= 2 {
			return formPost
		}
		return formProfile
	case KindDashboard:
		if len(parts) >= 2 {
			return formThing
		}
		return formDashboard
	case KindNews:
		switch {
		case strings.HasPrefix(u.Host, "docs.") || strings.HasPrefix(u.Host, "developer.") || len(parts) > 0 && (parts[0] == "docs" || parts[0] == "developers"):
			return formDocs
		case len(parts) == 0:
			return formHome
		case slices.ContainsFunc(parts, func(p string) bool { return slices.Contains(listPaths, p) || slices.Contains(headings, p) }):
			return formList
		case len(parts) == 1 && !strings.Contains(parts[0], "-"):
			return formSite
		}
		return formArticle
	}
	return kind
}
