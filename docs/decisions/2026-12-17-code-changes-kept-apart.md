# Changes to code are kept apart from the news

## The problem

The user, 16 December 2026: "One thing that the app is not really good at
is to find the most significant stories for the day and suggest them for
the brief. The current judging process is trying to do that somehow at
the moment, but for one, it's kind of slow, and then the quality is
questionable. The grouping isn't very effective in the sense that there
are still hundreds of stories unrejected." They asked for judging that is
faster and surfaces the most important changes in Ethereum of the day.
On 17 December they chose "Sieve and regroup" from the research below,
and asked: "how are we making sure that we are not collecting like mere
code changes and things that are actually not news?"

What was measured, on the report of 16 December 22:40, by hand and by
the app's own code run over its brief. The scripts are in the project's
files, `judging-research/`.

- The 249 stories of 16 December: 104 were changes to code, pull
  requests merged and issues opened on GitHub, 45 news, 32 moves on a
  dashboard, 25 chatter, 23 about another chain, 12 pieces of a thread
  and 8 not about crypto. The user took in 20: 13 news, 6 dashboard
  moves and 1 piece of a thread, no change to code.
- Across six briefs, the user took in 1 of 152 stories of code changes.
- Judging is 86 % of the work after a collection: 191 asks of 0.98 s
  each, 188 of 219 s. Each story of code changes is one of those asks.
- Grouping chained one story of 79 items, 57 of them merged pull
  requests, by meaning ties of 0.70 one to the next. It held the
  post-quantum call thread the user wanted, which the judge then read as
  a heap of code.
- With code changes at the foot of Rejected and the judge's order kept
  for the rest, 24, 45 and 67 % of the user's picks stood in the top 10,
  20 and 30 % of Rejected, against 20, 41 and 58 % for the order as it
  is. Eight other orders were tried, by the item's kind and source, by
  the nearest past picks, by the user's beats, by a list judged at once
  and by the judge's odds of each score, and none did better beyond the
  noise. The doc "Finding the day's biggest stories" has the tables.

## Six simulations

**1. Collect less.** The GitHub kind reads releases alone. Nothing to
group or judge, but a change the user would want, a client's fix for a
flaw, is never seen, and the choice of what a source brings is the
user's, in Sources. It cuts what the user asked to keep.

**2. Set them aside, as the items not about crypto are.** Story.Aside
already keeps a story out of grouping and judging until the user takes
it up. But a story set aside counts as weak, and a source whose stories
are mostly weak becomes a wire, `store.Data.Age`: every GitHub source
would turn into one within 20 briefs. Aside means not about crypto, and
a change to Ethereum's code is.

**3. A field on the story, Code, set by grouping.** A second flag beside
Aside, written once and kept. It is state the items already say, which
can go stale when a story gains an item, and every place that writes a
story would have to keep it right.

**4. Two plans, one for code and one for the rest.** Grouping runs Plan
over each part, as the research probe did. Two passes, and the two
groupings have to be put together without their new stories' IDs
clashing, the trouble putAside already works round.

**5. A rule over items: a change to code ties only to another.** One
line in `ties`, where every tie is made, and one predicate on the item,
`store.Item.Code`, that grouping, judging and Rejected's order read.
Nothing is stored. A story of code changes alone is not judged until the
user takes it up, the way a story set aside waits, and Rejected lists it
under the news, the largest first. It is not counted as judged, so it
neither ages its source nor shields it.

**6. The line drawn by the list a source reads, not by the item's kind.**
The review of the pull request found that three of the starting
sources are lists the user named for their news, `ethereum/EIPs/pulls`,
`ethereum/ERCs/pulls` and `ethereum/pm/issues`, the call agendas, and
that the one story of merged pull requests the user took in six briefs
came from one of them. By kind alone, an EIP's merged pull request
would also stop joining its topic on Ethereum Magicians. A repository
read whole, the way Find sources suggests a client's, is read for its
releases, and its issues and merged pull requests are its code. Only
the GitHub reader knows which it read, so it says so on the item. It
costs 5 to 8 asks of the judge a day, the stories of those lists.

## What converges

Every simulation but the first keeps the changes collected and out of
the judge's way. Three of them, 2, 3 and 5, wait for the user to take a
story up before it is judged, as Aside does. Only 5 adds no state and no
second pass, and 6 draws its line where the user drew it, by what he
asked a source to read.

## The decision

Simulation 5, with the line of 6. Releases stay news: a client's
release is what a reader of the brief acts on, and the user took them
in.

- `store.Item.Code`: the item is a merged pull request or an issue of a
  repository read whole, set by the GitHub reader. An item collected
  before has none and is news.
- `stories.ties`: no tie between an item of code and one that is not,
  by a key, words or meaning. `stories.Plan` joins no unit of code to
  one that is not, so a story that already holds both, grouped before,
  takes no more of either kind through the other.
- `stories.Code`: every item of a story is code. The judge skips such a
  story until `takenUp`, and the decision log's `proposed` says
  `code` on an act on it, as it says `aside`.
- `review.listed`: Rejected is the news by score, then the stories of
  code, by score and then the largest first, then those about another
  chain, then those set aside.

## What follows

It costs nothing to run: one comparison per pair of items in grouping,
and one map of the brief's items when Today lists Rejected. It buys
about 95 fewer asks of the judge on a day like 16 December, about half
of judging, reasoned from that day's counts and not timed on the Mac,
and news no longer lost in a heap of code. Most of that comes from the
client repositories added on 15 December: on 10 to 14 December the
stories of code were 1 to 16 a day.

It is wrong if the user takes in code changes from the foot of Rejected
more than now and then, or if news a pull request tells first, a fix
for a flaw, waits there unseen. The log at Publish that says where the
user's picks stood in Rejected, the next part of this work, will show
both.

## Later: a repository reads no code at all

On 20 December 2026 the user found the changes to code useless: "Most of
the GitHub stuff is completely useless." On 21 December they chose that
a repository reads them no more. On the report of the night between,
1,215 items from GitHub in ten briefs led to one story of a brief, and
the brief of 20 December held 104 stories of code. A repository read
whole now reads its releases and its security advisories, which are
news, and no issue or merged pull request. A page of one list the user
named, like ethereum/EIPs/pulls or ethereum/pm/issues, still reads what
it names, as news. No new item is code from then on, and what this record
built stays for the briefs that hold code already.

## Later: GitHub is no source at all

On 27 December 2026 the user chose that Collect stops reading GitHub and
that its repositories leave Sources. Of 6,749 items in the 17 briefs of
10 to 26 December, 1,474 came from GitHub, and one of the 136 stories in
those briefs did: "those GitHub repositories are not really news". News
of a release that matters reaches the app through the other sources.

The kind `GitHub` stays in `internal/collect/kinds.go`, with no reader
and knowing no link, so what was kept as one is marked removed as the
app starts, the way every source whose site the app no longer knows is.
A link to GitHub in a post is still followed, and research still opens
the pages of GitHub a story leads to. The repositories removed stay in
the file, so research still knows whose they are, and an older build
shows them again. A maker's repository the app never read is known from
the stories kept in the last month, their posts, notes and facts, see
`repositoryOf` in `internal/discover/places.go`.
