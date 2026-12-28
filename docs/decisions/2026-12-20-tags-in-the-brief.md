# Tags in the brief

## The problem

The user asked on 19 and 20 December 2026 for the brief to tag the
people and organisations its stories name, on X, on Farcaster and in the
email, to grow the newsletter on X. Their rules, 20 December 2026:

- Tag people too, not only organisations.
- One or two tags a brief, and nobody twice in about ten days.
- In the email or on Substack a tag is a real link, to the X account, or
  to Farcaster when X is not known.
- A tag shows in a draft as @ and the handle, in an accent colour, once
  a draft, in the blurb, never in the headline. Each draft may tag
  someone else.
- A click on a tag opens a menu over the draft card: the name, the X
  account, the Farcaster account, each opening the profile, and Remove
  tag. Typing @ lists the names free to tag, and a profile link pasted
  there adds one.
- Tags are a page of their own, Tags and Suggested, laid out like the
  Sources table, not a tab of Sources: a tag lives another life than a
  source.
- New names never show in a draft. They wait under Suggested.
- No tags from the note, which the model reads.

What the code has today: an X post's author is `Item.Author`, "@handle",
and a cast's the same, with no display name. A draft is
`store.Draft{Headline, Blurb}`, written by `internal/stories` and edited
by the user through `internal/review`. The brief as it goes out is
`brief.Of`, written as Markdown and the email's HTML by `internal/brief`,
and as a thread by `brief.Thread`, which `internal/publish` fits to each
network. A brief that went out keeps its email, `Brief.Sent`.

## Five simulations

### 1. A tag is a kind of source

Principle: one primitive per thing, so an account is a source of kind X
or Farcaster with a flag that says it is tagged. The Sources table,
tabs and acts come for free. What moves: `store.Source` gains a name to
tag by and a last-tagged time. What it costs: a source is read, paused,
put on probation and retired by its yield. A tag is named and waits ten
days. An account that is a tag but not a source would be a source that
is never read, and every reader, budget and count would need to skip
it. The user ruled it out: different life cycles, different interfaces.

### 2. Tags in `ethertimes.json`, beside the sources

Principle: the store keeps the app's small lasting state in one file,
with its rules on `Data`, as the searches are, `Data.AddSearch` and the
rest. A tag is `store.Tag`, a name and two handles, and `Data.Tags`.
Removing one keeps it as never, so it is not suggested again. When it
was last tagged is not kept on the tag: it is read from the briefs that
went out, each keeping the handles it tagged on its sent email,
`Email.Tags`, through the index the store keeps of every brief. The
names that cross: `store.Tag`, `Tags.Find`, `Named`, `Free`,
`Store.Tagged`. Next changes, a tag found on DefiLlama or a check of an
account on X, touch `internal/discover` and `Data.AddTag` alone.

### 3. A file of their own, `tags.json`

Principle: each kind of thing its own file. Same shape as 2, with a
second lock and a second writer. What it buys: nothing a file of a few
kilobytes needs. Every other small list of the app is in
`ethertimes.json`, and a second file is a second way to read and write
the same kind of thing.

### 4. Tags kept on each brief

Principle: what a brief says is the brief's. Each brief keeps who it
tags. What it costs: the names and accounts would be typed again in
every brief, or copied from the one before, as Queued stories are. The
ten-day rule reads across briefs anyway. A tag is the user's lasting
knowledge of who is who, not a part of one day's work.

### 5. No record: tags read from the items, choices in the log

Principle: keep nothing that can be worked out. Suggestions come from
the authors of the items, and the user's accepts and rejects are lines in
`decisions.jsonl`. What it costs: the app would read its own log to know
its state, which the log rules keep for a tool outside the app, and an
edit of a name would be a line to replay. The log stays the record of
acts, not the state.

## What converges

Four of the five keep tags apart from sources and apart from a brief.
Three find the last time a tag went out from the briefs themselves,
since a brief that went out is the one place that knows what it said.
All five carry a tag in the draft as its words, @ and the handle, so
the user edits it as any word, and Undo takes it back like any
edit. Only 1 reuses the Sources code, and only 5 keeps no new state.

## The decision

Candidate 2, in layers, each using only those under it:

1. `internal/store`: `Tag`, `Data.Tags` with `AddTag`, `EditTag`,
   `NeverTag` and `ForgetTag`, which hold the rules, `ParseProfile` for
   a pasted link, `Tags.Find`, `First`, `Named` and `Out` for a tag in
   a text, `Free` for the ten days, `Email.Tags` and `Store.Tagged`.
2. `internal/stories` gives the model every draft with the names,
   `named`, and tags nobody: the user tags by hand, with @, as they
   chose on 21 December 2026, until the drafts are good enough to tag
   well. A first build tagged each draft's first free name as it
   landed, `Tags.Mark`, taken out that day.
   `internal/brief` tags at most two a brief, `brief.tag`, each
   free and none twice, and names the rest. The email links a tag in
   X's blue, a thread says @ and the handle that network knows or the
   name. `internal/publish` keeps the handles on the sent email.
3. `cmd/ethertimes-app/tags.go`: the Tags page, its suggestions from the
   authors of the posts and casts of the stories in the open brief, and
   the acts, through `Data` alone. What the user types over a suggestion
   is kept beside the tags since 24 December 2026, see
   [its record](2026-12-24-what-is-typed-over-a-suggestion.md).
4. The interface: the Tags page, `screens/Tags.svelte`, in the Sources
   table's own styles, `listing.css`, the tag in a draft and the email
   preview, `lib/tags.ts`, and its menu and the @ list, both
   `TagPop.svelte`. The panel is not `Pick.svelte`: the keyboard stays
   in the words at the caret while the @ list is open, which a list
   that takes the focus cannot do.

## How a tag is carried in a draft

All five carry a tag as its words. Three other ways were weighed, and
each lost to the same thing, that a blurb is words the user edits:

- A field on the draft, `Draft.Tag`, beside the blurb. An edit that
  removes the name would leave a tag the words no longer say, and the
  user would need a control of its own to see or change it.
- Marks in the text, like a link's span kept beside it. Every edit, a
  drag of a sentence, Undo, the model writing again, would have to move
  the marks with the words.
- The name in the words, tagged only at Publish. The user would not see
  in a draft whom it tags until the brief went out.

The token is what the user sees and types, so it needs no second
record. What it costs: the model must never see one, so every text it
reads goes through `Named`, and a token of a handle no tag has loses
its @ on the way out, `Tags.Out`.

## What follows

It costs one list in `ethertimes.json`, one field on the sent email,
and a read of the briefs' index of the last ten days when a draft lands
and when the brief is drawn, which the index answers from memory after
the first read. The Tags page reads the index of every brief, to say
when each tag last went out, once each time the page opens.

Today tells the drafts whom each story tags, `brief.Tagging`, by the
same rule `Of` sends them by, as the user asked on 21 December 2026: a
tag that would go out as the name shows in red, and once the other
stories of the brief tag two, the @ list of a story in the brief offers
no more names and says so. A story outside the brief tags as it likes
until it is taken in. Why a tag cannot go out is said at the tag, on
the menu of the red one beside its name and in the @ list beside the name
typed, in the red of the tag, since
the user missed it on 27 December 2026: DefiLlama had been tagged four
days before, and the list offered only a link to paste. A suggestion is named by its handle until the user names it,
since an item carries no display name. It buys tags that never go out
more than twice a brief or twice in ten days, by one rule in one place.

It would be wrong if the user wants a tag in a brief that went out before
`Email.Tags` was kept to count, or wants a tag changed on a draft that
went out: both read the brief as it went.
