import { flushSync } from "svelte";
import { describe, expect, test } from "vitest";
import { keepScroll } from "./keepscroll.svelte";

// A list that stands at top, which a search narrows, as WebKit scrolls
// it: up as it gets shorter, and not back as it gets longer.
function listed(top: number, typed = "") {
  const el = { scrollTop: top } as HTMLElement;
  const at = $state({ typed, tab: "left out" });
  const end = $effect.root(() =>
    keepScroll(
      () => at.typed,
      () => el,
      () => at.tab,
    ),
  );
  flushSync();
  return {
    el,
    end,
    search: (typed: string, pulled?: number) => {
      at.typed = typed;
      flushSync();
      if (pulled !== undefined) el.scrollTop = pulled;
    },
    tab: (tab: string) => {
      at.tab = tab;
      flushSync();
    },
  };
}

describe("a list a search narrows", () => {
  test("stands where it stood once the search is empty again", () => {
    const l = listed(1500);
    l.search("kind:data", 40);
    // Another kind and words on the way keep the place it had at first.
    l.search("kind:news", 10);
    l.search("kind:news lido", 0);
    expect(l.el.scrollTop).toBe(0);
    l.search("");
    expect(l.el.scrollTop).toBe(1500);
    // And again, from where it stands now.
    l.el.scrollTop = 700;
    l.search("kind:data", 0);
    l.search("");
    expect(l.el.scrollTop).toBe(700);
    l.end();
  });

  test("keeps its place when another tab was chosen meanwhile", () => {
    const l = listed(1500);
    l.search("kind:data", 0);
    l.tab("brief");
    l.el.scrollTop = 30;
    l.search("");
    expect(l.el.scrollTop).toBe(30);
    l.end();
  });

  test("keeps its place when it opened with a search already", () => {
    const l = listed(20, "lido");
    l.search("");
    expect(l.el.scrollTop).toBe(20);
    l.end();
  });
});
