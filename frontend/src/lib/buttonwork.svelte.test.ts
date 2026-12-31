import { describe, expect, test } from "vitest";
import { kept, shown, type Work } from "./buttonwork.svelte";

// A button whose state a test sets, one after the other, as ButtonWork
// reads them.
function button(now: Work<string>) {
  let last = kept(null, now);
  const says = () => {
    const { face, on, fraction } = shown(last, now);
    return [face, on, fraction];
  };
  return {
    // What the button says and what its rule is handed. It is the same
    // before the state was taken in and after, so nothing wrong shows for a
    // frame.
    is(next: Work<string>) {
      now = next;
      const first = says();
      last = kept(last, now);
      expect(says()).toEqual(first);
      return first;
    },
    // The rule says its line has gone.
    ends() {
      if (!now.busy) last = null;
      return says();
    },
    finishing: () => shown(last, now).finishing,
  };
}

const rest = { busy: false, face: "Collect" };

describe("the work behind a button", () => {
  // Publish went from four fifths to Sent in one step, Collect and Research
  // the same way, found by Tim on 30 December 2026.
  test("keeps its word until its rule filled and ended, and only then says the next", () => {
    const b = button(rest);
    expect(b.is({ busy: true, fraction: 0.8, face: "Writing" })).toEqual(["Writing", true, 0.8]);
    expect(b.is({ busy: false, fraction: -1, face: "Collect" })).toEqual(["Writing", false, 1]);
    expect(b.finishing()).toBe(true);
    // What the state says meanwhile waits too.
    expect(b.is({ busy: false, fraction: -1, face: "Continue" })).toEqual(["Writing", false, 1]);
    expect(b.ends()).toEqual(["Continue", false, -1]);
    expect(b.finishing()).toBe(false);
  });

  test("fills no rule of work that stopped or failed, nor of work nobody could measure", () => {
    const b = button(rest);
    b.is({ busy: true, fraction: 0.4, face: "Stopping" });
    expect(b.is({ busy: false, cut: true, face: "Continue" })).toEqual(["Stopping", false, -1]);
    expect(b.ends()).toEqual(["Continue", false, -1]);
    b.is({ busy: true, face: "Connecting" });
    expect(b.is({ busy: false, face: "Connect" })).toEqual(["Connecting", false, -1]);
    expect(b.ends()).toEqual(["Connect", false, -1]);
  });

  test("goes on with new work begun before its rule had ended, which that end leaves alone", () => {
    const b = button(rest);
    b.is({ busy: true, fraction: 0.9, face: "Writing" });
    b.is(rest);
    expect(b.is({ busy: true, fraction: 0, face: "Collecting" })).toEqual(["Collecting", true, 0]);
    expect(b.ends()).toEqual(["Collecting", true, 0]);
    expect(b.is(rest)).toEqual(["Collecting", false, 1]);
  });

  // Download pressed, another model chosen while it said Starting, and the
  // start failed: with no rule left to say it ended, the button said
  // Starting for good.
  test("whose rule is not on the page has nothing to finish either", () => {
    const work = { busy: true, face: "Starting" };
    expect(kept(work, { busy: false, face: "Download" }, false)).toBe(null);
    expect(kept(work, { busy: false, face: "Download" }, true)).toBe(work);
    expect(kept(null, work, false)).toBe(work);
  });

  test("turned to something else, or never seen at work, has nothing to finish", () => {
    const b = button({ ...rest, of: "today" });
    b.is({ busy: true, fraction: 0.5, of: "today", face: "Sending" });
    expect(b.is({ busy: false, of: "yesterday", face: "Not sent" })).toEqual(["Not sent", false, -1]);
    expect(b.is({ busy: false, of: "today", face: "Sent" })).toEqual(["Sent", false, -1]);
    expect(b.finishing()).toBe(false);
  });
});

// "And then actually doing the same with the collect button and wherever else
// it's broken", Tim on 31 December 2026. So a new button with work goes this
// way too, or its rule stands here with why it has no last word to wait with.
const noLastWord: Record<string, string> = {
  "Dictate.svelte <Rule on={d.listening || d.hearing || writing} />": "an icon, which says nothing",
  "Report.svelte <Rule on={attaching} />": "the paperclip, which says nothing",
  "ModelList.svelte <Rule fraction={share(mine)} />": "every model listed is on this Mac, so no row has a Download",
  "ModelList.svelte <Rule on={asked === model.name} />": "the same",
};

test("every button with work shows its rule this way", () => {
  const files = import.meta.glob(["../components/*.svelte", "../screens/*.svelte"], { query: "?raw", import: "default", eager: true }) as Record<string, string>;
  const own = Object.entries(files).flatMap(([path, source]) => {
    const name = path.split("/").pop()!;
    const rules = source.match(/<Rule\b[^>]*>|<Split\b[\s\S]*?\n\s*>/g) ?? [];
    return rules.filter((r) => !/\{\.\.\.(\w+\.)?rule\}|rule=\{\w+\.rule\}/.test(r)).map((r) => `${name} ${r}`);
  });
  expect(own.sort()).toEqual(Object.keys(noLastWord).sort());
});
