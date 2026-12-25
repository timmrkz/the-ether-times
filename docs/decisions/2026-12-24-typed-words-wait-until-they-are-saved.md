# Typed words wait until they are saved

24 December 2026, for what is typed on Today when it cannot be saved.

## The problem

The user asked for the worst of what a scan of the front end found to be
fixed. One was that words typed in a draft or the email that cannot be
saved vanish from the screen, and Publish still offers to send the old
ones. On the code as it was:

- A card, the email, the subject and a note each put their save into
  `today.notes`, one promise. Two joined it and two wrote over it, so an
  act could overtake a note.
- Each let go of its words before the answer was back. A save that failed
  was a toast, and the field then showed what Go still had.
- `Publish.svelte` waited for `today.notes`, which never says that
  something failed.

## Five simulations

### 1. Each field keeps its own

Principle: state lives where it is used. The card, the email, the subject
and the note each hold their failed words, as `Note.svelte` does for Post
the rest, and Publish asks every field on screen. It takes 5 files and one
name, `settled`. A field that is gone cannot answer, and a card and the
email show the same words from two homes. So the words still vanish with
the pane.

### 2. Go keeps them

Principle: Go is the one that knows. A save always answers yes and Go holds
in memory what the disk refused. No field changes. But what Go sends is
then no longer what the files say, against rule 2 of ARCHITECTURE.md, and
every reader of a brief, the email's checks and Publish among them, has to
know which of the two it reads. About 6 packages.

### 3. The web view's own storage

Principle: what must not be lost is written down at once. Every key goes to
`localStorage` as well, and is offered back at the next start. It is the
only one that outlives a quit. It is also a second file of the user's
words outside the app's folder, which no Forget reaches, and a start has to
merge the two. About 7 files.

### 4. One line of saves, which holds what failed

Principle: what waits for one thing stands in one place. Every save joins
one line with its words and the call that keeps them. What fails stays
there under its brief, story and field. A field reads its words from there,
an act and Publish ask it whether all are kept, and it tries again. One new
file, 7 callers, four names: `keep`, `done`, `settled`, `lost`.

### 5. The hand stays in the field

Principle: one thing at a time. A field whose words are not saved keeps the
keyboard, as a form does, until they are. Nothing new is held. On a full
disk the app then lets nobody out of a blurb, and the next brief, which a
Collect opens by itself, takes the field away all the same. About 4 files.

## What converges

All but the second keep the words in the window. Three of the five need
them by brief, story and field, since the field on screen may be another
one by then. Four need Publish to ask, and to be told yes or no. Only the
third outlives a quit, and only it needs a second file.

## The decision

Candidate 4, each layer using only those under it:

1. The fields, `Drafts.svelte`, `Story.svelte`, `lib/typing.svelte.ts` for
   the email and `lib/subject.svelte.ts` for the subject, hand over their words with the call that saves
   them, and show `lost` where there is any.
2. `lib/today.svelte.ts` owns the one line, `today.saves`. Every act waits
   for it, and `unsaved` says in a toast what was not done, and where the
   words stand, by the story's place in its list, never by its text.
3. `lib/saves.svelte.ts` knows no screen and no call: the order, what
   failed, and when it is tried again.

Words are let go of only once nothing takes them any more: their brief is
no longer the newest, or went out, or their story is gone. A toast then says which
words were not kept, by where they stood.

`hands` in `today.svelte.ts` stays apart, see
[the record of what is typed](2026-12-24-what-is-typed-lies-over-today.md):
it is what a row shows at every key, and this is what a save holds. A save
that goes through draws nothing.

## What follows

Each field still keeps its own short rest after the last key, and its last
words until then. A fifth field would be the time to give them one.

A new field typed into on Today joins with `keep` and `done`, and Publish
waits for it with no change. Words that were never saved are still lost
when the app quits. A report of that would be the sign to take up the
third candidate.
