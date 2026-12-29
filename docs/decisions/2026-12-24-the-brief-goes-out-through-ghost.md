# The brief goes out through Ghost

24 December 2026.

## The problem

Kit blocked the user's account for sending, so no brief goes out by email.
The user, 24 December 2026: "we have been blocked, and that was not our
decision. So the question is just where to move next and what provider
should we use. I like the idea of Substack, but that manual step of like
copy paste is horrible." And after the providers were compared: "Please
work on replacing Kit with Ghost then. We'll try this."

What the code is before it: everything that reaches Kit is one package of
347 lines behind `publish.Service`, six methods, as
[the first record](2026-12-11-the-brief-and-publishing.md) set out. Around
it Kit has a key, a switch, a test tag and its name on the screens. Every
brief that went out through Kit keeps Kit's ID and link.

What Ghost is, read in its code at v6.85.1:

- A post on the user's own site is the brief. It is a draft until its
  status is published or scheduled, and it is emailed when that same call
  names a newsletter. The post and its one email are saved together or not
  at all, and a second email for a post is refused by the database.
- A change has to name when the post was last changed. Ghost refuses one
  over a change made since.
- A test email is sent only for a person's token, not for the key of an
  integration. It goes to one address, ten times an hour, and Ghost writes
  `[TEST]` before the subject.
- The site's own domain sends calls to the admin on to `name.ghost.io`.

## Five simulations

### 1. What a change of service touches: one package behind `Service`

`internal/publish/ghost` in the place of `internal/publish/kit`.

- Layers: unchanged. Names that cross: the six of `Service`, none new.
- What moves: the key, the switch and the names on the screens. The test
  tag goes, and the site's address comes.
- Next changes: another service is again one package.
- Cost: an ID kept in a brief does not say which service gave it. Ghost's
  are 24 hexadecimal digits and Kit's are short numbers, so the package
  answers `ErrGone` for one that is not its own, without a call.

### 2. Who may know about whom: each brief names its service

`Brief.Service` says who sent it, and the publisher asks that one.

- Layers: unchanged. Names that cross: a field in the brief's file, and a
  choice of service in the publisher.
- What moves: every place that makes a publisher hands it a map.
- Next changes: two services at once would need it.
- Cost: a field for briefs nobody will read from Kit again, since the
  account is blocked and a sent brief is never read back. A build before
  this one drops the field. Dropped.

### 3. What can fail alone: Kit and Ghost side by side

Kit stays as a place under Publish to beside Ghost, as Substack is.

- Layers: one more package, a list of services.
- What moves: Create, Send and Settle each run for every service, with a
  post, a step and a link each.
- Next changes: a third service would be cheap.
- Cost: the most, for a service that sends nothing. "Never twice" would
  have to hold over two. Dropped.

### 4. What a method means: a test is a post of the publisher's

`Service` gains `Delete`, and the publisher makes, tests and removes a
post for each test.

- Layers: unchanged. Names that cross: one more.
- What moves: Ghost's way of testing goes into `internal/publish`.
- Next changes: a service that sends a test in one call would have to
  pretend.
- Cost: how one service sends a test is known outside its package.
  Dropped, the post of a test is made and removed inside `Test`.

### 5. What we own: the mail sent by the app

Mail through a sender like Resend, with a site, a sign-up and a list of our
own.

- Layers: a server beside the app, the first.
- What moves: subscribers, unsubscribes, bounces and the past briefs.
- Next changes: every one of them is ours.
- Cost: weeks, a store of people's addresses to keep safe, and a server
  that runs while the Mac is closed. The user asked for a provider.
  Dropped.

## What converges

`Service` stays as it is in four of the five, and so does the publisher's
order of steps, which is what keeps a brief from going out twice. What a
service needs to do a step stays inside its package. Only the third keeps
Kit.

## The decision

```
cmd/ethertimes-app     hands the token, the address and the client over
internal/publish       the steps, never twice, `Service`
internal/publish/ghost Ghost's Admin API behind `Service`
internal/publish.Call  one call, no redirect, an answer cut at a size
```

- The package takes Kit's place, and Kit's is removed. `Service` keeps its
  six methods. Two of its promises are written out: `Read` answers
  `ErrGone` for a post the service never made, and `Test` marks the
  subject itself, since Ghost does so and two marks would be one too many.
- A brief sent through Kit keeps its ID, link and time as they are.
  Nothing asks Ghost for it. An open brief with a draft in Kit gets a new
  one in Ghost.
- The brief goes in as one HTML card, which Ghost keeps as it is. Bare
  HTML it would take apart into blocks and drop the styles.
- The address of a brief's page on the site is `brief-2026-12-24`, made of
  the brief's day, and a draft whose answer was lost is found by it.
- A brief stays Sending until Ghost says the mail was handed over, where
  Kit's Sending counted as sent. The app asks again by itself after a send,
  after 2 seconds and then twice as long each time, for a quarter of an
  hour. Mail Ghost stopped is `Brief.Stopped`, said in the preview until
  Ghost sends it after all, and in a toast as it is found.
- Ghost takes no time less than two minutes away. A brief set for a sooner
  one waits up to three minutes, and never goes out before the time the
  user confirmed.
- Ghost is off until it is switched on, since a site has to be set up
  first. The setting is a new one, so what was chosen for Kit is not read.
- The token signs a pass of five minutes for each call and is never sent.
  The address has to be the one that ends in `ghost.io`, since the app
  follows no redirect with a pass in its hand.

## What follows

It buys an email again, on a site and a domain of the user's own, with the
past briefs, and a list that can be taken along. It costs a token that can
do nearly all the user can do on that site, where Kit's could do much the
same on its account, and 29 dollars a month for 1,000 subscribers.

On 25 December 2026 it was tried on a Ghost 6.85.1 run for it, with no
mail service: the drafts, the publishing and the schedules worked as the
stand-in has them. It showed one fault. Ghost's own theme never breaks a
line in a table, so on the site the brief was cut off at the right. It
goes to Ghost without the email's column since, `brief.Bare`, and Ghost's
own column holds it in the email and on the page.

The same day the user typed the site's own domain on the tile, where every
call with the token would fail. The app asks a typed address once, with no
token, where its admin answers, and keeps that, `ghost.Address`, or
refuses it at the field.

On 26 December 2026 the user saw a gap over the first headline of the
email, and the same Ghost showed two causes. It breaks a style with a quote
in it, which Gmail then drops whole, so the email's styles hold none. And it
leaves 32 pixels over the brief once the newsletter's header is off, with no
setting for it, so the card brings a rule of its own that makes them 20, as
at the sides.

Not known before the first real send: whether a site on trial sends mail.

### A test goes the way the brief does, 26 December 2026

Two tests on 25 and 26 December never arrived where the brief itself had.
Ghost took both and keeps nothing of a test, so nobody could say why. On a
Ghost 6.84.2 run for it, with a stand-in for its mail service, a test was
the same email as the brief's but for its links, which led straight to the
other sites and not through the user's, and it had no record. Five ways were
weighed:

1. Ghost's own test, with the app claiming less. It stays a guess.
2. The app sends the test itself, by a mail server. It is no test of what
   the readers get, and one more key.
3. The email of a post to one subscriber alone. It is the brief's own way,
   and Ghost keeps whether it was delivered or refused, and with which words.
4. A second newsletter with the test's address as its one reader. Its look
   is set by hand a second time and drifts.
5. Ghost's test, looked up at its mail service. Ghost(Pro) gives no way in.

The third was built, `internal/publish/ghost/test.go`:

- The address has to be a subscriber's. One that is not, or that Ghost
  stopped sending to, is said before anything is sent.
- Ghost emails everybody when a post names no one. So the post is scheduled
  a year ahead for the one subscriber, and published only when Ghost's
  answer holds that subscriber. Otherwise it is removed. Both calls name the
  subscriber, so nothing hangs on Ghost keeping it.
- The post is an email alone, never on the site. It stays until the next
  test, so the links of its email work, and the next test removes it.
- Its subject begins with `Test of`, since 30 December 2026. Under `[TEST]`
  Gmail showed the brief as one more email of the test's conversation: it
  leaves words in square brackets out when it groups emails by subject.
  Round ones may do, but plain words need no rule about brackets: briefs
  whose words differ already are conversations of their own.
- `Service` gains `Tested`. The app asks each minute for ten minutes, then
  less often, for over an hour, since Ghost hears of its emails about every
  five minutes. The preview says on its way, delivered, refused or
  nothing heard, and a test refused is in a toast with why.

It was wrong if a test email reaches anyone but the user, if a brief reaches
a reader twice, or if Ghost blocks the site as Kit did. In the last case the
next service is one package again.

### Publish outlasts an outage, 27 December 2026

On 27 December Ghost answered the first call of Publish with 503. The app
said "Ghost answered 503" and nothing else, so the user could not know
whether the brief had gone out. It had not: only its draft was being made.

Ghost answers 503 with a page while it starts or is worked on, before it
looks at a call. What stands before Ghost can answer 502, 503 or 504 too, and
Ghost may have taken the call then. So a 503 never says by itself that
nothing happened, and three ways to try again were weighed:

1. Each call made again where it is made, in `ghost.call`. Making a draft
   again could make a second, and only the publisher knows what to look for.
2. Each step of the publisher with a way of its own to try again. It is a
   second set of rules beside the ones for a second press.
3. The whole of Publish done again, as a second press does it. The step
   written into the brief already says what to ask first.

The third was built, in `Publisher.Send`. An answer that may pass is
`publish.ErrAway`: a 503, and any failure of 500 or more with no word of
Ghost's in it. Publish then waits 2, 4, 8, 16, 30 and 30 seconds, and begins
no try after two minutes, by the wall clock, so a Mac that slept meanwhile
sends nothing as it wakes. The brief takes no act all the while. Ghost's own
scheduler asks a site being worked on every 5 seconds, 30 times. This
follows:

- A send whose answer was lost, and which Ghost says it has, counts as sent
  at once. It was an error before.
- A send with no answer may land after the app looked and saw a draft, since
  Ghost goes on with a call that what stands before it gave up on. So a draft
  found then proves nothing. `Brief.Asked` keeps when the send was asked for,
  and the brief says it is sending until Ghost has it, or has had only a draft
  for two minutes, longer than a call runs.
- Every error says that nobody got an email, or that it is not known yet. In
  the second case the app goes on asking for a day, and a toast says whether
  Ghost took the brief or never got it. Once it did, its threads are posted
  as Publish would have.
- That a draft is gone counts only in Ghost's own words, and when Ghost finds
  that very draft all the same, it is taken. A page that said 404 once,
  after a send that landed late, would have made a second post and a second
  email.
- A draft whose answer was lost is looked for whatever became of it. Only a
  draft was looked for, so one sent by hand in Ghost would have been made
  and sent a second time.

On a Ghost 6.85.1 killed and started again at the making of the draft and at
the send, before and after it took the call, and with a send that arrived 1 to
4 seconds after it was given up on, each brief ended as one post with one
email.
