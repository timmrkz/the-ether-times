package store

import (
	"fmt"
	"time"
)

// SourceKind is what a source is, and so how a collection reads it.
type SourceKind string

// The kinds of source there are, see the spec's Sources.
const (
	KindX         SourceKind = "x"
	KindExa       SourceKind = "exa"
	KindForum     SourceKind = "forum"
	KindGitHub    SourceKind = "github"
	KindFeed      SourceKind = "feed"
	KindFarcaster SourceKind = "farcaster"
	KindData      SourceKind = "data"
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
	Paused    SourceState = "paused"
)

// Source is one place collections read from: an X account, a forum, a
// feed, a GitHub repository, a Farcaster account or channel, or an Exa
// search. The collection, internal/collect, is the one writer of its
// cursor and its health.
type Source struct {
	ID      int64       `json:"id"`
	Kind    SourceKind  `json:"kind"`
	Address string      `json:"address"`
	Name    string      `json:"name,omitempty"`
	State   SourceState `json:"state"`
	// Cursor is where the next collection carries on: a post ID, an
	// ETag, a Last-Modified date or a time, as the kind needs.
	Cursor  string    `json:"cursor,omitempty"`
	Added   time.Time `json:"added"`
	Checked time.Time `json:"checked,omitzero"`
	// Errors is how many collections in a row failed on it.
	Errors int    `json:"errors,omitempty"`
	Note   string `json:"note,omitempty"`
	// Health is what its last collections made of it, the newest last,
	// at most KeptCollections of them.
	Health []Collection `json:"health,omitempty"`
	// Found is when it last gave an item that was new.
	Found time.Time `json:"found,omitzero"`
	// Spent is what it cost this month, for a source of a paid API.
	Spent Spend `json:"spent,omitzero"`
	// Replies lets an X account's replies in, for an account that
	// answers with substance. Reposts stay out.
	Replies bool `json:"replies,omitempty"`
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
	Error string        `json:"error,omitempty"`
	Took  time.Duration `json:"took"`
	// Cost is what it cost, in millionths of a dollar.
	Cost int64 `json:"cost,omitempty"`
	// Skipped is why it was not read, when that was no fault of its own:
	// no key saved, or the month's budget spent.
	Skipped string `json:"skipped,omitempty"`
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
		spent := c.Cost
		if s.Spent.Month == monthOf(c.At) {
			spent += s.Spent.Micros
		}
		s.Spent = Spend{Month: monthOf(c.At), Micros: spent}
	}
}

// SpentIn is what the source cost in the month of at.
func (s Source) SpentIn(at time.Time) int64 {
	if s.Spent.Month != monthOf(at) {
		return 0
	}
	return s.Spent.Micros
}

// The states of a source's health, as Sources colours them.
const (
	HealthNew  = "new"
	HealthGood = "good"
	// HealthEmpty has found nothing for Empty.
	HealthEmpty = "warn"
	// HealthFailed failed the last time it was read.
	HealthFailed = "bad"
	// HealthWaiting was not read for want of a key or a budget, no fault
	// of its own.
	HealthWaiting = "wait"
)

// Empty is how long without a new item makes a source empty, see the
// spec's Health.
const Empty = 14 * 24 * time.Hour

// HealthAt says how the source stands at now, as a state, the words
// Sources shows, and why: OK, Failed 1 of last 4 with what the last
// failure said, Empty for 14 days, or why it could not be read. A source
// whose last collection failed says so at once, in its row, so the one
// that failed is the one Tim sees.
func (s Source) HealthAt(now time.Time) (state, words, why string) {
	if len(s.Health) == 0 {
		return HealthNew, "Not collected yet", ""
	}
	last := s.Health[len(s.Health)-1]
	if last.Skipped != "" {
		return HealthWaiting, last.Skipped, ""
	}
	if s.Errors > 0 {
		failed, said := 0, ""
		for _, c := range s.Health {
			if c.Error != "" {
				failed++
				said = c.Error
			}
		}
		return HealthFailed, fmt.Sprintf("Failed %d of last %d", failed, len(s.Health)), said
	}
	since := s.Found
	if since.IsZero() {
		since = s.Added
	}
	if quiet := now.Sub(since); quiet >= Empty {
		return HealthEmpty, fmt.Sprintf("Empty for %d days", int(quiet/(24*time.Hour))), ""
	}
	return HealthGood, "OK", ""
}

// Due says whether a collection reads the source: one that is active or
// on probation. A suggested one waits for Tim, and a retired or paused
// one is not read.
func (s Source) Due() bool {
	return s.State == Active || s.State == Probation
}
