// The collection as Today and Sources show it: one state, told by the Go
// side on the collecting event, see collecting.go. A press shows at once,
// see pressed, and the next event says how it really stands.

import { api, errorText, onCollecting, type Collecting } from "./api";
import { collectView, ended, forward, pressed, unread } from "./collecting";
import { toasts } from "./toast.svelte";

class CollectingState {
  now = $state<Collecting | null>(null);
  // What Collect shows, its rule kept going forward, see forward.
  #forward = forward();
  view = $derived(this.#forward(this.now, collectView(this.now)));

  constructor() {
    if (typeof window === "undefined") return;
    onCollecting((c) => this.told(c));
    // How the last collection ended is known as the app starts, before
    // the window listens, so the window asks once. An event that came
    // first wins.
    api
      .collection()
      .then((c) => this.now ?? (this.now = c))
      .catch(() => {});
  }

  told(c: Collecting) {
    const words = ended(this.now, c);
    const picks = unread(this.now, c);
    this.now = c;
    if (picks) toasts.say("collect", picks.why, { report: picks.failed });
    if (words) toasts.say("collect", words, { report: true });
  }

  press() {
    const press = this.view.press;
    if (!press) return;
    this.now = pressed(this.now, press);
    const asked = this.now;
    // One Go did not take, since something is still to be set up, leaves the
    // button at rest.
    const went = press === "stop" ? api.stopCollecting() : api.collect().then((c) => void (!c.running && this.now === asked && (this.now = c)));
    went.catch((e) => toasts.say("collect", errorText(e), { report: true }));
  }
}

export const collecting = new CollectingState();
