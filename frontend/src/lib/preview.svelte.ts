// The brief as Preview shows it, the email itself with its checks, and
// the test email and Publish, see internal/review's Preview and
// cmd/ethertimes-app/briefing.go. Read when the preview opens, and told
// again by the Go side while it is open, when an act or the work on the
// stories changed the email, and as each check that asks the model or
// the web comes back. It was read again for every Today told, as each
// story was judged or drafted too, which issue 225 took away.

import { api, errorText, onPreview, type Preview } from "./api";
import { cashtagsHold, shareOut, threadState, type ThreadState } from "./brief";
import { tags } from "./tags.svelte";
import { today } from "./today.svelte";
import { toasts } from "./toast.svelte";

export type SendTo = "test" | "all";

const TO_KEY = "send-to";

// Where the brief a press waits on is kept, so an app that closed in its
// countdown says so as it is opened again, see closedOn.
const HELD_KEY = "publish-held";

function keepHeld(brief: string) {
  try {
    if (brief) localStorage.setItem(HELD_KEY, brief);
    else localStorage.removeItem(HELD_KEY);
  } catch {
    // A webview without storage says nothing of it.
  }
}

// How long a press on Publish can be taken back, in seconds: the button
// says Undo meanwhile, its time running down along its foot, and nothing
// reaches anybody before it is over, as Tim asked on 29 December 2026 in
// place of the box that asked first.
export const undoLasts = 5;

// How late the end of that time may come, in milliseconds: enough for the
// slow timers of an app out of sight. A Mac put to sleep stops the
// countdown and wakes it hours later, and what goes out in Tim's name goes
// out when he pressed for it or not at all.
const lateMost = 15_000;

// Held is a press that cannot be taken back once it is done, waiting out
// its countdown: Publish, Mark sent with Ghost off, or Post the rest.
// brief is the one it was pressed on, at when, and ready the version of the
// brief as it stood then, or null when it is not to go out after all.
export type Held = {
  act: "publish" | "mark" | "post";
  brief: string;
  at: number;
  ready: Promise<string | null>;
};

// A choice never made is a test: nothing reaches a subscriber until
// Publish is picked.
function readTo(): SendTo {
  try {
    return localStorage.getItem(TO_KEY) === "all" ? "all" : "test";
  } catch {
    return "test";
  }
}

class PreviewState {
  now = $state<Preview | null>(null);
  // The test email and Publish while they reach Ghost, and when the last
  // test went, so the pane says it where it was asked for.
  testing = $state(false);
  publishing = $state(false);
  // Post the rest from the moment it is pressed until the Go side's answer
  // says it is posting, so the click shows in its frame.
  reposting = $state(false);
  // The brief Post the rest was pressed on, until its thread is out or
  // stopped again: only then is its posting counted on screen, since X
  // shows nowhere while all went, as Tim chose on 17 December 2026.
  private again = $state("");

  // How the brief's thread on X stands as the preview's head and Publish
  // show it, see lib/brief's threadState: nothing while the thread of a
  // brief just sent posts as it should, and the count while Post the rest
  // posts.
  get thread(): ThreadState | null {
    const p = this.now;
    if (!p || p.brief !== today.now?.brief) return null;
    const t = threadState(p.threads, this.reposting);
    if (t?.posting && this.again !== p.brief && !this.reposting) return null;
    return t;
  }

  // held is what was pressed and waits out its countdown, null for nothing.
  // It is kept here and not on the button, so it goes on, and can be taken
  // back, with the preview closed or on another page, where the dot and the
  // ring of Today show it, see lib/working.ts. The Go side knows only that
  // something waits, so closing the window asks first, see quit.go. To quit
  // sends nothing.
  held = $state.raw<Held | null>(null);
  private timer: ReturnType<typeof setTimeout> | undefined;

  // press starts the countdown of act on the brief shown. What was typed a
  // moment ago is kept first and the brief read as it is then, while the
  // countdown runs, since what goes out is the brief as it stood at the
  // press: one that changed since is refused, see internal/publish. With
  // words that could not be kept the brief waits, since what would go out
  // is without them, and so it does with cashtags no network takes.
  press(act: Held["act"]) {
    const brief = today.now?.brief;
    if (!brief || this.held || this.going || this.reposting) return;
    const held: Held = {
      act,
      brief,
      at: Date.now(),
      ready: this.asPressed().then((version) => {
        if (version === null && this.held === held) this.undo();
        return version;
      }),
    };
    this.hold(held);
    this.timer = setTimeout(() => void this.due(held), undoLasts * 1000);
  }

  private hold(held: Held | null) {
    this.held = held;
    keepHeld(held?.brief ?? "");
    void api.publishWaits(!!held).catch(() => {});
  }

  private async asPressed(): Promise<string | null> {
    const p = (await today.unsaved("nothing was sent")) ? null : await this.load();
    return p && !cashtagsHold(p) ? p.version_now : null;
  }

  // undo takes the press back, and says whether there was one to take back.
  undo(): boolean {
    if (!this.held) return false;
    clearTimeout(this.timer);
    this.hold(null);
    return true;
  }

  // typed takes the press back at the first key typed into the brief, since
  // whoever corrects a word does not want the brief to go out without it.
  // The button says so where it is in sight, and a toast where it is not.
  typed() {
    if (this.undo() && !today.previewing) toasts.say("today", "You changed the brief before it went out, so nothing was sent. Press Publish again when it is ready.");
  }

  // quits is the app on its way out. What waits is not sent any more, and
  // what is kept of it says so as the app opens again.
  quits() {
    clearTimeout(this.timer);
    this.held = null;
  }

  // closedOn says once, as the app opens, that it was closed or ended
  // before a brief pressed for went out, so nobody believes it did.
  closedOn() {
    let brief = "";
    try {
      brief = localStorage.getItem(HELD_KEY) ?? "";
    } catch {
      // As keepHeld.
    }
    if (!brief) return;
    keepHeld("");
    toasts.say("today", "The app was closed before the brief went out, so nothing was sent. Press Publish again to send it.");
  }

  // due does what was pressed, its countdown over. It is on its way from
  // the same frame, so the button goes from Undo to Sending with nothing
  // between.
  private async due(held: Held) {
    if (this.held !== held) return;
    this.hold(null);
    if (Date.now() - held.at > undoLasts * 1000 + lateMost) {
      toasts.say("today", "The Mac was asleep before the brief went out, so nothing was sent. Press again to send it now.");
      return;
    }
    if (held.act === "mark") this.marking = true;
    else if (held.act === "publish") this.publishing = true;
    const version = await held.ready;
    // Words changed since without a key, like a sentence dropped on a card,
    // reach the Go side first, which then refuses this version.
    const lost = version !== null && (await today.unsaved("nothing was sent"));
    this.marking = this.publishing = false;
    if (version === null || lost) return;
    // The Go side sends the brief Today shows, so another one opened
    // meanwhile sends nothing.
    if (today.now?.brief !== held.brief) {
      toasts.say("today", "Another brief was opened before this one went out, so nothing was sent. Go back to it and press again.");
      return;
    }
    if (held.act === "mark") await this.mark();
    else if (held.act === "post") await this.postAgain();
    else await this.publish(version);
  }

  // going says the brief is on its way: from the end of the countdown
  // until its email went out and every post of its threads with it. The
  // button says so and its rule runs for as long. Publish answers sooner,
  // as Ghost takes the email and before the first post, and the rule ended
  // there while the button still said Sending, Tim found on 29 December
  // 2026.
  get going(): boolean {
    if (this.publishing || this.marking) return true;
    const p = this.now;
    if (!p || p.brief !== today.now?.brief) return false;
    return (p.step === "sending" && !p.stopped) || !!threadState(p.threads)?.posting;
  }

  // share is how much of that is done, from 0 to 1, the email one step and
  // each post one, and -1 while it is not known, as for an email alone.
  get share(): number {
    if (this.publishing || this.marking) return -1;
    return shareOut(this.now);
  }

  // The brief whose way out is drawn along the foot of the button right
  // now, with the word beside the line, and null for none, see drawing.
  private line = $state.raw<{ brief: string; word: string } | null>(null);

  // finishing is the word the button keeps once all is out, "" for none,
  // while its line still fills to the end and runs off. going ends with the
  // last post, the very step that fills the line, so the line went at four
  // fifths and the word turned to Sent at once, Tim found on 30 December
  // 2026. What stopped or failed has no end to run to, and a brief that
  // went out with its line out of sight has none to finish.
  get finishing(): string {
    const p = this.now;
    if (!this.line || !p || this.line.brief !== p.brief || p.brief !== today.now?.brief) return "";
    return !this.going && !this.thread && p.step === "sent" && !p.stopped ? this.line.word : "";
  }

  // drawing says the line runs beside word on the brief shown, and drawn
  // that it ran off, or that nothing shows it any more.
  drawing(word: string) {
    this.line = { brief: today.now?.brief ?? "", word };
  }
  drawn() {
    this.line = null;
  }

  // What the split button by Preview does, kept between runs of the app:
  // test, his own address only, as often as Tim likes, or all, every
  // subscriber. Tim asked for a kept choice so he can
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

  // A ticket on Publish and Post the rest, whose answers carry no count of
  // their own, so one older than a preview told meanwhile is dropped,
  // see the interface skill. A read is kept by its count, see older.
  private asked = 0;

  // What Today said as the preview was last left, so one opened again
  // knows whether the email it was left with is still the brief's, see
  // BriefPreview.svelte.
  left: unknown = null;

  // Where the email was scrolled to, and of which brief, so it is there
  // again when the preview comes back from a story's page.
  place = { brief: "", top: 0 };

  constructor() {
    if (typeof window === "undefined") return;
    // The Go side tells the preview of the newest brief when its checks
    // land. With an earlier brief on Today it is not the one shown, so it
    // is dropped, and the email in the pane stays the brief's own.
    onPreview((p) => {
      if (p.brief !== today.now?.brief || this.older(p)) return;
      this.asked++;
      this.stopped(this.now, p);
      this.now = p;
      if (!this.reposting && !threadState(p.threads)?.posting) this.again = "";
    });
  }

  // watch tells the Go side the preview opened, or gave way, see
  // EtherTimes.Previewing. Each saying is counted, so one that comes
  // late is not taken over a later one.
  // It counts from the clock, so a page loaded again, with the Go side
  // still running, counts on from where the page before it stood.
  private said = 0;
  watch(on: boolean) {
    this.said = Math.max(this.said + 1, Date.now());
    void api.previewing(on, this.said).catch(() => {});
  }

  // older says p was made before the preview shown, see Preview's made:
  // told and read answers reach the window by separate ways, so either
  // may come last.
  private older(p: Preview): boolean {
    return (p.made ?? 0) > 0 && (p.made ?? 0) < (this.now?.made ?? 0);
  }

  // copy puts the subject or the email of the brief shown on the
  // clipboard, and says whether it did. The brief is named, since another
  // may be on Today once what was typed is saved, and its answer is then
  // not shown. With Substack on, the email is kept as it was copied, see
  // internal/publish's handoff.go.
  async copy(what: "subject" | "email"): Promise<boolean> {
    const brief = this.now?.brief ?? "";
    // What was typed a moment ago is in it.
    if (await today.unsaved("nothing was copied")) return false;
    try {
      const p = await (what === "subject" ? api.copySubject(brief) : api.copyEmail(brief));
      if (this.now?.brief === brief) this.now = p;
      return true;
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
      return false;
    }
  }

  // marking is Mark sent while it runs: with Ghost off, Publish marks the
  // brief sent on Substack, and keeps the post's page when the feed shows
  // it.
  marking = $state(false);

  private async mark() {
    if (this.marking) return;
    this.marking = true;
    try {
      const m = await api.markSent(true);
      this.now = m.preview;
      today.load();
      // A brief gone out makes whom it tagged wait ten days.
      void tags.load();
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
      void this.load();
    } finally {
      this.marking = false;
    }
  }

  // load reads the preview, which starts the checks on what changed. The
  // answer is shown unless a newer preview came meanwhile, see older.
  load(): Promise<Preview | null> {
    return api
      .preview()
      .then((p) => {
        if (!this.older(p)) this.now = p;
        return p;
      })
      .catch((e) => {
        toasts.say("today", errorText(e), { report: true });
        return null;
      });
  }

  // stopped says in a toast, once, that a thread posting stopped, from
  // was to now, why with it, so the head of the preview is not the only
  // place it shows, as the mockup "When X stops" asks. The head keeps
  // saying it until the thread is out.
  // Publish and Post the rest count as posting until their answer, which
  // may come after the thread stopped.
  private stopped(was: Preview | null, now: Preview) {
    if (was?.brief !== now.brief) return;
    const posting = this.publishing || this.reposting || threadState(was.threads)?.posting;
    const after = threadState(now.threads);
    if (!posting || !after?.stopped) return;
    // A toast for each network that stopped, with its own reason.
    for (const e of after.each.filter((e) => e.stopped)) {
      const why = e.thread.failed ? ` ${e.thread.failed}` : "";
      toasts.say("today", `${e.words}.${why}`, { report: true });
    }
  }

  // reword gives the post a thread stopped at the words typed in the
  // panel of the preview's head, and words is every save of them so far,
  // which Post the rest waits for, so it never posts the words before.
  // One that failed keeps it from posting, see postAgain.
  private words: Promise<unknown> = Promise.resolve();
  // Every one of them, those a field that went still waits for too, which
  // the next field knows nothing of.
  waitFor(kept: Promise<unknown>) {
    const before = this.words;
    this.words = kept.then(() => before).then(() => {});
  }
  // The brief whose words were last not kept, "" for none.
  private unkept = "";
  // What Post the rest waits for: each field open in the panel, which
  // says whether its words are kept, the last of a dictation with them.
  private fields = new Set<() => Promise<boolean>>();
  waitsFor(settled: () => Promise<boolean>): () => void {
    this.fields.add(settled);
    return () => this.fields.delete(settled);
  }
  // The posts whose last words said are still being written down, their
  // field gone, by brief and network. One shown again waits for them.
  private awaited = $state.raw<readonly string[]>([]);
  coming(brief: string, network: string): boolean {
    return this.awaited.includes(`${brief} ${network}`);
  }
  async reword(brief: string, network: string, words: string | Promise<string>) {
    if (typeof words === "string") return this.send(brief, network, words);
    const key = `${brief} ${network}`;
    this.awaited = [...this.awaited, key];
    try {
      await this.send(brief, network, await words);
    } finally {
      this.awaited = this.awaited.filter((k) => k !== key);
    }
  }
  // cut says the words of the brief's post are not whole, since its
  // dictation broke off as the field went, so Post the rest posts nothing
  // until they were looked at, see postAgain.
  cut(brief: string) {
    this.unkept = brief;
  }
  private async send(brief: string, network: string, text: string) {
    const ticket = ++this.asked;
    try {
      const p = await api.rewordPost(brief, network, text);
      this.unkept = "";
      if (ticket === this.asked && p.brief === this.now?.brief) this.now = p;
    } catch (e) {
      this.unkept = brief;
      throw e;
    }
  }

  // postAgain posts what is left of the brief's threads, once its email
  // went out, see Publish.svelte. The window is told each post as it
  // goes, so an answer older than one of those is dropped. The words of a
  // post are kept first, and it posts nothing, and says so, when they are
  // not, or when another brief was opened meanwhile, since the Go side
  // posts the brief shown.
  async postAgain() {
    if (this.reposting || threadState(this.now?.threads)?.posting) return;
    this.reposting = true;
    const brief = this.now?.brief ?? "";
    this.again = brief;
    const kept = (await Promise.all([...this.fields].map((settled) => settled()))).every(Boolean);
    await this.words;
    const why =
      !kept || (this.unkept && this.unkept === brief)
        ? "The post's words were not kept whole, so nothing was posted. Check them under the time the brief went out, then press Post the rest again."
        : today.now?.brief !== brief
          ? "Another brief was opened before the post's words were kept, so nothing was posted."
          : "";
    if (why) {
      this.unkept = "";
      this.again = "";
      this.reposting = false;
      toasts.say("today", why);
      return;
    }
    const ticket = ++this.asked;
    try {
      const p = await api.postAgain();
      if (ticket === this.asked) this.now = p;
    } catch (e) {
      this.again = "";
      toasts.say("today", errorText(e), { report: true });
      void this.load();
    } finally {
      this.reposting = false;
    }
  }

  // test sends the brief as it is to Tim's own address only.
  async test() {
    if (this.testing) return;
    this.testing = true;
    try {
      if (await today.unsaved("nothing was sent")) return;
      this.now = await api.testEmail();
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    } finally {
      this.testing = false;
    }
  }

  // publish sends the brief to every subscriber, now, the brief of this
  // version and nothing else. Its countdown came first, see press. A brief
  // that changed since is refused and read again, so the preview shows what
  // would go now.
  private async publish(version: string) {
    if (this.publishing) return;
    this.publishing = true;
    const ticket = ++this.asked;
    try {
      const p = await api.publish("", version);
      // The thread posting after the send tells the window its posts,
      // which may come before this answer.
      if (ticket === this.asked) this.now = p;
      today.load();
      void tags.load();
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
      void this.load();
    } finally {
      this.publishing = false;
    }
  }
}

export const preview = new PreviewState();
