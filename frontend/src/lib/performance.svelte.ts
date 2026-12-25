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
  private reading: Promise<void> | null = null;
  private again = false;

  // One read at a time: one asked for while another is out is made once
  // that is back, for all who asked, since runs begin and end close
  // together. A read that fails says why in the page's place, until one
  // was shown.
  load(): Promise<void> {
    if (this.reading) {
      this.again = true;
      return this.reading;
    }
    this.reading = api
      .performance(Number(this.days))
      .then((page) => {
        this.page = page;
        this.problem = "";
      })
      .catch((e) => {
        this.problem = errorText(e);
      })
      .then(() => {
        this.reading = null;
        if (!this.again) return;
        this.again = false;
        return this.load();
      });
    return this.reading;
  }

  // One of the page's own links: a run or a step, on its tab.
  open(to: { tab: "runs"; run: string } | { tab: "steps"; step: string }) {
    if (to.tab === "runs") this.run = to.run;
    else this.step = to.step;
    this.tab = to.tab;
  }
}

export const performancePage = new Performance();
