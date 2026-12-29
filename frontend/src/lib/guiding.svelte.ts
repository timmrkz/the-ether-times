// The cards of Memory as its page shows them, see lib/guiding.ts. The next card
// is there the moment one was answered: the page holds a few dozen, and what was
// said is kept behind it, one press after the other, so an Undo never overtakes
// the press it takes back.

import { api, errorText, type MemoryCard, type MemoryDeck, type MemoryKind } from "./api";
import { cardKey, dealt, stepped, type Grade } from "./guiding";
import { toasts } from "./toast.svelte";

// Once this few cards are left more are asked for.
const FEW = 10;

interface Answered {
  card: MemoryCard;
  grade: Grade;
}

class Guiding {
  kind = $state<MemoryKind>("answers");
  problem = $state("");
  // The one of the five chosen for the card shown, the middle to begin with.
  grade = $state<Grade>(0);
  #cards = $state.raw<Partial<Record<MemoryKind, MemoryCard[]>>>({});
  #waiting = $state.raw<Partial<Record<MemoryKind, number>>>({});
  // What was answered since the app opened, by tab, the last one last, for Undo.
  #answered = $state.raw<Partial<Record<MemoryKind, Answered[]>>>({});
  #kept: Promise<unknown> = Promise.resolve();
  #asked = 0;

  cards = $derived(this.#cards[this.kind]);
  card = $derived(this.cards?.[0]);
  last = $derived(this.#answered[this.kind]?.at(-1));

  waiting(kind: MemoryKind): number | undefined {
    return this.#waiting[kind];
  }

  show(kind: MemoryKind) {
    if (kind === this.kind) return;
    this.kind = kind;
    this.grade = 0;
    void this.load();
  }

  // load asks for the cards of the tab, once every press made is kept.
  load = (): Promise<void> => {
    const kind = this.kind;
    const ticket = ++this.#asked;
    return this.#kept
      .then(() => api.memory(kind))
      .then((d: MemoryDeck) => {
        if (ticket !== this.#asked) return;
        const answered = new Set((this.#answered[kind] ?? []).map((a) => cardKey(a.card)));
        this.#cards = { ...this.#cards, [kind]: dealt(this.#cards[kind] ?? [], d.cards, answered) };
        this.#waiting = d.waiting;
        this.problem = "";
      })
      .catch((e) => {
        if (ticket === this.#asked) this.problem = errorText(e);
      });
  };

  move(by: -1 | 1) {
    this.grade = stepped(this.grade, by);
  }

  // take answers the card shown with grade and brings the next.
  take(grade: Grade = this.grade) {
    const card = this.card;
    const kind = this.kind;
    if (!card) return;
    this.#put(kind, this.cards!.slice(1), -1);
    this.#answered = { ...this.#answered, [kind]: [...(this.#answered[kind] ?? []), { card, grade }] };
    this.grade = 0;
    this.#keep(
      () => api.pressMemory(card.brief, { ...of(card), grade }),
      () => this.#back(kind, card),
    );
    if (this.cards!.length < FEW && this.cards!.length < (this.#waiting[kind] ?? 0)) void this.load();
  }

  // undo brings the last card of the tab back, on what was said of it.
  undo() {
    const last = this.last;
    if (!last) return;
    this.#back(this.kind, last.card);
    this.grade = last.grade;
    this.#keep(
      () => api.unpressMemory(last.card.brief, { ...of(last.card), grade: 0 }),
      () => {},
    );
  }

  // open opens the page of the card shown in the browser.
  open() {
    const card = this.card;
    if (card) api.openMemory(card.brief, { ...of(card), grade: 0 }).catch(failed);
  }

  #back(kind: MemoryKind, card: MemoryCard) {
    this.#answered = { ...this.#answered, [kind]: (this.#answered[kind] ?? []).filter((a) => cardKey(a.card) !== cardKey(card)) };
    this.#put(kind, [card, ...(this.#cards[kind] ?? [])], 1);
  }

  #put(kind: MemoryKind, cards: MemoryCard[], more: number) {
    this.#cards = { ...this.#cards, [kind]: cards };
    this.#waiting = { ...this.#waiting, [kind]: Math.max(0, (this.#waiting[kind] ?? 0) + more) };
  }

  #keep(press: () => Promise<void>, refused: () => void) {
    this.#kept = this.#kept.then(press).catch((e) => {
      refused();
      failed(e);
    });
  }
}

const of = (c: MemoryCard) => ({ kind: c.kind, about: c.about, of: c.of });

function failed(e: unknown) {
  toasts.say("memory", errorText(e), { report: true });
}

export const guiding = new Guiding();
