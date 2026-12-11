// The brief as Preview shows it, the email itself with its checks, and
// the test email and Publish, see internal/review's Preview and
// cmd/ethertimes-app/briefing.go. Read when the preview opens and after
// every act while it is open, and told again by the Go side as each
// check that asks the model or the web comes back.

import { api, errorText, onPreview, onToday, type Preview } from "./api";
import { today } from "./today.svelte";
import { toasts } from "./toast.svelte";

class PreviewState {
  now = $state<Preview | null>(null);
  // The test email and Publish while they reach Kit, and when the last
  // test went, so the pane says it where it was asked for.
  testing = $state(false);
  publishing = $state(false);
  tested = $state<Date | null>(null);

  // A ticket on every read, so an answer older than one shown is
  // dropped, see the interface skill.
  private asked = 0;

  constructor() {
    if (typeof window === "undefined") return;
    onPreview((p) => {
      this.asked++;
      this.now = p;
    });
    onToday(() => {
      if (today.previewing) this.load();
    });
  }

  // load reads the preview, which starts the checks on what changed.
  load(): Promise<Preview | null> {
    const ticket = ++this.asked;
    return api
      .preview()
      .then((p) => {
        if (ticket === this.asked) this.now = p;
        return p;
      })
      .catch((e) => {
        toasts.say("today", errorText(e), { report: true });
        return null;
      });
  }

  // test sends the brief as it is to the test tag in Kit only.
  async test() {
    if (this.testing) return;
    this.testing = true;
    try {
      this.now = await api.testEmail();
      this.tested = new Date();
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    } finally {
      this.testing = false;
    }
  }

  // publish sends the brief to every subscriber, at a time in RFC 3339
  // or now for "", the brief whose version the box showed and nothing
  // else. Asked first, see Publish.svelte. A brief that changed since is
  // refused and read again, so the preview shows what would go now.
  async publish(at: string, version: string) {
    if (this.publishing) return;
    this.publishing = true;
    try {
      this.now = await api.publish(at, version);
      today.load();
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
      void this.load();
    } finally {
      this.publishing = false;
    }
  }
}

export const preview = new PreviewState();
