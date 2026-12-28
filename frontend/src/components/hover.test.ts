import { parse } from "svelte/compiler";
import { describe, expect, it } from "vitest";

// No hover text, see CLAUDE.md. A title on an element is the system's
// tooltip, the box macOS opens over whatever the pointer rests on for a
// moment, and the app once had one on nearly every control: it stood
// over the words being read, the field being typed in and the screenshot
// being taken. What a control does is in its words or its aria-label,
// and what needs explaining has an info mark, Info.svelte, opened where
// it stands. So no element of the interface has a title, no SVG has a
// <title>, and no script sets one.
//
// Each Svelte file is read by Svelte's own parser, so an attribute is
// found however it is written, title=, TITLE=, {title} or spread from
// an object written in place, and a title inside an expression or a
// string is no attribute.
const files = import.meta.glob(["../**/*.svelte", "../**/*.ts", "!../**/*.test.ts"], {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

// What may carry a title that shows nothing on hover. Confirm and Bar take
// a title as the words of their head, which they draw. A frame does not:
// macOS opened The email over the words of the preview, as Tim's picture
// of 27 December 2026 shows, so its name is its aria-label.
const allowed = new Set(["Confirm", "Bar"]);

type Node = { type?: string; name?: string; attributes?: Node[]; expression?: Node; properties?: Node[]; key?: Node; value?: unknown };

// Whether an attribute is a title: by its name, or a spread of an object
// written in place that has one.
function isTitle(a: Node): boolean {
  if (a.type === "Attribute") return a.name?.toLowerCase() === "title";
  if (a.type === "SpreadAttribute" && a.expression?.type === "ObjectExpression") {
    return (a.expression.properties ?? []).some((p) => p.key?.name === "title" || p.key?.value === "title");
  }
  return false;
}

// Every element and component of a file's markup that has a title, and
// every <title>, as file: <tag>.
function titled(file: string, source: string): string[] {
  const found: string[] = [];
  const walk = (node: unknown) => {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) return node.forEach(walk);
    const n = node as Node;
    if (n.attributes && n.name) {
      if (n.name === "title" || (n.attributes.some(isTitle) && !allowed.has(n.name))) found.push(`${file}: <${n.name}>`);
    }
    for (const value of Object.values(n)) walk(value);
  };
  walk(parse(source, { modern: true }).fragment);
  return found;
}

// A script that sets a title on an element by its name.
const setsTitle = /setAttribute(?:NS)?\(\s*(?:[^,()]+,\s*)?["'`]title["'`]|createElement(?:NS)?\(\s*(?:[^,()]+,\s*)?["'`]title["'`]/;

describe("no hover text", () => {
  it("finds a title however it is written, and none in an expression or a string", () => {
    expect(titled("a", `<button title="Go">Go</button><span {title}></span><b TITLE="x"></b><i {...{ title: "x" }}></i>`)).toEqual([
      "a: <button>",
      "a: <span>",
      "a: <b>",
      "a: <i>",
    ]);
    expect(titled("a", `<svg><title>x</title></svg><svelte:element this="p" title="x" />`)).toEqual(["a: <title>", "a: <svelte:element>"]);
    expect(titled("a", `<script>const a = "<p title='x'>";</script><input bind:this={title} aria-label={\`\${n} titles\`} />{a ? "<i title=1>" : ""}`)).toEqual([]);
    expect(titled("a", `<iframe title="The email"></iframe><Confirm title="Remove it?" /><Mark title="x" />`)).toEqual(["a: <iframe>", "a: <Mark>"]);
    expect(setsTitle.test(`el.setAttribute("title", "x")`)).toBe(true);
    expect(setsTitle.test(`el.setAttributeNS(null, 'title', "x")`)).toBe(true);
    expect(setsTitle.test(`document.createElementNS(svg, "title")`)).toBe(true);
    expect(setsTitle.test(`document.title = "x"; brief.title = t`)).toBe(false);
  });

  it("reads the app's files at all", () => {
    expect(Object.keys(files).filter((file) => file.endsWith(".svelte")).length).toBeGreaterThan(20);
  });

  it("puts a title on no element", () => {
    const found = Object.entries(files)
      .filter(([file]) => file.endsWith(".svelte"))
      .flatMap(([file, text]) => titled(file, text));
    expect(found).toEqual([]);
  });

  it("sets a title from no script", () => {
    expect(Object.entries(files).filter(([, text]) => setsTitle.test(text)).map(([file]) => file)).toEqual([]);
  });
});
