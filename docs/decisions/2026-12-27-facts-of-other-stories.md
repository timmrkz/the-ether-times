# Facts of other stories stay out of the drafts

27 December 2026.

## The problem

The user asked for "experiments with embedding and other creative ways of
changing how the intelligence layers work internally and then together", and not
for other words in a prompt.

Research finds pages by the words they share with a story, and every fact went to
Write. For "Swarm is coming home to Ethereum" 28 of 29 facts were about something
else, and 7 of its 8 drafts told of a framework for swarms of AI agents. In six
stories 16 of 36 drafts told of another matter. The language model wrote what it
was given, so no prompt mends it.

Several ways to tell a story's own facts from the others were tried in a cloud
session, on stories sent from 21 to 26 December. One reader put down 520 facts of
20 of them as the story's own or not, before anything was measured. The number is
how often a fact of the story comes before another one, where 50 is chance. The
first five rows are the mean of 10 stories, the last is over every fact of the
12 stories its line was set on.

| Way | Of 100 |
| --- | ---: |
| the fact beside the headline, as points of the embedding model | 71 |
| the points with the middle of the space taken out | 76 |
| words the two share | 78 |
| how much less surprised a small language model is by the fact after the headline | 80 |
| points turned by what 128 past stories teach of which sentences belong together | 80 |
| the whole page beside the whole post, with the middle taken out | 94 |

The last one won by what it compares, not by a cleverer model. On the 8 stories
its line was not set on it is 95, and the line keeps 82 % of their own facts and
leaves 88 % of the others.

## Five simulations

### 1. Who may know about whom: Write picks

`ResearchFile` in `internal/stories`, which every reader of the facts asks,
measures as it is asked.

- Layers: the drafting holds the embedding model.
- What moves: nothing in the store. `ResearchFile` takes a context, a model and
  the brief's items, and so does each of its 7 callers, the fact check among them.
- Next changes: the note's answers and the background each need the same pick, and
  each would measure again.
- Cost: every Write, Polish and fact check waits for the embedding model, which
  has to be loaded beside the language model.

### 2. What changes together: research sorts them out as it reads

The language model's sorting of a page says which facts are of the story.

- Layers: all inside `internal/research`.
- What moves: a line of the sorting prompt.
- Next changes: every change of that prompt moves what is left out.
- Cost: the same model that kept the facts judges them. It did read the headline
  each time, and kept 28 of 29.

### 3. Where state lives and how long: a mark on the fact

Research marks a fact as it ends, and whoever reads the facts for a draft leaves
the marked ones.

- Layers: `internal/stories` measures, `internal/research` says when, the store
  keeps the mark, `given` reads it.
- What moves: one field, `Fact.Apart`. It stands beside `Fact.Beside`, a fact of
  other news that a page about the story tells, which a draft may still be given
  under its bridge. So they are two marks, and `Research.OwnNews` is the one place
  that knows both, for whoever wants the story's own news alone.
- Next changes: a second judge, names and amounts, sets the same mark. The user's
  own word on a fact would take it back.
- Cost: a mark is as old as its run, so it is made again at each.

### 4. What runs together: a page of something else is never kept

A page's point is asked for as it is read, and a far page is thrown away.

- Layers: inside research's turn.
- What moves: the pick of pages. A far page would no longer lead anywhere.
- Next changes: a page dropped wrongly is gone, and nothing can be learned from it.
- Cost: an ask of the embedding model for each page. The questions research closes
  with such pages, 163 of 318 in 48 stories, stay open and cost more turns.

### 5. What a test has to build: facts in, facts out

One function takes a story and its facts and gives those of the story.

- Layers: a function of `internal/stories` with no state, `Embed` its only outside.
- What moves: a file with the facts left out, beside the one with all of them.
- Next changes: two files of one research to keep alike.
- Cost: none to test. It is what the Laboratory tried, with nothing kept.

## What converges

- **The measuring is one function without state**, in 1, 3 and 5.
- **Nothing is thrown away**, in 1, 3 and 5. The check is wrong for one page in
  ten, and research goes on from what it read.
- **It is asked once a run**, in 2, 3 and 4, where the embedding model is loaded
  already.
- Only 2 asks the language model, and only 4 changes what research reads.

## The decision

The third, with the function of the fifth.

```
cmd/ethertimes-app/        hands the brief's items and the embedding model over
internal/research/         Run.Apart, asked before what the facts come to is told
internal/stories/          MarkApart measures, given and answeredBy leave out
internal/store/            Fact.Apart, Research.LeftOut and OwnNews
```

- **A page, not a fact, is compared**: what research kept of it as one point,
  beside the point of what the story's items say, with the middle of 32 other
  items of the brief taken out. Under 0.40 its facts are marked.
- **What stays however far it lies**: a page the story's items or the user's
  note link to, and the reason a story happened.
- **No bridge goes to a far page.** The first version let those through, since a
  bridge joins two matters on purpose. In the user's report of 27 December 2026,
  17:49, 7 of 44 drafts told another matter, and all 7 had it from such a bridge.
  So `between` looks for bridges among the story's own facts alone.
- **Two layers check one another.** The language model says what answers the user's
  note, and the answer counts where its page lies close to the question. It had
  closed "What are the details of the Swarm postage batch?" with a standard for
  quantum safe wallets, at 0.10 from the story. Of the pages said to answer a note
  in three stories the four wrong ones lie at 0.34 and less from their question,
  and the best right one at 0.72. A question left with no such answer is not found,
  and the next run looks for it again.
- **What the facts come to is told from the story's own**, and not from what was
  told before, which carried the framework back in. With no fact left the story is
  drafted from its posts.
- **Nothing else is told from them**: not the chain of a hack, not the day the news
  happened. In a full file they go before the story's own.
- **Where nothing can be measured every fact stays**: a story of a dashboard's
  numbers or a link alone, a brief of fewer than 16 other items, a model that fails.
  The log says which, `apart_unmeasured` or `apart_failed`.
- **A story researched before this has no marks** until Research is pressed again.

## What it gave

On the user's Mac on 27 December, six stories drafted from every fact and from
their own, 47 drafts read by one reader without knowing which, one run at 677724b.

| Drafts that tell of another matter | From every fact | From its own | Change |
| --- | ---: | ---: | ---: |
| Swarm | 4 of 4 | 0 of 4 | 100 % fewer |
| Coinbase on stablecoins | 3 of 4 | 0 of 4 | 100 % fewer |
| Titan's blocks | 3 of 4 | 0 of 3 | 100 % fewer |
| Nethermind's storage | 2 of 4 | 1 of 4 | 50 % fewer |
| Securitize | 2 of 4 | 1 of 4 | 50 % fewer |
| Galaxy | 0 of 4 | 0 of 4 | 0 % |
| Together | 14 of 24 | 2 of 23 | 85 % fewer |

The stories were chosen because research strayed there, so the usual story gains
less. A run before it, with every answer to the note let through, had failed, 7 of
24 against 6 of 24.

## What follows

- **It leaves out good facts too.** Of 132 sentences the user kept in 51 stories
  they typed into, 11 are from a page it would leave out. By one reader 6 of them
  belonged to the story, and 5 told of another one and had gone out.
- **It does not see two things of one kind**: two wallets of one whale, two deals of
  one company, two hacks. Names, amounts and dates tell those apart, not closeness.
- **Right bridges go too.** Of ten to a far page in two reports four were right.
  The six others joined what only happened at the same time, or gave a purpose
  nobody stated.
- **Research still closes questions with such pages.** That is the next place for
  the same check.
- It was wrong if the user misses facts in drafts more often than they take out
  foreign ones. The log's `facts_apart` and the report's briefs, whose facts carry
  the mark, say how often and which.
