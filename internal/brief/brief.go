// Package brief is the brief as it goes out, see the spec's Drafting the
// brief: its title, its opening line, its stories in their sections,
// each with the wording that goes in and its links, the first source
// first and credited, and how long it takes to read. It writes the brief
// as Markdown and the Markdown as the email's HTML, one function each,
// so the preview, the checks and publishing all read the same brief.
// The checks before publishing are here too, see check.go, and they are
// the one thing of a brief it writes.
//
// What goes in is decided elsewhere: the drafts by internal/stories,
// which draft and Tim's own wording by internal/review.
package brief

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Name is the newsletter's name, its masthead.
const Name = "The Ether Times"

// The settings the brief reads.
const (
	// SecondsSetting is the longest the brief may take to read.
	SecondsSetting = "reading_seconds"
	// FooterSetting is the line at the foot of every brief.
	FooterSetting = "footer"
)

// WordsAMinute is how fast a reader reads, as the mockups count it.
const WordsAMinute = 230

// LinksMost is the most links a story carries.
const LinksMost = 3

// Seconds is how long a headline and its blurb take to read, rounded.
func Seconds(d store.Draft) int {
	n := len(strings.Fields(d.Headline)) + len(strings.Fields(d.Blurb))
	return (n*60 + WordsAMinute/2) / WordsAMinute
}

// Link is one link of a story: where it leads, and who it credits.
type Link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Entry is one story as the brief runs it.
type Entry struct {
	Story    string `json:"story"`
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
	Links    []Link `json:"links"`
	Seconds  int    `json:"seconds"`
	// Drafted is false for a story with no wording yet, which runs
	// under its own headline and no blurb.
	Drafted bool `json:"drafted"`
}

// Section is one section of the brief with its stories, in order.
type Section struct {
	Name    string  `json:"name"`
	Entries []Entry `json:"entries"`
}

// Brief is the brief as it goes out.
type Brief struct {
	Title    string    `json:"title"`
	Number   int       `json:"number"`
	Date     string    `json:"date"`
	Opening  string    `json:"opening"`
	Sections []Section `json:"sections"`
	Footer   string    `json:"footer"`
	Seconds  int       `json:"seconds"`
	// Cap is the longest it may take to read, from Settings.
	Cap int `json:"cap"`
}

// Stories is every entry of the brief, in order.
func (b *Brief) Stories() []Entry {
	var out []Entry
	for _, s := range b.Sections {
		out = append(out, s.Entries...)
	}
	return out
}

// Issue is what the brief knows of itself beside its stories: its
// number, the day it goes out, and Settings.
type Issue struct {
	Number int
	Day    time.Time
	Footer string
	Cap    int
	// Sources are the sources by ID, for the credits.
	Sources map[int64]store.Source
}

// Of is the brief b as it goes out: the stories of its order, in the
// order the brief runs them, each with its wording and links.
func Of(b *store.Brief, is Issue) Brief {
	out := Brief{Number: is.Number, Date: is.Day.Format("2 January 2006"), Footer: strings.TrimSpace(is.Footer), Cap: is.Cap,
		Opening: cmp.Or(b.OpeningEdit, b.Opening), Sections: []Section{}}
	items := map[string]store.Item{}
	for _, it := range b.Items {
		items[it.ID] = it
	}
	byID := map[string]*store.Story{}
	for i := range b.Stories {
		byID[b.Stories[i].ID] = &b.Stories[i]
	}
	for _, id := range InOrder(b) {
		s := byID[id]
		if s == nil {
			continue
		}
		e := Entry{Story: s.ID, Headline: s.Headline, Links: Links(s, items, is.Sources)}
		if d, ok := s.Chosen(); ok {
			e.Headline, e.Blurb, e.Drafted = d.Headline, d.Blurb, true
		}
		e.Seconds = Seconds(store.Draft{Headline: e.Headline, Blurb: e.Blurb})
		out.Seconds += e.Seconds
		name := cmp.Or(stories.SectionName(s.Section), "Other")
		if n := len(out.Sections); n == 0 || out.Sections[n-1].Name != name {
			out.Sections = append(out.Sections, Section{Name: name})
		}
		last := &out.Sections[len(out.Sections)-1]
		last.Entries = append(last.Entries, e)
	}
	out.Title = Title(b, out)
	return out
}

// InOrder is the stories of the brief in the order it runs them: its
// sections in their order, and within each the brief's order.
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

// Title is the brief's title: Tim's own, or the number, the day and the
// top story, as the spec has it, The Ether Times #12 · 9 December: Glamsterdam
// gets a devnet date.
func Title(b *store.Brief, out Brief) string {
	if t := strings.TrimSpace(b.Title); t != "" {
		return t
	}
	day := out.Date
	if i := strings.LastIndexByte(day, ' '); i > 0 {
		day = day[:i]
	}
	t := fmt.Sprintf("%s #%d · %s", Name, out.Number, day)
	if all := out.Stories(); len(all) > 0 {
		t += ": " + all[0].Headline
	}
	return t
}

// Links is the links of a story: each item's page, the first item first,
// each once, at most LinksMost, credited by the author's handle for a
// post or a cast, else by the source's name, else by the site.
func Links(s *store.Story, items map[string]store.Item, srcs map[int64]store.Source) []Link {
	out := []Link{}
	seen := map[string]bool{}
	for _, id := range s.Items {
		it, ok := items[id]
		if !ok || seen[it.URL] || !web(it.URL) {
			continue
		}
		seen[it.URL] = true
		out = append(out, Link{Name: credit(it, srcs[it.Source]), URL: it.URL})
		if len(out) == LinksMost {
			break
		}
	}
	return out
}

// credit is who an item is credited to.
func credit(it store.Item, src store.Source) string {
	if (it.Kind == "post" || it.Kind == "cast") && it.Author != "" {
		return "@" + strings.TrimPrefix(it.Author, "@")
	}
	if src.Name != "" {
		return src.Name
	}
	if u, err := url.Parse(it.URL); err == nil {
		return sources.Site(u.Host)
	}
	return "Source"
}

// web says link is the address of a web page, the only kind of link a
// brief carries.
func web(link string) bool {
	u, err := url.Parse(link)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil
}

// IssueOf is what the brief b knows of itself, read from the store: its
// number, one more than the briefs before it that went out, the day it
// goes out, the footer and the cap from Settings, and the sources.
func IssueOf(st *store.Store, b *store.Brief) (Issue, error) {
	ids, err := st.Briefs()
	if err != nil {
		return Issue{}, err
	}
	is := Issue{Number: 1, Day: SendDay(st, b), Sources: map[int64]store.Source{}}
	for _, id := range ids {
		if id >= b.ID {
			break
		}
		other, err := st.Brief(id)
		if err != nil {
			return Issue{}, err
		}
		if other.Out() {
			is.Number++
		}
	}
	st.Read(func(d *store.Data) {
		is.Footer, is.Cap = d.Text(FooterSetting), d.Int(SecondsSetting)
		for _, s := range d.Sources {
			is.Sources[s.ID] = *s
		}
	})
	return is, nil
}

// SendDay is when the brief b goes out, in Berlin: when it was sent or
// scheduled, else at the send time of the day its window ends, or of the
// next day when that time was past.
func SendDay(st *store.Store, b *store.Brief) time.Time {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		berlin = time.UTC
	}
	if !b.SendAt.IsZero() {
		return b.SendAt.In(berlin)
	}
	var at string
	st.Read(func(d *store.Data) { at = d.Text(store.SendTime) })
	end := b.Window.To.In(berlin)
	send, err := time.ParseInLocation("15:04", at, berlin)
	if err != nil {
		return end
	}
	day := time.Date(end.Year(), end.Month(), end.Day(), send.Hour(), send.Minute(), 0, 0, berlin)
	if end.After(day) {
		day = day.AddDate(0, 0, 1)
	}
	return day
}
