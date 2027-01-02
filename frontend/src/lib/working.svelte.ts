// What the app works on as the sidebar shows it: the runs Go tells of on the
// working event, and with them what each page knows of its own work, put
// together in lib/working.ts.

import { api, onKeys, onWorking, type Works } from "./api";
import { collecting } from "./collecting.svelte";
import { models } from "./downloads.svelte";
import { finding } from "./finding.svelte";
import { laboratory } from "./laboratory.svelte";
import { readyIn } from "./researchline";
import { preview } from "./preview.svelte";
import { nav } from "./state.svelte";
import { storyLight } from "./storylight.svelte";
import { groupOf, rowOf } from "./today";
import { today } from "./today.svelte";
import { standing, updates } from "./updates.svelte";
import { inHand, type Work } from "./working";

class WorkingState {
  runs = $state.raw<Works>({ now: [], before: [], usual: {} });
  // Whether a sign-in to X waits for X, see xsignin.go.
  connecting = $state(false);
  // The clock the time left goes by, see tick.
  clock = $state(Date.now());
  // What the Updates page works on, its own dot's pulse, see updatesDot.
  // How long a build still takes is said with the time left and not in its
  // words.
  #updating = $derived.by(() => {
    const at = standing(updates.shown && { ...updates.shown, left: undefined });
    return at.mark === "look" ? { head: at.head, more: at.more, left: updates.shown?.left?.seconds ?? -1 } : null;
  });
  // In how many seconds each story of the line of research has its drafts.
  #ready = $derived(this.usual("research") > 0 ? readyIn(today.line, this.usual("research"), today.room, this.clock) : new Map<string, number>());
  works = $derived(
    inHand({
      runs: this.runs.now,
      collecting: collecting.now,
      collect: collecting.view,
      finding: finding.now,
      find: finding.view,
      stories: [
        ...today.line.filter((s) => s.place === 0).map(({ id }) => ({ id, run: "research" as const, stopping: today.stopping.includes(id), drafting: today.researchDrafts(id), fraction: today.researchDone(id) })),
        ...today.redrafting.map((id) => ({ id, run: "write" as const, stopping: today.stopping.includes(id), drafting: false, fraction: today.draftDone(id) })),
      ],
      line: today.line.filter((s) => s.place > 0),
      ready: this.#ready,
      stopping: today.stopping,
      usual: this.runs.usual,
      now: this.clock,
      models: models.state,
      connecting: this.connecting,
      laboratory: laboratory.now,
      lab: laboratory.view,
      updating: this.#updating,
      held: preview.held,
    }),
  );

  // Listens from the start of the app until it closes.
  listen(): () => void {
    let told = false;
    const noWorking = onWorking((w) => ((told = true), (this.runs = w)));
    // What began before the window listened is asked for once, and an event
    // that came first wins.
    api
      .working()
      .then((w) => told || (this.runs = w))
      .catch(() => {});
    const noKeys = onKeys((k) => (this.connecting = k.some((key) => key.connecting)));
    return () => {
      noWorking();
      noKeys();
    };
  }

  // usual is how many seconds a kind of run usually takes, 0 while none ran.
  usual(name: string): number {
    return (this.runs.usual[name] ?? 0) / 1000;
  }

  // tick keeps the clock going while something says the time left.
  tick(every = 1000): () => void {
    this.clock = Date.now();
    const timer = setInterval(() => (this.clock = Date.now()), every);
    return () => clearInterval(timer);
  }

  // stop ends a piece of work the way its own button does: Research and
  // Write ask first, and a story that waits its turn leaves the line at once.
  stop(w: Work) {
    if (w.stop === "collect") collecting.press();
    else if (w.stop === "find") finding.press();
    else if (w.stop === "laboratory") laboratory.press();
    else if (w.stop === "light") storyLight.stop();
    else if (w.stop === "publish") preview.undo();
    else if (w.stop === "line") today.pressResearch(w.story);
    else if (w.stop) today.askStop(w.story, w.stop);
  }

  // leads says whether a click on a piece of work goes somewhere: to a page
  // that is not open, or to its story. A row that would only close its panel
  // looked like one that does something, as the user found on 30 December 2026.
  leads(w: Work): boolean {
    return nav.view.name !== w.page || !!rowOf(today.now, w.story) || !!rowOf(today.newest, w.story);
  }

  // headline is what the story of a piece of work is called, "" for none. The
  // work is on stories of the newest brief, so with an earlier one shown it is
  // looked up in the newest as it was last seen.
  headline(w: Work): string {
    return (rowOf(today.now, w.story) ?? rowOf(today.newest, w.story))?.headline ?? "";
  }

  // go opens the page of a piece of work, and its story there, in the brief
  // it is in.
  go(w: Work) {
    nav.go({ name: w.page });
    if (today.now && !rowOf(today.now, w.story) && today.newest && rowOf(today.newest, w.story)) {
      void today.goTo(today.newest.brief, w.story);
      return;
    }
    const list = today.now && groupOf(today.now, w.story);
    if (!list || nav.view.name !== "today") return;
    today.tab = list;
    today.show(w.story);
  }
}

export const working = new WorkingState();
