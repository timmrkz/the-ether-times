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
// A Svelte file is read as text, since what it renders is only known once
// it runs. Its markup is read tag by tag, every attribute by its name,
// with what is between braces or quotes skipped, so a title inside an
// expression or a string is no attribute.
const files = import.meta.glob(["../**/*.svelte", "../**/*.ts", "!../**/*.test.ts"], {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

// What may carry a title that shows nothing on hover. A frame's title is
// what a screen reader calls it, and under the pointer is the frame's own
// page, never the frame. Confirm and Bar take a title as the words of
// their head, which they draw.
const allowed = new Set(["iframe", "Confirm", "Bar"]);

// Where a quoted string or a template starting at i ends, past its
// closing quote. A template's ${...} is read as braces.
function pastString(text: string, i: number): number {
  const quote = text[i];
  for (let j = i + 1; j < text.length; j++) {
    if (text[j] === "\\") j++;
    else if (text[j] === quote) return j + 1;
    else if (quote === "`" && text[j] === "$" && text[j + 1] === "{") j = pastBraces(text, j + 1) - 1;
  }
  return text.length;
}

// Where the braces opening at i close, past the closing one, with the
// strings inside them skipped.
function pastBraces(text: string, i: number): number {
  let depth = 0;
  for (let j = i; j < text.length; j++) {
    const c = text[j];
    if (c === '"' || c === "'" || c === "`") j = pastString(text, j) - 1;
    else if (c === "{") depth++;
    else if (c === "}" && --depth === 0) return j + 1;
  }
  return text.length;
}

// The markup of a Svelte file: what is left once its scripts, its style
// and its comments are taken out.
function markup(source: string): string {
  return source
    .replace(/<script\b[\s\S]*?<\/script>/g, "")
    .replace(/<style\b[\s\S]*?<\/style>/g, "")
    .replace(/<!--[\s\S]*?-->/g, "");
}

// Every tag of the markup with the names of its attributes: name= or
// name alone, and {name}, the shorthand of name={name}.
function tags(source: string): { tag: string; attributes: string[] }[] {
  const text = markup(source);
  const found: { tag: string; attributes: string[] }[] = [];
  for (let i = 0; i < text.length; i++) {
    if (text[i] === "{") {
      i = pastBraces(text, i) - 1;
      continue;
    }
    const open = /^<([A-Za-z][\w.:-]*)/.exec(text.slice(i, i + 80));
    if (!open) continue;
    const attributes: string[] = [];
    let j = i + open[0].length;
    while (j < text.length && text[j] !== ">") {
      const c = text[j];
      if (c === "{") {
        // {name} alone is the shorthand of name={name}, and after an =
        // it is a value.
        const end = pastBraces(text, j);
        const inside = text.slice(j + 1, end - 1).trim();
        const value = /=\s*$/.test(text.slice(i, j));
        if (!value && /^[A-Za-z_$][\w$]*$/.test(inside)) attributes.push(inside);
        j = end;
      } else if (c === '"' || c === "'") {
        j = pastString(text, j);
      } else if (/[A-Za-z:_@-]/.test(c)) {
        const name = /^[A-Za-z:_@-][\w:.|-]*/.exec(text.slice(j))![0];
        attributes.push(name);
        j += name.length;
      } else {
        j++;
      }
    }
    found.push({ tag: open[1], attributes });
    i = j;
  }
  return found;
}

describe("no hover text", () => {
  it("reads the attributes of a tag, and nothing in an expression or a string", () => {
    expect(tags(`<button title="Go" onclick={() => go()}>Go</button>`)).toEqual([{ tag: "button", attributes: ["title", "onclick"] }]);
    expect(tags(`<span {title} class:on={a > b}>x</span>`)).toEqual([{ tag: "span", attributes: ["title", "class:on"] }]);
    expect(tags(`<input bind:this={title} />`)).toEqual([{ tag: "input", attributes: ["bind:this"] }]);
    expect(tags(`<b aria-label={\`\${n} titles\`} data-x="title=no">{a < b ? "<i title=1>" : ""}</b>`)).toEqual([
      { tag: "b", attributes: ["aria-label", "data-x"] },
    ]);
    expect(tags(`<script>const a = "<p title='x'>";</script><Mark label="Done" />`)).toEqual([{ tag: "Mark", attributes: ["label"] }]);
  });

  it("finds the app's tags, so it reads them at all", () => {
    const all = Object.entries(files).filter(([file]) => file.endsWith(".svelte"));
    expect(all.length).toBeGreaterThan(20);
    expect(all.flatMap(([, text]) => tags(text)).length).toBeGreaterThan(500);
  });

  it("puts a title on no element", () => {
    const titled = Object.entries(files)
      .filter(([file]) => file.endsWith(".svelte"))
      .flatMap(([file, text]) =>
        tags(text)
          .filter((t) => t.tag === "title" || (t.attributes.includes("title") && !allowed.has(t.tag)))
          .map((t) => `${file}: <${t.tag}>`),
      );
    expect(titled).toEqual([]);
  });

  it("sets a title from no script", () => {
    const set = Object.entries(files).filter(([, text]) => /\.title\s*=(?!=)|setAttribute\(\s*["'`]title["'`]|createElement\(\s*["'`]title["'`]/.test(text));
    expect(set.map(([file]) => file)).toEqual([]);
  });
});
