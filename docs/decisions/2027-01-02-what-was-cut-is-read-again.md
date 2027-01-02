# What was cut is read again

2 January 2027, for the user's choice that the articles the app cut in December
are fetched again, whole.

## The problem

Since [the whole text of a source is kept](2027-01-02-the-whole-text-of-a-source-is-kept.md)
the app cuts nothing it reads. What it read before stands at 2,000 letters, a
page research read at 3,000. Asked whether those are to be fetched again, the
user chose so on 2 January 2027.

What was counted, once, on the report of 1 January 2027, 23 briefs:

- 4,195 texts are cut, each counted once in a brief, of 3,607 links. Most are
  articles, 2,664, then pull requests and issues, 693, pages research read, 559,
  topics of forums, 220, and 50 pages a link led to, which were cut at 600
  letters. A report has the pages of the last seven briefs alone, so there are more.
- 2,007 of them, 48 %, are of one site, and some 18 % of GitHub. The rest are of
  some 140 other sites.
- Reading the sources took 13.7 s in the Collect of that evening, the whole
  Collect 165 s.

## Five designs

1. **What changes together.** Each brief gets a list of what it lacks,
   `briefs/<id>/cut.json`, made once, and a line goes once it is read. It is
   plain to see what is left. But it is a second copy of what the brief and its
   texts say already, 23 files that are wrong the day either changes. Names
   crossing: `Cut`, `AddCut`, `DropCut`.
2. **Where work that can wait goes.** Each collection reads some of it beside
   its sources within its `sources.Room`, as the links left over are. What is
   left is worked out from the brief and its texts, and one place in
   `ethertimes.json` says where the next goes on. Names crossing: `Reread`. One
   place cannot say that a page is still to be asked for, so the end has to be told
   by what comes back.
3. **The source's own reader.** A feed is asked for its older pages, as some
   blogs let one, and gives ten articles an answer, with their HTML. It is the
   cheapest for the one site that has half of all. But few feeds can, each in its own
   way, and the pages research read are of no source. Names crossing: a second
   way to read, in each kind.
4. **All at once.** A button in Settings that reads all of it in some ten
   minutes. It is done the same day. But it asks one site for 2,000 pages in one go,
   which is how a site comes to refuse the app, and it is a control for
   something that is done once. Names crossing: a binding, a run, its progress.
5. **When it is asked for.** Whoever wants a text whole reads it then. Nothing is
   fetched that nobody needs. But memory needs all of them at once, and a page
   is gone more surely each month. Names crossing: a reader, into every user of
   the texts.

## What converges

Four of five keep what they read with the texts of the brief it was cut in, as a
page with the day it was read on. Three read it through `Looker.Look`, which knows a pull
request, a forum and any other page. Only 1 keeps a list, and the others work
out what is left. 2 is how the app does all work of this kind, a bit at every
Collect and the most useful first, as the user asked on 19 and 21 December 2026.

## The decision

```
cmd/ethertimes-app   hands the collection Looker.Look, and logs how many were read
        |
internal/collect     reread: what is cut and not whole yet, the newest brief first,
        |            up to 100 a Collect, two of one site at once
internal/store       Texts and AddTexts, as before, and Data.Reread, the place the
                     next Collect goes on from
```

- **A Collect takes no longer for it.** It runs while the sources are read and is
  ended with them. A page it was at then is asked for again by the next one.
- **It ends once nothing comes back any more.** All briefs gone through is a pass,
  and a day after one began at the soonest the next asks for what is still cut.
  After three in a row that brought nothing, nothing is asked for again. So a site
  that takes few requests a Collect still gives all it has, over more days, and a
  page that is gone is asked for once a day. A first build stopped after two passes,
  and with a site that answers 20 pages a Collect 1,145 texts never came back.
- **A page is kept only when it holds the start the app has** and goes on: at least
  half of its runs of five words. On 214 items whose page research read in December
  too it was 78 to 100 %, and 20 real pages read on 2 January 2027 all held it. A
  front page, a page of cookies or a teaser among other stories does not.
- **A site that refused twice,** or said it takes no more for now, is asked for none
  of its other pages in that Collect.
- **A brief that cannot be read or written** holds up none of the others.
- **It shows as the Collect it is part of,** and the log's line of a Collect says
  how many were read, `reread`, and how many could not be, `reread_unread`.

## What follows

- It takes 42 Collects or more by that report. The user collected 25 times in the 12
  days before it, so three weeks or more. Working out what is next took 16 ms of
  each, 38 at most.
- A link that stands cut in two briefs is read for each, 588 of the 4,195. Finding
  the other brief would read all of them at every Collect.
- A page says what it says today. Its text has the day it was read, `Text.At`, so
  who replays a day of December sees that it is from after it.
- What a site took away or hides behind a paywall stays cut.
- The code has done its work once `reread.idle` in `ethertimes.json` is 3, and
  can be taken out then, with its place.
- It would be wrong if Collects got longer, or if a site that is a source began
  to refuse the app.
