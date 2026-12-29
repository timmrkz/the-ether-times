// The cards of Memory as its page shows them, see lib/guiding.ts. The next card
// is there the moment one was answered: the page holds a few dozen, and what was
// said is kept behind it, one press after the other, so an Undo never overtakes
// the press it takes back.

import { api, errorText, type MemoryCard, type MemoryDeck, type MemoryKind, type MemoryLearnt } from "./api";
import { BAD, cardKey, dealt, GUIDED, pressOf, PROGRESS, stepped, tabWithCards, type Grade, type Tab } from "./guiding";
import { toasts } from "./toast.svelte";

// Once this few cards are left more are asked for.
const FEW = 10;

interface Answered {
  card: MemoryCard;
  grade: Grade | typeof BAD;
}

class Guiding {
  tab = $state<Tab>("answers");
  problem = $state("");
  // The one of the five chosen for the card shown, the middle to begin with.
  grade = $state<Grade>(0);
  #cards = $state.raw<Partial<Record<MemoryKind, MemoryCard[]>>>({});
  #waiting = $state.raw<Partial<Record<MemoryKind, number>>>({});
  // What was answered since the app opened, by tab, the last one last, for Undo.
  #answered = $state.raw<Partial<Record<MemoryKind, Answered[]>>>({});
  #kept: Promise<unknown> = Promise.resolve();
  #asked = 0;
  // What came of the presses, for the tab Progress.
  learnt = $state.raw<MemoryLearnt[]>();

  kind = $derived(this.tab === PROGRESS ? undefined : this.tab);
  cards = $derived(this.kind && this.#cards[this.kind]);
  card = $derived(this.cards?.[0]);
  last = $derived(this.kind && this.#answered[this.kind]?.at(-1));

  waiting(kind: MemoryKind): number | undefined {
    return this.#waiting[kind];
  }

  // open is the page coming on the screen: the cards in the order that teaches
  // most by now, not the ones left from before, and a tab with something to do,
  // unless one was picked meanwhile.
  open(): Promise<void> {
    this.#cards = {};
    this.grade = 0;
    const from = this.tab;
    return this.load().then(() => {
      if (this.tab === from && !this.problem) this.tab = tabWithCards(from, this.#waiting);
    });
  }

  show(tab: Tab) {
    if (tab === this.tab) return;
    this.tab = tab;
    this.grade = 0;
    void this.load();
  }

  // load asks for the cards of every tab, once every press made is kept, or for
  // what came of the presses.
  load = (): Promise<void> => {
    const progress = this.tab === PROGRESS;
    const ticket = ++this.#asked;
    return this.#kept
      .then(() => Promise.all([api.memory(), progress ? api.memoryLearnt() : undefined]))
      .then(([deck, learnt]) => {
        if (ticket !== this.#asked) return;
        this.#deal(deck);
        if (learnt) this.learnt = learnt;
        this.problem = "";
      })
      .catch((e) => {
        if (ticket === this.#asked) this.problem = errorText(e);
      });
  };

  #deal(d: MemoryDeck) {
    const cards: Partial<Record<MemoryKind, MemoryCard[]>> = {};
    const waiting: Partial<Record<MemoryKind, number>> = {};
    for (const { kind } of GUIDED) {
      const answered = new Set((this.#answered[kind] ?? []).map((a) => cardKey(a.card)));
      const more = d.cards[kind] ?? [];
      cards[kind] = dealt(kind === this.kind ? this.card : undefined, more, answered);
      // One answered since the cards were asked for waits no more.
      waiting[kind] = (d.waiting[kind] ?? 0) - more.filter((c) => answered.has(cardKey(c))).length;
    }
    this.#cards = cards;
    this.#waiting = waiting;
  }

  move(by: -1 | 1) {
    this.grade = stepped(this.grade, by);
  }

  // take answers the card shown with grade and brings the next.
  take(grade: Grade | typeof BAD = this.grade) {
    const card = this.card;
    const kind = this.kind;
    if (!card || !kind || (grade === BAD && kind !== "answers")) return;
    this.#put(kind, this.cards!.slice(1), -1);
    this.#answered = { ...this.#answered, [kind]: [...(this.#answered[kind] ?? []), { card, grade }] };
    this.grade = 0;
    this.#keep(
      () => api.pressMemory(card.brief, pressOf(card, grade)),
      () => this.#back(kind, card),
    );
    if (this.cards!.length < FEW && this.cards!.length < (this.#waiting[kind] ?? 0)) void this.load();
  }

  // undo brings the last card of the tab back, on what was said of it.
  undo() {
    const last = this.last;
    if (!last) return;
    this.#back(last.card.kind, last.card);
    this.grade = last.grade === BAD ? 0 : last.grade;
    this.#keep(
      () => api.unpressMemory(last.card.brief, { ...pressOf(last.card, last.grade), grade: 0 }),
      () => {},
    );
  }

  // read opens the page of the card shown in the browser.
  read() {
    const card = this.card;
    if (card) api.openMemory(card.brief, pressOf(card, 0)).catch(failed);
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

function failed(e: unknown) {
  toasts.say("memory", errorText(e), { report: true });
}

export const guiding = new Guiding();
