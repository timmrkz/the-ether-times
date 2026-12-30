// The story typed into where it stands in the email of the preview, as
// the user asked on 22 December 2026, see lib/emailframe.ts. What is
// typed is kept a moment after the last key and logged once the story is
// left, as on its card, see Drafts.svelte. Its row and the reading time
// follow every key, see today.typing, and the brief's checks, which
// Publish waits for, follow every time it is kept.

import { api, type EmailWords } from "./api";
import { live, seconds } from "./brief";
import { preview } from "./preview.svelte";
import { afterRest } from "./rest";
import type { Where, Wording } from "./saves.svelte";
import { oneLine } from "./today";
import { today } from "./today.svelte";

const whereOf = (brief: string, story: string): Where => ({ brief, story, field: "wording" });

class MailTyping {
  // The story the keyboard is in, "" for none, and the brief it is of.
  story = $state("");
  private brief = "";
  // How many stories left are still on their way into their drafts.
  private keeping = $state(0);
  // What the email read there as its draft was last kept, which says what
  // was typed since, see brief.Typed on the Go side, and the draft it
  // showed, which stays the one typed over when others land meanwhile. One
  // for each time a story is gone into.
  private kept: { draft: number; words: EmailWords } | null = null;
  // The words as last typed, not kept yet, and whether any were typed
  // since the story was gone into.
  private words: EmailWords | null = null;
  private changed = false;
  private timer: number | null = null;
  private saved: Promise<unknown> = Promise.resolve();

  // holds says the email shown stays as the hand has it: a new one would
  // take the caret away, and the one from before what was typed is kept
  // would bring the old words back for a moment.
  get holds(): boolean {
    return !!this.story || this.keeping > 0;
  }

  // into says the keyboard went into a story of brief, which shows a draft
  // and reads words, or into none for "".
  into(brief: string, story: string, draft = -1, words?: EmailWords) {
    if (story === this.story && (!story || brief === this.brief)) return;
    this.left();
    this.brief = brief;
    this.story = story;
    this.kept = words ? { draft, words } : null;
    if (story) today.stand(story);
  }

  // typed keeps what the story reads now, once the hand rests.
  typed(story: string, words: EmailWords) {
    if (!story || story !== this.story) return;
    preview.typed();
    if (!this.changed) {
      // The marks of a polish go once the card is changed.
      const cards = today.story?.id === story ? today.story.cards : [];
      today.seen(story, cards.find((c) => c.at === live(cards, null)));
    }
    this.changed = true;
    this.words = words;
    today.typing(story, { headline: oneLine(words.headline), seconds: seconds(words.headline, words.blurb) });
    if (this.timer) clearTimeout(this.timer);
    this.timer = afterRest(() => {
      this.save();
      // The email shown stays as the hand has it, see holds.
      void this.saved.then(() => (this.story === story ? preview.load() : null));
    }, 300);
  }

  private save() {
    if (this.timer) clearTimeout(this.timer);
    this.timer = null;
    const { brief, story, words, kept } = this;
    if (!words || !kept) return;
    this.words = null;
    // Every act waits for it, see lib/saves.svelte.ts.
    this.saved = today.saves.keep(whereOf(brief, story), words satisfies Wording, async () => {
      await api.editEmail(brief, story, kept.draft, kept.words, words);
      kept.words = words;
    });
  }

  // left lets go of the story: the last words are kept, logged as one
  // act, and the email is read with them in it before it is shown.
  left() {
    const { brief, story } = this;
    this.save();
    this.story = "";
    if (!this.changed) return;
    this.changed = false;
    this.keeping++;
    void today.saves
      .done(whereOf(brief, story), () => today.logged(story, () => api.editDone(brief, story)).finally(() => preview.load()))
      .finally(() => this.keeping--);
  }
}

export const mailTyping = new MailTyping();
