import { parse } from "svelte/compiler";
import { describe, expect, it } from "vitest";

// Every control has a name in the app's log, see docs/LOGGING.md. A press
// on a control is a line of the log, and the line says which control it
// was by its data-log, its aria-label or its own words, see controlOf in
// lib/said.ts. In a part marked data-private its words are never read,
// since a story, an item or a note may stand among them, so there a
// control needs a data-log or an aria-label. Without one the line says
// "pressed button" and nobody can tell Queue from Reject, which was so
// for a third of the presses in a report of 22 December 2026.
//
// Each Svelte file is read by Svelte's own parser. What is private is
// followed from file to file: a component used inside a private part is
// private itself, with all it uses.
const files = import.meta.glob(["../**/*.svelte"], { query: "?raw", import: "default", eager: true }) as Record<string, string>;

type Node = {
  type?: string;
  name?: string;
  attributes?: Node[];
  value?: unknown;
  data?: string;
  expression?: Node;
};

const usable = new Set(["button", "a", "input", "textarea", "select"]);
const roles = new Set(["button", "link", "menuitem", "menuitemradio", "menuitemcheckbox", "option", "tab", "checkbox", "radio", "switch", "slider", "textbox", "combobox"]);

const attribute = (n: Node, name: string) => n.attributes?.find((a) => a.type === "Attribute" && a.name === name);

// The text of an attribute written out, "" for one worked out as it runs.
function written(a: Node | undefined): string {
  return Array.isArray(a?.value) ? (a.value as Node[]).map((v) => v.data ?? "").join("") : "";
}

function isControl(n: Node): boolean {
  if (n.type !== "RegularElement") return false;
  return usable.has(n.name ?? "") || roles.has(written(attribute(n, "role"))) || !!attribute(n, "contenteditable");
}

// The field of SearchField.svelte, which hands on what it is given.
const takesRest = (n: Node) => n.name === "input" && !!n.attributes?.some((a) => a.type === "SpreadAttribute" && a.expression?.name === "rest");

// Whether an element holds words, its own or worked out as it runs.
function hasWords(node: unknown): boolean {
  if (!node || typeof node !== "object") return false;
  if (Array.isArray(node)) return node.some(hasWords);
  const n = node as Node;
  if (n.type === "Text") return !!n.data?.trim();
  if (n.type === "ExpressionTag" || n.type === "RenderTag") return true;
  return Object.entries(n).some(([key, value]) => key !== "attributes" && key !== "expression" && hasWords(value));
}

const nameOf = (file: string) => file.replace(/^.*\//, "").replace(".svelte", "");

// The snippets a component draws in an inert part of its own, like the
// room Table.svelte keeps for a row's buttons.
function drawnInert(source: string): Set<string> {
  const out = new Set<string>();
  const walk = (node: unknown, inert: boolean) => {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) return node.forEach((n) => walk(n, inert));
    const n = node as Node;
    if (n.attributes) inert ||= !!attribute(n, "inert");
    if (n.type === "RenderTag" && inert) out.add((n.expression as { callee?: Node })?.callee?.name ?? "");
    for (const value of Object.values(n)) walk(value, inert);
  };
  walk(parse(source, { modern: true }).fragment, false);
  return out;
}

type Read = { nameless: string[]; needsName: string[]; uses: string[]; usesInPrivate: string[] };

// What one file holds: its controls with no name at all, those named by
// their words alone, and the components it uses, in a private part and
// not.
function read(source: string, inertOf: Map<string, Set<string>>): Read {
  const out: Read = { nameless: [], needsName: [], uses: [], usesInPrivate: [] };
  // user is the component whose snippets are read, right inside its tag.
  const walk = (node: unknown, secret: boolean, user = "") => {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) return node.forEach((n) => walk(n, secret, user));
    const n = node as Node & { start?: number };
    let within = secret;
    if (n.type === "SnippetBlock" && inertOf.get(user)?.has(n.expression?.name ?? "")) return;
    if (n.type && n.type !== "Fragment") user = n.type === "Component" ? (n.name ?? "") : "";
    if (n.attributes) {
      // What is inert takes no press, a row that only keeps a column's width.
      if (attribute(n, "inert")) return;
      within ||= !!attribute(n, "data-private");
      if (n.type === "Component") (within ? out.usesInPrivate : out.uses).push(n.name ?? "");
      // A search field gets its label from where it is used, so each use is
      // looked at in its place, but for the one of Pick, which bits-ui names.
      const control = n.name === "SearchField" ? !n.attributes.some((a) => a.type === "SpreadAttribute") : isControl(n) && !takesRest(n);
      if (control && !attribute(n, "data-log") && !attribute(n, "aria-label")) {
        const at = `<${n.name}> on line ${source.slice(0, n.start).split("\n").length}`;
        const words = n.name !== "input" && n.name !== "textarea" && hasWords((n as { fragment?: unknown }).fragment);
        if (within || !words) out.nameless.push(at);
        else out.needsName.push(at);
      }
    }
    for (const value of Object.values(n)) walk(value, within, user);
  };
  walk(parse(source, { modern: true }).fragment, false);
  return out;
}

// Every control the log could not name, as file: <tag> on line n.
function unnamed(sources: Record<string, string>): string[] {
  const inertOf = new Map(Object.entries(sources).map(([file, source]) => [nameOf(file), drawnInert(source)]));
  const all = new Map(Object.entries(sources).map(([file, source]) => [nameOf(file), read(source, inertOf)]));
  const secret = new Set<string>();
  const follow = (name: string) => {
    const file = all.get(name);
    if (!file || secret.has(name)) return;
    secret.add(name);
    [...file.uses, ...file.usesInPrivate].forEach(follow);
  };
  for (const file of all.values()) file.usesInPrivate.forEach(follow);
  return [...all].flatMap(([name, file]) => [...file.nameless, ...(secret.has(name) ? file.needsName : [])].map((at) => `${name}: ${at}`));
}

describe("every control has a name in the log", () => {
  it("finds a control the log could not name, and none it could", () => {
    const story = `<script></script>\n<button><i></i></button><button>Queue</button><button data-log="Queue">Queue</button><a aria-label="Close" href="x"></a>`;
    // Its words are its name, until something round it is private.
    expect(unnamed({ "Story.svelte": story })).toEqual(["Story: <button> on line 2"]);
    expect(unnamed({ "Story.svelte": story, "Today.svelte": `<div data-private><Pane /></div>`, "Pane.svelte": `<Story />` })).toEqual([
      "Story: <button> on line 2",
      "Story: <button> on line 2",
    ]);
    expect(unnamed({ "A.svelte": `<div data-private><button>Yes</button></div><div inert><button></button></div>` })).toEqual(["A: <button> on line 1"]);
    // A snippet drawn where nothing takes a press needs no name, one drawn
    // elsewhere does.
    const table = `<script></script><tr inert><td>{@render room()}</td></tr><tr><td>{@render acts()}</td></tr>`;
    const page = `<Table>{#snippet room()}<button></button>{/snippet}\n{#snippet acts()}<button></button>{/snippet}</Table>`;
    expect(unnamed({ "Table.svelte": table, "A.svelte": page })).toEqual(["A: <button> on line 2"]);
    expect(unnamed({ "A.svelte": `<div role="tab"></div><SearchField /><input {...rest} /><textarea></textarea>` })).toEqual([
      "A: <div> on line 1",
      "A: <SearchField> on line 1",
      "A: <textarea> on line 1",
    ]);
  });

  it("reads the app's files at all", () => {
    expect(Object.keys(files).length).toBeGreaterThan(20);
  });

  it("names no control of the app by nothing", () => {
    expect(unnamed(files)).toEqual([]);
  });
});
