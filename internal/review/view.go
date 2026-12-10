package review

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The groups of Today's list, in the order it shows them.
const (
	GroupBrief     = "brief"
	GroupUndecided = "undecided"
	GroupLeftOut   = "left out"
)

// group is the group of Today's list a story is in: the brief, when Tim
// accepted it or the votes picked it and he has not decided, left out,
// when he rejected it, the votes left it out or it is covered with
// nothing new, and undecided for the rest, the close calls and whatever
// the votes have not counted yet.
func group(s store.Story) string {
	switch {
	case stories.InBrief(s):
		return GroupBrief
	case s.State == store.StateReject, s.State == "" && s.Default == store.DefaultLeftOut,
		s.State == "" && s.Covered && !s.Update && s.Judged != "":
		return GroupLeftOut
	}
	return GroupUndecided
}

// InOrder is the stories of the brief in the order it runs them: its
// sections in order, and within each the brief's order.
func InOrder(b *store.Brief) []string {
	section := map[string]string{}
	for _, s := range b.Stories {
		section[s.ID] = s.Section
	}
	out := slices.Clone(b.Order)
	slices.SortStableFunc(out, func(x, y string) int {
		return cmp.Compare(stories.SectionAt(section[x]), stories.SectionAt(section[y]))
	})
	return out
}

// Today is the brief as Today shows it.
type Today struct {
	// Brief is the brief's ID, "" while there is none, and Date the day
	// it goes out, as the title bar says it.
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
	t := Today{Brief: brief, Date: sendDay(r.Store, b), Voted: b.Voted, InBrief: []Row{}, Undecided: []Row{}, LeftOut: []Row{}}
	t.Undo, t.Redo, err = r.Steps(brief)
	if err != nil {
		return Today{}, err
	}
	sims := simulations(&b)
	byID := map[string]store.Story{}
	for _, s := range b.Stories {
		byID[s.ID] = s
	}
	for n, id := range InOrder(&b) {
		row := rowOf(&b, byID[id], sims)
		row.Number = n + 1
		t.InBrief = append(t.InBrief, row)
	}
	var undecided, left []store.Story
	for _, s := range b.Stories {
		switch group(s) {
		case GroupUndecided:
			undecided = append(undecided, s)
		case GroupLeftOut:
			left = append(left, s)
		}
	}
	// The close calls, the most votes first, then the judge's score, and
	// the newest story first on a tie.
	slices.SortStableFunc(undecided, func(a, b store.Story) int {
		return cmp.Or(cmp.Compare(b.Votes, a.Votes), cmp.Compare(b.Score, a.Score))
	})
	// Left out by the judge's score, see the spec's The vote.
	slices.SortStableFunc(left, func(a, b store.Story) int {
		return cmp.Or(cmp.Compare(boolInt(a.Covered && !a.Update), boolInt(b.Covered && !b.Update)), cmp.Compare(b.Score, a.Score))
	})
	for _, s := range undecided {
		t.Undecided = append(t.Undecided, rowOf(&b, s, sims))
	}
	for _, s := range left {
		t.LeftOut = append(t.LeftOut, rowOf(&b, s, sims))
	}
	return t, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// sendDay is the day brief goes out, in Berlin, as the title bar says it:
// the day of its window's end, or the next when the send time of that
// day was past.
func sendDay(st *store.Store, b store.Brief) string {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		berlin = time.UTC
	}
	if !b.SendAt.IsZero() {
		return b.SendAt.In(berlin).Format("2 January 2006")
	}
	var at string
	st.Read(func(d *store.Data) { at = d.Text(store.SendTime) })
	end := b.Window.To.In(berlin)
	send, err := time.ParseInLocation("15:04", at, berlin)
	if err == nil {
		day := time.Date(end.Year(), end.Month(), end.Day(), send.Hour(), send.Minute(), 0, 0, berlin)
		if end.After(day) {
			end = day.AddDate(0, 0, 1)
		}
	}
	return end.Format("2 January 2006")
}

func rowOf(b *store.Brief, s store.Story, sims int) Row {
	from := map[int64]bool{}
	for _, it := range b.Items {
		if slices.Contains(s.Items, it.ID) {
			from[it.Source] = true
		}
	}
	return Row{ID: s.ID, Headline: s.Headline, Section: stories.SectionName(s.Section), Sources: len(from), Group: group(s),
		Update: s.Update, Covered: s.Covered && !s.Update, Status: status(s, sims),
		Accepted: s.State == store.StateAccept, Rejected: s.State == store.StateReject}
}

// status is the line a story's pane opens with.
func status(s store.Story, sims int) string {
	var parts []string
	if name := stories.SectionName(s.Section); name != "" {
		parts = append(parts, name)
	}
	switch {
	case s.Judged == "":
		parts = append(parts, "Not judged yet")
	case s.Covered && !s.Update:
		parts = append(parts, "In a recent brief, nothing new")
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
	// Editors are the simulations the votes were counted from, each with
	// what it made of this story and the user's note on it.
	Editors []Editor `json:"editors"`
	// Earlier is every act on this story in the briefs before, and on
	// the story it updates, the oldest first, see the spec's Looking back.
	Earlier []Earlier `json:"earlier"`
}

// Editor is one simulation as the story pane lists it.
type Editor struct {
	ID   string `json:"id"`
	Lens string `json:"lens"`
	// Place is where it put the story in its brief, from 1, 0 when it
	// did not pick it, with Why its line on it.
	Place int    `json:"place"`
	Why   string `json:"why"`
	Note  string `json:"note"`
}

// Earlier is one act on a story in a brief before, as Looking back
// lists it.
type Earlier struct {
	At   time.Time `json:"at"`
	Act  string    `json:"act"`
	Note string    `json:"note"`
	// Updated says the act was on the story this one updates.
	Updated bool `json:"updated"`
}

// Item is one item of a story, as the pane lists it under Sources.
type Item struct {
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
	names := map[int64]string{}
	r.Store.Read(func(d *store.Data) {
		for _, src := range d.Sources {
			names[src.ID] = src.Name
		}
	})
	out := Story{Row: rowOf(&b, *s, simulations(&b)), Why: s.Why, Note: s.Note, Items: []Item{}, Editors: []Editor{}}
	for _, sim := range b.Simulations {
		if sim.Pool != b.Voted || b.Voted == "" {
			continue
		}
		e := Editor{ID: stories.SimulationID(sim), Lens: sim.Lens, Note: sim.Note}
		for i, p := range sim.Picks {
			if p.Story == id {
				e.Place, e.Why = i+1, p.Why
			}
		}
		out.Editors = append(out.Editors, e)
	}
	if out.Earlier, err = r.earlier(brief, *s); err != nil {
		return Story{}, err
	}
	if out.Group == GroupBrief {
		out.Number = slices.Index(InOrder(&b), id) + 1
	}
	for _, it := range b.Items {
		if !slices.Contains(s.Items, it.ID) {
			continue
		}
		from := names[it.Source]
		if u, err := url.Parse(it.URL); err == nil && from == "" {
			from = strings.TrimPrefix(u.Host, "www.")
		}
		out.Items = append(out.Items, Item{Source: from, Kind: it.Kind, Author: it.Author, At: it.At, URL: it.URL, Title: it.Title, Text: it.Text})
	}
	slices.SortStableFunc(out.Items, func(a, b Item) int { return a.At.Compare(b.At) })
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
