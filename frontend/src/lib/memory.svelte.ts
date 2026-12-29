// What the app learns in the Laboratory, as every part of the window shows it:
// one state, told by the Go side on the memory event, see remembering.go there.

import { api, errorText, onMemory, type Memory } from "./api";
import { growView, pressedGrow } from "./memory";
import { toasts } from "./toast.svelte";

class MemoryState {
  now = $state.raw<Memory | null>(null);
  view = $derived(this.now && growView(this.now));
  // An answer on its way, so none is given twice.
  going = $state(false);
  #grew = false;

  constructor() {
    if (typeof window === "undefined") return;
    onMemory((m) => {
      // Why Grow could not go on is said whole, and stays behind its mark. It
      // goes by a plain field: an effect that asks for news here must not
      // follow the news it gets.
      if (this.#grew && !m.growing && m.error) failed(m.error);
      this.#grew = m.growing;
      this.now = m;
    });
    api
      .memory()
      .then((m) => this.now ?? (this.now = m))
      .catch(() => {});
  }

  // open has the app read the briefs told since, as the page is opened. How it
  // goes comes by the event alone, since a call's own answer may come after it
  // and be older.
  open = async () => {
    try {
      await api.openMemory();
    } catch (e) {
      failed(e);
    }
  };

  press() {
    const press = this.view?.press;
    if (!press || !this.now) return;
    this.now = pressedGrow(this.now, press);
    (press === "stop" ? api.stopMemory() : api.growMemory()).catch(failed);
  }

  // say keeps what the user says of two stories, 0 for nothing any more.
  async say(key: string, said: number) {
    if (this.going) return;
    this.going = true;
    try {
      await api.answerMemory(key, said);
    } catch (e) {
      failed(e);
    } finally {
      this.going = false;
    }
  }
}

function failed(e: unknown) {
  toasts.say("memory", errorText(e), { report: true });
}

export const memory = new MemoryState();
