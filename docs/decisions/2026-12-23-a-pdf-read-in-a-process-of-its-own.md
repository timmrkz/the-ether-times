# A PDF is read in a process of its own

23 December 2026, for the filing research could not open.

## The problem

A story on an exchange taking a stablecoin as margin rested on a filing
with the regulator, a PDF, and research worked from retellings of it. The
page reader, `page.Reader`, took HTML and plain text only.

A PDF comes from strangers, by a link in a post or a page, and its parser
is somebody else's code. Measured with the parser in the app's own
process, held to 2 seconds through the reads it makes and to a panic of
its own:

- 662 bytes, a font whose widths begin at letter -9000000000000000000,
  ran past 10 seconds and past 1.1 GB, and on after its research was
  stopped.
- 2,682 bytes, a page of numbers packed twice, filled 4.3 GB in 9
  seconds.
- 200 KB and 800 KB of a font's own lists ran past 10 seconds.

The time was only looked at when the parser read more of the file. Nothing
in Go ends a goroutine that does not look.

## Five simulations

### 1. Who may know about whom: a bound at every place

The page reader stays as it is, and every loop, list and packed part is
held to a number before the parser gets it.

- Layers: unchanged. Names that cross: none.
- Next changes: every new version of the parser is read again for what it
  unpacks by itself, as its lists of objects.
- Cost: about 100 lines that follow packed parts from outside, and a file
  locked against printing cannot be followed, so it is refused. It holds
  what was thought of and nothing else. Dropped.

### 2. What changes together: a parser of our own

About 900 lines that read objects, packed parts, fonts and pages, each
under one budget of bytes and steps.

- Layers: unchanged, no dependency.
- Names that cross: none.
- Next changes: every PDF made in a way it does not know is ours to
  learn.
- Cost: the most code, for a format known for its exceptions. Dropped.

### 3. Where state lives and how long: a process for one file

The app starts its own program a second time, for one PDF. It gets the
file on its input, writes the title and the text, and ends. It is ended
when its time is over, its research is stopped, or it holds too much
memory.

- Layers: the app's Go side hands the page reader a function, as it hands
  others a model. The page package holds both ends, `Apart` and
  `ServePDF`.
- Names that cross: `Reader.PDF`, `Apart`, `ServePDF`. 3.
- Next changes: another format read by somebody else's code goes the same
  way.
- Cost: about 30 ms a PDF to start the program, and one more program
  that runs.

### 4. What runs together: one reader kept running

As 3, but the process stays and reads every PDF, started again when it
was ended.

- Names that cross: those of 3 and a message for each file.
- Cost: something to keep, to quit with the app and to find again after a
  crash, as llama-server is, to save 30 ms on a page that takes a second
  to fetch and longer to be read by the model. Dropped.

### 5. What a test has to build: a program of its own

As 3, with a second small program in the bundle.

- Names that cross: those of 3.
- Next changes: it is built, signed, checked and updated beside the app.
- Cost: a build, a signature and a place in the bundle for a few lines.
  The app already starts its own program to check that a new build loads
  and to put one in place, `installIfAsked`, so this is the way it has.
  Dropped for 3.

## What converges

- The parser gets the file and gives back a title and a text, and what
  goes wrong is said in a few fixed words: all five.
- It is ended from outside: 3, 4 and 5. Only that holds what nobody
  thought of.
- The program is the app's own, started for one file: 3.

## The decision

```
the app              cmd/ethertimes-app/        starts itself for one PDF, readPDF, and answers as it in main
the sources          internal/sources/page/     Reader.PDF, the function it is handed
                                                Apart, the process started, fed, ended and its answer read
                                                ServePDF, the whole of that process, on readPDF
```

- **What it is given.** The file and nothing the app was started with, no
  key among it. The app fetches the file itself, https only and never
  from this Mac or its network, up to 16 MiB for a link that names a PDF.
- **When it is ended.** After 5 seconds, with its research, or once it
  holds more than 256 MiB, which it looks at every 5 ms. Its answer is
  read as untrusted, to a size.
- **What is read.** The title the file gives itself, and its text from
  the first page on, up to `page.MaxText`, of its first 40 pages. A scan
  holds no text and says so, and so does a file locked with a password.
  One locked against printing alone opens. Forms, drawings a page calls
  by name like a figure or a stamp, and links are not read.
- **How words are put together.** A PDF holds pieces of text and where
  each stands, often with no spaces, and the parser's own text breaks
  words at the end of a piece. So the app reads where each piece ends
  from the widths of its letters, and parts two pieces by the room
  between them. What a font says its letters mean, its `ToUnicode`, comes
  before the encoding it names, which the parser reads the other way
  round.
- **Who has it.** Research and a note's links. The readers of a site and
  of a wire's links follow no PDF.

**The parser** is `github.com/ledongthuc/pdf`, pinned to a commit of
9 December 2026. It has the licence of Go itself, BSD, and needs only
`golang.org/x/text`. Its source starts no program, asks no network, reads
no environment and runs nothing on import. What was tried and why not:

- `razvandimescu/gopdf` lays text out best and needs nothing else, but a
  broken file of 700 bytes kept it going for ever, found by fuzzing
  within seconds. The one chosen read 2.2 million broken files with no
  such one.
- PDFium in WebAssembly needs memory a program may write and run, which
  the hardened runtime refuses.
- `pdfcpu` gives no text, and `tsawler/tabula` brings a program for
  reading pictures.

## What follows

- It costs a dependency, about 30 ms for each PDF read, and a second
  process of the app that lives that long.
- It buys the filing itself in front of the model. The files above end in
  0.1 to 5 seconds, the app never holding more than the file.
- What would show it wrong: filings called a scan that a person can
  select text in, or a Mac so busy that starting the program takes the
  5 seconds.
