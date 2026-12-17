import { describe, expect, it } from "vitest";

// A list's trigger is not pressed smaller. A list opens on the press, and
// bits-ui measures the trigger with its transform to place the list and to
// hand it the trigger's width as its least. Pressed at 97 % for 80 ms, the
// trigger was measured smaller on every frame of the press and back again
// on the release, so a list whose names are narrower than its trigger, the
// Channel list on Updates, changed width inside the ResizeObserver that
// placed it, and WebKit logged "ResizeObserver loop completed with
// undelivered notifications" once a frame, issue 185.
//
// So no rule of app.css that moves a pressed button may reach a trigger,
// which is a button of the class pick, see Pick.svelte.
const css = Object.values(
  import.meta.glob("../app.css", {
    query: "?raw",
    import: "default",
    eager: true,
  }) as Record<string, string>,
)[0];

// Every rule of the stylesheet as its selector and its declarations,
// those inside an @media too. Comments are taken out first.
function rules(text: string): { selector: string; body: string }[] {
  const bare = text.replace(/\/\*[\s\S]*?\*\//g, "");
  return [...bare.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({ selector: m[1].trim(), body: m[2] }));
}

// The selectors of a list, split at the commas outside any brackets, so
// the commas of a :not() stay in their selector.
function selectors(list: string): string[] {
  const out = [""];
  let depth = 0;
  for (const c of list) {
    if (c === "(") depth++;
    if (c === ")") depth--;
    if (c === "," && depth === 0) out.push("");
    else out[out.length - 1] += c;
  }
  return out.map((s) => s.trim());
}

// Whether one selector of a list can match a pressed trigger: it is
// pressed, it is a button, and it does not leave the class pick out.
function reachesTrigger(selector: string): boolean {
  if (!/:active\b/.test(selector) || !/^button\b/.test(selector)) return false;
  const left = [...selector.matchAll(/:not\(([^)]*)\)/g)].flatMap((m) => m[1].split(",").map((s) => s.trim()));
  return !left.includes(".pick");
}

describe("a list's trigger when pressed", () => {
  const moved = rules(css).filter((r) => /(^|;|\s)(transform|scale|translate)\s*:/.test(r.body));

  it("finds the press of a button", () => {
    expect(moved.some((r) => /:active\b/.test(r.selector))).toBe(true);
  });

  it("is not moved by the press, so the list is placed against the trigger as it stands", () => {
    const reach = moved.flatMap((r) => selectors(r.selector).filter(reachesTrigger));
    expect(reach).toEqual([]);
  });
});
