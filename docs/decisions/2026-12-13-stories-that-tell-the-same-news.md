# Stories that tell the same news

13 December 2026, for the user's report that one piece of news ran twice
in a brief.

## The problem

The user, 13 December 2026, testing on their Mac: "multiple news items
tend to show up and also make it into the brief, basically talking about
the same thing. And that just means the grouping does apparently not
work well."

Measured on main at 33b330e:

- `Plan` in `internal/stories/group.go` joins an item to a story by a
  key both share, a page, a post, a forum thread or an EIP, or by its
  words. Words decide alone from 60 % in common, of all the words either
  has, and the model is asked from 30 %, at most 40 times a grouping.
- Two sources rarely tell one piece of news in the same words. A
  project's post, "Fluid DEX v2 is live on Arbitrum: smart collateral and
  smart debt, 40M in liquidity on day one", and a news site's title,
  "Instadapp brings its new exchange to Arbitrum", share 2 of 15 words,
  13 %. The model is never asked, and the two make two stories.
- Grouping only ever adds, "two stories are never joined afterwards", so
  a story the user decided on keeps its ID, its items and the decision.
- The judge reads one story at a time, and each simulation reads the
  whole list, up to 150 stories of about 70 tokens, eight times a run.
  Both editors who read the list pick both stories, since nothing tells
  them two are one.

## Five simulations

### 1. What a test has to build: a better measure of words

Lower the bar of words in common, or weigh each word by how few of the
day's items have it, so a name like Fluid weighs much and Ethereum
nothing, and ask the model when the weight two items share is large.

- Layers: none new, two numbers or a weighting in `group.go`.
- Names that cross: none.
- Next changes: every new kind of source moves the numbers again, and a
  weighting needs a day's items to mean anything.
- Cost: one line to about 80. The pair above shares 13 % of its words.
  Weighed against a day of 22 items, its shared words are 29 % of the
  lighter text, and the words each side has alone weigh as much as the
  names. Any bar that takes this pair asks of many pairs per item, and
  the questions, a second each, crowd out the late items of a
  collection. Dropped: no measure of words tells news told in other
  words from other news.

### 2. What the app already has: mark the copy as covered by today's story

The model reads the list once, as in 4 below, and a story it names as
the same news as another is marked with the fields a story of a recent
brief already has, `Covered`, `Covers` and `CoveredBy`, naming a story
of today instead of a brief's. It stays in the brief, out of the
editors' list, in Rejected with "Same news as …".

- Layers: as 4, with no story taken out.
- Names that cross: `JoinAsk`, `ParseJoins`, and `Covers` read two ways,
  brief/story or story.
- Next changes: every reader of `Covers` learns the second form: the
  pane, the checks before publishing, `coveredHeadlines`, and the vote,
  which opens an update of a recent brief's story in Undecided. The kept
  story's drafts, its judge and Find sources read the items of the
  stories that cover it, or read half the news.
- Cost: nothing is deleted, so Undo and every act keep their story, and
  grouping still only adds. But two rows of one piece of news stay on
  Today, and four readers of a story's items learn to follow a mark.
  Dropped for 4 with a rule that never takes a story the user acted on.

### 3. Where state lives: the judge names what a story is about

The judge answers one more field, the project or proposal the news is
about, and stories with the same name are asked about.

- Layers: one field of `Judgement` and of `store.Story`.
- Names that cross: `Story.About`.
- Next changes: every reader of a name has to agree how it is spelled,
  Fluid, Fluid DEX, Instadapp.
- Cost: a few tokens a judgement, and a second step to compare names.
  The model names the same thing in different ways from one story to the
  next, since each is judged alone. Dropped for that.

### 4. What runs together: the model reads the list once

After judging, the model reads the list the editors are about to read,
headline and first line of each, and names the groups of stories that
tell the same news. Each pair it names is asked once more, as grouping
asks of a pair in between, item against item, and a story the user has not
touched joins the other. The one that took it in is judged again.

- Layers: one step of `Editor.Run`, between judging and the
  simulations, in `internal/stories/join.go`, over the store and the
  model it already has.
- Names that cross: `JoinAsk`, `ParseJoins`, `Join`, `Brief.Joined`,
  the pool it was last asked of, so a run with nothing new asks nothing,
  and `Result.Joined` for the log.
- Next changes: a story told by numbers, or one of the user's own, reads
  the same, through `firstLine`, which the simulations now share.
- Cost: one question a run with new stories, about the length of one of
  the eight simulations, and one short question for each pair it names.
  It breaks "never joined afterwards", for a story nobody touched only,
  and a story that goes takes nothing of the user's with it.

### 5. What a person sees: tell the editors

Tell the simulated editors never to pick two stories of the same news,
and leave the stories apart.

- Layers: one sentence of `simulationFormat`.
- Names that cross: none.
- Next changes: none.
- Cost: nothing. But the two stories stay apart on Today, each with half
  the sources, the one the editors did not pick still fills the brief up
  when it is short of stories, `fill` in `vote.go`, and its drafts read
  half the items. Dropped as the fix, kept as a thought if 4 still lets
  pairs through.

## What converges

Every simulation keeps grouping by keys and words as it is: it is
quick, and it is right for what it joins. Simulation 1 shows that words
alone cannot tell the same news in other words, and 2, 3 and 4 that the
model can, once it sees the stories side by side rather than one at a
time. 2, 4 and 5 all act on the list the editors read, which is where a
duplicate costs the user something: a story in it can reach the brief.
2 and 4 differ in what becomes of the copy. 2 keeps it and teaches four
readers to follow a mark, 4 makes one story of the two, so the judge,
the drafts and Find sources read every source with no change of their
own. What 2 gets right, that nothing the user did can go, 4 takes as its
rule.

## The decision

Simulation 4. The model reads the pool once a run, the stories judged 2
or more, not covered and about Ethereum, and names the groups. Each pair
is asked again, story against story, with `AlikeAsk`, so it takes two
yeses to join. See What the first run showed for why that is not
`Same`.

A story the user touched never goes. Touched is what every act on Today
leaves in the brief, `store.Brief.Touched`: a decision, a note, a
wording, a draft or round picked, a redraft, a main item, a place in a
list ordered by hand, a story of the user's own, or a line of the
decision log that names it, `store.Log.Named`, which every act writes a
moment after the brief. So Undo always finds the story its act was on.
A story the user touched takes the others in, and two they touched stay
apart. Otherwise the story with the most items stays, else the first.
A story that stays and that nobody touched loses its drafts, which were
the model's alone, so the drafting writes it afresh from all its items.
One the user touched keeps its drafts, and Redraft reads the new items.
The log has a line for each join, with the two IDs.

```
cmd/ethertimes-app      collecting, the log lines with joins
        │
internal/stories        Editor.Run: group, judge, join, simulate, draft
        │                  join.go: JoinAsk, ParseJoins, Join
        │
internal/store          Brief.Joined, Brief.Touched, Log.Named, Story
```

## What follows

- A run with new stories asks one question more, about as long as one
  simulation. A run that joins judges the stories that took others in
  again.
- A story that joins another leaves the list and the brief, with the
  model's drafts of it. The one that took it in is drafted afresh when
  nobody touched it and it is in the brief.
- Wrong would look like two pieces of news in one story on Today, two
  sources that tell different things. Each join is a log line, "a story
  was joined to another that tells the same news", with both IDs, so a
  wrong one can be traced in a report. A join cannot be taken back on
  Today: rejecting the story is the way out.

## What the first run showed

The first run on the user's Mac, the same evening, joined nothing, and
two stories whose drafts both said a network checks proof speed stayed
apart. The run's log said why, in numbers.

- The judge said 94 of 118 stories were not about Ethereum. It answered
  `ethereum`, yes or no, before anything else, and most of Ethereum's
  own news never says the word: a devnet, a test network, a client, a
  proof. Now it names the one other chain a story is about, `chain`,
  and `stories.Elsewhere` takes the story out only when its items name
  that chain too. Ethereum's test networks, its largest layer 2s and a
  word put for nothing never take a story out. Tested on a table of
  answers. A story the judge took out wrongly that run was judged again
  with the new question.
- The list named two pairs, and `Same` turned both down. `Same` was
  written for two items while grouping, where it errs to no. It read
  each story's first item only, by the item's own headline, and says
  two texts on one topic are different news. The second question now
  reads each story whole: the headline the user reads on Today, its
  drafted one once there is a draft, and the start of four of its
  items with the pages they link to. The model first says in a few
  words what news each story tells, then whether that is one piece of
  news, and a test of a change and the change itself count as one. The
  list reads the drafted headline too.
- What was not known from the log: whether the two stories were among
  the pairs, or the user had acted on both. The line "the work on the
  stories ended" now says `join_paired`, `join_apart` and `join_held`,
  the pairs the list named, those the second question kept apart and
  those kept because the user acted on both, so the next report says
  which.

## Later, 22 December 2026

The user read stories about Bitcoin, Aptos and Solana at the foot of
Rejected and wrote that they should not even be there. The briefs of 16
to 21 December held 227 of them. Showing none was not safe, because the
judge is wrong about some: a token minted on Ethereum through a bridge
of its own chain, an options protocol that lost 68 ETH.

- `stories.Unlisted` reads the story's items once more as the judge's
  answer is kept. A story is written `unlisted`, and Today does not show
  it, when every item came from a wire, a title names the other chain, by
  its name or its ticker, none names Ethereum, and the texts name
  Ethereum at most once or less than half as often as the other chain. On those briefs that is about
  145 of the 227, counted with the chain a story names most, since a
  report does not hold the judge's answer.
- Only wires, because the judge was wrong most where a source is
  followed for Ethereum: proposals of Aave's governance, an edit of Sky's
  Atlas, a chain of Agglayer.
- Only with the chain in a title. About 45 stories more name no chain
  there: tokenized stocks and funds, stablecoins, rules for crypto, a vote
  at LayerZero. The user had queued one and said that such news concerns
  Ethereum where Ethereum carries most of it, a thing the words of a story
  cannot say. They stay at the foot of Rejected until the judge can.
- A story once seen is never gone from every list. Any act on it, the
  user's or the app's, takes `unlisted` away for good, after Undo too, and
  the judge never sets it on a story it judged and showed before, or on
  one an act still stands on.
- Nothing is thrown away. The story stays in the brief's file, and the
  run's log line counts them, `unlisted` beside `elsewhere`.
- No source is marked on Sources for this. The five sources with the most
  such stories gave 32 to 45 in a hundred, none over half, and all five
  are wires already.

It was wrong if the user misses Ethereum news that a report then shows
as `unlisted`. The words are `ethereumWords` in `judge.go`.
