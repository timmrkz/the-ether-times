// The work behind a button, from the press to what the button says once it
// is over, one sequence for every button in the app:
//
//   at rest    the button shows what its state says
//   working    the work runs, and the rule along its foot with it
//   finishing  the work is over, and the button keeps what it showed last
//              while its rule fills to the end, its strokes run off and
//              its line fades, see end in components/Rule.svelte
//   at rest    the button shows what its state says now
//
// The last step of a piece of work fills the rule and ends the work at
// once. Each button took its own state for what it shows, so it went to its
// last word in that very step with its rule cut short, Publish at four
// fifths, found by Tim on 30 December 2026. "There is a very simple sequence
// of events", he said the day after, so it is here once and no button has an
// end of its own.
import { untrack } from "svelte";

// Work is how the work behind a button stands now, and what the button
// shows of it.
export type Work<Face> = {
  busy: boolean;
  // How far it came, from 0 to 1, and -1 or none while nobody can say, see
  // Rule.svelte.
  fraction?: number;
  // The work that ended did not get to its end: it was stopped or it failed.
  // Its rule fills no further, and ends the same way from where it stands.
  cut?: boolean;
  // What the work is on, where the same button may turn to something else
  // meanwhile, as Publish to another brief. That one has nothing to finish.
  of?: string;
  // What the button shows that the work changes: its words, what a press
  // does, which button it is.
  face: Face;
};

// kept is the work a button still has to finish once its state says now: the
// work as it last ran, until its rule has ended or the button turned to
// something else. With no rule on the page, up, nothing would ever say that
// it ended, so work that is over then is over at once.
export function kept<Face>(last: Work<Face> | null, now: Work<Face>, up = true): Work<Face> | null {
  if (now.busy) return now;
  return up && last?.of === now.of ? last : null;
}

// Shown is what the button shows of the work: finishing while the work is
// over and its rule is not, and what its rule is handed. Work whose share
// nobody could say has no end to fill to, so its strokes run off alone.
export type Shown<Face> = { finishing: boolean; face: Face; on: boolean; fraction: number };

export function shown<Face>(last: Work<Face> | null, now: Work<Face>): Shown<Face> {
  const left = now.busy ? null : kept(last, now);
  if (!left) return { finishing: false, face: now.face, on: now.busy, fraction: now.fraction ?? -1 };
  return { finishing: true, face: left.face, on: false, fraction: !now.cut && (left.fraction ?? -1) >= 0 ? 1 : -1 };
}

export class ButtonWork<Face> {
  readonly #read: () => Work<Face>;
  readonly #now = $derived.by(() => this.#read());
  #last = $state.raw<Work<Face> | null>(null);
  readonly #shown = $derived(shown(this.#last, this.#now));
  // Whether it runs, for a rule that goes with its button, when nothing
  // worked out from state is to be read any more, see INTERFACE.md.
  #busy = false;
  // How many of its rules are on the page: none while the button is not
  // there, as where a card has nothing to download.
  #rules = 0;
  #ended = () => {
    if (!this.#busy) this.#last = null;
  };
  #onpage = (there: boolean) => {
    this.#rules += there ? 1 : -1;
    if (this.#rules === 0) this.#ended();
  };

  readonly finishing = $derived(this.#shown.finishing);
  readonly face = $derived(this.#shown.face);
  // rule is what the button hands its rule, Rule.svelte.
  readonly rule = $derived({
    on: this.#shown.on,
    fraction: this.#shown.fraction,
    onended: this.#ended,
    onpage: this.#onpage,
  });

  // Made while the component with the button is set up, which is where its
  // effect belongs, so a button out of sight has nothing to finish.
  constructor(read: () => Work<Face>) {
    this.#read = read;
    $effect.pre(() => {
      const now = this.#now;
      this.#busy = now.busy;
      untrack(() => (this.#last = kept(this.#last, now, this.#rules > 0)));
    });
  }
}
