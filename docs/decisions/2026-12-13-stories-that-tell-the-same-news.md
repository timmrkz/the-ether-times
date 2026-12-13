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

### 1. What a test has to build: lower the bars of the words

Ask the model from 15 % of words in common, and allow more questions.

- Layers: none new, two numbers in `group.go`.
- Names that cross: none.
- Next changes: every new kind of source moves the numbers again.
- Cost: one line. The pair above still shares 13 %, and a bar low
  enough for it asks of every two posts about Arbitrum. Dropped: no bar
  of shared words tells news told in other words from other news.

### 2. Who may know about whom: weigh the words by how rare they are

Weigh each word by how few of the day's items have it, so a name like
Fluid weighs much and Ethereum nothing, and ask the model when the
weight two items share is large.

- Layers: none new, a weighting in `group.go` over the brief's items.
- Names that cross: none.
- Next changes: the weights need a day's items to mean anything, so a
  first small collection groups as before.
- Cost: about 80 lines. Worked through on the pair above: its shared
  words weigh 29 % of the lighter text against a day of 22 items, and
  the unrelated words each side has weigh as much as the names. Any bar
  that takes this pair asks of many pairs per item, and the questions,
  a second each, crowd out the late items of a collection. Dropped: it
  is still a measure of words.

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
  It breaks "never joined afterwards", for a story the user has not
  touched only.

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

Every simulation but 3 keeps grouping by keys and words as it is: it is
quick, and it is right for what it joins. Simulations 1 and 2 show that
words alone cannot tell the same news in other words, and 3 and 4 that
the model can, once it sees the stories side by side rather than one at
a time. 4 and 5 both act on the list the editors read, which is where a
duplicate costs the user something: a story in it can reach the brief.
Only 4 makes one story of the two, so the drafts read every source.

## The decision

Simulation 4. The model reads the pool once a run, the stories judged 2
or more, not covered and about Ethereum, and names the groups. Each pair
is asked again with `Same`, story against story, so it takes two yeses
to join. The story that stays is the one the user touched, else the one with
the most items, else the first. One the user touched never joins another:
two stories the user touched stay apart.

```
cmd/ethertimes-app      collecting, the log line with joined
        │
internal/stories        Editor.Run: group, judge, join, simulate, draft
        │                  join.go: JoinAsk, ParseJoins, Join
        │
internal/store          Brief.Joined, Story
```

## What follows

- A run with new stories asks one question more, about as long as one
  simulation. A run that joins judges the stories that took others in
  again.
- A story that joins another leaves the list and the brief. Its drafts
  go with it, and the one that took it in is drafted again when it is in
  the brief.
- Wrong would look like two pieces of news in one story on Today, two
  sources that tell different things. The log line "the work on the
  stories ended" says how many were joined, so a run that joins many is
  seen.
