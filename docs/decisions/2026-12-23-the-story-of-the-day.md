# The story of the day

23 December 2026, for the user, who could not tell which story was the
day's best. It adds one step to
[judging](2026-12-10-stories-and-review.md).

## The problem

The user, 19 December 2026: "Nothing says what's the top story for the
day. I don't know what the best story is now." The judge reads one story
at a time and scores it from 1 to 5. It hardly gives a 5, none of 33
stories on 22 December, so 12 to 36 stories of a day stand at the same 4
and the one with the most items comes first. That says how often a story
was told, not how much it matters.

What the app takes into the brief by itself, and what heads Rejected, is
the first of that order. Hacks were put before the rest on 22 December.
The rest stayed as it was.

What was first did not stay first either. The app researches the stories
it took in, the best first, and each went on top again as its drafts
landed. So the one drafted last stood first, and the best of the day last.
A test of a whole Collect showed it.

## Five simulations

Each was held against what the user kept in the briefs of 14 to 21
December.

### 1. A finer score

The judge says 1 to 10, or the app reads how sure the model was of its 4
from the odds of each score. The odds cost nothing. Over the first two
briefs they put a kept story over one that was left in 44 % of the pairs,
where today's order does in 67 %. Judged alone, a story cannot say how it
stands beside the others.

### 2. Rules in Go

By the money in it, the number of sources, its age or its kind. All were
measured on 22 December and told the user's picks no better than chance.

### 3. An order asked for at once

The model reads the day's stories side by side and answers with an order.
Measured on 22 December: 43 % of the pairs right, and 50 % with the
user's past choices beside them, worse than the order there was.

### 4. The model thinks, then names the best

The same stories side by side, but the model may think before it answers:
who is touched, what is different for them from today, how large it is,
whether it happened. It names the five best and orders nothing below
them.

### 5. The user marks the best

A mark on a row says top story. It is one more act a day, and it gives
nothing to a brief that starts by itself.

## What converges

1, 2 and 3 fail on the same thing: an answer without a reason. 5 leaves
the work with the user. 4 is 3 with the time to weigh one story against
another, and it needs nothing on screen, since the first row is already
where the best story goes.

## What was measured

With Gemma 4 26B, the app's own model, on the stories at 4 or 5 of the
briefs of 14 to 18 December, one run each. Of the first three rows of a
brief, how many the user kept, the stories that were queued left out:

| Order | rows | kept | share |
| --- | --- | --- | --- |
| by chance | 11 | 2.7 | 24 % |
| by score, then items | 11 | 2 | 18 % |
| the model thinks and compares | 11 | 6 | 55 % |

## The decision

```
judged     every story by itself, a 1 to 5       judge
compared   those at 4 or 5 that nobody acted on,
           side by side, the model thinking      best, CompareAsk
kept       the best, up to five, in order        store.Brief.Best
used       hacks, then the best, then the score  Better
held       a story the app took in keeps its
           place while the app researches it     Began, Ended
```

- One question a Collect, after the last story is judged and before the
  app takes news into the brief. It is asked again only when a story it
  has not compared is there, so taking a story in or a draft starts none.
- The model reads each story's headline and the first 330 letters of its
  first item, up to 60 stories, in the order of their IDs, which says
  nothing. It has no ear for what the user kept before: beside the
  stories, the user's past choices made no order better on 22 December.
- `store.Brief.Best` holds IDs only. A story whose score fell under 4
  since is no story of the day any more.
- An answer that does not fit leaves the order as it was, and the next
  run asks again.
- What the user takes in, or presses Research or Draft on, still goes on
  top as it lands, as they asked. Only the app's own picks stay put.
- Nothing new is on screen. The best story is the first the app takes
  into the brief, and the first of Rejected once the brief is full.

## What follows

- A Collect that brought news worth a brief ends about 25 s later on the
  user's Mac: 1500 tokens of thinking at 60 a second. Collect says
  Judging meanwhile.
- It would be wrong if the first three rows the app takes in are left out
  as often as before. The decision log says that, since taking in and
  removing are both in it.
