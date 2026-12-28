// What the app learns in the Laboratory, as every part of the window shows it:
// one state, told by the Go side on the memory event, see remembering.go there.

import { api, errorText, onMemory, type Memory, type MemoryTask } from "./api";
import { toasts } from "./toast.svelte";

class MemoryState {
  now = $state.raw<Memory | null>(null);
  // Those answered here, gone from the page at once.
  private going = $state.raw<string[]>([]);

  constructor() {
    if (typeof window === "undefined") return;
    onMemory((m) => (this.now = m));
    api
      .memory()
      .then((m) => this.now ?? (this.now = m))
      .catch(() => {});
  }

  // next is the one to answer now.
  next(task: MemoryTask) {
    return this.now?.ready[task].find((a) => !this.going.includes(a.key));
  }

  // prepare has the app answer the next ones, as their page is opened. How it
  // goes comes by the event alone, since a call's own answer may come after it
  // and be older.
  prepare = async () => {
    try {
      await api.growMemory();
    } catch (e) {
      failed(e);
    }
  };

  // say keeps what the user says of one, 0 for nothing any more, one after the
  // other, so an Undo pressed at once never comes before its answer.
  say(key: string, said: number) {
    const before = this.saying;
    return (this.saying = this.said(before, key, said));
  }
  private saying: Promise<unknown> = Promise.resolve();

  private async said(before: Promise<unknown>, key: string, said: number) {
    const others = this.going.filter((k) => k !== key);
    this.going = said ? [...others, key] : others;
    try {
      await before;
      await api.answerMemory(key, said);
    } catch (e) {
      this.going = this.going.filter((k) => k !== key);
      failed(e);
    }
  }
}

function failed(e: unknown) {
  toasts.say("memory", errorText(e), { report: true });
}

export const memory = new MemoryState();
