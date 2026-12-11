// The keys Today's acts have now, read once as the app starts and kept
// as Settings changes them, so Today and every tooltip that names a key
// follow at once, see lib/shortcuts.ts.

import { api } from "./api";
import { current, label, type Act } from "./shortcuts";

class Keymap {
  // The keys chosen in place of the ones the acts came with, act to key.
  chosen = $state<Record<string, string>>({});
  now = $derived(current(this.chosen));

  async load() {
    try {
      this.chosen = (await api.shortcuts()) ?? {};
    } catch {
      // The keys the acts came with, until the Go side answers.
    }
  }

  // Keeps next, and gives back what the Go side kept, which is what the
  // keys are from then on. A refusal leaves them as they were.
  async set(next: Record<string, string>) {
    this.chosen = (await api.setShortcuts(next)) ?? {};
  }
}

export const keymap = new Keymap();

// A tooltip's words about a key, " X does the same.", or nothing for an
// act that has no key now.
export function saysKey(act: Act, does = "does the same"): string {
  const key = keymap.now[act];
  return key ? ` ${label(key)} ${does}.` : "";
}
