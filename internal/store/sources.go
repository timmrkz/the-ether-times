package store

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// SourceKind is what a source is, and so how a collection reads it.
type SourceKind string

// The kinds of source there are, see the spec's Sources.
const (
	KindX         SourceKind = "x"
	KindExa       SourceKind = "exa"
	KindForum     SourceKind = "forum"
	KindFeed      SourceKind = "feed"
	KindFarcaster SourceKind = "farcaster"
	KindData      SourceKind = "data"
	// KindGitHub follows links to GitHub, and read repositories until 27
	// December 2026, whose sources and items folders still hold, see
	// internal/sources/github.
	KindGitHub SourceKind = "github"
	// KindSite is a site with no feed, read from the page that lists
	// its articles, see internal/sources/site.
	KindSite SourceKind = "site"
	// KindEvents is a list of what happened on chain, one event an item,
	// like the hacks DefiLlama lists, see internal/sources/events.
	KindEvents SourceKind = "events"
	// KindBookmarks is the bookmarks of the account the app is signed in
	// to on X: every post Tim bookmarks there goes into the brief, see
	// Item.Bookmarked and internal/sources/x's Bookmarks.
	KindBookmarks SourceKind = "bookmarks"
)

// SourceState is where a source is in its life, see the spec's Finding
// new sources.
type SourceState string

// The states a source passes through.
const (
	Suggested SourceState = "suggested"
	Probation SourceState = "probation"
	Active    SourceState = "active"
	Retired   SourceState = "retired"
	// Wire is a news wire: read at every collection, its items make
	// stories as any source's do, and Find sources follows their links
	// to where the news started too, see Data.Age and
	// docs/decisions/2026-12-15-news-wires-read-for-their-links.md.
	Wire   SourceState = "wire"
	Paused SourceState = "paused"
	// Removed is a source Tim removed. It is kept, with its cursor and
	// its health, but neither read nor listed, so Put it back, or adding
	// it again, brings it back as it was.
	Removed SourceState = "removed"
)

// Source is one place collections read from: an X account, a forum, a
// feed, a Farcaster account or channel, or an Exa search. The
// collection, internal/collect, is the one writer of its cursor and its
// health.
type Source struct {
	ID      int64      `json:"id"`
	Kind    SourceKind `json:"kind"`
	Address string     `json:"address"`
	// Name is the name the user typed over it on Sources, see
	// Data.NameSource, empty for one named by its link, see
	// collect.Kinds.Title.
	Name  string      `json:"name,omitempty"`
	State SourceState `json:"state"`
	// Cursor is where the next collection carries on: a post ID, an
	// ETag, a Last-Modified date or a time, as the kind needs.
	Cursor  string    `json:"cursor,omitempty"`
	Added   time.Time `json:"added"`
	Checked time.Time `json:"checked,omitzero"`
	// ReadTo is when the last collection that read it whole and kept what
	// it gave began: everything it published before then was asked for.
	// Zero for a source never read whole, or not read by a collection
	// since, like a paused one, see Collector.Collect. Health does not
	// say it: that keeps the last KeptCollections alone, and counts a
	// read whose news was not kept, or that left some to the next.
	ReadTo time.Time `json:"read_to,omitzero"`
	// Errors is how many collections in a row failed on it.
	Errors int `json:"errors,omitempty"`
	// Health is what its last collections made of it, the newest last,
	// at most KeptCollections of them.
	Health []Collection `json:"health,omitempty"`
	// Found is when it last gave an item that was new.
	Found time.Time `json:"found,omitzero"`
	// Was is the state a removed source had, which putting it back gives
	// it again.
	Was SourceState `json:"was,omitempty"`
	// Spent is what it cost this month, for a source of a paid API.
	Spent Spend `json:"spent,omitzero"`
	// Since is when it came into its state, the start of its probation
	// or of its time as active, zero for a source from before 11
	// December 2026, whose Added stands in.
	Since time.Time `json:"since,omitzero"`
	// Why is why the app suggested it, or moved it on, in words, see
	// internal/discover and Data.Age. Empty for a source added or moved
	// by hand.
	Why string `json:"why,omitempty"`
	// Resumes is the state a paused source had, which Resume gives it
	// again, and Paused when it was paused, so its time on probation or
	// as active does not run while it is.
	Resumes SourceState `json:"resumes,omitempty"`
	Paused  time.Time   `json:"paused,omitzero"`
	// By is the way Find sources found it, as Sources names it, Briefs or
	// Exa, empty for a source added by hand or found before 12
	// December 2026, see internal/discover.
	By string `json:"by,omitempty"`
	// Newest is the newest item it had when it was found, so Suggested
	// shows what it says, nil when it was not read before it was
	// suggested.
	Newest *Newest `json:"newest,omitempty"`
	// Kept is when the user removed the app's suggestion to remove the
	// source for its cost, see Data.Costly, which does not suggest it
	// again for ProbationBriefs briefs, the time a source has on
	// probation.
	Kept time.Time `json:"kept,omitzero"`
	// Search is the key of the search that found it, see Search, empty
	// for one no search found.
	Search string `json:"search,omitempty"`
	// Unknown says the app removed it as it opened, since its kind's
	// reader did not know its address, as a build older than the one
	// that added it does. A build that knows it again brings it back,
	// see collect.AddStarting, issue 241. One Tim removed has none.
	Unknown bool  `json:"unknown,omitempty"`
	Newer   Newer `json:",embed"`
}

// Newest is a source's newest item as Suggested shows it: its title,
// when it was published, and its link, which Suggested opens.
type Newest struct {
	Title string    `json:"title"`
	At    time.Time `json:"at"`
	URL   string    `json:"url,omitempty"`
	Newer Newer     `json:",embed"`
}

// KeptCollections is how many collections of a source its health keeps,
// so Sources can say Failed 3 of last 10.
const KeptCollections = 10

// Collection is what one collection made of one source.
type Collection struct {
	At time.Time `json:"at"`
	// Found is how many items were new.
	Found int `json:"found"`
	// Error is why it failed, empty when it did not.
	Error string `json:"error,omitempty"`
	// Hung says the Error is that the collection gave up on it, since it
	// had not answered when every other source was read, see collect's
	// patience.
	Hung bool          `json:"hung,omitempty"`
	Took time.Duration `json:"took"`
	// Filled is how much of Took went into work that could wait, which
	// only fills the time the other sources take, see sources.Room.
	Filled time.Duration `json:"filled,omitempty"`
	// Cost is what it cost, in millionths of a dollar, and Once the part
	// of it paid once, see Spend.Once.
	Cost int64 `json:"cost,omitempty"`
	Once int64 `json:"once,omitempty"`
	// Skipped is why it was not read, when that was no fault of its own:
	// no key saved, or the month's budget spent.
	Skipped string `json:"skipped,omitempty"`
	// Cut is how many new items it gave past its cut-off, far more than
	// it usually gives, which were left out, the newest kept. More says
	// it had more still, which its reader never asked for, as X does to
	// pay for no more than the cut-off. A cut read does not count in
	// what the source usually gives, see collect's cut-off.
	Cut  int  `json:"cut,omitempty"`
	More bool `json:"more,omitempty"`
	// Kept is when the oldest item kept of a cut read is from. What the
	// source gives again from before it, in the same brief, stays left
	// out, so a feed that gives its whole window on every read lets no
	// more of a burst in on the next Collect.
	Kept time.Time `json:"kept,omitzero"`
	// Visited is how many places the walk of a site read or tried to,
	// and Missed how many of them could not be read while others could,
	// with Misses the first few by name and why. A walk that could read
	// none has Error too. All empty for a source that walks no site.
	Visited int    `json:"visited,omitempty"`
	Missed  int    `json:"missed,omitempty"`
	Misses  string `json:"misses,omitempty"`
	// Calls is how many calls that walk asked, but for the site's index
	// and a history filled in the room, what the cut-off on them is worked out from. More says it left
	// places for the next collection there.
	Calls int   `json:"calls,omitempty"`
	Newer Newer `json:",embed"`
}

// Collected keeps what a collection at made of the source: c in its
// health, the errors in a row, and when it last found something.
func (s *Source) Collected(c Collection) {
	s.Health = append(s.Health, c)
	if n := len(s.Health); n > KeptCollections {
		s.Health = append([]Collection(nil), s.Health[n-KeptCollections:]...)
	}
	s.Checked = c.At
	switch {
	case c.Error != "":
		s.Errors++
	case c.Skipped == "":
		s.Errors = 0
	}
	if c.Found > 0 {
		s.Found = c.At
	}
	if c.Cost > 0 {
		if month := MonthOf(c.At); s.Spent.Month != month {
			s.Spent = Spend{Month: month, Newer: s.Spent.Newer}
		}
		s.Spent.Micros += c.Cost
		s.Spent.Once += min(c.Once, c.Cost)
	}
}

// SpentIn is what the source cost in the month of at.
func (s Source) SpentIn(at time.Time) int64 {
	if s.Spent.Month != MonthOf(at) {
		return 0
	}
	return s.Spent.Micros
}

// The states of a source's health, as Sources colours them.
const (
	HealthNew  = "new"
	HealthGood = "good"
	// HealthFailed failed the last time it was read.
	HealthFailed = "bad"
	// HealthSome was read, but for some of the places of its site.
	HealthSome = "some"
	// HealthWaiting was not read for want of a key or a budget, no fault
	// of its own.
	HealthWaiting = "wait"
)

// quietAfter is how long without a new item before a source's health says
// for how long. It is OK all the same.
const quietAfter = 14 * 24 * time.Hour

// HealthAt says how the source stands at now, as a state, the words
// Sources shows, and why: OK, New with that it was not collected yet,
// Failed with how often and what the last failure said, OK with how long
// nothing came, Skipped with why it could not be read, Cut with
// what its last read left out as far more than usual, or how many places
// of its site failed, 2 failed, while others were read. The
// words are a word or two, so the column of Health is narrow, and why is
// behind the row's info mark, as Tim asked on 14 December 2026. A source whose last collection failed says so at
// once, in its row, so the one that failed is the one Tim sees. One that
// was read and had nothing new is OK, however long, as the user asked on
// 24 December 2026: nobody has to post.
func (s Source) HealthAt(now time.Time) (state, words, why string) {
	if len(s.Health) == 0 {
		return HealthNew, "New", "Not collected yet"
	}
	last := s.Health[len(s.Health)-1]
	if last.Skipped != "" {
		return HealthWaiting, "Skipped", last.Skipped
	}
	if s.Errors > 0 {
		failed := 0
		for _, c := range s.Health {
			if c.Error != "" {
				failed++
			}
		}
		return HealthFailed, "Failed", fmt.Sprintf("Failed %d of the last %d collections: %s", failed, len(s.Health), s.Failure())
	}
	// Some places of its site failed, as Tim asked on 21 December 2026,
	// so one that fails at some point is seen before all of them do.
	if last.Missed > 0 {
		return HealthSome, fmt.Sprintf("%d failed", last.Missed), fmt.Sprintf("%d of %d places failed. %s", last.Missed, last.Visited, last.Misses)
	}
	// A read that gave far more than usual did its work, and says what
	// it left out, so a burst of spam or a big day is seen.
	switch {
	case last.Cut > 0:
		return HealthGood, "Cut", fmt.Sprintf("Gave far more than usual: kept the newest %d, left out %d", last.Found, last.Cut)
	case last.More && last.Visited > 0:
		return HealthGood, "Cut", fmt.Sprintf("Had far more to ask than usual: read %d places and left the rest for the next Collect", last.Visited)
	case last.More:
		return HealthGood, "Cut", fmt.Sprintf("Had far more than usual: read %d and left the rest unread", last.Found)
	}
	since := s.Found
	if since.IsZero() {
		since = s.Added
	}
	if quiet := now.Sub(since); quiet >= quietAfter {
		return HealthGood, "OK", fmt.Sprintf("Nothing new for %d days", int(quiet/(24*time.Hour)))
	}
	return HealthGood, "OK", ""
}

// since is when s came into its state.
func (s Source) since() time.Time {
	if s.Since.IsZero() {
		return s.Added
	}
	return s.Since
}

// Due says whether a collection reads the source: one that is active,
// on probation or a wire. A suggested one waits for Tim, and a retired
// or paused one is not read.
func (s Source) Due() bool {
	return s.State == Active || s.State == Probation || s.State == Wire
}

// NeedsLook says Tim should look at the source at now: one collections
// read failed, or some places of it did, or waits for a key or a budget. Sources lists it under
// Failing, and the source Today says failed is one of them.
func (s Source) NeedsLook(now time.Time) bool {
	if !s.Due() {
		return false
	}
	switch state, _, _ := s.HealthAt(now); state {
	case HealthFailed, HealthSome, HealthWaiting:
		return true
	}
	return false
}

// lostFrom is how many collections in a row have to fail on a source until it
// counts as lost, beside FreshDays without a word of it.
const lostFrom = 3

// Lost says collections read the source and nothing came of it for so long at
// now that its news is old by the time it answers. The app tries on, and the user
// may pause it. One that failed a time or two is not, since most sites that fail
// answer again by themselves. One never read whole, or paused since, which
// forgets when it was, is held to the first of the failures its health has.
func (s Source) Lost(now time.Time) bool {
	from := s.ReadTo
	if from.IsZero() {
		from = now
		for _, c := range slices.Backward(s.Health) {
			if c.Error == "" {
				break
			}
			from = c.At
		}
	}
	return s.Due() && s.Errors >= lostFrom && now.Sub(from) >= FreshDays*24*time.Hour
}

// Failure is what the last collection that failed on the source said, "" where
// none its health has did.
func (s Source) Failure() string {
	for _, c := range slices.Backward(s.Health) {
		if c.Error != "" {
			return c.Error
		}
	}
	return ""
}

// Tally is how the listed sources stand at one moment, the numbers on
// top of Sources and the counts of its tabs.
type Tally struct {
	// Listed is every source Sources lists, Read the ones collections
	// read, active or on probation, see Source.Due.
	Listed, Read int
	// Healthy, Failing and Waiting count the read sources by their
	// health, one some places of failed as Failing, Look the ones that need a look, see NeedsLook.
	Healthy, Failing, Waiting, Look int
	Suggested                       int
}

// Listed is every source Sources lists, in the order they were added:
// all but the removed ones.
func (d *Data) Listed() []*Source {
	out := make([]*Source, 0, len(d.Sources))
	for _, src := range d.Sources {
		if src.State != Removed {
			out = append(out, src)
		}
	}
	return out
}

// Tally counts the listed sources by how they stand at now.
func (d *Data) Tally(now time.Time) Tally {
	var t Tally
	for _, src := range d.Listed() {
		t.Listed++
		if src.State == Suggested {
			t.Suggested++
		}
		if !src.Due() {
			continue
		}
		t.Read++
		if src.NeedsLook(now) {
			t.Look++
		}
		switch state, _, _ := src.HealthAt(now); state {
		case HealthGood:
			t.Healthy++
		case HealthFailed, HealthSome:
			t.Failing++
		case HealthWaiting:
			t.Waiting++
		}
	}
	return t
}

// Source is the source id, nil when there is none.
func (d *Data) Source(id int64) *Source {
	for _, src := range d.Sources {
		if src.ID == id {
			return src
		}
	}
	return nil
}

// MaxSourceName is how long the name the user gives a source may be, in
// runes, as a tag's name.
const MaxSourceName = MaxTagName

// NameSource gives the listed source id the name typed over the one
// Sources shows, and gives it as it was and as it is. No name, or link,
// what the source is named without one, is none: it is named by its link
// again.
func (d *Data) NameSource(id int64, name, link string) (before, after Source, err error) {
	src := d.Source(id)
	if src == nil || src.State == Removed {
		return Source{}, Source{}, fmt.Errorf("there is no source %d to name", id)
	}
	if name = strings.Join(strings.Fields(name), " "); name == link {
		name = ""
	}
	if utf8.RuneCountInString(name) > MaxSourceName {
		return Source{}, Source{}, fmt.Errorf("a name is at most %d characters", MaxSourceName)
	}
	before = *src
	src.Name = name
	return before, *src, nil
}

// RemoveSource removes a listed source and gives it as it was. The next
// collection leaves it out.
func (d *Data) RemoveSource(id int64) (Source, error) {
	src := d.Source(id)
	if src == nil || src.State == Removed {
		return Source{}, fmt.Errorf("there is no source %d to remove", id)
	}
	before := *src
	src.Was, src.State = src.State, Removed
	return before, nil
}

// PutBackSource brings a removed source back as it was, in the place it
// had, and gives it.
func (d *Data) PutBackSource(id int64) (Source, error) {
	src := d.Source(id)
	if src == nil || src.State != Removed {
		return Source{}, fmt.Errorf("there is no source %d to put back", id)
	}
	src.State, src.Was, src.Unknown = src.Was, "", false
	if src.State == "" {
		src.State = Active
	}
	return *src, nil
}
