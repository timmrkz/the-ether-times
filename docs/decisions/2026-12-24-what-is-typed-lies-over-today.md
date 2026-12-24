# What is typed lies over Today until Go has it

24 December 2026, for fields whose words show everywhere as they are
typed.

## The problem

The user asked that "the fields that I'm updating in the app update the
preview and its own representation in real time and not only after I
leave a field or click somewhere else". On the code as it is, main at
2838475, a word typed on a card, in the email or in a note stood in its
field alone:

- Go is told the words 0.3 s after the last key, and tells the window
  Today only from `EditDone` and `NoteDone`, once the field is left.
- The story's row, the seconds of its card, the brief's reading time and
  the card's name are all drawn from what Go sends. That is four places
  for a card, three for the email and two for a note.
- Making Today takes Go about 20 ms on a busy day of 343 stories, and a
  key is drawn in 1.5 ms.

## Five simulations

### 1. Go answers every key

Principle: Go is the one that knows. Every key saves and is answered with
Today. No rule is copied and nothing new is held. It writes the brief's
file whole at every key, 2.4 MB on that day, and the row follows a
frame or two late, later while a Collect runs. Answers overtake keys, so
the window needs an order for them. About 3 files.

### 2. Each place reads the field

Principle: state lives where it is used. The row asks the card for its
headline, the meter asks for the seconds. Four components learn of the
one typed into, and a row outlives the pane it would ask. Every new
place that shows a headline is a new gap. About 6 files.

### 3. A copy of Today laid over at every key

Principle: what is said is never changed. The window keeps Go's Today and
what the hand typed, and derives a third from both. It was built first.
A key made every row's object anew, so all of Today was looked at again:
3.3 ms a key against 1.7.

### 4. What is typed laid over Today where it changed

Principle: what changes together stands together. The window keeps what Go
said and what the hand typed, by story. A key writes the headline and
seconds of one row, so only what shows them is drawn again. A Today that
Go tells meanwhile is laid under it. Go's answer to the leaving is Today
with the words in it, and takes their place in one step. One store and
the three fields know it. About 0.2 ms a key.

### 5. The stories a store of their own, edited in the window

Principle: the window owns what it edits. Rows, cards and the email all
read one draft, and Go is sent changes to keep. Nothing is held twice.
It turns the truth round, against rule 2 of ARCHITECTURE.md: Undo, the
checks and drafts that land all change a draft from the Go side, so the
window would merge. Most of `frontend/src/lib/` and the three fields.

## What converges

Three of the five keep Go's word and the hand's apart, 3, 4 and 5 in its
own way. All but the first need the seconds and the first line of a note
worked out in the window. All five need the leaving answered with Today,
or the old words show for a moment between the two.

## The decision

Candidate 4, each layer using only those under it:

1. `frontend/src/components/`: the card, the note and, through
   `lib/typing.svelte.ts`, the email say each key to `today.typing`.
2. `frontend/src/lib/today.svelte.ts`: `said`, `hands` and `logged`, and
   `typeOver` in `lib/today.ts`.
3. `cmd/ethertimes-app/`: `EditDone` and `NoteDone` answer with Today.
4. `internal/brief/` and `internal/review/` keep the rules. Their copies,
   `seconds` in `lib/brief.ts` and `firstLine` in `lib/today.ts`, are
   held to the same cases, `internal/review/testdata/typed.json`.

A card keeps which draft is typed over and its words as the field holds
them, `follows` in `Drafts.svelte`, apart from `hands`. It was weighed
to have one of the two. They end at two moments, `hands` with Go's
Today and `follows` with the story read after it, which brings the
cards, and a row has no use for a card's place or its line breaks. What
both say, the seconds, is worked out once and given to both.

What takes the model or the web, a story's checks, is Go's alone. The
window reads them after each pause, and no link is asked for while the
note it stands in is typed into, `checking` in `briefing.go`.

## What follows

Two small rules live twice, and the shared cases fail when they part. A
new field typed into a story calls `today.typing` and is logged through
`today.logged`, and everything follows. A third rule to copy would be the
sign that Go should be asked at each key after all.
