import { describe, expect, test } from "vitest";

// The spec says every text colour has a contrast of at least 4.5 to 1 on
// every ground it sits on, in both themes. A colour that misses it is
// still a colour on screen, nothing breaks, so only a test notices: the
// words of a button that cannot be pressed were once ink at 45 %, about
// 3.4 to 1, and white on the dark theme's red about 3.1 to 1.
// Vitest hands a stylesheet over empty, ?raw too, unless the config lets
// it through, see test.css in vite.config.ts.
const css = Object.values(
  import.meta.glob("../app.css", {
    query: "?raw",
    import: "default",
    eager: true,
  }) as Record<string, string>,
)[0];

// The custom properties of the first rule that starts with head.
function tokens(head: string): Map<string, string> {
  const start = css.indexOf(head);
  expect(start, head).toBeGreaterThanOrEqual(0);
  const body = css.slice(css.indexOf("{", start) + 1, css.indexOf("}", start));
  return new Map(
    [...body.matchAll(/(--[a-z0-9-]+):\s*([^;]+);/g)].map((m) => [
      m[1],
      m[2].trim(),
    ]),
  );
}

function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

const light = tokens(":root {");
const dark = tokens(':root[data-theme="dark"] {');

// The paper, the rail, a surface, what is selected, and a button's face.
const grounds = ["--ink-0", "--ink-1", "--ink-2", "--ink-3", "--btn"];
const words = ["--text", "--muted", "--faint", "--ok", "--warn", "--err"];
// Words that only stand on one ground: a primary button at rest and under
// the pointer, and a button that removes under the pointer.
const pairs = [
  ["--on-ink", "--accent"],
  ["--on-ink", "--accent-hi"],
  ["--ink-0", "--err"],
];

describe.each([
  ["light", light],
  ["dark", dark],
])("the %s theme", (_, theme) => {
  const hex = (name: string) => {
    const value = theme.get(name);
    expect(value, name).toMatch(/^#[0-9a-f]{6}$/);
    return value!;
  };

  test.each(words.flatMap((w) => grounds.map((g) => [w, g])))(
    "%s reads at 4.5 to 1 on %s",
    (w, g) => {
      expect(contrast(hex(w), hex(g))).toBeGreaterThanOrEqual(4.5);
    },
  );

  test.each(pairs)("%s reads at 4.5 to 1 on %s", (w, g) => {
    expect(contrast(hex(w), hex(g))).toBeGreaterThanOrEqual(4.5);
  });
});

// Dark is written twice, once for the system's choice and once for the
// theme picked in Settings. The two must be one theme.
test("dark is the same theme whichever way it is chosen", () => {
  expect(tokens(':root:not([data-theme="light"]) {')).toEqual(dark);
});
