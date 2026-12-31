// The cards of Memory as its page shows them, see lib/guiding.ts. The next card
// is there the moment one was answered: the page holds a few dozen, and what was
// said is kept behind it, one press after the other, so an Undo never overtakes
// the press it takes back.

import { api, errorText, type MemoryCard, type MemoryDeck, type MemoryKind, type Letters } from "./api";
import { BAD, cardKey, dealt, GUIDED, pressOf, stepped, tabWithCards, type Grade } from "./guiding";
import { toasts } from "./toast.svelte";

// Once this few cards are left more are asked for.
const FEW = 10;

interface Answered {
  card: MemoryCard;
  grade: Grade | typeof BAD;
  marked?: Letters;
}

class Guiding {
  tab = $state<MemoryKind>("answers");
  problem = $state("");
  // The one of the five chosen for the card shown, the middle to begin with.
  grade = $state<Grade>(0);
  // The words of the card shown the user marked as the answer, over the app's own.
  marked = $state.raw<Letters | undefined>();
  // before is what was chosen before any words were marked, see unmark.
  #before: Grade = 0;
  #cards = $state.raw<Partial<Record<MemoryKind, MemoryCard[]>>>({});
  #waiting = $state.raw<Partial<Record<MemoryKind, number>>>({});
  // What was answered since the app opened, by tab, the last one last, for Undo.
  #answered = $state.raw<Partial<Record<MemoryKind, Answered[]>>>({});
  #kept: Promise<unknown> = Promise.resolve();
  #asked = 0;
  #marking: Promise<void> | undefined;

  cards = $derived(this.#cards[this.tab]);
  card = $derived(this.cards?.[0]);
  last = $derived(this.#answered[this.tab]?.at(-1));

  waiting(kind: MemoryKind): number | undefined {
    return this.#waiting[kind];
  }

  // open is the page coming on the screen: the cards in the order that teaches
  // most by now, not the ones left from before, and a tab with something to do,
  // unless one was picked meanwhile.
  open(): Promise<void> {
    this.#cards = {};
    this.#fresh();
    const from = this.tab;
    return this.load().then(() => {
      if (this.tab === from && !this.problem) this.tab = tabWithCards(from, this.#waiting);
    });
  }

  show(tab: MemoryKind) {
    if (tab === this.tab) return;
    this.tab = tab;
    this.#fresh();
    void this.load();
  }

  // load asks for the cards of every tab, once every press made is kept.
  load = (): Promise<void> => {
    const ticket = ++this.#asked;
    return this.#kept
      .then(() => api.memory())
      .then((deck) => {
        if (ticket !== this.#asked) return;
        this.#deal(deck);
        this.problem = "";
        void this.#mark();
      })
      .catch((e) => {
        if (ticket === this.#asked) this.problem = errorText(e);
      });
  };

  // The answers nobody marked yet, those of before the app had its reading model. The
  // cards are there before them, and one is left alone once the user marked words in it.
  // One look at a time: a page opened again meanwhile waits for the one that runs.
  #mark(): Promise<void> {
    if (this.#marking) return this.#marking;
    this.#marking = this.#markOnce().finally(() => (this.#marking = undefined));
    return this.#marking;
  }

  #markOnce(): Promise<void> {
    return api
      .memoryMarks()
      .then((marks) => {
        if (!marks.length) return;
        const at = new Map(marks.map((m) => [`${m.about} ${m.of}`, m.answer]));
        const cards = this.#cards.answers?.map((c) => {
          const answer = at.get(`${c.about} ${c.of}`);
          return answer ? { ...c, other: { ...c.other, answer } } : c;
        });
        this.#cards = { ...this.#cards, answers: cards };
      })
      .catch(failed);
  }

  #deal(d: MemoryDeck) {
    const cards: Partial<Record<MemoryKind, MemoryCard[]>> = {};
    const waiting: Partial<Record<MemoryKind, number>> = {};
    for (const { kind } of GUIDED) {
      const answered = new Set((this.#answered[kind] ?? []).map((a) => cardKey(a.card)));
      const more = d.cards[kind] ?? [];
      cards[kind] = dealt(kind === this.tab ? this.card : undefined, more, answered);
      // One answered since the cards were asked for waits no more.
      waiting[kind] = (d.waiting[kind] ?? 0) - more.filter((c) => answered.has(cardKey(c))).length;
    }
    this.#cards = cards;
    this.#waiting = waiting;
  }

  move(by: -1 | 1) {
    this.grade = stepped(this.grade, by);
  }

  // mark takes the words the user marked as the answer. That they are one says the
  // sentence is right, so Right is chosen, and Return or another button says it.
  mark(words: Letters) {
    if (!this.marked) this.#before = this.grade;
    this.marked = words;
    if (this.grade <= 0) this.grade = 2;
  }

  // unmark brings the app's own mark back, and what was chosen before.
  unmark() {
    if (!this.marked) return;
    this.marked = undefined;
    this.grade = this.#before;
  }

  #fresh() {
    this.grade = 0;
    this.marked = undefined;
  }

  // take answers the card shown with grade and brings the next.
  take(grade: Grade | typeof BAD = this.grade) {
    const { card, marked } = this;
    const kind = this.tab;
    if (!card || (grade === BAD && kind !== "answers")) return;
    this.#put(kind, this.cards!.slice(1), -1);
    this.#answered = { ...this.#answered, [kind]: [...(this.#answered[kind] ?? []), { card, grade, marked }] };
    this.#fresh();
    this.#keep(
      () => api.pressMemory(card.brief, pressOf(card, grade, marked)),
      () => this.#back(kind, card),
    );
    if (this.cards!.length < FEW && this.cards!.length < (this.#waiting[kind] ?? 0)) void this.load();
  }

  // undo takes the words marked by hand off again, and with none brings the last card
  // of the tab back, on what was said of it.
  undo() {
    if (this.marked) return this.unmark();
    const last = this.last;
    if (!last) return;
    this.#back(last.card.kind, last.card);
    this.grade = last.grade === BAD ? 0 : last.grade;
    this.marked = last.marked;
    this.#before = 0;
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
