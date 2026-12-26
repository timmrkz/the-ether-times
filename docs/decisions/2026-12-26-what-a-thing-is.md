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
  note of the user's own, the story's items and the pages the run read, and
  DefiLlama's list of projects. No list of names is kept by hand. A list of
  words is: `kindOfThing`, about 50 kinds of thing a sentence may call it, a
  protocol, an exchange, a rollup. A kind that is not among them is not
  found until somebody adds its word.
- **A name alone proves nothing.** By the name Electra, Ethereum's upgrade,
  was an exchange, and at least 10 of 104 names found in the list were
  another project. So the list is believed only where the story leads to the
  project: a link to its site or to its page on DefiLlama, its account on X,
  or a number that is DefiLlama's own. What the app kept of other stories is
  left out for the same reason, since Polygon's Plasma bridge was the chain
  Plasma there. A note counts only where its own headline has the whole name.
- **Only a sentence that says it counts.** "Metis, an Ethereum layer-2
  network" is taken out of the news it stands in. "Kleros is the target of a
  lawsuit" is not one, nor is a note that holds an opinion.
- **Praise is left out,** of a page and of a project's account of itself,
  since the fact check reads both as sources. Where nothing else is left of
  an account, the kind DefiLlama lists it under is told alone.
- **Readers told twice are not told again.**
- **One draft tells it,** the one of how the thing works, in place of its
  bridge, and the others share the bridges. Where four bridges fill the
  drafts, nothing is added. Nor is it where the sources answer the user's
  note, since every draft tells that, as they asked on 25 December.
- **A project's own account is a source, never words to copy,** and the
  draft is told so.
- **An old hack is dated by DefiLlama's list.** A headline that names what
  was hit, with what was taken to within 5 %, gives the ask that dates the
  news one more day to choose from. Only a headline that tells of the loss
  itself is looked up, since four of the first five matches were fresh news
  about an old hack. The model still decides, and the move to Rejected is
  the one there was.
- **No research waits long for a list.** It gets 10 seconds, one that failed
  is not asked for again for 10 minutes, and Stop ends the wait at once.

## What follows

- On the 74 stories of the briefs of 19 to 26 December in the user's own
  report, the look-up finds a sentence for 16, each about the right thing.
  Three of them say only the kind. It found 20 before a name alone stopped
  counting. No wrong one was seen among the 96 names it finds in all stories
  of 16 to 26 December, read by hand.
- Of what the user's notes asked about, it does not find Kleros, RFQ, the
  EEZ or EigenDA.
- Of the items of all days, one hack matches, Truebit's.
- What the drafts make of it is not measured, since a cloud session has no
  model of the size the app uses. The log says for every story where the
  sentence came from, `what_it_is`, and how many drafts tell it,
  `explained`, so the next report does.
- It costs a run about 60 ms, and once a day about 2.5 MB for the list of
  projects and 0.9 MB, unpacked, for that of hacks.
- It answers neither why a number moved nor how two things belong
  together. Nothing tried for those worked.
- It was wrong if the drafts told a sentence the user takes out most days,
  or if `explained` stays at 0 where `what_it_is` found something.
