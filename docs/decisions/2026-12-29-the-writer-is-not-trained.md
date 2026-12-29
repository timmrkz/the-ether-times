# The writer is not trained on the briefs that went out

29 December 2026.

## The question

The user rewords what the app drafts every evening, and the next draft gets 20 of
their blurbs as examples. On 28 December they asked for more: "Like really get
better, because the model is not getting smarter." So a layer beside the language
model's file was trained on the stories they sent, on their Mac, and built into the
app: a few lessons at a time after a Collect or a Publish, while nobody asks the model.

A lesson was what Write is asked for a story and the words that went out. A sentence
with a number, a name or a day the sources lack was not learned from.

## The line, set before it ran

A reader who is told nothing compares 24 stories written both ways. The layer stays
only if its drafts are preferred on 17 or more, and it adds no more that is false.

## What came of it

One run on the user's Mac, 29 December, 13:59 to 15:58: 93 lessons, three times over,
from the briefs up to 24 December, watched on that of the 25th. The best layer, after 168 lessons, wrote the 24
stories of 26 to 28 December. Three readers, other Claudes, read eight stories each,
beside everything research had read for them.

| | As today | Trained |
| --- | ---: | ---: |
| Stories where its drafts were preferred | 23 | 1 |
| Stories where they read better, truth aside, 2 the same | 15 | 7 |
| Drafts with something false, of 96 | 14 | 59 |
| Stories with no false draft, of 24 | 14 | 1 |

How far the model was from the user's own words, on stories it never learned from,
lower is closer, one run:

| | Before | After 96 lessons | Change |
| --- | ---: | ---: | ---: |
| The user's words for each story | 2.444 | 1.769 | 28 % closer |
| The same lessons, the words mixed up | 2.444 | 1.976 | 19 % closer |

So it did learn, two thirds of it only how the user sounds, and it wrote worse:

- In two stories it took news from the user's other blurbs, which stand in the ask as
  examples of style, and told it as the story's own. No lesson held such examples.
- It gave causes, aims and effects no source gives, as the user may, who knows the field.
- It swapped a coin's name for that of a competitor, and cut headlines off.

## The decision

The training is out of the app, whole: the lessons, the layer, the memory lent to it,
the Python programs and their packages. `clearTraining` takes away what it left on
the user's Mac, page texts among it.

The numbers are of the lessons before a later change, which also left out what the
fact check doubts. That was not tried again: 59 against 14 is too far for it.

## What holds for the next try

- Coming closer to the user's words says nothing about whether a draft is right or
  liked. The training looked like a success by its own measure on every look.
- What the user sends holds what they know and no page says. Learned from as it is, it
  teaches the model to add things. Leaving out names and numbers did not stop that.
- A blind reading comes before any draft of a real brief is written a new way.
