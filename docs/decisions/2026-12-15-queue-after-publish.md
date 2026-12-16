# A story a sent brief did not send is queued after Publish

15 December 2026, for a story found in Rejected right after Publish.

## The problem

The user's report of 15 December 2026, 23:58 Berlin: "I just send a brief
for the day. and I found a story in rejected that I want to queue for
the next day. But now I can't move the story apparently. And I think I
should be able to just always cue it if I wanted to".

Read from the code on main at 749932a:

- A brief that went out, `Brief.Out`, is only read. `Store.UpdateOpen`
  refuses every change to it with `ErrOut`, and the window turns every
  key, button and drag off, `today.readOnly`.
- Only publishing writes a brief that is out, through
  `Store.UpdateBrief`: its step, its link and the email that went out.
- The next collection opens the next brief, `Store.OpenBrief`, which
  starts with the stories queued in the last one, `carryQueued`. Until
  then the sent brief is the newest.
- A resend, a test of the sent brief, builds the email from the stories
  in `Order`, the items and Settings, `brief.Compose`.
- Undo is off for a sent brief, `review.Today`, and an undo writes
  through `UpdateOpen`.

## Five simulations

**1. Who may know about whom: the store keeps what went out.** A second
update, `Store.UpdateUnsent`, takes a sent brief while it is the newest
and refuses a change to anything it sent, compared before and after.
`review` sends Queue, Reject and Reopen through it, and says which
stories they reach, `review.Unsent`. The window reads a mark on each
row. One new name crosses from `review` to the store, one field to the
window. Costs one pull request, about 150 lines.

**2. What changes together: a list of its own for the next brief.**
Queue on a sent brief writes the story to a list in `ethertimes.json`,
which `OpenBrief` empties into the next brief. The sent brief stays
untouched. A new home for state, a second way a story is queued, and
`carryQueued` reads two places. Undo needs a second book.

**3. Where state lives: the next brief opens at Publish.** Publishing
opens the next brief at once, and Queue on a story of the sent one
copies it there. No sent brief is ever written. But a collection's
window starts at the last brief's end, a brief with no items stands
open for a day, and the empty brief shows on Today after every Publish.
Touches publishing, collecting and Today.

**4. What runs together: `review` decides alone.** `review` checks the
act and the story and writes through `UpdateBrief`, past `UpdateOpen`.
No new store name, but the rule that keeps what went out moves out of
the store into one caller, and the next caller that wants an exception
copies it.

**5. What a test has to build: the brief keeps a copy of what it sent.**
At Publish the brief keeps a copy of its stories in `Sent`, beside the
email, and stops being out for acts. A test builds two briefs in one.
`Out` changes meaning for collecting, `Used` and the carry.

## What converges

Four of the five keep the sent brief as the place Queued lives, since
`carryQueued` already reads it, and four keep a rule in one place that
what went out never changes. Only 2 needs a new home for state, and only
3 changes when a brief opens, both dropped. 4 moves the rule out of the
store, dropped. 5 changes what `Out` means everywhere, dropped.

## The decision

Simulation 1, drawn as layers, each using only the ones under it:

    window      Today.svelte, Story.svelte    read Row.unsent, Undo and Redo
    bindings    cmd/ethertimes-app/today.go   Queue, Reject, Reopen, UndoAct on the brief shown
    review      review.Unsent, actUnsent      which stories, which acts, what Z reaches
    store       Store.UpdateUnsent            what went out stays as it went, only the newest

Z after Publish reaches only the acts logged after the brief's publish
line, so nothing done before it is taken back.

## What follows

It costs a compare of what went out, twice, on each act on a sent
brief. It buys a story found after Publish for the next brief, with Q,
X, the pane's buttons, a drag and Z. It would be wrong if a resend of a
sent brief ever came out different from the first send, or if the
next brief started without a story queued after Publish. Queueing from
an earlier brief, once the next one is open, is not part of it.
