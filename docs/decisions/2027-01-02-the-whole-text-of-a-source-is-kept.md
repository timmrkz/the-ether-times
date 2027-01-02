# The whole text of a source is kept

2 January 2027, for the user's ask that the app keep its sources as they
are.

## The problem

The user, 1 January 2027, when they heard that the app kept the first 2,000
letters of an article: "The app needs to keep the sources as they are. I
mean, we're building a machine that is designed to mimic its environment.
And what you're doing is to just give it half of the truth. If that." On how
long, the same night: "I don't know if it's necessary to keep more than 60
days of just the source material. Maybe it's important that [...] we are able
to replay it from further back. And then what should never be deleted are the
briefs that we generate."

What was measured, on the report of 1 January 2027, 23 briefs, counted once
by the session that built this:

- 3,191 items stand at the limit of 2,000 letters. Of the feeds' articles
  60 % (2,302 of 3,806), of the forums' topics 63 % (193 of 307), of the posts
  on X 1 % (9 of 1,219).
- 67 % of the pages research read (789 of 1,176) stand at 3,000 letters.
- 11 articles of the site that was cut most are 13,766 to 23,928 letters long,
  so what was kept is a tenth of them.

On main at 531a185:

- A reader cuts a text as it reads it, `sources.PlainHTML` and its like, so
  nothing after it ever has the rest.
- The limit holds `brief.json` small, which every key pressed on Today writes
  whole, and the prompts short.
- `Store.Forget` would have taken the words of every item no brief ran away
  after 60 days, and the pages research read for every story, a sent one too.
  The first brief is of 10 December 2026, so it had not done so yet.

## Five designs

1. **What changes together.** The whole text stands on its item,
   `Item.Text`, in `brief.json`. One home, no new file, and what the prompts
   take is cut as it is asked. But `brief.json` grows from about 0.5 MB to
   about 4 MB a day, and every act on Today writes it whole. Names crossing:
   none.
2. **Where a text is used.** The pages research read grow where they are,
   `pages/<story>.json`, and each item gets such a file. Write reads that file
   while the user waits, and it would read some ten times as much to show the
   model the same. An item of no story has no file. Names crossing: one field.
3. **One thing, one file.** `texts/<hash>.json` for each text, read and removed
   one by one. That is about 300 files a day, 100,000 a year, each packed
   alone: 260 items of one day packed alone are 184 KB, in groups of a hundred
   119 KB. Names crossing: `Text`, `AddText`, `Text(id)`.
4. **Nothing is decided at the door.** The answer as it came, the HTML of every
   page, so a better reader can read it again. It is the whole truth, but
   several times the size, most of it menus and scripts, and nobody can use it
   without the reader of that day. Names crossing: the answer's bytes, out of
   every reader.
5. **One log a brief, only appended to.** `briefs/<id>/texts.jsonl.zst`, a line
   a text, packed a frame at a time. Adding costs the same at the first Collect
   of a day and at its tenth, nothing a person waits for reads it, and a whole
   day is read at once, which is how memory is made. Two readings of a page are
   two lines, and who reads them says which is better. Names crossing: `Text`,
   `AddTexts`, `Texts`, and `Uncut` on what a reader gives.

## What converges

All five end with a reader that gives the whole text and a later step that
cuts it. So the cut moves out of reading: a reader gives `Uncut` beside the
`Text` it gave before, letter for letter the same. Four of five keep the texts with
their brief, which is where a day is looked for. Three keep them out of the files
Today and Write read.

From design 4 comes that what a source sent is kept too where it is the text
itself and no whole web page, `Text.Raw`: the HTML of an article in a feed and of a
forum's post, the Markdown of GitHub. Its words alone lose which number of a table
stands in which column. It makes such a text 1.6 times as large once packed, 253 KB
for 48 real articles in place of 154 KB. Of a web page the lines, the headings and
the columns are kept, `Linked.Laid`, and its HTML is not.

## The decision

```
cmd/ethertimes-app   KeepPages hands research's pages on, a report carries
        |            texts/<brief>.jsonl of the last 7 briefs
internal/collect     the texts of a batch are kept before the batch itself,
        |            so a text that could not be written is read again
internal/sources     each reader gives Text, cut as before, and Uncut
        |
internal/store       briefs/<id>/texts.jsonl.zst, Text, AddTexts, Texts
```

- **The prompts take what they took.** Judging, grouping, research and Write
  read `Text`, which has not changed. Whether they do better with more is a
  trial of its own.
- **Whole has one ceiling**, `sources.MaxUncut`, the 4 MiB past which an answer
  is refused. It is there so that an answer made to hurt cannot fill the disk.
- **The texts have no end date.** It is the choice of the session that built
  it, since the user was not sure: memory is made again from the first text
  each time its design changes, and a page that is gone cannot be fetched
  again. An end is one function in `forget.go` if the user wants one.
- **Forget still keeps `brief.json` small.** After 60 days it takes the words
  of the items no story in the brief has out of it, once the texts have them, with
  the headlines and the research of the stories left out, which can be made again.
  It removes no brief, no story in one, sent or not, and none of the pages read for
  it, and it leaves a damaged brief alone, which
  [a damaged file is set aside](2026-12-24-a-damaged-file-is-set-aside.md)
  had it empty.

## What follows

- About 1.8 MB a day on the disk, about 0.7 GB a year. It is an estimate: the
  number of texts is the report's, their length and how small they pack come
  from 72 real articles and pages a cloud session could reach.
- A Collect reads each feed's articles to their end rather than to letter
  2,000, and writes one frame each time it keeps a batch.
- What the app never had is not there: a feed that gives a summary, the
  replies under a forum's topic, the text in a picture, what is behind a
  paywall, and what was cut before this was built, which
  [is read again](2027-01-02-what-was-cut-is-read-again.md).
- A reader added later can forget to give the whole text. The test
  `TestEveryReaderGivesTheWholeText` names each one.
- It would be wrong if a day came to more than 10 MB, or if Collect got slower
  by more than a person notices. The folder's size is what to look at then.
