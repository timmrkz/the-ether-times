// The tab Light of Memory: every story of every brief to search, and the light
// of the one picked, see components/StoryLight.svelte. It is kept while the app
// is open, so coming back to the page finds the story where it was left.

import { api, errorText, type Connectable, type LightTold } from "./api";

class StoryLight {
  // Whether the tab is the one shown.
  on = $state(false);
  all = $state.raw<Connectable[] | null>(null);
  problem = $state("");
  typed = $state("");
  picked = $state.raw<Connectable | null>(null);
  told = $state.raw<LightTold | null>(null);
  // Why the one picked could not be told.
  why = $state("");
  working = $derived(!!this.picked && !this.told && !this.why);
  #asked = 0;
  // What was told while the app is open, so a story is never worked out twice. A
  // brief still being made changes, so its stories are told again.
  #kept = new Map<string, LightTold>();

  load = (): Promise<void> =>
    api
      .lightStories()
      .then((all) => {
        this.all = all;
        this.problem = "";
        if (!this.picked && all.length > 0) void this.pick(all[0]);
      })
      .catch((e) => void (this.problem = errorText(e)));

  // pick shows another story. An answer for one picked before is dropped.
  pick(of: Connectable): Promise<void> {
    const ticket = ++this.#asked;
    this.picked = of;
    this.told = null;
    this.why = "";
    const key = `${of.brief}/${of.story}`;
    const kept = this.#kept.get(key);
    if (kept) {
      this.told = kept;
      return Promise.resolve();
    }
    return api
      .storyLight(of.brief, of.story)
      .then((told) => {
        if (of.brief !== this.all?.[0]?.brief) this.#kept.set(key, told);
        if (ticket === this.#asked) this.told = told;
      })
      .catch((e) => {
        if (ticket === this.#asked) this.why = errorText(e);
      });
  }

  again = (): Promise<void> => (this.picked ? this.pick(this.picked) : Promise.resolve());
}

export const sameStory = (a: Connectable | null, b: Connectable): boolean => a?.brief === b.brief && a.story === b.story;
export const storyLight = new StoryLight();
