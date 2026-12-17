// The brief as Preview shows it, the email itself with its checks, and
// the test email and Publish, see internal/review's Preview and
// cmd/ethertimes-app/briefing.go. Read when the preview opens and after
// every act while it is open, and told again by the Go side as each
// check that asks the model or the web comes back.

import { api, errorText, onPreview, onToday, type Preview } from "./api";
import type { Hand } from "./brief";
import { today } from "./today.svelte";
import { toasts } from "./toast.svelte";

export type SendTo = "test" | "all";

const TO_KEY = "send-to";

// A choice never made is a test: nothing reaches a subscriber until
// Publish is picked, and that still asks first.
function readTo(): SendTo {
  try {
    return localStorage.getItem(TO_KEY) === "all" ? "all" : "test";
  } catch {
    return "test";
  }
}

class PreviewState {
  now = $state<Preview | null>(null);
  // The test email and Publish while they reach Kit, and when the last
  // test went, so the pane says it where it was asked for.
  testing = $state(false);
  publishing = $state(false);
  // The brief the last test was of, kept with its time, so another
  // brief chosen by the arrows never says it.
  private test_ = $state<{ brief: string; at: Date } | null>(null);
  get tested(): Date | null {
    return this.test_ && this.test_.brief === today.now?.brief ? this.test_.at : null;
  }
  // What the split button by Preview does, kept between runs of the app:
  // test, the test tag in Kit only, as often as Tim likes, or all, every
  // subscriber, which asks first. Tim asked for a kept choice so he can
  // test the brief again and again, 11 December 2026. It is a view
  // preference, so it lives in the webview, as the sidebar's does.
  to = $state<SendTo>(readTo());

  aim(to: SendTo) {
    this.to = to;
    try {
      localStorage.setItem(TO_KEY, to);
    } catch {
      // A webview without storage simply forgets the choice.
    }
  }

  // A ticket on every read, so an answer older than one shown is
  // dropped, see the interface skill.
  private asked = 0;

  constructor() {
    if (typeof window === "undefined") return;
    // The Go side tells the preview of the newest brief when its checks
    // land. With an earlier brief on Today it is not the one shown, so it
    // is dropped, and the email in the pane stays the brief's own.
    onPreview((p) => {
      if (p.brief !== today.now?.brief) return;
      this.asked++;
      this.now = p;
    });
    onToday(() => {
      if (today.previewing) this.load();
    });
  }

  // The press of a brief handed to Substack while it runs, and why the
  // post was not on the feed when Mark sent found none, so Publish asks
  // before it marks the brief sent anyway.
  handing = $state<Hand | null>(null);
  missing = $state("");

  // hand does one press of a brief handed to Substack: copies the
  // subject and opens a new post, copies the email, or marks it sent,
  // anyway after Tim's yes when the feed did not show the post.
  async hand(what: Hand, anyway = false) {
    if (this.handing) return;
    this.handing = what;
    this.missing = "";
    try {
      if (what === "mark") {
        const m = await api.markSent(anyway);
        this.now = m.preview;
        this.missing = m.missing;
        if (!m.missing) today.load();
      } else {
        this.now = await (what === "subject" ? api.copySubject() : api.copyEmail());
      }
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
      void this.load();
    } finally {
      this.handing = null;
    }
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
      this.test_ = { brief: this.now.brief, at: new Date() };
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
