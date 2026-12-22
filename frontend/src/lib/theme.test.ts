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

// The colour share of a over b, as color-mix in srgb paints it.
function mix(a: string, b: string, share: number): string {
  const one = (i: number) => {
    const [x, y] = [a, b].map((c) => parseInt(c.slice(i, i + 2), 16));
    return Math.round(x * share + y * (1 - share))
      .toString(16)
      .padStart(2, "0");
  };
  return `#${one(1)}${one(3)}${one(5)}`;
}

const light = tokens(":root {");
const dark = tokens(':root[data-theme="dark"] {');

// Every rule of the stylesheet with its declarations, by each selector in
// its list, the rules inside @media included. A selector written twice
// keeps its last rule, as the cascade would.
const rules = new Map<string, Map<string, string>>();
for (const m of css
  .replace(/\/\*[\s\S]*?\*\//g, "")
  .matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
  const declarations = new Map(
    [...m[2].matchAll(/([a-z-]+):\s*([^;]+);/g)].map((d) => [
      d[1],
      d[2].trim(),
    ]),
  );
  // A comma inside :not() or :has() belongs to that selector.
  for (const selector of m[1].split(/,(?![^(]*\))/))
    rules.set(selector.trim().replace(/\s+/g, " "), declarations);
}

// What a rule sets property to, as the name of the token it reads.
function reads(selector: string, property: string): string {
  const value = rules.get(selector)?.get(property);
  expect(value, `${selector} { ${property} }`).toMatch(/^var\(--[a-z0-9-]+\)$/);
  return value!.slice(4, -1);
}

// The paper, the rail, a surface, what is selected, and a button's face.
const grounds = ["--ink-0", "--ink-1", "--ink-2", "--ink-3", "--btn", "--raised"];
const words = ["--text", "--muted", "--faint", "--ok", "--warn", "--err"];
// The words of a button on its own face, as the rules of app.css paint
// them: at rest, under the pointer and pressed, and a quiet one that
// cannot be pressed, in ink 3. One with a face that cannot be pressed
// lies flat and faded, see below.
const buttons: [string, string][] = [
  ["button.primary", "button.primary"],
  ["button.primary", "button.primary:hover:not(:disabled)"],
  ["button.danger", "button"],
  ["button.danger:hover:not(:disabled)", "button.danger:hover:not(:disabled)"],
  ["button:disabled:not(:has(> .rule-frame)):not(.split > :has(~ .rule-frame))", "button"],
  [
    "button:not(.quiet, .link, .item, .mark, .danger):active:not(:disabled)",
    "button:not(.quiet, .link, .item, .mark, .danger):active:not(:disabled)",
  ],
];
const pairs = buttons.map(([w, g]) => [
  reads(w, "color"),
  reads(g, "background"),
]);

// A button that cannot be pressed lies flat on its ground, faded, its
// words in ink 3, a primary or a danger one too, as Tim asked on 19
// December 2026.
test.each([
  "button:not(.quiet, .link, .item, .mark):disabled:not(:has(> .rule-frame)):not(.split > :has(~ .rule-frame))",
  "button.primary:disabled:not(:has(> .rule-frame)):not(.split > :has(~ .rule-frame))",
])("%s has no face", (selector) => {
  expect(rules.get(selector)?.get("background")).toBe("transparent");
  expect(reads(selector, "border-color")).toBe("--line");
  expect(reads(selector, "opacity")).toBe("--disabled");
});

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

  // The icon at the end of a story's row says where it came from. It is a
  // picture and no word, so 3 to 1 holds it, on a row and on the one open.
  const kinds = ["--news", "--data", "--bookmark"];
  test.each(kinds.flatMap((k) => ["--ink-1", "--rail-on"].map((g) => [k, g])))("%s reads at 3 to 1 on %s", (k, g) => {
    expect(contrast(hex(k), hex(g))).toBeGreaterThanOrEqual(3);
  });

  // The disc of a story not done yet is brighter than the one under a
  // mark at work or in line, whose strokes and number would not read on
  // it: the number at 4.5 to 1, the strokes at 3 to 1 on a row. On the
  // open row in light they are a little under, and there Research and
  // Draft on the pane say the work too.
  test.each(kinds)("a mark in %s at work or in line reads", (k) => {
    const share = (name: string) => parseFloat(theme.get(name)!) / 100;
    expect(share("--disc")).toBeGreaterThan(share("--disc-faint"));
    const number = mix(hex("--muted"), hex("--text"), 0.5);
    for (const [g, least] of [["--ink-1", 3], ["--rail-on", 2.6]] as const) {
      const disc = mix(hex(k), hex(g), share("--disc-faint"));
      expect(contrast(hex(k), disc)).toBeGreaterThanOrEqual(least);
      expect(contrast(number, disc)).toBeGreaterThanOrEqual(4.5);
    }
  });

  // The tick of a story done wears the ground of the rows, and reads on
  // the full disc as a picture does. So does the dot of a story
  // researched before, on the tinted disc, in dark. In light the disc
  // cannot be dark enough for that and still tell from the one of a story
  // done, so the dot is held to 2 to 1.
  test.each(kinds)("the tick and the dot on a mark in %s read", (k) => {
    const ground = hex("--ink-1");
    expect(contrast(ground, hex(k))).toBeGreaterThanOrEqual(3);
    const disc = mix(hex(k), ground, parseFloat(theme.get("--disc")!) / 100);
    expect(contrast(ground, disc)).toBeGreaterThanOrEqual(theme === light ? 2 : 3);
  });

  // The page on screen in the sidebar holds only its icon and its name.
  test.each([
    ["--text", "--rail-on"],
    ["--muted", "--rail-on"],
  ])("%s reads at 4.5 to 1 on %s", (w, g) => {
    expect(contrast(hex(w), hex(g))).toBeGreaterThanOrEqual(4.5);
  });

  test.each(pairs)("%s reads at 4.5 to 1 on %s", (w, g) => {
    expect(contrast(hex(w), hex(g))).toBeGreaterThanOrEqual(4.5);
  });
});

// Dark is written twice, once for the system's choice and once for the
// theme picked in Settings. The two must be one theme.
// A toast is a red of its own in each theme, so its words are held to
// that red at 4.5 to 1, and its mark, which is no text, at 3 to 1.
test.each([
  ["light", light],
  ["dark", dark],
])("a toast's words and mark read on the red of a toast in %s", (_, theme) => {
  expect(contrast(theme.get("--on-toast")!, theme.get("--toast")!)).toBeGreaterThanOrEqual(4.5);
  expect(contrast(theme.get("--toast-mark")!, theme.get("--toast")!)).toBeGreaterThanOrEqual(3);
});

test("dark is the same theme whichever way it is chosen", () => {
  expect(tokens(':root:not([data-theme="light"]) {')).toEqual(dark);
});
