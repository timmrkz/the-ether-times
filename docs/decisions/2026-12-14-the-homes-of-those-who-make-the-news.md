# The homes of those who make the news

14 December 2026, the first half of the fourth step of
[the engine that finds where news starts](2026-12-12-an-engine-for-primary-sources.md),
after [the local model in Find sources](2026-12-13-the-model-in-find-sources.md).

Since 23 December 2026 a maker's own site is searched for once, not every
20 briefs, see
[searches that learn from the brief](2026-12-23-searches-that-learn-from-the-brief.md).

## The problem

The engine's record names the fourth step "actors' homes, and runs
that rank the searches by what was added". This record is the first
half, the homes. The ranking is a pull request of its own after it.

What the user asked of it, 12 and 13 December 2026:

- "This is the type of story we need to be breaking": a researcher's
  own disclosure, published with its exploit code. The homes include
  security researchers' own blogs and repositories, and their
  advisories.
- Proprietary AMMs on Ethereum are a topic the briefs must follow, and
  the homes include their builders' own blogs, repositories and
  dashboards, not only those of protocols and research.

What the code on main at 03cf537 does and does not do:

- Find sources finds a source only where a story's own links or the
  page Exa gives point. A team that made three stories the user kept,
  each told on X or by a reteller, is never found, unless one search
  happened to give its own page.
- `stories.OpeningAsk` already names who made each story it searches,
  `Opening.Maker`, and the run throws the name away once the search is
  written.
- `discover.Finder.ask` already turns a site into a source: its feed,
  its forum, its GitHub, by the probes of each kind.

## Five simulations

Each works the change through from one principle of its own, see
Changing the architecture in [ARCHITECTURE.md](../ARCHITECTURE.md).

### 1. Who may know about whom: the name the model gave, kept

The maker is the model's answer to a question the run asks already. It
is kept with the story's search, `store.Search.Maker`, a name and no
text of the story, for the month a search is kept. `discover` counts
the makers over the month's searches, and a maker of two stories or
more gets a search of its own, for its own site. What crosses a package
line is a name, from `stories` to `discover` to `store`. Cost: nothing
more of the model to find the makers, one Exa search a maker found.

### 2. What changes together: a question of its own for every story

A new question names everyone in every story the user kept, the
traced ones too, whose start the links told without Exa. It finds more
makers, and changes with the questions in `internal/stories`. Cost: a
model call a story, every run, for makers that mostly come back the
same, and a traced story points at its start's site already, which the
trace suggests. Dropped for the cost: what it adds over 1 is the makers
of traced stories, whose sites are found anyway.

### 3. Where state lives: actors as a kept thing

A store of actors, `store.Actor`, each with its names, its homes and
the stories it made, shown on a page of its own, and edited by the
user. It names the thing the user asked for. It is a new home for
state, a new screen and a second record beside the searches for the
same work. Dropped: the Searches page shows every search with what it
found, so a maker's search, with the maker as what made it, is the
actor's row already. CLAUDE.md's one primitive per thing.

### 4. What runs together: the model names the home

The model is asked for the maker's homepage and the run reads it. No
Exa search at all. But the model knows what it knew when it was made,
writes plausible domains for makers it does not know, and a domain it
made up would be fetched from the user's Mac. Dropped: a home is a page
some search gave, never an address the model wrote.

### 5. What a test has to build: free sources first

GitHub's search of users and organisations by name gives a profile
with its blog link and repositories, free with the key the app has.
It suits researchers and builders, and finds only those on GitHub, by
a name that often matches several. A test builds a GitHub stand-in on
top of Exa's. Taken in part: no search of GitHub by name, since a wrong
match costs the user's attention, but the home Exa gives is asked by
`Finder.ask`, whose probes find its GitHub and its feed, and its GitHub
leads to the team's other repositories through `related`, as for every
source.

## What converges

The maker comes from the question the run asks already (1). A maker of
two stories or more gets one Exa search every 20 briefs, asked like the user's
own searches and kept like them, so the Searches page shows it with
what it found (not 3). The page is the maker's own only when the model
reads it so, with a sentence it quotes, like a story's origin (not 4).
The site goes through the probes every site goes through, so a blog,
a forum and a GitHub are found the same way (5 in part).

## The decision

- `stories.HomeAsk` reads one page Exa gave for a maker, its address,
  title, date and first 1,500 characters, and answers whether the
  maker publishes it on its own site, with a sentence quoted from the
  page, `ParseHome`, held to a schema and fuzzed. The pages are read in
  Exa's order until one is the maker's own.
- `store.Search.Maker` is who the model said made a story, kept with
  the story's search, for as long as it is kept. `store.SearchHome`,
  "home", is a maker's search.
- `discover.homeAsk` counts the makers of the month's story searches by
  their name, lower case, without "the" and "team", and asks each maker
  of two stories or more, `MinStories`, whose search is due as one of
  the user's own is: never asked, or asked before the last
  `store.ProbationBriefs` briefs went out, since every wait in the app
  counts in briefs. A maker's search stays on Searches like the user's
  own, and is not asked once it found a source, suggested, added or
  removed, since the maker's home is known then. A paused one waits.
- One maker's search goes before the stories, so a month of many
  stories still asks one, and the rest after them and before the wider
  search, in the room of `MaxOrigins`.
- It asks in the page's own voice, as an opening does: "We are", the
  maker, "This is our own site, with our blog, announcements, research
  and releases." It asks for pages of any time, dated or not, since a
  home page, a documentation site or an organisation on GitHub has no
  date, and Exa gives them closest first. The model reads them in that
  order, passing over a site the app reads already, until one is the
  maker's own.
- The opening question leaves the maker empty when the posts do not
  name one, so "Ethereum" or "the community" never counts as a maker.
- The decision log never holds a maker or an opening: an act on a
  search is logged with its key, its way, whether it is paused or
  removed, and the words only of one of the user's own.
- Without the model it asks no maker's search: a maker is only named
  by the model, and only the model tells the maker's page from another.
- The why of a home is "Home of", the maker, "who made", the count,
  "stories you kept". The Searches page says "Home of" the maker.
- Researchers, advisories and the builders of proprietary AMMs are
  makers like any other: the model names the researcher of a
  disclosure and the team of an AMM as it names a client team.

## What follows

- At most one Exa search a maker every 20 briefs, inside the run's 12
  searches, so a run costs no more than before. The model reads up to
  10 pages a maker's search, while Today's drafts wait their turn.
- A maker's name differs between stories, "Sigma Prime" and "the
  Lighthouse team". Those count apart, and a maker is asked late or not
  at all. A name made one by hand is not worth a control on screen
  before the counts show it matters.
- The ranking of searches by what the user added, the second half of
  the fourth step, reads the same rows.
