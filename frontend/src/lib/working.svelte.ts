// What the app works on as the sidebar shows it: the runs Go tells of on the
// working event, and with them what each page knows of its own work, put
// together in lib/working.ts.

import { api, onKeys, onWorking, type Works } from "./api";
import { collecting } from "./collecting.svelte";
import { models } from "./downloads.svelte";
import { finding } from "./finding.svelte";
import { laboratory } from "./laboratory.svelte";
import { lineLeft } from "./researchline";
import { preview } from "./preview.svelte";
import { nav } from "./state.svelte";
import { groupOf } from "./today";
import { today } from "./today.svelte";
import { standing, updates } from "./updates.svelte";
import { inHand, type Work } from "./working";

class WorkingState {
  runs = $state.raw<Works>({ now: [], before: [] });
  // Whether a sign-in to X waits for X, see xsignin.go.
  connecting = $state(false);
  // The clock of an open panel, so what runs says for how long, see tick.
  clock = $state(Date.now());
  // What the Updates page works on, its own dot's pulse, see updatesDot.
  #updating = $derived.by(() => {
    const at = standing(updates.shown);
    return at.mark === "look" ? { head: at.head, more: at.more } : null;
  });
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
      line: { ids: today.line.filter((s) => s.place > 0).map((s) => s.id), left: lineLeft(today.line, today.usual, today.room, this.clock) },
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

  // tick keeps the clock going while a panel is open.
  tick(): () => void {
    this.clock = Date.now();
    const timer = setInterval(() => (this.clock = Date.now()), 1000);
    return () => clearInterval(timer);
  }

  // stop ends a piece of work the way its own button does: Research and
  // Write ask first.
  stop(w: Work) {
    if (w.stop === "collect") collecting.press();
    else if (w.stop === "find") finding.press();
    else if (w.stop === "laboratory") laboratory.press();
    else if (w.stop === "publish") preview.undo();
    else if (w.stop) today.askStop(w.story, w.stop);
  }

  // go opens the page of a piece of work, and its story there.
  go(w: Work) {
    nav.go({ name: w.page });
    const list = today.now && groupOf(today.now, w.story);
    if (!list || nav.view.name !== "today") return;
    today.tab = list;
    today.show(w.story);
  }
}

export const working = new WorkingState();
