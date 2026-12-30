// Find as Suggested shows it: one state, told by the Go side on
// the finding event, see finding.go. A press shows at once, see pressed,
// and the next event says how it really stands.

import { api, errorText, onFinding, type SourceFinding } from "./api";
import { ended, findView, pressed } from "./finding";
import { toasts } from "./toast.svelte";

class FindingState {
  now = $state<SourceFinding | null>(null);
  view = $derived(findView(this.now));

  constructor() {
    if (typeof window === "undefined") return;
    onFinding((f) => this.told(f));
    // How the last run ended is known as the app starts, before the
    // window listens, so the window asks once. An event that came first
    // wins.
    api
      .sourceFinding()
      .then((f) => this.now ?? (this.now = f))
      .catch(() => {});
  }

  told(f: SourceFinding) {
    const words = ended(this.now, f);
    this.now = f;
    if (words) toasts.say("sources", words, { report: true });
  }

  press() {
    const press = this.view.press;
    if (!press) return;
    this.now = pressed(this.now, press);
    const asked = this.now;
    // One Go did not take leaves the button at rest, as Collect's does.
    const went = press === "stop" ? api.stopFinding() : api.findSources().then((f) => void (!f.running && this.now === asked && (this.now = f)));
    went.catch((e) => toasts.say("sources", errorText(e), { report: true }));
  }
}

export const finding = new FindingState();
