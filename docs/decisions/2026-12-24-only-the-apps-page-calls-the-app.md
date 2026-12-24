# Only the app's own page calls the app

24 December 2026, for the calls the Go side answers.

## The problem

The user asked for a scan of the front end, which found that a web link
dropped on the window opened in place of the app. A page that stands in
the window is then a stranger inside. Wails 3.1.0 asks
nothing of a call on a desktop, so the Go side answered whoever asked.
Every binding is reached that way, those that save a key and send a brief
among them.

Read off a real Wails window on Linux, WebKitGTK, with a page of another
origin in it: three kinds of request reached the Go side. The same page
could read no answer.

## Five simulations

### 1. Let no other page in

Principle: a guest who is not let in needs no watching. The window takes
every drop that would open a link, in the app's page and in the email's
frame. A web view can also refuse to leave its page, but Wails has no hook
for that, so it would take code of our own under Wails, on the Mac alone.
It closes the one way in that is known, and no other.

### 2. The header Wails sends

Principle: use what is there. Every call of Wails' runtime carries a header
of its own, and a page of another origin should have to ask before it sends
one. It was built first. WebKitGTK does not ask on the app's own scheme, so
the page set the header and got through. 1 file.

### 3. Where the request says it comes from

Principle: ask the browser. `Origin` and `Referer` name the page. The app's
own calls carry no `Origin`, and neither did two of the three strange ones,
so the rule would rest on `Referer`, which a page can leave out, and on how
each engine fills both in. The Mac's cannot be tried in CI. 1 file.

### 4. A pass in the app's page

Principle: who may call is who knows. A word of chance made at each start is
written into the page as it is served, and every call shows it. It rests on
one rule every engine keeps, that a page cannot read another origin's. 2
files, and one name on both sides.

### 5. Calls over the native bridge

Principle: another road. Wails can hand messages over with the origin of the
page that sent them. Every call, its answer and its error would need a
transport of our own, and what Wails sends by itself still comes the old
way. About 6 files, and a part of Wails to follow at each upgrade.

## What converges

Every one but the first checks in one place, before Wails, in the
middleware. The first is needed beside any of them, since a page that is
not there also covers nothing the user was doing.

## The decision

Candidates 1 and 4:

1. `frontend/src/lib/drop.ts`, and the same rule in `lib/emailframe.ts`:
   only a field takes what is dropped.
2. `frontend/src/lib/pass.ts`, taken before anything else in `main.ts`:
   every call shows the pass of the page.
3. `cmd/ethertimes-app/ourcalls.go`: the pass is made, written into
   `index.html` alone, and asked for. No script holds it, since any page
   may run a script of another.

## What follows

A call without the pass is refused with 403 and a line in the app's log,
which names no more than its method. Should the page ever be served without
its pass, no call is answered and the app shows nothing of its own.
`TestTheWindowIsGivenThePass` holds both halves together as `main` hands
them to Wails, and `TestTheInterfaceShowsThePass` the names both sides
use.
