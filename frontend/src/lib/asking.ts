// One ask at a time for what a screen shows, however often what it shows
// changes. Sources asked for its list again at every source a collection
// read, never waiting for the ask before: 138 of them in one Collect of
// Tim's report of 22 December 2026, piled up until each took 1.4 s,
// issue 455.
//
// An act of the person is answered by an ask that began after it, since
// one under way may have been read before the act. News of a run can wait
// a moment, so it asks no sooner than REST after the last answer, and
// once for all that came meanwhile.

// How long after an answer news of a run asks again: twice a second is
// as fast as rows that fill by themselves are read.
export const REST = 500;

// asking is the asks that ask makes and show draws. failed hears why one
// ended with no answer.
export function asking<T>(ask: () => Promise<T>, show: (answer: T) => void, failed: (why: unknown) => void = () => {}) {
  // The ask under way, and the one that follows it for an act.
  let out: Promise<void> | null = null;
  let after: Promise<void> | null = null;
  let resting: ReturnType<typeof setTimeout> | undefined;
  // News came that no ask has begun since.
  let news = false;
  // An act came since the ask under way began, or was being saved as it
  // did, so its answer is dropped for that of the ask that follows: it
  // would take the act back on screen for a moment.
  let old = false;
  // The acts Go is still saving.
  const saving = new Set<Promise<unknown>>();
  let left = false;

  function begin(): Promise<void> {
    clearTimeout(resting);
    resting = undefined;
    news = false;
    old = saving.size > 0;
    // An ask that failed leaves what is on screen, and is in the log. The
    // screen says so when it has nothing to show yet.
    out = ask()
      .then((answer) => {
        if (!old && !left) show(answer);
      })
      .catch((e) => {
        if (!left) failed(e);
      })
      .finally(() => {
        out = null;
        if (left) return;
        resting = setTimeout(() => {
          resting = undefined;
          if (news && !saving.size) begin();
        }, REST);
      });
    return out;
  }

  // now asks after what was just done. It ends once an answer asked for
  // after it is shown. Any number of them during one ask share the one
  // that follows.
  function now(): Promise<void> {
    if (after) return after;
    if (!out) return begin();
    old = true;
    after = out.then(() => {
      after = null;
      return begin();
    });
    return after;
  }

  return {
    now,
    // act is an act Go is saving, which the screen shows already: from
    // the click on, nothing read before it was saved is drawn. It ends as
    // the act does, once the screen shows what Go made of it, so an undo
    // can wait for the row it brings back.
    act<R>(saved: Promise<R>): Promise<R> {
      old = true;
      saving.add(saved);
      return saved.finally(async () => {
        saving.delete(saved);
        while (saving.size) await Promise.allSettled(saving);
        await now();
      });
    },
    // For news of a run, at once when nothing was asked for a while.
    soon(): void {
      if (out || after || saving.size || resting !== undefined) news = true;
      else begin();
    },
    // The screen is gone: nothing more is drawn, and no news asks.
    leave(): void {
      left = true;
      clearTimeout(resting);
      resting = undefined;
    },
  };
}
