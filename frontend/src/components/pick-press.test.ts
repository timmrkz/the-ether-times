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
// So no rule that moves a pressed element may reach a trigger, which is a
// button of the class pick, see Pick.svelte: none in app.css, and none in
// the style of Pick.svelte itself.
const sheets = import.meta.glob(["../app.css", "./Pick.svelte"], {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

// The stylesheet of a file: a .css file whole, and a Svelte file's <style>.
function style(file: string, text: string): string {
  if (file.endsWith(".css")) return text;
  return text.match(/<style[^>]*>([\s\S]*?)<\/style>/)?.[1] ?? "";
}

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

// The last compound of a selector, the element it styles, split at the
// combinators outside any brackets, so a :not() stays whole.
function last(selector: string): string {
  let depth = 0;
  let from = 0;
  for (let i = 0; i < selector.length; i++) {
    const c = selector[i];
    if (c === "(") depth++;
    if (c === ")") depth--;
    if (depth === 0 && /[\s>~+]/.test(c)) from = i + 1;
  }
  return selector.slice(from);
}

// Whether one selector of a list can match a pressed trigger: it is
// pressed, it names a button or the class pick or nothing in front of the
// press, and it does not leave the class pick out.
function reachesTrigger(selector: string): boolean {
  const subject = last(selector);
  if (!/:active\b/.test(subject)) return false;
  if (!/^(button\b|\.pick\b|:active\b|\*)/.test(subject)) return false;
  const left = [...subject.matchAll(/:not\(([^)]*)\)/g)].flatMap((m) => m[1].split(",").map((s) => s.trim()));
  return !left.includes(".pick");
}

describe("a list's trigger when pressed", () => {
  const moved = Object.entries(sheets).flatMap(([file, text]) =>
    rules(style(file, text))
      .filter((r) => /(^|;|\s)(transform|scale|translate|rotate)\s*:/.test(r.body))
      .map((r) => ({ ...r, file })),
  );

  it("reads app.css and Pick.svelte", () => {
    expect(Object.keys(sheets).map((f) => f.split("/").pop())).toEqual(["app.css", "Pick.svelte"]);
  });

  it("finds the press of a button", () => {
    expect(moved.some((r) => /:active\b/.test(r.selector))).toBe(true);
  });

  it("is not moved by the press, so the list is placed against the trigger as it stands", () => {
    const reach = moved.flatMap((r) => selectors(r.selector).filter(reachesTrigger).map((s) => `${r.file}: ${s}`));
    expect(reach).toEqual([]);
  });
});
