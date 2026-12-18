# Each brief a thread on X

## The problem

The user, 15 December 2026, looking for ways to grow the newsletter: "Let's
figure out how we can make posting on Twitter as seamless as possible
... I wouldn't even add a link. I would just do the title and the blurb.
No links ... maybe we could even automate this for Twitter. Using the
API." On the card that followed they chose "X thread through the API":
Publish also posts the brief on X, one post per story.

Their choices since, on the mockups of 17 December 2026:

- A story longer than X allows is cut at the last whole word that fits
  and ends in three dots, on X only. The email stays whole.
- No bold: it is X Premium's text formatting, and Unicode bold letters
  count double and break search and screen readers. The headline is a
  plain line of its own.
- The first post ends "Full newsletter: link in bio."
- What X did shows nowhere while all went well. Only when posting
  stopped does the status in the head of the preview, "Sent today at
  13:02", carry it, "X stopped at 4 of 9", and it opens a panel over the
  email, not pushing it down.

On 18 December: "Okay, let's start building that."

What was found on the code and on X as they are.

- `internal/publish/` is the one writer of a brief's post, its step, its
  link and its send time. Every call that cannot be taken back is
  written into the brief, `Brief.Step`, before it is made, and after a
  failure the service is asked how the brief stands before anything is
  tried again.
- The X key in `internal/keys/` is an app-only Bearer token. It reads
  and cannot post. Posting for an account takes OAuth 1.0a in its name:
  four values, the app's API key and secret and the account's access
  token and secret, made in console.x.com by the account that owns the
  developer app, with its permission set to Read and write before the
  token is made.
- A thread is a post and replies to it, each naming the one before in
  `reply.in_reply_to_tweet_id` of `POST /2/tweets`. The call takes no
  key that makes a repeat a no-op. X refuses a post that says the same
  as a recent one of the account's, which stops a repeat from showing
  twice, but not from failing.
- X counts a post's length by weight, in
  `twitter-text/config/v3.json`, read on 18 December 2026: 280 at most,
  one for every code point up to U+10FF and a few punctuation ranges,
  two for everything else, the three dots `…` included, and 23 for a
  link, whatever its length.
- Prices, from guides and not seen in X's console: $0.015 a post, $0.20
  a post with a link, $0.005 a post read. A brief of eight stories is
  nine posts, $0.135, about $4 a month, in the monthly X budget of
  Settings.

## Five simulations

### 1. Who may know about whom: X under publishing, as Kit is

`internal/publish/x/` knows X's API and nothing of briefs, beside
`internal/publish/kit/`. `internal/publish/` gains `Network`, what a
place to post a thread can do: post a text, as a reply to an ID or not,
find a post the account already made with a text, and fit a text to its
length. The words of the thread come from `internal/brief/`, which
already makes the subject, the Markdown and the email from the stored
brief. Names crossing: `publish.Network`, `brief.Thread`. A second
network, Farcaster, is a second package under `publish/` and nothing
else. Costs one interface with one implementation for now.

### 2. What changes together: the thread inside Kit's package

The thread goes with the email, so `kit.Send` posts it after the send.
No new boundary. But X then fails a send to Kit, a retry of Kit's send
posts again, and Kit's package learns OAuth. Two services that fail
apart are tied together. Rejected in every other simulation.

### 3. Where state lives: the thread as a record in the brief

The brief already keeps how its email went, `Post`, `Step`, `Sent`. The
thread is kept beside it, `Brief.Threads`, one per network: the texts as
they were made when Publish was pressed, and for each post whether it
was asked for and the ID X gave it. A post is marked asked before the
call and gets its ID after it. A post asked for with no ID is first
looked for, and only posted when it is not found: a reply as the
account's own reply to the post before, among the posts made since it,
since X rewrites a word it takes for a link and a thread answers each
post once, and a first post by its words, those links aside. Post again goes on from the first post with no ID, so
nothing is posted twice and nothing is posted that the user did not see
as Publish was pressed. The decision log is not the place: it records
the user's acts, and the email's publish line is already there. Costs
one field in `brief.json`, read by older builds as nothing.

### 4. What runs together: posting after the email, apart from it

The email is what matters, and X is a place it is told about. So the
thread starts once Kit took the send, never before and never in place of
it, runs as work of its own, and a failure on X never touches the
email's step or the brief's state. A scheduled brief posts once it went
out. Post again on the same button the email went from. Costs a second
step after Publish that the interface has to show when it stops.

### 5. What a test has to build: words, counting and calls apart

The words of the thread, root and stories, are a pure function of
`brief.Brief`, tested by table. Counting and cutting to X's weight are
pure functions of a string, tested with hand-counted cases and the
weights of `v3.json`. The OAuth signature is tested against the worked
example in X's own documentation. The calls go to a fake X in a test
server, the answers are read by one parser that is fuzzed, and posting a
thread with an answer lost is tested on the fake that keeps what it
took. Nothing needs Kit, a model or the network. This simulation asks
for the same parts as 1 and 3.

## What converges

- Four of five keep X apart from Kit, and apart from the email's step: a
  failure on X never touches what went out by email. Only 2 tied them,
  and it fails the rule that a send is never made twice.
- 1, 3 and 5 put the words in `internal/brief/`, the counting and the
  calls in `internal/publish/x/`, and the order of the calls, with what
  is written before each, in `internal/publish/`, the way the email
  already goes.
- 3 and 4 keep the thread in the brief, made when Publish is pressed,
  each post written as asked before its call and with its ID after.
- Only 1 names `Network` as an interface now. Casting each brief to
  Farcaster is designed beside this, so a second network is in sight,
  and the interface costs little. Whether it comes in the second pull
  request or waits for Farcaster is decided there, by whether the
  publisher reads simpler with it.
- The review asked for three alternatives the simulations did not draw:
  the thread in a file of its own beside `brief.json`, posting as a job
  of the queue, and finding a lost post by its place in the thread. The
  third is taken, see 3. The first splits one brief's publishing over two
  files written apart. The second is how the email is not sent either,
  so a post would wait behind a collection.

## The decision

```
interface   the status in the preview's head, its panel over the email,
            Publish's Post again
app         the binding that starts the thread after the email went
publish     Publisher.Share: one thread per network, a post at a time,
            Brief.Threads written before each call and after it
brief       Thread: the first post, fewer headlines when it is long,
            and one per story, whole
publish/x   Count and Fit to X's weight, OAuth 1.0a, Post and Find
keys        one key of four values for posting on X
```

It is built in three pull requests, each one self-contained:

1. The words and the calls: `brief.Thread`, `internal/publish/x/` with
   its counting, cutting, signing, posting and finding, and this record.
   Nothing calls it yet.
2. Publishing: `Brief.Threads`, `Publisher.Share`, the key of four
   values in Settings, the setting that turns it on, off by default, and
   the posts counted in the X budget.
3. The interface: the status and its panel, shown only when posting
   stopped, and Post again.

## What follows

- It costs about $4 a month in posts. A post looked for after its answer
  was lost costs a look up of the account and up to ten posts read,
  $0.010 and $0.005 each, about $0.015 for a reply, since only the posts
  made after the one it answers are read. These count in the X budget
  too.
- It buys every brief on X with no work by hand, story by story, each
  one liked, reposted and answered on its own.
- A word in a blurb that X takes for a link, `ethereum.org`, makes that
  post a post with a link, counted as 23 and paid as a link. It is
  counted that way here, so the cut stays right. Whether to break such
  words waits until one is seen in a brief.
- It would show wrong if X refused replies to the account's own posts
  in a row, or if a lost answer were common enough that the reads cost
  more than the posts. The log says each post's outcome, never its
  text.
