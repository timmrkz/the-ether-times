// The one line every save of what is typed on Today stands in: a card,
// the email, the subject and a note. The saves go one after the other,
// each field is logged after its last, and every act waits for the line
// to its end, so the log has what was typed before the act and Cmd+Z takes
// back the act.
//
// Words that could not be saved are not let go of. They stay here, whole,
// with the save that keeps them, and whoever shows the field shows them,
// see lost. They are tried again at the next key, at the next act and
// before the brief goes anywhere, which waits until all are kept, issue
// 571.

/** Where words were typed: into the wording of a story, on a card or in
 *  the email, into its note, or into the subject of the brief for "". */
export interface Where {
  brief: string;
  story: string;
  field: "wording" | "note" | "subject";
}

/** What a story reads, and the card it was typed on, absent for the one
 *  picked, as the email shows it. */
export interface Wording {
  at?: number;
  headline: string;
  blurb: string;
}

interface Kept {
  where: Where;
  words: unknown;
  // What saves the words, null once they are.
  send: (() => Promise<unknown>) | null;
  // What logs the field, once it was left before its words were saved.
  log: (() => Promise<unknown>) | null;
  failed: boolean;
}

export interface Around {
  /** The words could not be saved, said once until they are. */
  failed(why: unknown): void;
  /** Whether the place takes no words any more: its brief is not the
   *  newest, or went out, or its story is gone. */
  over(where: Where): boolean;
  /** The words of a place that is over were let go of, not saved, which
   *  is said once. */
  dropped(where: Where): void;
  /** Once the window shows what the Go side has after a field was logged. */
  shown(): Promise<unknown>;
}

const keyOf = (p: Where) => `${p.field} ${p.brief} ${p.story}`;

export class Saves {
  private line: Promise<unknown> = Promise.resolve();
  // What is not saved and logged yet, by place, and of it what failed,
  // which alone is drawn: a save that goes through draws nothing.
  private open = new Map<string, Kept>();
  private failed = $state.raw<Record<string, Kept>>({});
  // The places whose last words are still being written down, see comes,
  // each until those are saved.
  private awaited = $state.raw<Record<string, { where: Where; saved: Promise<void> }>>({});

  constructor(private around: Around) {}

  /** The words of a place that could not be saved, null with none. */
  lost(where: Where): unknown {
    return this.failed[keyOf(where)]?.words ?? null;
  }
  /** Every place with words that could not be saved. */
  get places(): Where[] {
    return Object.values(this.failed).map((k) => k.where);
  }

  /** Whether words for a place are still being written down after its field
   *  went, so a field shown there again takes no others until they are
   *  in. */
  coming(where: Where): boolean {
    return keyOf(where) in this.awaited;
  }

  /** keep saves words with send, after every save before it. Words typed
   *  since take the place of those still waiting. It never fails: words
   *  that could not be saved stay, see lost. */
  keep(where: Where, words: unknown, send: () => Promise<unknown>): Promise<void> {
    const k = this.put(where, words, send);
    return this.join(async () => void (await this.save(k)));
  }

  /** comes saves words still being written down as their field goes, once
   *  they are there. They stand in the line only from then on: the speech
   *  model has no time limit, and an act on another story is not theirs to
   *  hold up. What needs them waits for them, see whole. */
  comes(where: Where, words: Promise<string>, send: (words: string) => Promise<unknown>): Promise<void> {
    const key = keyOf(where);
    const saved = words.then((said) => this.keep(where, said, () => send(said)));
    this.awaited = { ...this.awaited, [key]: { where, saved } };
    return saved.finally(() => {
      const { [key]: _, ...rest } = this.awaited;
      this.awaited = rest;
    });
  }

  /** done logs the field once it is left and its words are saved, those
   *  still being written down among them. */
  done(where: Where, log: () => Promise<unknown>): Promise<void> {
    const comes = this.awaited[keyOf(where)];
    if (comes) return comes.saved.then(() => this.done(where, log));
    return this.join(async () => {
      const k = this.open.get(keyOf(where));
      if (!k) return void (await log().catch((e) => this.around.over(where) || this.around.failed(e)));
      k.log = log;
      if (await this.save(k)) await this.logged(k);
    });
  }

  /** settled waits for every save, tries those that failed again, and
   *  says whether all words are kept, or all of story's. */
  settled(story?: string): Promise<boolean> {
    return this.join(async () => {
      for (const k of [...this.open.values()].filter((k) => k.failed)) if (await this.save(k)) await this.logged(k);
      return !this.places.some((p) => story === undefined || p.story === story);
    });
  }

  /** whole is settled for what takes the words themselves, Write, Research
   *  and Publish: it waits for words still being written down too, all of
   *  them or story's. */
  async whole(story?: string): Promise<boolean> {
    await Promise.all(Object.values(this.awaited).filter((a) => story === undefined || a.where.story === story).map((a) => a.saved));
    return this.settled(story);
  }

  private put(where: Where, words: unknown, send: () => Promise<unknown>): Kept {
    const key = keyOf(where);
    const k = this.open.get(key) ?? { where, words, send, log: null, failed: false };
    Object.assign(k, { words, send, log: null });
    this.open.set(key, k);
    if (k.failed) this.draw();
    return k;
  }

  private join<T>(work: () => Promise<T>): Promise<T> {
    const done = this.line.then(work);
    this.line = done.catch(() => {});
    return done;
  }

  // save saves the words of k as they are by now, and says whether they
  // are kept.
  private async save(k: Kept): Promise<boolean> {
    const send = k.send;
    if (!send) return true;
    try {
      await send();
      if (k.send !== send) return false;
      k.send = null;
      // Its field is still typed into, and holds the words itself.
      if (k.failed && !k.log) this.mark(k, false);
      return true;
    } catch (e) {
      if (this.around.over(k.where)) this.drop(k);
      else {
        if (!k.failed) this.around.failed(e);
        this.mark(k, true);
      }
      return false;
    }
  }

  private async logged(k: Kept) {
    const log = k.log;
    if (!log) return;
    k.log = null;
    await log().catch((e) => this.around.over(k.where) || this.around.failed(e));
    // The words stay drawn until what the Go side has is on screen, so
    // the old ones never show between.
    if (k.failed) await this.around.shown().catch(() => {});
    if (k.send) return;
    this.open.delete(keyOf(k.where));
    if (k.failed) this.mark(k, false);
  }

  private drop(k: Kept) {
    this.open.delete(keyOf(k.where));
    if (k.failed) this.mark(k, false);
    this.around.dropped(k.where);
  }

  private mark(k: Kept, failed: boolean) {
    k.failed = failed;
    this.draw();
  }
  private draw() {
    this.failed = Object.fromEntries([...this.open].filter(([, k]) => k.failed).map(([key, k]) => [key, { ...k }]));
  }
}
