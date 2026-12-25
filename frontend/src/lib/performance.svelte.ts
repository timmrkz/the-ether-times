// What the Performance page shows, kept outside the page, so it is there on
// coming back: the tab, the days it looks at, the run and the step opened,
// and what was read last, which stands until it is read again. See
// lib/performance.ts for the words.

import { api, errorText, type PerformancePage } from "./api";
import type { PerformanceTab } from "./performance";

class Performance {
  tab = $state<PerformanceTab>("overview");
  days = $state("7");
  // The run open on Runs, "" for the newest, and the step open on Steps,
  // "" for the list of them.
  run = $state("");
  step = $state("");
  page = $state.raw<PerformancePage | null>(null);
  problem = $state("");
  private reads = 0;

  // A ticket on every read, so an answer older than one already shown is
  // dropped. A read that fails says why in the page's place, until one was
  // shown.
  load(): Promise<void> {
    const ticket = ++this.reads;
    return api
      .performance(Number(this.days))
      .then((page) => {
        if (ticket !== this.reads) return;
        this.page = page;
        this.problem = "";
      })
      .catch((e) => {
        if (ticket === this.reads) this.problem = errorText(e);
      });
  }

  // One of the page's own links: a run or a step, on its tab.
  open(to: { tab: "runs"; run: string } | { tab: "steps"; step: string }) {
    if (to.tab === "runs") this.run = to.run;
    else this.step = to.step;
    this.tab = to.tab;
  }
}

export const performancePage = new Performance();
