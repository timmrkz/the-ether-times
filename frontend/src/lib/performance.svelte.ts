// What the Performance page shows, kept outside the page, so it is there on
// coming back: the tab, the days it looks at, the run and the brief opened,
// and what was read last, which stands until it is read again. See lib/performance.ts and lib/briefquality.ts for the words.

import { api, errorText, type BriefQuality, type MemoryLearnt, type PerformancePage } from "./api";
import type { OpenAt, PerformanceTab } from "./performance";

// What was read last, and why the last read failed.
class Read<T> {
  page = $state.raw<T | null>(null);
  problem = $state("");
  private reading: Promise<void> | null = null;
  private again = false;
  private readonly ask: () => Promise<T>;

  constructor(ask: () => Promise<T>) {
    this.ask = ask;
  }

  // One read at a time: one asked for while another is out is made once
  // that is back, for all who asked, since runs begin and end close
  // together. A read that fails says why in the page's place, until one
  // was shown.
  load(): Promise<void> {
    if (this.reading) {
      this.again = true;
      return this.reading;
    }
    this.reading = this.ask()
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
}

class Performance {
  tab = $state<PerformanceTab>("overview");
  days = $state("7");
  // What is open on a tab, kept as the page is left: the run on Runs or else
  // its kind, the brief on Briefs, the day on Mac and the part on Builds. "" is
  // the newest, and the first kind and part.
  run = $state("");
  kind = $state("");
  brief = $state("");
  day = $state("");
  part = $state("");
  readonly times = new Read<PerformancePage>(() => api.performance(Number(this.days)));
  readonly briefs = new Read<BriefQuality>(() => api.briefQuality(Number(this.days)));
  // What came of the presses on the page Memory, over all there is.
  readonly learnt = new Read<MemoryLearnt[]>(() => api.memoryLearnt());

  // One of the page's own links: a run or a day, on its tab.
  open(to: OpenAt) {
    if (to.tab === "runs") this.run = to.run;
    else this.day = to.day;
    this.tab = to.tab;
  }
}

export const performancePage = new Performance();
