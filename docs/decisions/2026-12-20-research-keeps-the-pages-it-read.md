# Research keeps the pages it read

20 December 2026, for the user's ask to make research answer the
questions in their notes and find the essence of a large page.

## The problem

The user, 20 December 2026, 14:37 Berlin, on research: "the part about
answering the questions that I have in the notes, those need to get
improved by a lot. That's a real problem." And on large pages: "how do
we find the essence of the issue ... without having to maybe ingest or
load or read everything all the time?" At 16:04 Berlin they agreed to
the first two steps of the design doc, in one pull request: keep the
pages research reads, then split the note into questions.

What was measured, from the report of 20 December 12:25 (47 stories of
16 to 19 December, 686 pages, 59 runs):

- 9 of 17 notes asked research something. 2 were answered well, 3 in
  part, 4 missed, and 3 were closed by facts about something else.
- Every way of asking that could do better, a note split into
  questions, a page cut into numbered blocks the model points at, can
  only be compared on the pages the runs read. The app keeps none of
  them: the trail has each page's link, its note and its fact count,
  and the file its quotes, never the text. A page read again a day
  later is another page.

On main at 20fb71a:

- `research.Run.turn` reads a page with `Read`, gives it to the model
  in `Run.note`, with its text, its title and at most 40 of its links,
  and keeps a line of the trail, `store.Read`, in `brief.json`.
- A page's text is at most `page.MaxText`, 3,000 letters. About 170
  pages are read a day, so a page with the links shown is about 6 KB,
  and a day about 1.1 MB.
- `Store.Forget` takes other people's words out of a brief 60 days
  after its window, see CLAUDE.md's Careful with people.

## Five designs

1. **What changes together.** Each line of the trail holds the page's
   text, `store.Read.Text`, in `brief.json`. A page and its line change
   together, and a report carries both already. But every key pressed
   on Today rewrites `brief.json` whole, and a brief with 12 researched
   stories would grow by about 1 MB, which makes every act on Today
   slower, the path a person waits on. Names crossing: one field.
2. **Where state lives and how long.** A file for each story,
   `briefs/<id>/pages/<story>.json`, beside the brief, written by
   `internal/store/` alone, `Store.AddPages`, from what research hands
   the app. Forget removes the folder with the words of the brief's
   items. Two stories researched at once write two files, so neither
   rewrites the other's. Names crossing: `store.ResearchPage`,
   `Store.AddPages`, `Store.PagesBytes`, `research.Run.KeepPages`.
3. **What runs together.** One `pages.json` for each brief, the way
   `points.bin` is one file. But two research runs go at once on the
   user's Mac, and each flush would read and rewrite every story's
   pages, about 1 MB, under the briefs lock every act on Today also
   takes.
4. **One log, only appended to.** `briefs/<id>/pages.jsonl`, a line a
   page. Cheap to write, but a second log beside `decisions.jsonl`,
   which CLAUDE.md's one primitive per thing rules out, and a page read
   again is two lines that a reader must settle.
5. **Who may know about whom.** A cache in the page reader,
   `pages/<hash>.json` in the app's folder by the link's hash, which
   would also spare reading a page twice. But it keeps the page as it
   was read, not as the model was given it, the links research showed
   among them, it has no brief to be forgotten with, so it needs a rule
   of its own for other people's words, and it would grow with every
   page the app ever read.

## What converges

Four of the five keep the pages by brief, as Forget does, and four put
the writing in `internal/store/`. The file for each story of design 2
is kept: it keeps `brief.json` the size it is, so no act on Today pays,
and two runs never write the same file.

From design 5, only the page as the model was given it is kept: its
text, its title and the links it was shown, which is what a way of
asking is tried on again. Its cache is dropped: reading a page again is
not what is slow, the model's writing is.

Pages are written at the end of each turn of research, a stopped one's
too, so a stop keeps what was read, like the turns research keeps.
Research says when, `Run.KeepPages`, and the app only says where. Every page can be read again, so the file is written without a
flush, `fileio.WriteUnflushed`, and one that cannot be read is no file.

Report a Problem carries the pages of the last seven briefs, about
8 MB before the zip squeezes it. All 60 days would be about 65 MB.

## The decision

```
cmd/ethertimes-app   research.Run.KeepPages passes each turn's pages to
        |            Store.AddPages, Report a Problem adds
        |            pages/<brief>/<story>.json for the last 7 briefs
internal/research    Run.note keeps each page as it gives it to the
        |            model, Run.KeepPages hears them as a turn ends
internal/store       briefs/<id>/pages/<story>.json, ResearchPage,
        |            AddPages, PagesBytes, removed by Forget
engine/fileio        WriteUnflushed, SafeChildIn
```

## What follows

- A run writes a file of about 6 KB a page, about 100 KB a story, at
  the end of each of its at most four turns. A run takes minutes, so a
  write of a few milliseconds a turn does not show.
- The app's folder holds about 1 MB more a day, about 65 MB at most
  after 60 days.
- A report holds the pages of the week, so a way of asking can be tried
  on the pages of real runs, in the cloud, with no model on the Mac.
- It would be wrong if the folder grew past 60 days of pages: Forget's
  test holds that a brief past it keeps none, a brief whose items an
  older build emptied too. Forget looks for the folder in every brief
  past the line, a check of a folder each.

## Later: the story's next run looks through them

26 December 2026. The pages are no longer only for trying things out. A story
researched again is given them, `Store.Pages` and `research.Run.Before`, see
[Research on a story](2026-12-15-research-on-a-story.md). A story queued takes
a copy into the next brief, and the brief it was in keeps its own for a report.
Forget takes both, each 60 days after its brief.
