# What is typed over a suggested tag is kept beside the tags

24 December 2026, for a name fixed on Suggested before its check.

## The problem

The user fixes the name of an account on Tags, Suggested, and presses
Return. The suggestion was added at once, so he could not fix a name
without also taking it: "if I fix the name in the input field and hit
enter the name is not fixed, but the item is accepted". From now on a
click on the name types over it, Return saves it, and only the check
adds it.

On the code as it is, main at acab0d1:

- A suggestion is kept nowhere. `store.Suggest` works it out from the
  open brief's stories each time Tags is read, so there is nothing to
  write a fixed name on.
- The one way in was `Data.AddTypedTag`, which makes a tag.
- An account comes back in later briefs, and is another suggestion of
  the same account by then.

## Five simulations

### 1. The page keeps it

Principle: state lives where it is used. `Tags.svelte` holds what was
typed until the check. No Go changes, and one name crosses, the old
`AddTagAs`. A restart, an update or a failed page loses the words with
nothing said, and everything in this app saves at once.

### 2. A tag that is only suggested

Principle: one primitive, extended. `Tag` gains a state, and a name
typed over makes a tag in it. Every reader of the tags has to leave it
out: `Tags.Of`, `Find`, `First`, `Named`, `Out`, `Free` and the page, the
seven that today read a list where all but `Never` count. One missed
tags a stranger in a brief. It was weighed as Met on 21 December 2026,
[tags suggested from what the app reads](2026-12-21-tags-suggested-from-what-the-app-reads.md),
and dropped for its other life cycle. That still holds: a tag is kept
until it is removed, and a suggestion ends with its brief.

### 3. On the item it came from

Principle: what changes together stands together. The name is written on
`Item.Name` of the brief. It goes with the brief, needs no forgetting,
and is lost in the next brief, where the same account is suggested under
its old name again. An account a story only names has no item, so it
would need a second place. It also changes what a source said.

### 4. A line of the decision log, read back

Principle: every act is in the log already. Suggested reads the last
line of each account. Nothing new is kept, and reading Tags reads the
whole log, which only grows. The log is for measuring and is read for
nothing else but Undo.

### 5. A map beside the tags, by account

Principle: a life of its own gets a place of its own. `Data.Edited`
holds a `Tag` by its network and handle, for 60 days as an item's words.
Two functions know it, `EditSuggested`, which writes it, and
`AddNamedTag`, which takes it at the check. `suggestedTags` lays it over
what `Suggest` gives. No reader of the tags changes.

## What converges

Four of the five keep it in Go. Three find the account by its network and
handle, since nothing else outlives a brief. Two need every other reader
to know that some rows are not real, 2 and 3, and that is what 5 does
without. The checks are the same as a tag's in all of them, so they are
one function, `Data.checked`, under `EditTag` and `EditSuggested`.

## The decision

Candidate 5, each layer using only those under it:

1. `internal/store/tags.go`: `Data.Edited`, `EditSuggested`, and the
   check in `AddNamedTag`.
2. `cmd/ethertimes-app/tags.go`: `EditSuggested` for the page, and
   `suggestedTags`, which shows what was typed.
3. `frontend/src/screens/Tags.svelte`, through `Typed.svelte`.

Only the check of a suggestion takes what was typed. It is the one
caller that gives a name, so a link pasted on Tags or in a draft is the
account it names, whatever was typed over its suggestion once.

A source's name typed over needs none of this: a source is kept, and
`Source.Name` was there. It is what the user calls it on Sources. The
model goes on reading the address.

## What follows

`ethertimes.json` gains one small map, forgotten after 60 days. A third
kind of thing typed over before it is taken in would be the sign that
suggestions want a place of their own, all of them, and not only the
words typed over them. A tag found under another account than its row
said would show this one was wrong.
