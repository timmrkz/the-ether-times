// The Laboratory as every part of the window shows it: one state, told by
// the Go side on the laboratory event, see laboratory.go there.

import { api, errorText, onLaboratory, type Laboratory } from "./api";
import { labView, pressed } from "./laboratory";
import { toasts } from "./toast.svelte";

class LaboratoryState {
  now = $state.raw<Laboratory | null>(null);
  view = $derived(this.now && labView(this.now));
  // The test shown, by its key, the first while none was picked.
  tab = $state("");

  constructor() {
    if (typeof window === "undefined") return;
    onLaboratory((l) => (this.now = l));
    // The window asks once, and an event that came first wins.
    api
      .laboratory()
      .then((l) => this.now ?? (this.now = l))
      .catch(() => {});
  }

  press() {
    const press = this.view?.press;
    if (!press || !this.now) return;
    this.now = pressed(this.now, press);
    (press === "stop" ? api.stopLaboratory() : api.startLaboratory()).catch((e) => toasts.say("laboratory", errorText(e), { report: true }));
  }
}

export const laboratory = new LaboratoryState();
