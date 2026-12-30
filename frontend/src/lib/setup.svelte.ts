// What is still to be set up, as the Go side last said it on the setup
// event, see setup.go. It is the one place a warning on Settings comes from:
// the row that says it, the dot on Settings in the sidebar and the buttons
// that wait for it all read it here, so none knows what another does not. A
// row that warns by anything else fails setup.test.ts.
import { api, onSetup, type Need, type PlaceSetup, type Setup } from "./api";
import { keymap } from "./keymap.svelte";
import { nav } from "./state.svelte";
import { SHORTCUTS } from "./shortcuts";
import { toasts } from "./toast.svelte";

// The row of the shortcuts, whose keys only the window knows, see current in
// lib/shortcuts.ts.
const keyless: Need = { id: "shortcuts", state: "warn", name: "Shortcuts", why: "One has no key.", find: "Shortcuts", fetching: false };

class SetupState {
  now = $state.raw<Setup | null>(null);
  readonly needs = $derived([...(this.now?.needs ?? []), ...(SHORTCUTS.some((s) => !keymap.now[s.act]) ? [keyless] : [])]);
  // What the app does no work without. Collect, Find, Research and Write wait
  // while there is any, see Held.svelte.
  readonly blocks = $derived(this.needs.filter((n) => n.state === "err"));
  // The dot on Settings, the worst of it.
  readonly dot = $derived(this.blocks.length > 0 ? "err" : this.needs.length > 0 ? "warn" : "");

  // What the row id of Settings warns about, if anything.
  of(id: string): Need | undefined {
    return this.needs.find((n) => n.id === id);
  }

  // How a place Publish sends to stands, by its setting.
  place(id: string): PlaceSetup | undefined {
    return this.now?.places.find((p) => p.id === id);
  }

  // refuses says a press that starts work is not taken now, and why, for a
  // key or a row's mark, which have no button to say it at.
  refuses(place: string): boolean {
    if (this.blocks.length === 0) return false;
    toasts.say(place, `Set this up in Settings first: ${this.blocks.map((n) => n.name).join(", ")}`);
    return true;
  }

  // Settings at the row that says n.
  show(n: Need) {
    nav.go({ name: "settings", sought: n.find });
  }

  listen(): () => void {
    const no = onSetup((s) => (this.now = s));
    // An event that came first wins.
    api
      .setup()
      .then((s) => (this.now ??= s))
      .catch(() => {});
    // A model can come or go while the user is in another app, in Finder or
    // with make models. An answer that differs is told on the event.
    const again = () => void api.setup().catch(() => {});
    window.addEventListener("focus", again);
    return () => {
      no();
      window.removeEventListener("focus", again);
    };
  }
}

export const setup = new SetupState();
