// Shared state: which page is on screen and how the app is arranged.

// The pages of the sidebar, Today, Sources, Searches, Tags and Memory at the top and
// Settings, Performance, Laboratory and Updates at the foot, and Acknowledgements from the Help
// menu. Bugs opens a window of its own, see bugs.go.
export type View =
  | { name: "today" }
  | { name: "sources" }
  | { name: "searches" }
  | { name: "tags" }
  | { name: "memory" }
  // Opened at one setting, it is searched for, see Settings.svelte.
  | { name: "settings"; sought?: string }
  | { name: "performance" }
  | { name: "laboratory" }
  | { name: "updates" }
  | { name: "acknowledgements" };

class Nav {
  view = $state<View>({ name: "today" });
  // A page that must not be left yet. It is asked before every move to
  // another page, and a page that says so keeps the app where it is and
  // shows what has to be put right first.
  hold: ((to: View) => boolean) | null = null;
  go(v: View) {
    if (this.hold && v.name !== this.view.name && this.hold(v)) return;
    this.view = v;
  }
}

export const nav = new Nav();

// How the app itself is arranged. It is a view preference, so it lives in
// the webview and not in ethertimes.json.
class Shell {
  pinned = $state(read());
  // How many boxes asking first are open, Confirm.svelte.
  asking = $state(0);

  set(open: boolean) {
    this.pinned = open;
    try {
      localStorage.setItem("sidebar", open ? "open" : "closed");
    } catch {
      // A webview without storage simply forgets the choice.
    }
  }
}

function read(): boolean {
  try {
    return localStorage.getItem("sidebar") !== "closed";
  } catch {
    return true;
  }
}

export const shell = new Shell();
