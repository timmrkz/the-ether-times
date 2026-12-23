// Package stories is what becomes of the items of a brief before Tim's
// review, see the spec's Stories and Judge: the items grouped into
// stories by the ties between them, each story judged by the local model,
// and then the drafts of each story Tim took into the brief, see the spec's Drafting the brief. The brief has no
// opening line: Tim wants the news alone, 11 December 2026. It is the one writer of what the model makes of a story: its
// items, headline, section, judgement, drafts and
// whether it is covered. What Tim makes of one, his decision, its place
// in the brief, the draft he picks, his own wording and his note, is
// internal/review's.
//
// In order: the items not about crypto set aside first, each a story of
// its own that is never grouped or judged and stands at the foot of
// Rejected, see docs/decisions/2026-12-16-items-not-about-crypto-set-aside.md.
// Then the other items grouped into stories, each judged once. A change
// to code groups only with other changes to code, and a story of them
// alone waits unjudged under the news in Rejected until Tim takes it up,
// see docs/decisions/2026-12-17-code-changes-kept-apart.md. A story
// about what a sent brief already had is marked covered, with how that
// was found, or an update. The simulations and their votes were removed
// on 15 December 2026, see
// docs/decisions/2026-12-15-stories-grouped-by-ties.md, and after a
// Collect the best news is taken into the brief up to Settings' least, see
// ToTakeIn. Which is best the model says once every story is judged, by
// thinking about those it proposed side by side, see
// docs/decisions/2026-12-23-the-story-of-the-day.md. Then the
// drafts of each story in the brief, added in rounds. A story of the
// user's own is never judged, and is drafted only by Draft, from its note.
// Last, each story judged worth a brief is marked with whether it could
// wait a day, Story.Wait, by its headline's meaning and its words, and
// none is moved: Tim's acts are measured against the marks first, see
// docs/decisions/2026-12-16-stories-that-can-wait.md.
// A redraft is a round of its own, of any story, in the brief or not,
// with the pages the links of the user's note lead to, read through
// Editor.Pages, and which of them could not be read.
//
// The model is asked through Model, so the package knows nothing of how
// it runs, and a test answers for it: engine.Ask in the app. The reader
// of a note's links is handed in the same way, collect.Looker in the
// app. Every answer is untrusted text, read by a parser made for it and
// fuzzed. See
// docs/decisions/2026-12-10-stories-and-review.md,
// docs/decisions/2026-12-12-the-pages-a-note-links-to.md, and for the
// drafts docs/decisions/2026-12-11-the-brief-and-publishing.md.
package stories
