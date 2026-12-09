package store

import "time"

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
// feed, a GitHub repository. Batch 1 fills them in. Batch 0 only keeps
// the shape, so the file is right from the first build.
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
}
