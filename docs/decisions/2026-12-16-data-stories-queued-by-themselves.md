# Data stories queued by themselves

16 December 2026, the second half of the user's report of that
evening: a Collect put little in Queued, while the week's large moves
"are very very good to actually just put them into the queue", though
"that doesn't mean that all of them need to be put there". He chose,
on a card, to queue the best few by themselves, after
[Numbers scored by their history](2026-12-16-numbers-scored-by-their-history.md)
gave each data story a score from its numbers alone.

## What was there

On main at 1c1a765:

- A data story, a story whose items are all findings of a dashboard,
  is scored in Go, `stories.byNumbers`, 4 for a move seen once in a
  hundred weeks or a new leader, 3 for a newcomer or a large move that
  breaks out of its month, 2 for a move that stands out a little.
- Queued holds what the user keeps for a day with room. A story there
  comes along into the next brief once this one goes out, note and
  drafts and all, until the user acts on it, `store.OpenBrief`.
- Only the user's acts change a story's state, through
  `internal/review/`, the one writer of state, each act a line of
  `decisions.jsonl` that Z takes back.
- The marks of stories that can wait are watch only: they move
  nothing, and leave out every data story.

## The five designs

Each from a principle of its own.

1. **One writer of acts.** `internal/stories` picks the story, as it
   picks every score, a function of the brief and the log alone.
   `internal/review` queues it as an act of the app's own, a line of
   the log with an act name of its own, `auto_queue`, which Undo takes
   back like any act. The app calls it once after each Collect, after
   the stories are judged.
2. **The chain sets it.** `byNumbers` sets a data story it scores 4 to
   Queued as it writes the score. No new call, but a second writer of
   state, no line in the log, and nothing for Z to take back.
3. **The user's acts only.** A mark on the row, like the marks of
   stories that can wait, and the user presses Q. Nothing moves by
   itself, which is not what he asked for: the queue fills by itself.
4. **A list of its own.** A list beside Queued for the numbers the app
   keeps. A second kind of queue with its own rules, against one
   primitive per thing, and one more tab on Today.
5. **At Publish.** When a brief goes out, the best data story of it
   goes into the next brief's Queued. It waits a day before it shows,
   and Publish, the one act that writes to the internet, would change
   stories too.

They converge on the first. The second and fourth break a rule of the
repository, the third and fifth fall short of what he asked.

## The decision

After each Collect, and never after the work an act asks for again,
the app queues at most one data story, `stories.NumbersToQueue`: of
the data stories scored 3 or more, about Ethereum, that nobody acted
on and no line of the log names, the one whose finding stands out
most. None whose subject, the last part of its finding's place, a data
story in Queued is already about, so one week of Base's fees and one of
Base's value secured do not both wait. None while five data stories
wait in Queued, so a queue the user leaves alone stops filling rather
than growing for good.

It is logged as `auto_queue`, `review.QueueByNumbers`, the app's act,
so a measure of the user's decisions can leave it out, while Undo and
Redo take it back and do it again like any act. A story taken back
with Z is named in the log, so it is never queued by itself again in
that brief, and the next Collect queues the next that stands out.

The score of 3 is where a move breaks out of its month or a list
gains a newcomer. A score of 2, a move that stands out only a little,
stays in Rejected for the user to take, as he took Aztec's +125 % on
16 December.

## What follows

- Cost: about 2.8 ms a Collect, the brief and the log read once and
  every story looked at, `BenchmarkQueueByNumbers` in a cloud session,
  250 stories after 2,000 acts. A Collect and its stories took about
  248 s in the user's report.
- The interface does not change: the story shows in Queued as one the
  user queued, and its mark is blue as every data story's is.
- Wrong if the user rejects most of what is queued: then the least
  score goes up to 4. Wrong too if the queue sits full of stale weeks:
  then a data story queued more than a week ago leaves it by itself.
