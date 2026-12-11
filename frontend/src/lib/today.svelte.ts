// Today as the window holds it: the stories as the Go side last told
// them, on the today event and in the answer to every act, the story
// open in the pane, and the rows an act took out of their group while
// they still show where they were, see lib/today.ts.

import { api, errorText, onPreview, onToday, type StoryView, type Today } from "./api";
import { after, gone, moved, rowOf, still, type Gone } from "./today";
import { toasts } from "./toast.svelte";

export type Act = "accept" | "reject" | "up" | "down";

class TodayState {
  now = $state<Today | null>(null);
  // The story open in the pane, and what the pane shows of it.
  open = $state<string | null>(null);
  story = $state<StoryView | null>(null);
  // Whether Left out is unfolded.
  leftOpen = $state(false);
  gone = $state<Gone[]>([]);
  // How many acts were made, so only the last one's row offers Undo.
  acts = $state(0);
  // Whether the pane shows the preview of the email in place of a story,
  // see Preview.svelte.
  previewing = $state(false);
  // The stories a Redraft runs for, which their Redraft says while the
  // model drafts, wherever the pane went meanwhile.
  redrafting = $state<string[]>([]);

  // The note of the pane as it is saved and logged, which every act
  // waits for, so the log has the note before the act and Z takes back
  // the act, see Story.svelte.
  notes: Promise<unknown> = Promise.resolve();

  // A ticket on every read, so an answer older than one already shown is
  // dropped, see the interface skill.
  private asked = 0;
  private storyAsked = 0;

  constructor() {
    if (typeof window === "undefined") return;
    onToday((t) => this.take(t));
    // A check that lands tells the preview, and the open story shows its
    // own checks, so it is read again.
    onPreview(() => {
      if (this.open && !this.previewing) this.read(this.open);
    });
    this.load();
  }

  load() {
    const ticket = ++this.asked;
    api
      .today()
      .then((t) => ticket === this.asked && this.take(t))
      .catch(() => {});
  }

  // take shows Today as the Go side says it is, and the open story with
  // it, since the votes or an act may have changed what its pane says.
  take(t: Today) {
    this.asked++;
    const changed = this.now?.brief !== t.brief;
    const voted = moved(this.now, t);
    this.now = t;
    this.gone = changed ? [] : [...still(t, this.gone), ...voted];
    if (changed) this.close();
    else if (this.open) this.read(this.open);
  }

  // show opens a story in the pane, or the next one there.
  show(id: string) {
    this.previewing = false;
    if (id === this.open) return;
    this.open = id;
    this.story = null;
    this.read(id);
  }

  close() {
    this.open = null;
    this.story = null;
    this.previewing = false;
  }

  // preview shows the email in the pane, or the story again.
  preview(on: boolean) {
    this.previewing = on;
  }

  private read(id: string) {
    const ticket = ++this.storyAsked;
    api
      .story(id)
      .then((s) => {
        if (ticket === this.storyAsked && this.open === id) this.story = s;
      })
      .catch(() => {});
  }

  // act does an act on a story and shows Today as it is after it. A
  // story that left its group keeps its place there for a moment, and
  // the pane goes on to the story that took its place, as the list does,
  // so the next is a key away.
  async act(what: Act, id: string) {
    const before = this.now;
    if (!before || !rowOf(before, id)) return;
    const n = ++this.acts;
    try {
      await this.notes;
      const t = await (what === "accept" ? api.accept(id) : what === "reject" ? api.reject(id) : api.move(id, what === "up" ? -1 : 1));
      const g = gone(before, t, id, n);
      if (g) {
        this.gone = [...still(t, this.gone), g];
        if (this.open === id) this.show(after(before, t, id));
      }
      this.take(t);
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // place puts a story of the brief before another, or last for "",
  // where a drag let go of it.
  async place(id: string, before: string) {
    this.acts++;
    try {
      await this.notes;
      this.take(await api.place(id, before));
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // undo takes back the last act, and redo does the last one undone
  // again.
  async step(how: "undo" | "redo") {
    if (!this.now?.[how]) return;
    this.acts++;
    try {
      await this.notes;
      this.take(await (how === "undo" ? api.undoAct() : api.redoAct()));
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // pick puts a draft of a story into the brief, -1 for Tim's own
  // wording, and next the next draft, as V does.
  async pick(id: string, n: number | "next") {
    this.acts++;
    try {
      await this.notes;
      this.take(await (n === "next" ? api.nextDraft(id) : api.pickDraft(id, n)));
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // redraft asks the model for new drafts of a story, as asked, which
  // takes the model's time. Its Redraft says so meanwhile.
  async redraft(id: string, asked: string) {
    if (this.redrafting.includes(id)) return;
    this.redrafting = [...this.redrafting, id];
    this.acts++;
    try {
      await this.notes;
      this.take(await api.redraft(id, asked));
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    } finally {
      this.redrafting = this.redrafting.filter((r) => r !== id);
    }
  }

  // forget lets go of a row gone once its moment is over.
  forget(g: Gone) {
    this.gone = this.gone.filter((x) => x !== g);
  }
}

export const today = new TodayState();
