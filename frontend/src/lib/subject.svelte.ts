// The subject of the brief as it is typed in the preview, kept a moment
// after the last key and logged once the field is left, the way a note is.
//
// The words and their brief are taken at the key. Read as they were kept,
// they were another field's: a pane that is gone leaves an empty one, and
// the next brief may stand in the field by then, issue 570.

import { api } from "./api";
import { preview } from "./preview.svelte";
import { afterRest } from "./rest";
import type { Where } from "./saves.svelte";
import { today } from "./today.svelte";

const whereOf = (brief: string): Where => ({ brief, story: "", field: "subject" });

/** One field of the subject, for as long as its pane stands. */
export class SubjectTyping {
  /** Typed into, or left with its words still on their way, so the field
   *  keeps what it holds. */
  on = $state(false);
  private words: { brief: string; subject: string } | null = null;
  private kept: typeof this.words = null;
  private timer: number | null = null;
  // One for each key, so words left behind end no typing begun since.
  private turn = 0;

  /** The subject of brief that could not be saved, null with none, see
   *  lib/saves.svelte.ts. */
  lost(brief: string): string | null {
    return today.saves.lost(whereOf(brief)) as string | null;
  }

  /** typed takes the field as it reads after a key, with brief shown. */
  typed(brief: string, subject: string) {
    preview.typed();
    this.on = true;
    this.turn++;
    this.words = { brief: this.words?.brief ?? brief, subject: subject.trim() };
    if (this.timer) clearTimeout(this.timer);
    this.timer = afterRest(() => this.save(), 300);
  }

  private save() {
    if (this.timer) clearTimeout(this.timer);
    this.timer = null;
    if (!this.words || this.words === this.kept) return;
    this.kept = this.words;
    const { brief, subject } = this.words;
    void today.saves.keep(whereOf(brief), subject, async () => {
      await api.retitle(brief, subject);
      await preview.load();
    });
  }

  /** left keeps the last words and logs them, once the field is left or
   *  its pane goes. */
  left() {
    if (!this.words) return;
    this.save();
    const { brief } = this.words;
    const n = this.turn;
    this.words = null;
    void today.saves
      .done(whereOf(brief), async () => today.take(await api.editDone(brief, ""), true))
      .finally(() => n === this.turn && (this.on = false));
  }

  /** shows says which brief stands in the field by now. Another one,
   *  opened under the hand, takes the field over at once. The one before
   *  takes no act any more, so nothing is logged on it. */
  shows(brief: string) {
    if (!this.words || brief === this.words.brief) return;
    this.save();
    this.words = null;
    this.on = false;
  }
}
