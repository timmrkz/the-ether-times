# What a thing is comes from what the app has, for one draft to tell

26 December 2026.

## The problem

The user, 26 December 2026: "we need to find other levers that make the app
better in problematic areas", with blocks "that we can maybe test against
one another, or change design and architecture the way research is being
done", instead of better wordings of the prompts.

Their notes on the stories of 17 to 26 December ask for the same few
things. About five ask what the thing in the headline is, like Kleros. About
six ask why it happened. Five say it was told before, one of them the hack of
Truebit, eleven months old. The drafts seldom say what a thing is, because no
layer is asked for it by itself: the model's answer to "what exactly
happened" closes the question, and nobody checks that it says what the thing
is.

## Five simulations

Each was tried on the stories of the user's own reports before any code,
one run each, so small differences say nothing.

### 1. A form the research fills

Eight blanks a story, who, what, when, how much, on which chain, what it is,
why, and what it means for Ethereum, and research runs until they are full.

- Layers: `internal/research` owns the form, `internal/store` keeps it.
- What moves: the questions of Settings become the blanks.
- Next changes: a new blank is a new field everywhere.
- Cost: research asks seven standing questions of every story already, so
  the form is a second name for them. On 12 stories the blank for Ethereum
  stayed empty 12 times.

### 2. A strict check of every answer

The questions stay, and the model is asked of each closed one whether its
sentence really answers it.

- Layers: one more ask in `internal/research`, after each round.
- What moves: when a question counts as closed.
- Next changes: every new question needs its own wording of the check.
- Cost: on 17 stories it found what the thing is for 10, and said yes to 5
  of the 7 wrong ones. It found a full reason for none.

### 3. A card for each thing, kept between days

What was learnt of Kleros is kept on its card and read the next time.

- Layers: a new file of `internal/store`, filled by `internal/research`.
- What moves: a new home for state, with its own rules for what is out of
  date.
- Next changes: every reader of a card has to know how old it may be.
- Cost: the archive holds the same facts already. About one in five stories
  that went out was about a thing researched before.

### 4. The app learns which place answers what

Every place, the notes, the pages, the archive, a list, Exa, is tried, and
the counts say which to ask first.

- Layers: counts beside `research.Learned`.
- What moves: the order of the places is a number and no line of code.
- Next changes: a new place starts with no count and is never tried first.
- Cost: about two months of stories before the counts say more than chance.

### 5. What each draft is handed is widened

Each angle is handed one thing to tell already, a bridge or an answer to the
note. What the thing is becomes one more of those, and plain Go finds it, in
sentences that have the form of an answer: "Kleros is a protocol …".

- Layers: `internal/research` finds it, `internal/store` keeps it with the
  story's research, `internal/stories` hands it to a draft.
- Names that cross: `store.Is`, and two functions a run is given, `Listed`
  and `Hacks`, which the app fills from `events.Index`.
- What moves: nothing. A list is asked for by the first story that needs it.
- Next changes: another place is one more look in `Run.lookUp`.
- Cost: where nothing says it in that form, nothing is said.

## What converges

All five need the same two things: a place to look, and a draft that has to
tell what was found. The first four also put a judge, a store or a count in
between, and each of those was the part that failed when it was tried. Handed
a sentence and told to say it, 6 of 6 drafts said it.

## The decision

The fifth.

```
cmd/ethertimes-app     hands the run DefiLlama's lists, logs what was found
internal/stories       one draft tells it, the fact check has it as a source
internal/research      looks for it, place by place
internal/sources/events   DefiLlama's lists, a day in memory
internal/store         keeps it with the story's research
```

- **The places have a fixed order,** and the first that says it is taken: a
  note of the user's own, the pages the run read, what the app kept, and
  DefiLlama's list of projects by exactly the name. Nothing is a list
  somebody keeps up by hand. It gets better on its own as notes and pages
  are kept.
- **Only a sentence that says it counts.** "Metis, an Ethereum layer-2
  network" is taken out of the news it stands in. One that says a thing is
  the first of its kind is left, since it boasts.
- **Letters alone, ICE, are looked for on the story's own pages only,** and
  a name two projects share is found nowhere.
- **Readers told twice are not told again.**
- **One draft tells it,** the one of how the thing works, in place of its
  bridge, and the others share the bridges. Where four bridges fill the
  drafts, nothing is added. Nor is it where the sources answer the user's
  note, since every draft tells that, as they asked on 25 December.
- **A project's own account is a source, never words to copy.** It praises
  itself, and the draft is told so.
- **An old hack is dated by DefiLlama's list.** A headline that names what
  was hit, with what was taken to within 5 %, gives the ask that dates the
  news one more day to choose from. The model still decides, and the move
  to Rejected is the one there was.

## What follows

- On the 74 stories of the briefs of 19 to 26 December in the user's own
  report, the look-up found a sentence for 20, each about the right thing.
  Two of them say little, and one explains Coinbase, which needs none. Of
  the items of all days, five name a hack that was listed before, Truebit's
  among them.
- What the drafts make of it is not measured, since a cloud session has no
  model of the size the app uses. The log says for every story where the
  sentence came from, `what_it_is`, and how many drafts tell it,
  `explained`, so the next report does.
- It costs a run about 50 ms, and once a day about 2.5 MB for each list a
  story needed.
- It answers neither why a number moved nor how two things belong
  together. Nothing tried for those worked.
- It was wrong if the drafts told a sentence the user takes out most days,
  or if `explained` stays at 0 where `what_it_is` found something.
