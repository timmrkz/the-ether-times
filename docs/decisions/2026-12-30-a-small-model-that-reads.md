# A small model that reads

30 December 2026. Part of linking questions with answers. It is built as commits of
their own, so it can be taken out again whole.

## The problem

Research finds the right sentence far more often than the right words in it. The
grammar cuts a sentence into small facts, and in practice, on 194 sentences that hold
an answer, it gave the right piece for 129. "Aave raised $13 billion of deposits" is
found for "How much did Aave raise?", and what is kept of it may be the wrong piece.

The user said on 30 December 2026: "the only thing that probably requires the language
model is to write the drafts". So what reads must not write, and must be small, since
their Mac holds the language model already.

## Five designs

### 1. The language model reads

Principle: one model does everything. No new part. It takes the language model's turn
from drafting, some seconds a question, and it is what the user asked to get away from.

### 2. The grammar reads better

Principle: no model at all. It is what the app does today, it costs nothing and it stays
whichever way this goes. It learns a shape at a time, and a sentence built in a way it
hasn't seen is cut wrongly.

### 3. A reading model through the speech library

Principle: use the runtime dictation has, onnxruntime. The app reaches it only through
sherpa-onnx, which offers speech and nothing else, so it takes a second way into the
same library, by hand, in the app's own process, where a crash ends the app.

### 4. A reading model through llama-server, from a file of ours

Principle: the program that runs the other models runs this one. Nobody publishes this
model as a file llama-server reads, so we would make one and host it, and everyone would
have to trust that what we host is what its maker made.

### 5. A reading model through llama-server, made on the Mac

Principle: the same, and nothing is hosted. The app fetches the maker's own file, held
to its SHA-256, and writes the other format itself. The same bytes always come out, so
the made file has a SHA-256 of its own, checked as it is made and before it is loaded.

## The decision

The fifth, with deepset's minilm-uncased-squad2, 33 million weights, under CC BY 4.0.

| Layer | What it does |
| --- | --- |
| `engine/reader` | cuts text into the pieces the model knows, makes its file, and reads the words off its states. No program, no network |
| `engine/read.go` | fetches it, starts it and asks it, on the ground the embedding model stands on, `modelHost.embed` |
| `stories.Editor.Reading` | holds it for a research, started at the first question |
| `research.Run.Mark` | one function: a question and sentences go in, the marked bytes and how sure come out |

**It never closes a question.** In an exam on 159 new questions, whose setup another
agent checked, it had the right words first for 147, against 98 for the search without a
model. But of 105 answers it was sure of 83 were right, 79 in 100, and the line set
before was 80. So what it marks is put forward, and what closes a question stays what it
was.

**Its answer is untrusted**, like any program's. It gives numbers, never text. The words
are always bytes of the very sentence, whole letters only, and an answer of any other
shape is refused.

**What research does with it.** Of the sentences closest to a question it reads 20, and
their order goes by how sure it is, how close they lie and how much of the question they
have. The language model is still shown the first four and says which answers it, or none.
The words it marked are kept with the sentence, and Memory shows those. Cards from before
the app had it are marked as Memory opens, once. The same 159 questions, asked of 4,094 facts of
December 2026 the way research asks:

| Of 159 questions | Before | Now | Change | Both |
| --- | ---: | ---: | ---: | ---: |
| the sentence with the answer comes first | 122 | 138 | 13 % more | 120 |
| it is among the four shown | 149 | 154 | 3 % more | 149 |
| the right words are marked in it | 94 | 123 | 31 % more | |

One run, the script's own marks, and the setup of this second look was not checked. From
where on its words count, 0.1, was chosen on these questions.

**It takes the place of the grammar's cutter.** The user asked on 30 December 2026 how a
design that lists words can ever be complete, and how much of English is tested. So both
were held against QA-SRL Gold Standard (Roit and others, 2020, MIT licence): questions
trained people asked of sentences of Wikinews and Wikipedia, with their answers marked.
Neither learned from it. On its development part, 7,188 questions of 1,000 sentences, and on
the app's own 256, each way showing only what it is sure enough of in the app:

| | Cutter | Reading model | Change |
| --- | ---: | ---: | ---: |
| public, right and shown | 2,440 | 2,462 | 1 % more |
| public, wrong and shown | 2,614 | 1,299 | 50 % fewer |
| the app's own, right and shown | 150 | 204 | 36 % more |
| the app's own, wrong and shown | 64 | 38 | 41 % fewer |

So the cutter is out, with its weights and its lists of words. 1,195 of the public ones
only the cutter showed right, so the two are not alike, and nobody has tried them together.

**Teaching its last layer more was tried and left out.** That layer is 768 weights over the
numbers the model gives for each piece of a sentence. Taught once by 7,103 of the public
answers, and held against the other part of the set, never opened before, 7,102 questions of
other articles, it met the line written first:

| Shown, public questions | Maker's layer | Taught | Change |
| --- | ---: | ---: | ---: |
| right | 2,519 | 2,485 | 1 % fewer, from 3 fewer to 0 |
| wrong | 1,254 | 759 | 39 % fewer, from 43 to 36 fewer |

But every public question has its answer in the sentence, and most sentences research reads
have none. The agent that checked it ran both over the app's own 97 practice questions with
1,803 sentences, a count whose setup nobody checked:

| Shown, the app's own sentences | Maker's layer | Taught | Change |
| --- | ---: | ---: | ---: |
| right | 171 | 157 | 8 % fewer |
| wrong, an answer is there | 34 | 37 | 9 % more |
| something, though no answer is there | 202 | 175 | 13 % fewer |

So a gain where it counts is not shown, and the model stays as its maker made it. What would
settle it: new sentences research really read, with and without an answer.

**The user's marks teaching it** was built, tried and taken out. Marks came as they would in
the app: one a sentence, left where the app was right, corrected where not, and used once
they won by more than luck. It took 100 to 270 of them before they were used. Of the three
parts of the line two were met. The third was not: marks dealt out at random were used for a
while in 4 of 10 rounds, and the line was 1. That is a gate too weak for being looked at so
often, not a sign that marks can't teach. They stay in the decision log.

## What follows

- It costs a download of 133 MB, of which 68 MB stay, and 0.2 to 0.7 GB of memory while a
  research asks it, gone before the drafts are written.
- On a cloud machine with four cores a question beside 20 sentences took 0.3 to 0.6 s. On
  the user's Mac it is not timed.
- Without the file no words are marked: research goes by closeness and shared words, and
  Memory shows the sentence alone.
- It was tried in llama.cpp b13177, the version the app ships: it marks the same words as
  the original for 598 of 600 sentences. A newer llama.cpp has to pass that again.
- It learns nothing by itself yet, see above.
- **What would show it was wrong**: answers put forward by it that the user calls wrong
  on Memory as often as those without it.
