# A bookmark on X is a pick

Added on 22 December 2026, as the user asked: an account with two posts
bookmarked is suggested on Sources, so the cursor keeps the posts of each
author too, see `collect.Kind.Picks`.

Added on 29 December 2026, after the user bookmarked a reply whose story said
nothing of what it was about: the post a bookmarked reply answers is read
with it, `Bookmarks.answered`, for half a cent, and a cent more for an author
the app does not know. X names the post in the bookmark itself. It is an item
of its own, marked `Answered`, so it leads the story and research starts from
it, and it is no pick: it counts for no author and takes no story into a
brief. X's free endpoint for showing a post in a page was the other way. It
was left, since it gives neither a post's links nor the post that one
answers. Where X could not be asked, the next Collect of the day asks once
more, `kept.Owed`, and the post joins the story of its reply. Of the 22 posts bookmarked from 23 to 29 December one was a reply.

22 December 2026, for the user's ask to get posts from their phone into
the next brief.

## The problem

The user, 22 December 2026, 00:54 Berlin, scrolling X on a phone at
night: "I just want to pick those items from the timeline and somehow
get it into the app ... with as little effort as possible". Until now
they made screenshots and were told to type each story in by hand. A
like is no such pick: "I'm liking all sorts of stuff in order to shape
my Twitter feed", and nor is a repost. A bookmark is two taps in X's
own app, seen by nobody else, and they read X as @TheEtherTimes, the
account the app is signed in to already.

What X gives, from its API reference and price list on 22 December 2026:

- `GET /2/users/{id}/bookmarks` lists them to the account's own
  sign-in with the scope `bookmark.read`, 1 to 100 a call. It does not
  say when a post was bookmarked, and the reference does not name the
  order. That the newest comes first is from X's post as the call came
  out, "up to 800 of your most recent", and is not checked.
- A bookmark costs $0.001 when the account owns the developer app, and
  $0.005, a post read, when it does not. The author sent with a post may
  cost $0.010. X charges each once a day.
- The folders of X Premium give only numbers, and a list on X holds
  accounts, not posts.

## Five designs

1. **Who may know about whom: a source like any other.** The bookmarks
   are one more kind in the table of kinds. The collection, its health,
   its budget and Sources are there. The reader needs a sign-in, which
   the app hands in, and nothing else in the app knows of X.
2. **What changes together: a part of the review.** After a Collect the
   review asks X and takes the stories in. One call, but the review
   would reach the network and a budget, and a post no source gave would
   have to be written as an item by a second writer.
3. **Where state lives: a list of picks beside the brief.** The
   collection writes the numbers of the posts into a list, and the
   review crosses them out. The list is a second home for what an item
   could say of itself, and has to be carried to the next brief.
4. **What runs together: asked when the post is bookmarked.** The app
   asks X every few minutes. Nothing in the app runs on a timer, as the
   user asked, and the Mac is asleep at night.
5. **What a test has to build: a mark on the item.** The reader is a
   function of X's answer and a cursor, and the review a function of a
   brief with marked items. Neither test knows of the other.

## What converges

The bookmarks are a source (1), read at a Collect (1, 4), and each is an
item that says itself that it was bookmarked (5, over 3's list). The
review is the one that moves a story (2), from the mark alone.

## The decision

```
cmd/ethertimes-app   the one sign-in to X, xOwner
        |  x.Owner, a user and a token
internal/collect     the kind bookmarks, the mark kept on an item it has
        |                     |
internal/sources/x   Bookmarks, what is new since the cursor
        |
internal/store       Item.Bookmarked
        ^
internal/review      TakeBookmarked takes its story in and clears the mark
```

- **What is new.** The cursor keeps the numbers of the newest 100
  bookmarks read. A read looks at the newest alone. Only when it is new
  does it ask for one more, from the newest again, until it reaches one
  it knows, or has four new ones and stops there. So it pays for what is
  new and one post beside, and never for a fifth. The user, 22
  December 2026, 11:57 Berlin, on the ten it read before: "it will never
  be 10", and "for days it could just spend money on no new content".
  X has no way to ask whether anything is new that is free, and charges
  a post once a day, so a day with nothing new costs half a cent.
- **Four at most.** The user, 22 December 2026, 12:21 Berlin: "let's
  just stop at 4". Of five bookmarked between two Collects the oldest is
  never read.
- **An old bookmark put on again** hides none under it: the read goes on
  until the newest known or two known in their old order. It is no new
  pick itself. Put on again right over a new one, the newest known hides
  that one until the next bookmark.
- **The first read** takes the four newest, however old. So does a later
  read that meets no post it knows, which four new ones are, and so is a
  list with every known one taken off.
- **Who wrote it.** The app knows the accounts among its sources by the
  user ID their first read gave, and keeps the 5,000 it looked up. Only an
  author it does not know is asked for, once, for a cent. One X does not
  give leaves the post without a name.
- **Folders do not count.** The user keeps the picks in a folder called
  Brief. Telling which bookmarks are in it means reading up to 20 of its
  posts, at a price X does not list, in an order it does not say, and
  people report it stopping at 20 with more in it. So every bookmark of
  the account is a pick, in a folder or not.
- **A post the app has.** The mark goes onto the item in the open brief.
  One an earlier brief left out comes into this one. One whose story was
  in an earlier brief does not come twice.
- **Once.** The story goes into the brief under those done, whatever the
  judge made of it, one line of the log, `bookmark`, which Z takes back. The mark
  goes in the same write, so a story the user takes out stays out. Where
  two briefs have the item, only the newer one's mark counts. It is
  researched and drafted like any story taken in.
- **Before the judge.** The story goes in as soon as the posts are
  grouped, `stories.Editor.Grouped`, not once the judge is done. The user, 22
  December 2026: "after collection, it should already be clear". It
  needs grouping, since a post alone is no story yet, and no judgement.
  In that day's log grouping ended 1 s after the reading and judging
  another 104 s later. The research on it still waits for the model
  until the judge is done. The judge's own picks go in under every
  bookmarked story the user has done nothing with yet.
- **It is the main source.** The headline links to the post bookmarked,
  before an article about it, until the user chooses another by hand,
  `brief.Main`, as they asked on 31 December 2026. A brief that went out
  with the article first stays as it went.
- **The user's own picks are not held back.** `Kind.Picked` takes the
  kind out of the cut-off and out of the day's share of the month. The
  month itself holds, and one read asks for four at most.
- **The sign-in** asks for `bookmark.read` too. One from before posts on
  as it did, and Settings asks for Connect once more, with no Client ID
  to paste.
- **Bookmarks that were not read are said on Today**, in a toast while
  Collect runs, with what to press. The row on Sources and the line in
  Settings said it already, and the user, 22 December 2026, saw only a
  brief with no bookmark in it. X never connected says nothing there.

## What follows

- By the highest prices the kind costs half a cent on a day with
  nothing new, and at most two cents for posts on any Collect, and a
  cent for each author never seen before.
- The sign-in kept on the Mac reads the account's bookmarks as well as
  posting as it. It cannot change them. The cursor names the newest 100,
  so a report leaves it out.
- X's token lasts two hours, so nearly every Collect now refreshes the
  sign-in, which only publishing did before. X takes a refresh token
  once, so Stop does not cut a refresh off.
- Pausing or removing the source on Sources turns it off.
- That X's list of all bookmarks holds those in folders too is from
  other people's reports, not from X's reference.
- It is wrong if X stops listing the newest bookmark first: posts then
  come late or not at all, and a read costs up to two cents.
