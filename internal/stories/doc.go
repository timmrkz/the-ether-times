// Package stories is what becomes of the items of a brief before Tim's
// review, see the spec's Stories, Judge and Simulate: the items grouped
// into stories, each story judged by the local model, and the brief
// picked several times by simulated editors, whose votes give each story
// its default and the brief its order, and then the drafts of each story
// in the brief, see the spec's Drafting the brief. The brief has no
// opening line: Tim wants the news alone, 11 December 2026. It is the one writer of what the model makes of a story: its
// items, headline, section, judgement, votes, default, drafts and
// whether it is covered. What Tim makes of one, his decision, its place
// in the brief, the draft he picks, his own wording and his note, is
// internal/review's.
//
// In order: the items grouped into stories, each judged once. A story
// about what a sent brief already had is marked covered, with how that
// was found, or an update. Then the simulations through their lenses,
// the votes that give the default selection, filled up by votes from
// the close calls to the fewest stories Settings asks for, the close
// calls, and the agreement with what went out. Then the drafts of each
// story in the brief, added in rounds. A story of the user's own is
// never judged or voted on, and is drafted only by Draft, from its note.
// A redraft is a round of its own, of any story, in the brief or not,
// with the pages the links of the user's note lead to, read through
// Editor.Pages, and which of them could not be read.
//
// The model is asked through Model, so the package knows nothing of how
// it runs, and a test answers for it. Every answer is untrusted text,
// read by a parser made for it and fuzzed.
//
// The model is a function it is handed, engine.Ask in the app, and so is
// the reader of a note's links, collect.Looker in the app. See
// docs/decisions/2026-12-10-stories-and-review.md,
// docs/decisions/2026-12-12-the-pages-a-note-links-to.md, and for the
// drafts docs/decisions/2026-12-11-the-brief-and-publishing.md.
package stories
