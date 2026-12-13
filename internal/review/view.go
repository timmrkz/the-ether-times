package review

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"net/url"
	"slices"
	"strings"
	"time"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The groups of Today's list, in the order it shows them.
const (
	GroupBrief     = "brief"
	GroupUndecided = "undecided"
	GroupLeftOut   = "left out"
	// GroupNone is no group: a story of Tim's own he took back, see
	// store.StateRemoved.
	GroupNone = ""
)

// Group is the group of Today's list a story is in: the brief, when Tim
// accepted it or the votes picked it and he has not decided, left out,
// when he rejected it, the votes left it out, it is covered with
// nothing new or it is not about Ethereum, and undecided for the rest, the close calls and whatever
// the votes have not counted yet.
func Group(s store.Story) string {
	switch {
	case s.State == store.StateRemoved:
		return GroupNone
	case stories.InBrief(s):
		return GroupBrief
	case s.State == store.StateUndecided:
		return GroupUndecided
	case s.State == store.StateReject, s.State == "" && s.Default == store.DefaultLeftOut,
		s.State == "" && s.Covered && !s.Update && s.Judged != "", s.State == "" && s.Elsewhere:
		return GroupLeftOut
	}
	return GroupUndecided
}

// InOrder is the stories of the brief in the order it runs them.
func InOrder(b *store.Brief) []string { return thebrief.InOrder(b) }

// Today is the brief as Today shows it.
type Today struct {
	// Brief is the brief's ID, "" while there is none, and Date its day,
	// as the head of Today says it, see store.Brief's Day.
	Brief string `json:"brief"`
	Date  string `json:"date"`
	// The groups of the list, each in the order it shows them.
	InBrief   []Row `json:"in_brief"`
	Undecided []Row `json:"undecided"`
	LeftOut   []Row `json:"left_out"`
	// Undo and Redo say there is an act to take back and one to do again.
	Undo bool `json:"undo"`
	Redo bool `json:"redo"`
	// Voted names the vote the groups come from, so the window can tell
	// a story a new vote moved from one an act moved.
	Voted string `json:"voted"`
	// Seconds is how long the brief takes to read, and Cap the longest
	// Settings allows, as the head of the preview of the email says it.
	Seconds int `json:"seconds"`
	Cap     int `json:"cap"`
	// Step is how far publishing got, see store.Brief.Step, and Link the
	// brief on the web once it is out.
	Step string `json:"step"`
	Link string `json:"link"`
	// Went is the brief when it went out, or is on its way: Today shows
	// it read only, with its Step and Link, until the next collection
	// opens the next brief.
	Went string `json:"went"`
	// SentAt is when it went out, or goes out when it is scheduled.
	SentAt time.Time `json:"sent_at,omitzero"`
	// Prev and Next are the briefs before and after this one, "" at
	// either end, which the arrows beside the date go
	// to. Earlier says this is not the newest brief: Today shows it read
	// only, like one that went out, and acts on none of it.
	Prev    string `json:"prev"`
	Next    string `json:"next"`
	Earlier bool   `json:"earlier"`
	// View counts the briefs chosen by the arrows or the calendar, so the window
	// drops a Today told before the latest choice. The app sets it.
	View int `json:"view"`
}

// Row is one story in Today's list.
type Row struct {
	ID       string `json:"id"`
	Headline string `json:"headline"`
	// Section is the section's name, "" before the story is judged.
	Section string `json:"section"`
	// Sources is how many sources its items came from.
	Sources int    `json:"sources"`
	Group   string `json:"group"`
	// Number is its place in the brief, from 1, 0 out of it.
	Number int `json:"number"`
	// Update and Covered say it was in a recent brief, and came back
	// with something new or did not.
	Update  bool `json:"update"`
	Covered bool `json:"covered"`
	// Status is the one line the story's pane opens with: its section and
	// how many editors picked it.
	Status string `json:"status"`
	// Accepted and Rejected say Tim decided it, against the default or
	// with it.
	Accepted bool `json:"accepted"`
	Rejected bool `json:"rejected"`
	// Seconds is how long its wording takes to read, 0 before it is
	// drafted, and Drafted says it has a wording.
	Seconds int `json:"seconds"`
	// Find is what Today's search looks in: its headlines, its blurb,
	// the titles of its items, who wrote them and the sources they came
	// from.
	Find    string `json:"find"`
	Drafted bool   `json:"drafted"`
	// Own is a story Tim added himself, see store.Story.Own.
	Own bool `json:"own"`
	// Data is a story told from a dashboard's numbers, its items the
	// findings of a walk, whose mark is blue.
	Data bool `json:"data"`
	// ToDraft says the drafting after a collection drafts it, by the
	// rule of stories.ToDraft, for what an act took into the brief.
	ToDraft bool `json:"-"`
}

// Today says how Today shows brief, or an empty Today for "".
func (r *Review) Today(brief string) (Today, error) {
	if brief == "" {
		return Today{InBrief: []Row{}, Undecided: []Row{}, LeftOut: []Row{}}, nil
	}
	b, err := r.Store.Brief(brief)
	if err != nil {
		return Today{}, err
	}
	t := Today{Brief: brief, Date: b.Day().Format("2 January 2006"), Voted: b.Voted, Step: b.Step, Link: b.Link,
		InBrief: []Row{}, Undecided: []Row{}, LeftOut: []Row{}}
	if b.Out() {
		t.Went, t.SentAt = brief, b.SendAt
	}
	if t.Prev, t.Next, t.Earlier, err = r.neighbours(brief); err != nil {
		return Today{}, err
	}
	r.Store.Read(func(d *store.Data) { t.Cap = thebrief.CapOf(d, &b) })
	t.Undo, t.Redo, err = r.Steps(brief)
	if err != nil {
		return Today{}, err
	}
	if t.Went != "" || t.Earlier {
		// Nothing of a brief that was sent, or of an earlier one, is
		// taken back.
		t.Undo, t.Redo = false, false
	}
	sims := simulations(&b)
	names := r.sourceNames()
	byID := map[string]store.Story{}
	for _, s := range b.Stories {
		byID[s.ID] = s
	}
	for n, id := range InOrder(&b) {
		row := rowOf(&b, byID[id], sims, names)
		row.Number = n + 1
		t.Seconds += row.Seconds
		t.InBrief = append(t.InBrief, row)
	}
	when, err := r.rejected(brief)
	if err != nil {
		return Today{}, err
	}
	for _, s := range listed(&b, GroupUndecided, when) {
		t.Undecided = append(t.Undecided, rowOf(&b, s, sims, names))
	}
	for _, s := range listed(&b, GroupLeftOut, when) {
		t.LeftOut = append(t.LeftOut, rowOf(&b, s, sims, names))
	}
	return t, nil
}

// listed is the stories of the list g outside the brief, in the order
// Today shows them. when is the place in the log of each story's last
// reject.
//
// Undecided: the close calls, the most votes first, then the judge's
// score, and the newest story first on a tie. Rejected: what was
// rejected by hand on top, the latest first, so a story rejected is seen
// arriving there, then the rest by the judge's score, see the spec's The
// vote. Then Tim's own order, where he dragged the list: a story it does
// not hold yet stays first, where the list put it, so what arrives is
// seen arriving, and the rest follow in the order he gave them.
func listed(b *store.Brief, g string, when map[string]int64) []store.Story {
	var out []store.Story
	for _, s := range b.Stories {
		if Group(s) == g {
			out = append(out, s)
		}
	}
	if g == GroupUndecided {
		slices.SortStableFunc(out, func(a, b store.Story) int {
			return cmp.Or(cmp.Compare(b.Votes, a.Votes), cmp.Compare(b.Score, a.Score))
		})
	} else {
		slices.SortStableFunc(out, func(a, b store.Story) int {
			return cmp.Or(cmp.Compare(when[b.ID], when[a.ID]),
				cmp.Compare(boolInt(a.Covered && !a.Update), boolInt(b.Covered && !b.Update)), cmp.Compare(b.Score, a.Score))
		})
	}
	hand := b.Hand[g]
	if len(hand) == 0 {
		return out
	}
	at := func(s store.Story) int {
		if i := slices.Index(hand, s.ID); i >= 0 {
			return i
		}
		return -1
	}
	slices.SortStableFunc(out, func(a, b store.Story) int { return cmp.Compare(at(a), at(b)) })
	return out
}

// listIDs is the IDs of ss, in order.
func listIDs(ss []store.Story) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.ID
	}
	return out
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func rowOf(b *store.Brief, s store.Story, sims int, names map[int64]string) Row {
	from := map[int64]bool{}
	data := false
	find := []string{s.Headline}
	for _, it := range b.Items {
		if slices.Contains(s.Items, it.ID) {
			from[it.Source] = true
			data = data || it.Kind == "finding"
			find = append(find, it.Title, it.Author, names[it.Source], siteOf(it.URL))
		}
	}
	row := Row{ID: s.ID, Headline: s.Headline, Section: stories.SectionName(s.Section), Sources: len(from), Group: Group(s),
		Update: s.Update, Covered: s.Covered && !s.Update, Status: status(s, sims),
		Accepted: s.State == store.StateAccept, Rejected: s.State == store.StateReject, Own: s.Own(), Data: data, ToDraft: stories.ToDraft(s)}
	if d, ok := s.Wording(); ok {
		row.Headline, row.Seconds, row.Drafted = d.Headline, thebrief.Seconds(d), true
		find = append(find, d.Headline, d.Blurb)
	} else if s.Own() {
		row.Headline = firstLine(s.Note)
	}
	if s.Own() {
		// Its row is named by its note's first line until Draft words it,
		// and the search finds it by what its row shows.
		find = append(find, firstLine(s.Note))
		for _, link := range stories.NoteLinks(s.Note) {
			find = append(find, siteOf(link))
		}
	}
	row.Find = strings.Join(slices.DeleteFunc(find, func(w string) bool { return w == "" }), " · ")
	return row
}

// firstLine is what a story of Tim's own is called in the list before
// Draft gives it a headline: the first line of his note, cut short, as
// Notes names a note by its first line.
func firstLine(note string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(note), "\n")
	line = strings.Join(strings.Fields(line), " ")
	if r := []rune(line); len(r) > firstLineMost {
		line = strings.TrimSpace(string(r[:firstLineMost])) + "…"
	}
	return line
}

// firstLineMost is how much of the note's first line names a story of
// Tim's own, in letters: a note is often a pasted page, and the row
// needs only its start.
const firstLineMost = 120

// siteOf is the site of a link, without www., "" for none.
func siteOf(link string) string {
	if u, err := url.Parse(link); err == nil {
		return strings.TrimPrefix(u.Host, "www.")
	}
	return ""
}

// sourceNames is the name of every source by its ID.
func (r *Review) sourceNames() map[int64]string {
	names := map[int64]string{}
	r.Store.Read(func(d *store.Data) {
		for _, src := range d.Sources {
			names[src.ID] = src.Name
		}
	})
	return names
}

// status is the line a story's pane opens with.
func status(s store.Story, sims int) string {
	var parts []string
	switch {
	case s.Own() && len(s.Drafts) == 0:
		parts = append(parts, "Your own story, not drafted yet")
	case s.Own():
		parts = append(parts, "Your own story")
	case s.Judged == "":
		parts = append(parts, "Not judged yet")
	case s.Elsewhere:
		parts = append(parts, "Not about Ethereum")
	case s.Covered && !s.Update:
		parts = append(parts, "In a recent brief, nothing new")
	case s.Covered:
		parts = append(parts, "In a recent brief")
	case sims == 0:
		parts = append(parts, "Not picked by any editor yet")
	default:
		parts = append(parts, fmt.Sprintf("Picked by %d of %d editors", s.Votes, sims))
	}
	if s.Update {
		parts = append(parts, "Update")
	}
	return strings.Join(parts, " · ")
}

// Story is one story as its pane shows it.
type Story struct {
	Row
	// Why is the judge's one line.
	Why  string `json:"why"`
	Note string `json:"note"`
	// Items are what it was built from, the first first.
	Items []Item `json:"items"`
	// Cards are its drafts as the pane shows them, see Cards.
	Cards []Card `json:"cards"`
	// Checks are the checks of a story in the brief that failed or have
	// not run yet, shown in its pane, where the story is, rather than
	// over the email, see the spec's Checks before publishing.
	Checks []thebrief.Finding `json:"checks"`
	// Unread are the links of Tim's note that could not be read for the
	// drafts shown, each with why, see store.Draft.Unread.
	Unread []string `json:"unread"`
}

// Item is one item of a story, as the pane lists it under Sources.
type Item struct {
	// ID names it, for SetMain, and Main says the headline links to it.
	ID   string `json:"id"`
	Main bool   `json:"main"`
	// Source is the name of the source it came from, or the site.
	Source string    `json:"source"`
	Kind   string    `json:"kind"`
	Author string    `json:"author"`
	At     time.Time `json:"at"`
	URL    string    `json:"url"`
	Title  string    `json:"title"`
	Text   string    `json:"text"`
}

// Story says how the pane shows the story id of brief.
func (r *Review) Story(brief, id string) (Story, error) {
	b, err := r.Store.Brief(brief)
	if err != nil {
		return Story{}, err
	}
	s, err := story(&b, id)
	if err != nil {
		return Story{}, err
	}
	names := r.sourceNames()
	out := Story{Row: rowOf(&b, *s, simulations(&b), names), Why: s.Why, Note: s.Note, Items: []Item{}, Cards: Cards(s), Checks: []thebrief.Finding{}, Unread: []string{}}
	if shown := s.Shown(); len(shown) > 0 && s.Drafts[shown[0]].Unread != "" {
		out.Unread = strings.Split(s.Drafts[shown[0]].Unread, "\n")
	}
	if s.Covered {
		if ran := r.ranAs(s.Covers, nil); ran != "" {
			out.Status += " · " + ran + foundBy(s.CoveredBy)
		}
	}
	if out.Group == GroupBrief {
		out.Number = slices.Index(InOrder(&b), id) + 1
		_, _, found, err := r.checked(&b)
		if err != nil {
			return Story{}, err
		}
		for _, f := range found {
			if f.Story == id {
				out.Checks = append(out.Checks, f)
			}
		}
	}
	// The main item first, the one the headline links to, see
	// brief.Main, then the rest in the story's own order.
	byID := map[string]store.Item{}
	for _, it := range b.Items {
		byID[it.ID] = it
	}
	ids := s.Items
	main := thebrief.Main(s, byID)
	if main != "" {
		ids = append([]string{main}, slices.DeleteFunc(slices.Clone(s.Items), func(i string) bool { return i == main })...)
	}
	if s.Own() {
		// Its sources are the links of the note, in Tim's order, each
		// named as the email credits it.
		for n, l := range thebrief.Links(s, byID, nil) {
			out.Items = append(out.Items, Item{ID: fmt.Sprintf("note-%d", n), Main: n == 0, Source: l.Name, Kind: "page", URL: l.URL, Title: l.URL})
		}
	}
	for _, itemID := range ids {
		it, ok := byID[itemID]
		if !ok {
			continue
		}
		from := names[it.Source]
		if u, err := url.Parse(it.URL); err == nil && from == "" {
			from = strings.TrimPrefix(u.Host, "www.")
		}
		out.Items = append(out.Items, Item{ID: it.ID, Main: it.ID == main, Source: from, Kind: it.Kind, Author: it.Author, At: it.At, URL: it.URL, Title: it.Title, Text: it.Text})
	}
	return out, nil
}

// ItemLink is the address of item n of the story id, as the pane lists
// them, for the browser to open. Only a web page's address is given: an
// item's address came from outside, and the browser is never handed
// another kind of link, like a file or an app's own.
func (r *Review) ItemLink(brief, id string, n int) (string, error) {
	s, err := r.Story(brief, id)
	if err != nil {
		return "", err
	}
	if n < 0 || n >= len(s.Items) {
		return "", fmt.Errorf("the story has no item %d", n)
	}
	u, err := url.Parse(s.Items[n].URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", errors.New("the item has no web page to open")
	}
	return u.String(), nil
}

// Preview is the brief as Preview shows it, the email itself, with its
// checks and how far publishing got.
type Preview struct {
	Brief string `json:"brief"`
	// Title is the email's subject as it goes out, TitleTyped what Tim
	// typed in its place, empty for the brief's own.
	Title      string `json:"title"`
	TitleTyped string `json:"title_typed"`
	// HTML is the email, the very HTML the newsletter service sends.
	HTML     string             `json:"html"`
	Stories  int                `json:"stories"`
	Seconds  int                `json:"seconds"`
	Cap      int                `json:"cap"`
	Findings []thebrief.Finding `json:"findings"`
	// Version names what the preview shows, so Publish sends only that,
	// see internal/publish.
	Version string `json:"version"`
	// VersionNow names the same email sent now, dated today, and
	// TitleNow is its subject, so the box that asks first names the
	// subject each of its buttons sends.
	VersionNow string `json:"version_now"`
	TitleNow   string `json:"title_now"`
	// SendAt is when it goes out by Settings, or when it was sent or
	// scheduled, and Step and Link how far publishing got.
	SendAt time.Time `json:"send_at"`
	Step   string    `json:"step"`
	Link   string    `json:"link"`
}

// EmailLink gives link back when it is a link of the brief's email as
// the preview shows it, on the web, so a click in the preview opens only
// what the email itself links to, in the browser, and nothing a page
// could name.
func (r *Review) EmailLink(brief, link string) (string, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("%q is no link on the web", link)
	}
	p, err := r.Preview(brief)
	if err != nil {
		return "", err
	}
	if !strings.Contains(p.HTML, `href="`+html.EscapeString(link)+`"`) {
		return "", errors.New("the email has no such link")
	}
	return link, nil
}

// Preview says how Preview shows brief.
func (r *Review) Preview(brief string) (Preview, error) {
	b, err := r.Store.Brief(brief)
	if err != nil {
		return Preview{}, err
	}
	out, is, found, err := r.checked(&b)
	if err != nil {
		return Preview{}, err
	}
	if b.Out() && b.Sent != nil {
		// What went out, as it went: no checks, and no other version.
		v := thebrief.Version(b.Sent.Subject, b.Sent.HTML)
		return Preview{Brief: brief, Title: b.Sent.Subject, TitleTyped: b.Title, HTML: b.Sent.HTML,
			Version: v, VersionNow: v, TitleNow: b.Sent.Subject,
			Stories: len(out.Stories()), Seconds: out.Seconds, Cap: out.Cap,
			Findings: []thebrief.Finding{}, SendAt: is.Day, Step: b.Step, Link: b.Link}, nil
	}
	r.nameRepeats(&b, found)
	html := thebrief.Email(out)
	// Sent now, the email carries today's date, which is not the send
	// day's after a collection past the send time: Send now holds to
	// that email's version, see internal/publish.
	// The email is made a second time only when the days differ.
	version := thebrief.Version(out.Title, html)
	versionNow, titleNow := version, out.Title
	if today := r.Store.Now().In(store.Berlin); today.Format(time.DateOnly) != is.Day.Format(time.DateOnly) {
		dated := is
		dated.Day = today
		nowOut := thebrief.Of(&b, dated)
		versionNow = thebrief.Version(nowOut.Title, thebrief.Email(nowOut))
		titleNow = nowOut.Title
	}
	return Preview{Brief: brief, Title: out.Title, TitleTyped: b.Title,
		HTML: html, Version: version, VersionNow: versionNow, TitleNow: titleNow,
		Stories: len(out.Stories()), Seconds: out.Seconds, Cap: out.Cap,
		Findings: found, SendAt: is.Day, Step: b.Step, Link: b.Link}, nil
}

// checked is the brief b as it goes out, what it knows of itself, and
// every check of it that failed or has not run yet.
func (r *Review) checked(b *store.Brief) (thebrief.Brief, thebrief.Issue, []thebrief.Finding, error) {
	is, err := thebrief.IssueOf(r.Store, b)
	if err != nil {
		return thebrief.Brief{}, is, nil, err
	}
	out := thebrief.Of(b, is)
	var bounds thebrief.Bounds
	r.Store.Read(func(d *store.Data) {
		bounds = thebrief.Bounds{Least: d.Int(stories.StoryCountMin), Most: d.Int(stories.StoryCountMax)}
	})
	return out, is, thebrief.Findings(b, out, bounds), nil
}

// foundBy says how a story was found to be news a recent brief ran, for
// the pane's status line after Ran as, so Tim can tell a link both
// share from the model's reading, as he asked on 12 December 2026.
func foundBy(by string) string {
	switch by {
	case store.CoveredLink:
		return ", found by a link both share"
	case store.CoveredWords:
		return ", found by words nearly the same"
	case store.CoveredModel:
		return ", found by the model reading both"
	case store.CoveredJudge:
		return ", found by the judge"
	}
	return ""
}

// nameRepeats says in each repeat of found which story of which brief
// it repeats, the way the story's pane does, for the box Publish asks
// in: "A repeat" alone named nothing to look at, Tim found on 12
// December 2026. Only the preview does it, so a story's pane reads no
// other brief for its checks, and each brief it names is read once.
func (r *Review) nameRepeats(b *store.Brief, found []thebrief.Finding) {
	covers := map[string]store.Story{}
	for _, s := range b.Stories {
		covers[s.ID] = s
	}
	read := map[string]*store.Brief{}
	for i, f := range found {
		if f.Kind != thebrief.CheckRepeat {
			continue
		}
		if ran := r.ranAs(covers[f.Story].Covers, read); ran != "" {
			found[i].Says = ran + foundBy(covers[f.Story].CoveredBy)
		}
	}
}

// ranAs says how the story covers, a brief/story, went out, for the
// pane's status line and the check of a repeat, so a story the judge
// took for news a brief ran is seen to be that news, or not: "" when
// that brief is gone. read keeps the briefs read so far, nil for none.
func (r *Review) ranAs(covers string, read map[string]*store.Brief) string {
	from, id, ok := strings.Cut(covers, "/")
	if !ok {
		return ""
	}
	b, ok := read[from]
	if !ok {
		got, err := r.Store.Brief(from)
		if err == nil {
			b = &got
		}
		if read != nil {
			read[from] = b
		}
	}
	if b == nil {
		return ""
	}
	for i := range b.Stories {
		if s := &b.Stories[i]; s.ID == id {
			d, _ := s.Wording()
			out := "Ran as “" + d.Headline + "”"
			if !b.SendAt.IsZero() {
				out += " on " + b.SendAt.In(store.Berlin).Format("2 January")
			}
			return out
		}
	}
	return ""
}
