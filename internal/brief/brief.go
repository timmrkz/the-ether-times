// Package brief is the brief as it goes out, see the spec's Drafting the
// brief, worked out from the stored brief: its subject, the day's brief,
// and a heading at the top and the line under it when Settings has them,
// all three from Settings, and its entries in the user's order, each
// with the wording that goes in and its headline linking to the story's
// main source, Main, its links the first source first and credited, and
// how long it takes to read. It writes the brief
// as Markdown and the Markdown as the email's HTML, one function each,
// so the preview, the checks and publishing all read the same brief.
// The email, Email, is one centred column, so the preview shows the
// email Ghost sends, drawn to fit the pane, with the version that names
// what it says. The checks before publishing are here too, see check.go,
// with the brief's links asked for on the internet only, LinkWorks, and
// they are the one thing of a brief it writes.
//
// What goes in is decided elsewhere: the drafts by internal/stories,
// which draft and Tim's own wording by internal/review.
package brief

import (
	"cmp"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Name is the newsletter's name. The heading the email shows is a setting, MastheadSetting, none by
// default: the sender already names the newsletter and the subject says
// it is the day's brief, see Email.
const Name = "The Ether Times"

// The settings the brief reads.
const (
	// SecondsSetting is the longest the brief may take to read.
	SecondsSetting = "reading_seconds"
	// FooterSetting is the line at the foot of every brief.
	FooterSetting = "footer"
	// SubjectSetting, MastheadSetting and DatelineSetting are the
	// email's subject, its heading at the top and the line under it, each
	// with the words in braces filled in, see fill.
	SubjectSetting  = "subject"
	MastheadSetting = "masthead"
	DatelineSetting = "dateline"
)

// WordsAMinute is how fast a reader reads, as the mockups count it.
const WordsAMinute = 230

// LinksMost is the most links a story carries.
const LinksMost = 3

// Seconds is how long a headline and its blurb take to read, rounded.
// The window counts the same as they are typed, in lib/brief.ts, held to
// it by internal/review/testdata/typed.json.
func Seconds(d store.Draft) int {
	n := len(strings.Fields(d.Headline)) + len(strings.Fields(d.Blurb))
	return (n*60 + WordsAMinute/2) / WordsAMinute
}

// CapOf is the longest the brief b may take to read: the cap it went
// out under once it went out to every subscriber, and Settings' cap
// while it has not, a test email included, as Tim asked on 12 December
// 2026. A brief sent before the cap was kept was sent under Settings'
// cap, unless Settings changed it since, and then under the default:
// only the last change of a setting is known, and Settings only came
// to have a cap with the brief itself.
func CapOf(d *store.Data, b *store.Brief) int {
	now := d.Int(SecondsSetting)
	if !b.Out() || b.Sent == nil {
		return now
	}
	if b.Sent.Cap > 0 {
		return b.Sent.Cap
	}
	set, _ := d.Setting(SecondsSetting)
	if b.SendAt.IsZero() || !set.UpdatedAt.After(b.SendAt) {
		return now
	}
	for _, def := range store.Defaults {
		if def.Key == SecondsSetting {
			var n int
			if json.Unmarshal([]byte(def.Value), &n) == nil {
				return n
			}
		}
	}
	return now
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
	// Tag is whom the story tags where the brief goes out, nil for
	// nobody: its blurb carries the tag's token, see store.Tag, and
	// every other tag its blurb had is put as the name, see Of.
	Tag *Tagged `json:"tag,omitempty"`
}

// Tagged is a tag as a brief tags it: how it is named, its handle in
// the blurb and its handles on each network.
type Tagged struct {
	Name      string `json:"name"`
	Handle    string `json:"handle"`
	X         string `json:"x,omitempty"`
	Farcaster string `json:"farcaster,omitempty"`
	// Profile is the page the email links the tag to, on X, else on
	// Farcaster.
	Profile string `json:"profile"`
}

// On is the tag as a post on network says it, PaidX or
// NetworkFarcaster: @ and its handle there, or its name where it has
// none.
func (t Tagged) On(network string) string {
	if h := (store.Tag{X: t.X, Farcaster: t.Farcaster}).On(network); h != "" {
		return "@" + h
	}
	return t.Name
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
	Masthead string    `json:"masthead"`
	Dateline string    `json:"dateline"`
	Sections []Section `json:"sections"`
	Footer   string    `json:"footer"`
	Seconds  int       `json:"seconds"`
	// Cap is the longest it may take to read, from Settings.
	Cap int `json:"cap"`
}

// Tagged is the handles the brief tags, by store.Key, in order.
func (b *Brief) Tagged() []string {
	var out []string
	for _, e := range b.Stories() {
		if e.Tag != nil {
			out = append(out, store.Key(e.Tag.Handle))
		}
	}
	return out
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
	// Subject, Masthead and Dateline are the settings of the same
	// names, the words in braces not yet filled in.
	Subject, Masthead, Dateline string
	// Sources are the sources by ID, for the credits.
	Sources map[int64]store.Source
	// Tags are the tags Tim keeps, and Tagged when each handle was last
	// tagged by another brief, by store.Key, see store.Store.Tagged.
	Tags   store.Tags
	Tagged map[string]time.Time
}

// Of is the brief b as it goes out: the stories of its order, in the
// order the brief runs them, each with its wording and links.
func Of(b *store.Brief, is Issue) Brief {
	out := Brief{Number: is.Number, Date: is.Day.Format("2 January 2006"), Footer: strings.TrimSpace(is.Footer), Cap: is.Cap, Sections: []Section{}}
	items := map[string]store.Item{}
	for _, it := range b.Items {
		items[it.ID] = it
	}
	tagged := map[string]bool{}
	byID := map[string]*store.Story{}
	for i := range b.Stories {
		byID[b.Stories[i].ID] = &b.Stories[i]
	}
	for _, id := range InOrder(b) {
		s := byID[id]
		if s == nil {
			continue
		}
		d, drafted := s.Wording()
		e := Entry{Story: s.ID, Headline: d.Headline, Blurb: d.Blurb, Drafted: drafted, Links: Links(b, s, items, is.Sources)}
		tag(&e, is, tagged)
		e.Seconds = Seconds(store.Draft{Headline: e.Headline, Blurb: e.Blurb})
		out.Seconds += e.Seconds
		// One section with no name: the brief runs in the order it was
		// put in, and the email names no sections, as the user asked on
		// 11 December 2026.
		if len(out.Sections) == 0 {
			out.Sections = append(out.Sections, Section{})
		}
		out.Sections[0].Entries = append(out.Sections[0].Entries, e)
	}
	// The masthead and the line under it are filled once the reading
	// time is known, which the line may name.
	out.Masthead = oneLine(fill(is.Masthead, out, ""))
	out.Dateline = oneLine(fill(is.Dateline, out, ""))
	out.Title = Title(b, out, is.Subject)
	return out
}

// tag gives the entry e its tag, the first of its blurb, while the
// brief tags fewer than store.TagsABrief, none of them that one, and no
// other brief tagged it in the store.TagDays before the day it goes out,
// as Tim asked on 20 December 2026. Every other tag of the blurb, and
// any in its headline, goes out as the name. tagged is the handles the
// brief tags so far, by store.Key.
func tag(e *Entry, is Issue, tagged map[string]bool) {
	e.Headline = is.Tags.Named(e.Headline)
	var kept *store.Tag
	e.Blurb, kept = is.Tags.Out(e.Blurb, func(t store.Tag) bool {
		k := store.Key(t.Handle())
		return len(tagged) < store.TagsABrief && !tagged[k] && store.Free(t, is.Tagged, is.Day)
	})
	if kept != nil {
		tagged[store.Key(kept.Handle())] = true
		e.Tag = &Tagged{Name: kept.Name, Handle: kept.Handle(), X: kept.X, Farcaster: kept.Farcaster, Profile: kept.Profile()}
	}
}

// InOrder is the stories of the brief in the order it runs them, the
// brief's order as it was put.
func InOrder(b *store.Brief) []string { return slices.Clone(b.Order) }

// Title is the brief's title, the email's subject: the one typed on
// Preview for this brief, or else the subject of Settings filled in,
// the day's brief by default, Friday's brief · No. 12 · 11 December.
func Title(b *store.Brief, out Brief, subject string) string {
	if t := strings.TrimSpace(b.Title); t != "" {
		return t
	}
	first := ""
	if all := out.Stories(); len(all) > 0 {
		first = all[0].Headline
	}
	t := oneLine(fill(cmp.Or(subject, store.DefaultSubject), out, first))
	// A subject whose headline was the last word ends in a colon on a
	// brief with no story yet, and one that was the headline alone is
	// empty, which no email goes out with.
	return cmp.Or(strings.TrimRight(t, ": "), Name)
}

// fill is a setting's words with {number}, {date}, {day}, {weekday},
// {minutes} and {headline} filled in from the brief. Any other braces
// stay as typed.
func fill(text string, out Brief, headline string) string {
	day := out.Date
	if i := strings.LastIndexByte(day, ' '); i > 0 {
		day = day[:i]
	}
	weekday := ""
	if d, err := time.Parse("2 January 2006", out.Date); err == nil {
		weekday = d.Weekday().String()
	}
	return strings.NewReplacer("{number}", fmt.Sprint(out.Number), "{date}", out.Date, "{day}", day,
		"{weekday}", weekday, "{minutes}", fmt.Sprint(Minutes(out.Seconds)), "{headline}", headline).Replace(text)
}

// Minutes is a reading time in whole minutes, as a reader is told it:
// rounded, and never less than one.
func Minutes(seconds int) int { return max(1, (seconds+30)/60) }

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Lines is a blurb as Tim typed it, with the line breaks he put in it,
// as he asked on 19 December 2026, issue 322: each line on one line,
// and at most one empty line between two, which starts a paragraph.
// Nothing is left before the first line or after the last. A headline
// stays one line, see oneLine.
func Lines(s string) string {
	var out []string
	empty := false
	for line := range strings.Lines(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)) {
		line = oneLine(line)
		if line == "" {
			empty = len(out) > 0
			continue
		}
		if empty {
			out = append(out, "")
			empty = false
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// Paragraphs is a blurb in its paragraphs, each its lines, see Lines.
func Paragraphs(s string) [][]string {
	var out [][]string
	for p := range strings.SplitSeq(Lines(s), "\n\n") {
		if p != "" {
			out = append(out, strings.Split(p, "\n"))
		}
	}
	return out
}

// Links is the links of a story of b: each item's page, its main item first,
// the one its headline links to, see Main, then the rest in the story's
// order, each once, at most LinksMost, credited by the author's handle
// for a post or a cast, else by the source's name, else by the site.
func Links(b *store.Brief, s *store.Story, items map[string]store.Item, srcs map[int64]store.Source) []Link {
	out := []Link{}
	if s.Own() {
		// A story of Tim's own has the links of his note, in his order,
		// the first the one its headline links to.
		for _, link := range stories.NoteLinks(s.Note) {
			if len(out) == LinksMost {
				break
			}
			if web(link) {
				out = append(out, Link{Name: linkName(link), URL: link})
			}
		}
		return out
	}
	seen := map[string]bool{}
	ids := s.Told()
	if main := Main(b, s, items); main != "" {
		ids = append([]string{main}, slices.DeleteFunc(slices.Clone(s.Told()), func(id string) bool { return id == main })...)
	}
	for _, id := range ids {
		it, ok := items[id]
		if !ok || seen[it.URL] || !web(it.URL) {
			continue
		}
		seen[it.URL] = true
		out = append(out, Link{Name: Credit(it, srcs[it.Source]), URL: it.URL})
		if len(out) == LinksMost {
			break
		}
	}
	return out
}

// Main is the item the headline of s, a story of b, links to: the one
// chosen by hand, Story.Main, while the story still has it, then the post
// Tim bookmarked, stories.PickedIn, as he asked on 31 December 2026, or
// else the original before what was said of it: a release, an issue, a
// forum topic or an article before a post or a cast about it, and the
// earliest of a kind. In a brief that went out it is the one its email
// links to, whatever would be picked now. Empty for a story with no item on
// the web.
func Main(b *store.Brief, s *store.Story, items map[string]store.Item) string {
	if it, ok := items[s.Main]; ok && slices.Contains(s.Items, s.Main) && web(it.URL) {
		return s.Main
	}
	if b.Out() && b.Sent != nil {
		for _, id := range s.Told() {
			if it := items[id]; web(it.URL) && linked(b.Sent, it) {
				return id
			}
		}
	}
	if post := stories.PickedIn(*s, items); slices.Contains(s.Told(), post) && web(items[post].URL) {
		return post
	}
	best := ""
	for _, id := range s.Told() {
		it, ok := items[id]
		if !ok || !web(it.URL) {
			continue
		}
		if b, ok := items[best]; best == "" || !ok || cmp.Or(cmp.Compare(kindRank(it.Kind), kindRank(b.Kind)), it.At.Compare(b.At)) < 0 {
			best = id
		}
	}
	return best
}

// linked says the email e, as it went out, links to the page of it.
func linked(e *store.Email, it store.Item) bool {
	return strings.Contains(e.HTML, `href="`+html.EscapeString(escapeURL(it.URL))+`"`)
}

// kindRank is how near a kind of item is to the news itself: the thing
// that happened before the article on it, and that before a post. An
// event comes last: it links to a dashboard's page of what it happened
// to, not to anybody's account of it.
func kindRank(kind string) int {
	switch kind {
	case "release", "advisory", "issue":
		return 0
	case "topic":
		return 1
	case "article":
		return 2
	case "event":
		return 4
	}
	return 3
}

// Credit is who an item is credited to: the author of a post or a cast by
// its handle, else its source, src, by its name, else its site.
func Credit(it store.Item, src store.Source) string {
	if (it.Kind == "post" || it.Kind == "cast") && it.Author != "" {
		return "@" + strings.TrimPrefix(it.Author, "@")
	}
	u, err := url.Parse(it.URL)
	// A finding is credited to the dashboard it was read on, but for one
	// that links another site: a price read on Kraken links CoinGecko.
	elsewhere := false
	if at, bad := url.Parse(src.Address); it.Kind == "finding" && err == nil && bad == nil && at.Host != "" {
		elsewhere = sources.Site(u.Host) != sources.Site(at.Host)
	}
	if src.Name != "" && !elsewhere {
		return src.Name
	}
	if err == nil {
		return sources.Site(u.Host)
	}
	return "Source"
}

// linkName is how a link of Tim's note is credited, the way an item is:
// a post on X by its author's handle, any other page by its site.
func linkName(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return "Source"
	}
	site := sources.Site(u.Host)
	if site == "x.com" || site == "twitter.com" {
		if handle, _, ok := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/"); ok && handle != "" && handle != "i" {
			return "@" + handle
		}
	}
	return site
}

// Secure is a web page's address over https, as every link the email
// carries is, whatever scheme the source gave: the reader's browser takes
// care of the rest, as Tim asked, 11 December 2026.
func Secure(link string) string {
	if len(link) > 5 && strings.EqualFold(link[:5], "http:") {
		return "https:" + link[5:]
	}
	return link
}

// web says link is the address of a web page, the only kind of link a
// brief carries.
func web(link string) bool {
	u, err := url.Parse(link)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil
}

// IssueOf is what the brief b knows of itself, read from the store: its
// number, one more than the briefs before it that went out, the day it
// goes out by Settings, see SendDay, the footer and the cap from
// Settings, and the sources.
func IssueOf(st *store.Store, b *store.Brief) (Issue, error) {
	return IssueAt(st, b, time.Time{})
}

// IssueAt is IssueOf for a brief that goes out at at instead, so a brief
// sent now carries today's date, whatever day the send time would have
// given. A zero at is the day by Settings.
func IssueAt(st *store.Store, b *store.Brief, at time.Time) (Issue, error) {
	before, err := st.OutBefore(b.ID)
	if err != nil {
		return Issue{}, err
	}
	day := at.In(store.Berlin)
	if at.IsZero() {
		day = SendDay(st, b)
	}
	tagged, err := st.Tagged(day.AddDate(0, 0, -store.TagDays), b.ID)
	if err != nil {
		return Issue{}, err
	}
	is := Issue{Number: before + 1, Day: day, Sources: map[int64]store.Source{}, Tagged: tagged}
	st.Read(func(d *store.Data) {
		is.Tags = liveTags(d)
		is.Footer, is.Cap = d.Text(FooterSetting), CapOf(d, b)
		is.Subject, is.Masthead, is.Dateline = d.Text(SubjectSetting), d.Text(MastheadSetting), d.Text(DatelineSetting)
		for _, s := range d.Sources {
			is.Sources[s.ID] = *s
		}
	})
	return is, nil
}

// GoesOut is when the brief b would go out, for the preview and a copy of
// it: now for the newest brief not out yet, since Publish sends at the press,
// and zero, the day by Settings or the day it went, for any other.
func GoesOut(st *store.Store, b *store.Brief) time.Time {
	if b.Out() || st.Newest(b.ID) != nil {
		return time.Time{}
	}
	return st.Now()
}

// Tags is the tags the user keeps, to read outside the store's lock.
func Tags(st *store.Store) store.Tags {
	var out store.Tags
	st.Read(func(d *store.Data) { out = liveTags(d) })
	return out
}

// liveTags is a copy of the tags kept, for a read outside the store's
// lock. One copy of them all, not one each: the preview and Today read
// them every time they are drawn.
func liveTags(d *store.Data) store.Tags {
	live := d.Tags.Live()
	copied := make([]store.Tag, len(live))
	out := make(store.Tags, len(live))
	for i, t := range live {
		copied[i] = *t
		out[i] = &copied[i]
	}
	return out
}

// Tagging is whom the brief b tags, as Of tags them when it goes out:
// the handle of each story's tag, by the story's ID. Today reads it to
// show a tag that will not go out in red, and to offer no more names
// once the brief tags store.TagsABrief, as Tim asked on 21 December
// 2026.
func Tagging(st *store.Store, b *store.Brief) (map[string]string, error) {
	out := map[string]string{}
	var is Issue
	is.Tags = Tags(st)
	if len(is.Tags) == 0 {
		return out, nil
	}
	is.Day = SendDay(st, b)
	tagged, err := st.Tagged(is.Day.AddDate(0, 0, -store.TagDays), b.ID)
	if err != nil {
		return nil, err
	}
	is.Tagged = tagged
	seen := map[string]bool{}
	for _, id := range InOrder(b) {
		i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == id })
		if i < 0 {
			continue
		}
		d, _ := b.Stories[i].Wording()
		e := Entry{Blurb: d.Blurb}
		tag(&e, is, seen)
		if e.Tag != nil {
			out[id] = e.Tag.Handle
		}
	}
	return out, nil
}

// SendDay is when the brief b goes out, in Berlin: when it was sent or
// scheduled, else at the send time of the day its window ends, or of the
// next day when that time was past. A brief goes out every day, the news
// of the 24 hours before it, whatever day of the week it is: Tim, 12
// December 2026.
func SendDay(st *store.Store, b *store.Brief) time.Time {
	if !b.SendAt.IsZero() {
		return b.SendAt.In(store.Berlin)
	}
	return nextSend(st, b.Window.To)
}

// TagsAgain is when the first brief goes out that may tag somebody again whom
// one tagged at tagged, by the send time of Settings: the store.TagDays end at
// the hour that brief went out, and a brief that goes out before it on the last
// day is too early, see store.Free.
func TagsAgain(st *store.Store, tagged time.Time) time.Time {
	return nextSend(st, tagged.AddDate(0, 0, store.TagDays))
}

// nextSend is the first send time of Settings from after on, in Berlin.
func nextSend(st *store.Store, after time.Time) time.Time {
	berlin := store.Berlin
	var at string
	st.Read(func(d *store.Data) { at = d.Text(store.SendTime) })
	end := after.In(berlin)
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
