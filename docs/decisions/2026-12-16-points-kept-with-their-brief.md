# The embedding model's points kept with their brief

Replaced in part by
[news of a recent brief that comes back](2026-12-22-news-of-a-recent-brief-comes-back.md):
the next brief takes the points over rather than removing them.

16 December 2026, for the user's ask to keep the points on disk.

## The problem

The user, 15 December 2026, 21:05 Berlin: "Create a performance issue
for keeping points on disk if that really makes a difference
operationally." On 16 December they asked for it to be built.

What was measured, from the user's reports and logs, see the issue:

- Grouping took 29 s with 159 new items and 26 s with only 25 new
  items. Both times the embedding model was asked about all of the
  brief's ~570 items.
- From 10 to 15 December there were 36 collections in 35 app runs. The
  app is restarted between nearly every two Collects, often by an
  update, and one brief gets several Collects.

On main at 5899314:

- `stories.Points` in `internal/stories/meaning.go` keeps each item's
  point for grouping, by item ID and the SHA-256 of its text, the point
  for what it is about of an item that names nothing of crypto, and the
  centres of the examples those are held against. It lives in
  `cmd/ethertimes-app/main.go` as a field of the app, so a restart
  loses it.
- Only `Editor.group` asks for these points, through `meaningsOf`, and
  only for the newest brief while it is open. The marks of stories that
  can wait, `waits.go`, embed headlines and examples, about 30 texts,
  and research's `Related` embeds a story against earlier ones. Neither
  reads `Points`.
- The model is Qwen3 Embedding 0.6B, whose points have 1024 numbers.
  A brief of ~570 items, with the texts not about crypto asked twice and
  the examples, is about 700 points, 2.9 MB as float32.

## Five designs

1. **Who may know about whom.** The engine keeps a cache of every text
   it embedded, by the hash of the text, in a file of the app's folder.
   The stories would not change at all, and waits and research would
   gain from it too. But the engine would have to learn the app's
   folder and a rule for when a point is let go. Points are made from
   other people's words, and the rule for those, Forget, runs by brief.
   A cache with no brief would need a second rule of its own, and would
   grow with every text the app ever embedded. Names crossing: a cache
   path and a size limit into `engine`, and a pruning rule nobody owns.
2. **What changes together.** Each item holds its point in `brief.json`,
   `Item.Point`. Items and points change together, and one file holds
   both. But every key pressed on Today rewrites `brief.json` whole,
   and 700 points as JSON numbers are about 8 MB. That makes every act
   on Today slower, the path a person waits on. A report of a problem
   would carry them too, since it carries the brief whole. Measured in
   a cloud session: writing and reading 700 points of 1024 numbers as
   JSON took about 120 ms, three runs.
3. **Where state lives.** A file of its own beside the brief,
   `briefs/<id>/points.bin`, read and written by `internal/store/`,
   written only by `internal/stories/`. A point is kept by the hash of
   the text as it was asked, instruction and all, so the item's point
   for grouping, its point for what it is about and the examples all
   live in one map, and a text changed is another key. The file names
   what made the points, the model's weights and the way the engine
   asks it, so points made another way are not read. Only the open
   brief has one: a brief that went out is never grouped again, so the
   next brief removes the points of every brief before it as it starts.
   The file is the one copy: grouping reads it each time, about 3 ms,
   and the map the app kept in memory goes. Names crossing:
   `store.Points`, `Store.Points`, `Store.WritePoints`,
   `engine.Embedder` and `Editor.Embedder`.
4. **What runs together.** Nothing is kept, and each text is made
   cheaper instead. The user's report of 15 December 20:51 shows the
   embedding server started in about 1 s and then answered 540 texts in
   about 24 s, about 44 ms a text, with one slot, `-np 1`. More slots or
   larger batches might cut that, which would also speed up the first
   Collect of each brief, which no file can help. But it is not
   measured, the Mac's memory is shared with the language model, and
   every Collect would still embed the whole brief, about 570 texts by
   evening, to learn about 25 new ones. Removing the work beats speeding
   it up, and the two do not exclude each other, so the faster asking
   is an issue of its own.
5. **What a test has to build.** `stories.Points` takes an interface,
   `Load` and `Save`, so a test hands it a map. But every test of the
   stories already builds a store on memory, `afero.NewMemMapFs()`, so
   a test of a restart is a second run on the same store. The interface
   would cross a boundary for nothing.

## What converges

Four of the five keep the points by brief, as Forget and the store do,
and three put the writing in `internal/store/`. The file beside the
brief, from design 3, is kept. Writing it only as the app quits was
weighed too and dropped: the app is quit most often by an update
putting itself in place, or by a crash, and then the points would be
lost, which is the problem itself. So the points are written as soon
as grouping has them. From design 5, the editor needs nothing new to
build in a test but the embedder's name.

What only one needs is dropped here: the engine's cache of design 1
would help waits and research too, but they embed about 30 texts, not
700. The faster asking of design 4 is kept for later, as its own issue.

The file is binary, not JSON: 4 bytes a number instead of about 12,
and read and written in about 7 ms instead of about 120 ms. Every
point can be made again, so it is written without a flush to the
drive, `fileio.WriteUnflushed`, and a file that does not add up, or is
larger than any points could be, is read as no points and asked again.

## The decision

```
cmd/ethertimes-app   the editor, told the embedder's name, engine.Embedder
        |
internal/stories     meaningsOf: reads the brief's points, asks about the
        |            texts with none, writes them back when it asked
        |            something new or a text went
internal/store       briefs/<id>/points.bin, Store.Points, WritePoints,
        |            refused like UpdateOpen, removed by the next brief
engine/fileio        WriteUnflushed
```

## What follows

- A Collect after a restart asks the model only about the items new
  since. The log says so in two places: `texts` on "the embedding
  model answered", and `points_kept` on "the work on the stories
  ended".
- The app's folder holds one more file, about 3 MB, for the open brief
  only.
- A brief that went out keeps its file until the next Collect starts
  the next brief, which removes it. A write is refused under the lock
  the next brief is made under, so none lands after that.
- It would be wrong if grouping after a restart grew slower than
  before. The log's `ms` of the grouping step shows it.
