import { describe, expect, test } from "vitest";

import { onePress } from "./press";

// The buttons that start work and stop it again, as they are written.
const written = import.meta.glob(
  [
    "../components/Run.svelte",
    "../components/Dictate.svelte",
    "../components/Publish.svelte",
    "../components/Story.svelte",
    "../components/ModelCard.svelte",
    "../components/ModelList.svelte",
    "../screens/Report.svelte",
    "../screens/Settings.svelte",
    "../screens/Today.svelte",
  ],
  {
    query: "?raw",
    import: "default",
    eager: true,
  },
) as Record<string, string>;

describe("one press", () => {
  test("a click, or the keyboard, presses, and the clicks after it in a double or triple click do not", () => {
    let pressed = 0;
    const click = onePress(() => pressed++);
    click({ detail: 0 });
    expect(pressed).toBe(1);
    click({ detail: 1 });
    expect(pressed).toBe(2);
    click({ detail: 2 });
    click({ detail: 3 });
    expect(pressed).toBe(2);
  });

  test("every button that starts and stops work is pressed through it", () => {
    expect(written["../components/Run.svelte"]).toMatch(
      /<button[^>]*onclick=\{onePress\(press\)\}/,
    );
    expect(written["../components/Dictate.svelte"]).toMatch(
      /onclick=\{onePress\(\(\) => void d\.press\(\)\)\}/,
    );
    const story = written["../components/Story.svelte"];
    expect(story).toMatch(/onclick=\{onePress\(research\)\}/);
    expect(story).toMatch(/onclick=\{onePress\(redraft\)\}/);
    expect(written["../screens/Settings.svelte"]).toMatch(
      /onclick=\{onePress\(\(\) => work\.finishing \|\| connectX\(k\)\)\}/,
    );
    // The mark of a story's row, whose press the row hears.
    expect(written["../screens/Today.svelte"]).toMatch(
      /onePress\(\(\) => pressMark\(row\)\)\(e\)/,
    );
    // Cancel takes the place of Download, so the second click of a
    // double click on Download lands on it.
    expect(written["../components/ModelCard.svelte"]).toMatch(
      /onclick=\{onePress\(\(\) => work\.finishing \|\| oncancel\(\)\)\}/,
    );
    expect(written["../components/ModelList.svelte"]).toMatch(
      /onclick=\{onePress\(\(\) => void cancel\(\)\)\}/,
    );
    // Publish turns to Undo under the pointer, and Post the rest too.
    expect(written["../components/Publish.svelte"]).toMatch(
      /onclick=\{onePress\(held \? \(\) => preview\.undo\(\) : publish\)\}/,
    );
    expect(written["../components/Publish.svelte"]).toMatch(
      /onclick=\{onePress\(postAgain\)\}/,
    );
    // Pressed twice, Report would make a second report, with nothing in it
    // but the logs.
    expect(written["../screens/Report.svelte"]).toMatch(
      /onclick=\{onePress\(make\)\}/,
    );
    // No button keeps a check of its own beside it.
    for (const [file, text] of Object.entries(written))
      expect(text, file).not.toMatch(/detail (< 2|> 1)/);
  });
});
