// The Laboratory's memory as every part of the window shows it: one state, told
// by the Go side on the memory event, see remembering.go there.

import { api, errorText, onMemory, type Memory, type MemoryLink, type Said } from "./api";
import { keyOfLink, memoryPressed, memoryView } from "./memory";
import { toasts } from "./toast.svelte";

class MemoryState {
  now = $state.raw<Memory | null>(null);
  view = $derived(this.now && memoryView(this.now));
  // The pairs answered here, the last one last, each taken back by Undo.
  answered = $state.raw<MemoryLink[]>([]);
  // The pairs whose answer is on its way, gone from the list at once.
  private going = $state.raw<string[]>([]);
  ask = $derived((this.now?.ask ?? []).filter((l) => !this.going.includes(keyOfLink(l))));

  constructor() {
    if (typeof window === "undefined") return;
    onMemory((m) => (this.now = m));
    api
      .memory()
      .then((m) => this.now ?? (this.now = m))
      .catch(() => {});
  }

  press() {
    const press = this.view?.press;
    if (!press || !this.now) return;
    this.now = memoryPressed(this.now, press);
    (press === "stop" ? api.stopMemory() : api.growMemory()).catch(failed);
  }

  // say keeps what the user says of a pair, "" for nothing any more, one after
  // the other, so an Undo pressed at once never comes before its answer.
  say(l: MemoryLink, said: Said) {
    const before = this.saying;
    return (this.saying = this.said(before, l, said));
  }
  private saying: Promise<unknown> = Promise.resolve();

  private async said(before: Promise<unknown>, l: MemoryLink, said: Said) {
    const key = keyOfLink(l);
    if (said) this.going = [...this.going, key];
    const others = this.answered.filter((a) => keyOfLink(a) !== key);
    this.answered = said ? [...others, l] : others;
    try {
      await before;
      this.now = await api.judgeMemory(l.new.brief, l.new.story, l.old.brief, l.old.story, said);
    } catch (e) {
      this.answered = this.answered.filter((a) => a !== l);
      failed(e);
    }
    this.going = this.going.filter((k) => k !== key);
  }

  undo() {
    const last = this.answered.at(-1);
    if (last) void this.say(last, "");
  }
}

function failed(e: unknown) {
  toasts.say("memory", errorText(e), { report: true });
}

export const memory = new MemoryState();
