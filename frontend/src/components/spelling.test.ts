import { parse } from "svelte/compiler";
import { expect, it } from "vitest";

// A field that says nothing of spellcheck is checked for spelling, so a new
// one for links, handles or names would stand on red dots for good. Each
// field for text says yes or no itself: a no on the page does not reach
// them in every engine, Chromium 161 among them.
const files = import.meta.glob("../**/*.svelte", { query: "?raw", import: "default", eager: true }) as Record<string, string>;

type Node = { name?: string; attributes?: { type?: string; name?: string; value?: unknown }[] };

// The type of an input written out, "" where it is worked out or not said.
const typeOf = (n: Node) => (n.attributes?.find((a) => a.name === "type")?.value as { data?: string }[] | undefined)?.[0]?.data ?? "";

// Fields nobody writes words in, which no engine checks.
const wordless = new Set(["number", "password", "checkbox", "radio", "range", "file", "color"]);

function silent(file: string, source: string): string[] {
  const found: string[] = [];
  const walk = (node: unknown) => {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) return node.forEach(walk);
    const n = node as Node;
    const says = (name: string) => n.attributes?.some((a) => a.type === "Attribute" && a.name === name);
    const field = n.name === "textarea" || (n.name === "input" && !wordless.has(typeOf(n))) || says("contenteditable");
    if (Array.isArray(n.attributes) && field && !says("spellcheck")) found.push(`${file}: <${n.name}>`);
    for (const value of Object.values(n)) walk(value);
  };
  walk(parse(source, { modern: true }).fragment);
  return found;
}

it("finds a field that says nothing of spelling", () => {
  expect(silent("a", `<input /><input type="text" /><textarea></textarea><p contenteditable="true"></p>`)).toEqual(["a: <input>", "a: <input>", "a: <textarea>", "a: <p>"]);
  expect(silent("a", `<input spellcheck="false" /><textarea spellcheck={yes}></textarea><input type="number" /><p></p>`)).toEqual([]);
});

it("has every field say whether its words are checked for spelling", () => {
  expect(Object.entries(files).flatMap(([file, text]) => silent(file, text))).toEqual([]);
});
