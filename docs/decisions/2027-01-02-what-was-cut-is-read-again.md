# What was cut is read again

2 January 2027, for the user's choice that the articles the app cut in December
are fetched again, whole.

## The problem

Since [the whole text of a source is kept](2027-01-02-the-whole-text-of-a-source-is-kept.md)
the app cuts nothing it reads. What it read before stands at 2,000 letters, a
page research read at 3,000. Asked whether those are to be fetched again, the
user chose so on 2 January 2027.

What was counted, once, on the report of 1 January 2027, 23 briefs:

- 4,156 texts are cut, each counted once in a brief: 2,664 articles, 693 pull
  requests and issues, 559 pages research read, 220 topics of forums, 10 releases and 10
  posts. A report has the pages of the last seven briefs alone, so there are more.
- 2,007 of them, 48 %, are of one site, and 733, 18 %, of GitHub. The rest are of
  143 other sites.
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
   `ethertimes.json` says where the next goes on. Names crossing: `Reread`.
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
- **Every brief is gone through twice,** since a site may be down the first time.
  After that nothing is asked for again, and a Collect pays nothing for it.
- **A page is kept only when it says more than the app has.** The start before a
  paywall or a page that asks for cookies says less.
- **A site that refused twice** is asked for none of its other pages in that
  Collect.
- **It shows as the Collect it is part of,** and the log's line of a Collect says
  how many were read, `reread`, and how many could not be, `reread_unread`.

## What follows

- It takes 42 Collects or more, two weeks at three a day, and 13 ms of each to work
  out what is next, both by that report.
- A page says what it says today. Its text has the day it was read, `Text.At`, so
  who replays a day of December sees that it is from after it.
- What a site took away or hides behind a paywall stays cut.
- The code has done its work once `reread.times` in `ethertimes.json` is 2, and
  can be taken out then, with its place.
- It would be wrong if Collects got longer, or if a site that is a source began
  to refuse the app.
