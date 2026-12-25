// The tags as the app shows them, read once the window opens and again
// after every act on them, so the drafts on Today, their @ list and the
// Tags page all read the same list, see lib/tags.ts and tags.go.

import { api, errorText, type TagsPage } from "./api";
import type { TagsTab } from "./tags";
import { toasts } from "./toast.svelte";

class TagsState {
  now = $state<TagsPage | null>(null);
  // The tab the Tags page shows, kept outside it, so the page opens as it
  // was left, as Sources does.
  tab = $state<TagsTab>("tags");
  // Why they could not be read yet, which the page says in its place
  // while it has none to show.
  problem = $state("");
  // A ticket on every read, so an answer older than one shown is
  // dropped.
  private asked = 0;

  // onPage is an ask of the Tags page, which says itself that nothing
  // could be read. Any other failure is a toast, since the drafts on
  // Today go without their tags then.
  load(onPage = false): Promise<void> {
    const ticket = ++this.asked;
    return api
      .tags()
      .then((p) => {
        if (ticket !== this.asked) return;
        this.now = p;
        this.problem = "";
      })
      .catch((e) => {
        if (ticket !== this.asked) return;
        if (!this.now) this.problem = errorText(e);
        if (this.now || !onPage) toasts.say("tags", errorText(e), { report: true });
      });
  }

  // The tags kept, empty before the first read.
  get kept() {
    return this.now?.tags ?? [];
  }
}

export const tags = new TagsState();
