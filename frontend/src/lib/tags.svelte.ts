// The tags as the app shows them, read once the window opens and again
// after every act on them, so the drafts on Today, their @ list and the
// Tags page all read the same list, see lib/tags.ts and tags.go.

import { api, errorText, type TagsPage } from "./api";
import { toasts } from "./toast.svelte";

class TagsState {
  now = $state<TagsPage | null>(null);
  // A ticket on every read, so an answer older than one shown is
  // dropped.
  private asked = 0;

  load(): Promise<void> {
    const ticket = ++this.asked;
    return api
      .tags()
      .then((p) => {
        if (ticket === this.asked) this.now = p;
      })
      .catch((e) => {
        if (ticket === this.asked) toasts.say("tags", errorText(e), { report: true });
      });
  }

  // The tags kept, empty before the first read.
  get kept() {
    return this.now?.tags ?? [];
  }
}

export const tags = new TagsState();
