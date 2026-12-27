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

Once for each Collect the app queues at most one data story,
`stories.NumbersToQueue`: of the data stories scored 3 or more, about
Ethereum, that nobody acted on, the one whose finding stands out most.

- **Once a Collect.** The collection says, `CollectionEnd.Queue`, that it
  has not queued yet, and the first run of the work on the stories that
  gets through queues and clears it. A Collect stopped while judging
  queues when Continue gets through, one whose queueing failed on the
  next run an act asks for, and none queues twice.
- **Never what was acted on.** A finding is carried for a week of briefs,
  each time in a new story of the brief it is offered in. So the app
  skips a story with a finding of any story the log names, in this
  brief or the six before it, `review.actedOn`. A story taken back with
  Z, queued and taken out again, or opened in any way, stays where it
  was left, also on the next day.
- **One for each thing.** None about what a data story in Queued is
  already about, the last part of its finding's place, in small letters,
  `store.PlaceAbout`, so a list's row "Base" and a chart's "base" are
  one thing. Two sites that name one thing apart, like "Arbitrum One" and
  "arbitrum", are not caught.
- **Five at most.** None while five data stories the app queued wait in
  Queued, so a queue the user leaves alone stops filling rather than
  growing. Those he queued himself do not count: in his report of 17
  December, four of his own and the app's first would have stopped the
  next day's queueing.
- **A week in Queued.** A data story the app queued that nobody touched
  since goes back to Rejected seven briefs later, the week a finding is
  carried, `auto_unqueue`, as the user chose on a card that evening. So
  a queue he leaves alone never blocks a bigger move for good. Z brings
  it back, and then it stays, since a line of his names it. A story he
  acted on in any way, a note included, stays where he put it.
  Changed on 18 December 2026, when the user asked that every story in
  Queued goes back to Rejected once it waited five days without going
  out, his own and the app's alike, but a story he wrote himself, see
  `store.FreshDays` and `store.Story.QueuedOn`. Z still keeps it.
  Changed again on 21 December 2026, when the user asked that nothing
  is dragged along after five days anywhere: a story in Queued whose
  news began five days before the brief goes back too, however lately
  it was queued, see `store.Brief.Aged`. A data story counts by the
  day its numbers give, and a story the user wrote goes back too after
  five days in Queued. Z brings it back only until the next Collect:
  after five days it is gone, whoever made it, as the user said.
  Since 27 December 2026 it is three days, as the user asked, and two more
  for the day of a number, see Three days in place of five in
  [stories told by numbers](2026-12-12-stories-told-by-numbers.md).

It is logged as `auto_queue`, `review.QueueByNumbers`, later `review.AutoQueue`, the app's act,
and the week's end as `auto_unqueue`, the app's too,
so a measure of the user's decisions can leave it out, while Undo and
Redo take it back and do it again like any act. It leaves Redo as it
was: what the user undid while Collect ran is still his to do again.
The review's lock is held from the pick to the act, so no act of his
comes between.

The score of 3 is where a move breaks out of its month or a list
gains a newcomer. A score of 2, a move that stands out only a little,
stays in Rejected for the user to take, as he took Aztec's +125 % on
16 December.

## The stories that can wait

The app's marks of stories that can wait were built to queue such
stories by themselves once they hold. That queueing is this step with a
second picker: the same act, `auto_queue`, the same lock and log, the
same call once a Collect, with its own picker beside `NumbersToQueue`
and its own count. It needs no second queue.

Later, the same day: the user chose to queue them now rather than watch
five briefs first. The step became `review.AutoQueue`, which takes out
what waited a week, then queues the data story `NumbersToQueue` picks
and the story that can wait `WaitsToQueue` picks, see the record
[2026-12-16-stories-that-can-wait.md](2026-12-16-stories-that-can-wait.md).

## What follows

- Cost: about 3.5 ms a Collect, the briefs and the log read once and
  every story looked at, `BenchmarkQueueByNumbers`, later `BenchmarkAutoQueue`, in a cloud session,
  250 stories after 2,000 acts. A Collect and its stories took about
  248 s in the user's report.
- The interface does not change: the story shows in Queued as one the
  user queued, and its mark is blue as every data story's is.
- Cost grows with the decision log, which is read whole: about 28 ms
  after 20,000 acts, still a hundredth of a percent of a Collect.
- Wrong if the user rejects most of what is queued: then the least
  score goes up to 4. Wrong too if he takes back with Z most of what
  leaves after a week: then the week is too short.

## Later: a token's price no longer goes first

26 December 2026. The user found hardly any data stories in Queued, and
asked that they be good rather than many. The rules above are as they
were. What they chose from was not: since the prices of tokens are read,
the finding that stood out most after a Collect was often a price. From 22
to 26 December the app queued ten data stories. Four were a price or a
coin off its dollar, and the user rejected all four.

- A token's price stands out by 0.85 less, seven days in powers of ten,
  since how rare it is was counted in days and a dashboard's number in
  weeks. RARI, MOVE and USDS would not have been told at all,
  see the record of prices, Later.
- The findings of those days, ranked again: on 26 December "Daily active
  addresses on Ethereum Mainnet falls back under 500k" would have been
  queued in place of MOVE, and on 22 December "Weekly volume on Curve DEX
  falls back under $500 million" in place of RARI. The user rejected the
  first the same evening, see below.
- Left as it is: the app takes no data story into the brief by itself. The
  user takes them from Queued, and asked that no weak one gets in.

## Later the same evening: less going on is not queued

26 December 2026, 23:00. On main the user rejected the three data stories in
Queued: active addresses on Ethereum under 500k, Native Swap's volume under
$50 million, and Uniswap V2's volume up 252 %. All three were right and about
Ethereum. They said why: "we should maybe aim for stories that give people
hope and are exciting and are inspirational and tell what's happening.
Telling stories about how much less is going on today, like this is not
relevant." Of Uniswap V2: V4 is the latest, so the story has to say why V2.

- A finding of less going on is quiet, `store.Item.Quiet`: a number down, at
  a low, or back under a round number. It scores 2 at most, so it stands
  under the others in Rejected and is never queued by itself. The user can
  still take it. From 17 to 26 December the app queued 26 data stories, 11 of
  them quiet, and none of those 11 went out. Of the 15 others three did.
- Fewer who wait to leave staking, and less ETH, are no worse news than more,
  so those two are not quiet. A coin off its dollar is as it was.
- An older version of an app is quiet too, unless half of the project's
  number is still its own. Its text names the newest version, so research and
  Write can say why the old one. Uniswap V2 had 2 % of Uniswap's volume, and
  Aave V3 has 90 % of Aave's fees.
- The findings kept on those days, picked from again: every day from 17 to 26
  December still has one to queue. On 26 December that is Ink up 111 % in
  blobs, in place of active addresses.

It was wrong if the user takes quiet stories from Rejected by hand.
