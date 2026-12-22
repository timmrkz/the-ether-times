# The log hears an act where every act passes

22 December 2026, issue "The app log should tell what the user did and
what came of it".

## The problem

The user, 22 December 2026: "make sure that the app logs can tell most of
the things happening while a user is operating within it. What we do not
have logs for can't be improved."

Counted in the report they made that day at 19:32:

- 57 of the 166 presses of its last run had no name, only `pressed
  button`. All stood in the pane of a story, which is `data-private`.
- 146 of its 220 acts were followed by no line, so nobody could tell a
  press that changed something from one that did nothing.
- 93 % of the bytes of the log were llama-server's steps, 31 MB in under
  four days, and the log holds about four of its files.
- An error in the window named a column of the one built script.

What stays: the log never holds the text of an item, a story, a note or
a draft, only what a person meant is an act, and no press gets slower.
There are 146 controls in 49 Svelte files, 137 calls to Go, and 11
places that write to the decision log.

## Five simulations

### 1. Who knows what the act means: a line at each handler

Every button's handler says what it did, in words made for it. The best
words there can be, and no new boundary. About 146 handlers change, each
new one has to remember, and nothing can check that it did: a handler
that says nothing looks like one with nothing to say. This is how the log
came to miss what it missed. Dropped, but for what a control alone knows,
its name.

### 2. What changes together: a command layer in the window

Every act becomes a value, `{act: "queue", story}`, run by one function
that logs it, and a button and a shortcut hand in the same one. Shortcuts
have such a list already, for the 23 acts of Today. The rest would
move to it, with their results, their errors and their waiting, a
second door to Go in front of `api.ts`. It buys what the door there is
gives by naming its calls. Kept from it: a shortcut is named by the act
in its list, not by its key.

### 3. Where state lives: only the Go side writes

Every binding on `*EtherTimes` logs itself, so the truth is written where
it is kept. Of the 137 methods called 101 do something, 41 of them an act
the decision log takes, and Wails gives no place round them all. The one place there is, is under
them: `Log.Append` in the store, which every act on a story, a source, a
search and a tag passes. Kept: the store tells whoever listens of each
line it wrote, and the app's log writes its number, with the press.

### 4. What runs together: work it out when the report is read

Nothing new is written. A script joins the presses of the log, the
decision log and the briefs by their times. No cost in the app. But two
presses in one second join wrong, a setting is in no log at all, and what
was on screen is gone. Dropped: a join by time is a guess, and one by an
id is not.

### 5. What a test has to build: a table that must be whole

What can be forgotten is made impossible to leave out. Every call to Go
passes one function, `call` in `api.ts`, so a table with a row for each
method, which the type of that function reads, cannot miss one: the types
fail. Every control is an element of a Svelte file, so a test that reads
the files with Svelte's own parser finds each one the log could not name,
on every screen and in every state, where a walk sees only the states it
walks. Kept.

## What converges

Three places are passed by every act: the press, which `said.ts` hears
for the whole window, the door to Go, and the decision log. All but the
first design end in one of them. The name of a control is the one thing
none of them knows, so it is written on the control and a test asks for
it. What is on screen is state, not an act, and is said where that state
is owned, once it changes.

## The decision

| Layer | What it says to the log |
| --- | --- |
| a control | its name, `data-log` or its label, and what it is part of, `data-of` |
| `said.ts` | the press or the key, with the act it asks for |
| `shows.ts` | what the app shows, when it changes |
| `api.ts` with `calls.ts` | what a call did once it went well, for what no other log holds |
| `internal/store/` | each line of the decision log, through `Log.Tell` |
| `applog.go` | writes them, the steps of llama-server in a file beside |
| `windowlines.go` | an error of the window by our file and line |

The words of `calls.ts` are ids, names of settings and the app's own, and
a test hands every call a secret and looks for it in the line.

llama-server keeps every step it wrote before, in `llama-server.log` with
a cap of its own. Leaving the steps out was the other way: they found
slow answers in earlier reports, and nobody can ask for them afterwards.

The place of a window's error is looked up in the app, not by whoever
reads the report, since the report alone has to tell. The map holds no
source text, and the lookup is 60 lines and no new package.

## What follows

- A new control, a new call and a new act of the decision log are heard
  without a line of logging written for them, and one left out fails.
- What is new on screen has no such check. The review looks for it.
- The disk holds up to twice what it did, about 26 MB in place of 13.
- It was wrong if a report still leaves a reader asking what a press did,
  or if a line ever holds what somebody wrote.
