# Stories grouped by ties, and no simulations

15 December 2026, for the user's list of what does not work and the
research design that followed it. This record covers the first of two
pull requests, Collect. The second, research, names it.

## The problem

The user, 15 December 2026: Rejected holds duplicates, "lots of them
still belong together", and "in the past 24 hours, there weren't 50
things or more happening in Ethereum". Grouping should be generous: "it's
better to overgroup ... I could still break out separate items by a
manual split instead of a manual merge." Grouping should be "a
statistical way, fast, in Go", a hybrid of words and meaning, both
merged. The simulations bring nothing he needs, because he reads the
whole list anyway: "should I remove the simulations? Well, yes, this is
why we're doing this."

Measured on main at 38487db:

- `Plan` in `internal/stories/group.go` joins an item to the first story
  it shares a key with, a page, a post, a forum thread or an EIP its
  title names, or whose words it shares 60 % of. Between 30 % and 60 % it
  asks the model, at most 40 times a grouping. A paraphrase shares 10 to
  20 % and never joins.
- After judging, `Editor.join` asks the model once which stories of the
  pool, at most 150, tell the same news, and asks again for each pair it
  names. On the user's Mac on 14 December it paired 14 and joined none.
- The simulations, 8 asks of the whole pool, decide the default of every
  story: in the brief from 70 % of the votes, a close call from 30 %.
  Today's Rejected is sorted by votes, then score.

## Five designs

Each was worked through on the code as it is.

1. **Who may know about whom: ties in Go, the model knows nothing of
   grouping.** Two items are tied when they share a key (a page, a post,
   a forum thread, an EIP, a repository), when their words are close
   (TF-IDF cosine), or when their meaning is close (an embedding model).
   A story is every item a chain of ties reaches within a number of
   steps. `internal/stories` keeps grouping, the join step and the
   same-news asks go. The model only judges. 1 package changed, 0 new.
2. **What changes together: the model clusters.** The main model reads
   the day's headlines in batches of 40 and names groups. It is today's
   join made the only grouping. It is what failed on 14 December, takes a
   minute of model time a run, and cannot be generous on purpose.
3. **Where state lives: a topic per item.** The model writes a topic
   label for each item, and items with the same label are one story.
   About 500 asks a day, several minutes, and two labels for one thing
   split it again.
4. **What runs together: embeddings and DBSCAN alone.** Every item is a
   point, a radius makes the clusters. It misses what a shared link says
   for free and certainly, and it needs the embedding model before
   anything groups at all, so the app without that model groups nothing.
5. **What a test has to build: average linkage over one distance.** One
   distance, mixed from keys, words and meaning, and clusters joined
   while their average distance is small. It is the least generous,
   since one loose item lowers the average, and the mix of three
   measures into one number is a weight nobody can explain.

## They converge on 1

Designs 1, 4 and 5 compute in Go and agree that grouping is a measure,
not a question for the model. 2 and 3 are the model's way, which failed
or costs minutes. 4 and 5 lose what a shared link says for certain. So:

- **Ties**, each a reason two items are one story:
  1. the same page, post, forum thread, EIP or repository, linked or
     named. A pull request, an issue or a discussion ties by its own page
     only, never by its repository, since one repository like
     ethereum/EIPs holds many of them about unrelated things. Since 29
     December 2026 an EIP counts where a title or a post without one names
     it. A text under a title that names one EIP alone ties to those, and
     never to another such text. Two texts naming two EIPs each had chained
     a bookmarked post to an article on hardware wallets. On the 20 briefs
     of that day's report, without closeness in meaning, the largest story
     went from 43 items to 11 on the worst day. With no text counted at all
     the articles on the pause of slashing came apart. ERC-20, 721 and 1155
     are named of nearly every token and tie nothing
  2. one item links the other, or carries it on: an X post its author
     wrote as a reply to their own post, the way a thread is written,
     added on 16 December 2026 when a thread's reply with the link was
     judged apart from its first post. A thread whose posts link more
     than one page between them is a recap, and its posts stay apart,
     so it chains no stories into one. A page of which one source gives
     several places, like a tracker's page of updates, is a list and ties
     nothing, only its entries do, each by its own place, added on 22
     December 2026 when the choice of Izar's headliner was hidden in a
     story on slashing
  3. words: TF-IDF cosine of 0.35 or more over the day's items
  4. meaning: cosine of 0.70 or more between the points the embedding
     model, Qwen3 Embedding 0.6B, gives two items, through `Plan`'s
     `near`. The ties of all kinds feed one clustering, so the results
     merge by themselves, as the user asked. The log counts the pairs of
     items at 0.70 to 0.90 and names those at 0.70 or more by their
     items' IDs. On the first runs on the Mac, pairs at 0.75 and more
     were the same news, and from 0.70 news of one theme. The user chose
     themes, the stories wider and split by hand: on that day's brief
     about 316 stories, the largest of 31 items, against about 349 and
     19 at 0.75. Since 20 December 2026 a theme ties an item only to
     the first item of its cluster, see Themes do not chain
- **Whole chains.** A story is every item a chain of ties reaches, A
  and C joining when both are tied to B, and so on. It was at most 2
  ties from a story's first item until the first run on the Mac, 15
  December 2026: there a story's later items reached nothing, so the
  same news stayed apart at cosines of 0.85 to 0.95, while whole
  chains over that day's 568 items made no story of more than 19.
  Clusters start from the earliest item not yet in one. Since 29
  December 2026 only keys chain so, and other ties join two groups where
  a third of their pairs are tied, see
  [One memory that learns](2026-12-29-one-memory-that-learns.md).
- **Themes do not chain.** Until 20 December 2026 every meaning tie
  chained, and the user's report of 19 December showed post-quantum
  news of five days, Circle's deadline, then a Solana vote, then
  Bitcoin's, in one story of 147 items, chained theme by theme. Now
  meaning from 0.80 on, the same news retold, chains as keys and words
  do, and a theme, 0.70 up to 0.80, ties an item to the first item of
  its cluster, a kept story's too, and goes no further. A theme is then
  the theme of that first item, and a kept story does not grow by the
  theme of its later items every day it is kept.

  Six ways were tried, each grouping afresh the briefs of 18 December,
  17:10, and 19 December, 19:14, from the report, with every pair of
  items at cosine 0.70 or more its log names. Each count is of one run,
  the replay gives the same answer every time. Pairs split are the pairs
  at 0.80 or more that stood in two stories, of 360 and of 159, the
  same news kept apart.

  | Way | Largest story, 18 Dec | Largest story, 19 Dec | Pairs split, 18 Dec | Pairs split, 19 Dec |
  | --- | --- | --- | --- | --- |
  | Every meaning tie chains, from 0.70, as before | 138 | 145 | 11 | 2 |
  | Every meaning tie chains, from 0.75, the user declined it | 75 | 59 | 11 | 2 |
  | Meaning ties only to the first item, from 0.70 | 46 | 28 | 59 | 45 |
  | The same news chains from 0.80, a theme to the first item, chosen | 57 | 30 | 11 | 2 |
  | The same news chains from 0.85, a theme to the first item | 46 | 28 | 26 | 28 |
  | Meaning chains from 0.80, and no themes | 56 | 29 | 11 | 2 |

  The chosen way splits the same news no more than before and keeps the
  user's themes. Its largest stories, of 57 and 30, are changes to code,
  merged pull requests of Ethereum's repositories, and the work on
  Heze's post-quantum registrations. On 19 December Circle's deadline
  is a story of 15 and Bitcoin's quantum news one of 18. From 0.75 on,
  Coinbase's tokenized ETFs and Hegotá's accounts still chained into one
  story of 59. With no themes, a theme stands nowhere at all.
- **Past news takes nothing.** A story kept from day to day still grew
  by ties to its later items: the post-quantum story of 147 items took
  15 more on 20 December 2026, 10 by the same news at 0.81 to 0.88 and
  5 by EIP numbers and words. The user asked on 21 December
  that after five days nothing is dragged along. So a story whose news
  began `store.FreshDays` before the brief, `store.Brief.Aged`, takes no
  new item and joins no story, and its ties lead nowhere: the new news
  starts a story of its own. Any item that old makes it so, a finding
  or an event by the day it gives too, and a story of the user's own
  alike, but for an old post that a reply the user bookmarked answers: after five days it does not matter who made it or what it is
  about, as the user said. The app takes no such story into the brief
  or Queued by itself, and one in Queued goes back to Rejected after a
  Collect, whoever queued it and however often Z brought it back, so the
  next brief starts without it. News that is still news is found again.
  A finding carried from brief to brief stops once it is that old.
  Replayed on the brief of 20
  December, with the cosines its log names at 23:32, the story takes
  none of the 15, which go to stories of their own or join others. A
  limit worked out from a story's size was the first idea, and the
  user's five days are simpler and say the same everywhere. Since 27
  December 2026 they are three, as the user asked.
- **Every run, the same answer.** Grouping runs on every collection
  over all of the day's items, not only the new ones, since a new item
  can tie two stories together. Grouping the same items again changes
  nothing, since a story already holds every item its ties reach. With
  no new item, nothing is
  grouped at all, so a take-in that drafts waits on no grouping. The
  other design, grouping only the new items into the stories there are,
  never joins two stories a new item ties, which is the duplicates in
  Rejected this record began with.
- **The embedding model runs beside the language model.** llama-server
  gives embeddings only when it is started for them, and then gives
  nothing else, so it is a second server, started for one grouping and
  stopped after it, about 0.6 GB beside the language model. It is
  downloaded from Settings into a folder of its own. Without it,
  grouping uses the other three ties, and a failure of it is logged and
  leaves grouping to them. What it said of each item is kept while the
  app runs, so a second collection asks it only about the new items.
- **The guard.** A key that more than 5 % of the day's items share, at
  least 4 items, makes no tie, so etherscan.io or one big repository does
  not tie the whole day together.
- **Stories the user acted on stay.** A story keeps its ID and items. Since 29
  December 2026 one nobody worked on is grouped again with every new post, see
  [A story is grouped again](2026-12-29-one-memory-that-learns.md#a-story-is-grouped-again).
  Two stories a tie reaches are joined only when the user touched at most
  one of them, by the rule `Join` and `keeper` in `join.go` already keep,
  see [the record of 13 December](2026-12-13-stories-that-tell-the-same-news.md).
- **Split by hand.** Since grouping now errs toward too much, Today can
  split an item off a story into a story of its own: a source pill
  dragged out of the line on the story's pane, as a tab is dragged out of
  a window on the Mac, or Delete on the pill. Each story then names the
  other in `Story.Apart`, which counts as touched, so `Join` never puts
  them together, and `Plan` keeps a story out of a cluster that holds one
  it is kept apart from. The new story waits in Rejected until the judge
  reads it. Undo puts the item back in its place, with the story's
  headline, and takes the new story away, unless grouping put another
  item in it since, which then stays there.

Layers, each using only those under it:

```
cmd/ethertimes-app     Collect, Today, the split act
internal/review        Split, its undo, the decision log
internal/stories       ties, steps, Join, judging
internal/store         Brief, Story, Item
```

## Two strangers are two things that happened

Added on 27 December 2026. A post on a whale who swapped 4,408
BTC and an article on another whose wallet sold 16,700 ETH were one story by
their meaning, and the email told them as one investor. Meaning and words
are nearly the same for any two whales, and neither has a name.

So the rule two events had, that two things that happened are tied by no
likeness, holds for them too, `happening` in `internal/stories/stranger.go`.
Two items whose headlines each tell of a whale, a trader, a borrower or a
wallet nobody is named for, with an amount, are two unless an amount of the
one's headline stands in the other, as long or rounded, or they share an
address. A link the two share still ties them. Nothing between brings them
together either: a story that tells of one takes no item of another. Research
asks the same of a page, so the archive does not bring the other whale back,
`stories.OfAnother`.

Of the 30 such pairs that stood in one story from 14 to 26 December 2026 it
holds 20 apart. One may be of one borrower told of on two days. That is the
price: a whale still at it is told of with new amounts, so its next post
starts a story of its own. It is still marked as told before, since a mark
joins nothing. Two stories on one whale can be merged, and one story on two
is false.

## Two headlines on one incident are one story

Added on 27 December 2026. What comes of an event is told in other words than
the event: "Manta Pacific restarts block output" and "Bithumb Halts MANTA
Transfers" were two stories, and so were the theft at Coinbase and what Bybit
froze of it. The user merged both by hand. Alike in meaning as a theme is, 0.69
to 0.80, they were tied to a story's first item at most.

Each of three signs says too little by itself. A theme is chained nowhere, since
every piece of post-quantum news became one story by it. A rare name two items
share was right in 3 or 4 of 12 ties. And two thefts are not one. The three
together are enough, `oneIncident` in `internal/stories/incident.go`:

- Both headlines tell of the same kind of incident, something taken or
  something stopped.
- Every name in one headline is in the other, so two thefts the same firm
  counted are two.
- They are as alike in meaning as a theme is, `meaningTie`.

Two headlines that pass all three are still two when one has more to it:

- A victim more, one another headline tells of alone. "Panoptic and EVAA Lose
  $1.5M in Twin Exploits" stood in a story with Gala's bridge, and would have
  brought EVAA's into it.
- Something else that was stopped. An outage at Coinbase is not its halt of
  BLUR.
- Data taken and not money. The same company may have had both.

Replayed on the 18 briefs of 10 to 27 December, with the same embedding model:

- Both pairs the user merged are one story, and so are two more that stood
  apart, Coinbase's theft on 27 December and Hylo's on the 12th.
- No two stories of other news are tied. Of the pairs a kind and a name alone
  would tie, the nearest wrong one is 0.62 alike. Two flaws of one project
  that shared only the words CVE and API were 0.69, too near the line, so
  those words are no names here. Neither is Christmas Eve, the day of two
  thefts at two places.

It was wrong if a report shows two incidents of one name in one story, a second
theft at the same place in three days.

## And no simulations

`Editor.simulate`, `Vote`, the lenses and the agreement in Settings go.
No story has a default any more: a story is in the brief when the user
took it in, queued when they queued it, and in Rejected otherwise, sorted
by the judge's score. The judge already reads the user's own decisions
as examples, which was what the lens named for the user was for. The
judge stands in for the votes where something read them: a story it
scores 4 or 5, about Ethereum, is proposed, `stories.Proposed`. Taking in
one it does not propose is a pull in, and Find sources asks where a
proposed story started. Queue pressed again leaves a story in
Rejected, where the judge puts it, as Reject pressed again does. A
taken-in story still gets its drafts at once, as before: drafting moves
into research in the pull request after this one. A brief written by an
older build keeps the stories its votes picked, read as in the brief.
The autopilot, spec batch 5, needs a default pick again, and can bring
votes back then, on stories grouped this way.

## What it costs

`Plan` takes about 75 ms for 500 short items in a cloud session, by its
Go benchmark, and about 0.5 s for 500 items of 150 words, since every
pair of items is compared by its words. It is worked out before the
brief is held, so a key pressed on Today waits on none of it, and runs
only when an item is new. Reasoned, not measured: the run loses the
join asks and 8 simulations, minutes of the model, and has fewer
stories to judge. The embedding model reads about 600 tokens of each
item, a few hundred items a day, on a 0.6B model: reasoned to seconds
to tens of seconds, plus its start, measured only on the Mac.
