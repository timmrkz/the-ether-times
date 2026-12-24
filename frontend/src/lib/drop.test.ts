import { describe, expect, test } from "vitest";
import { dropStays, takesWords } from "./drop";

// What a drag is over, as the page has it.
const over = (what: object) => what as unknown as EventTarget;

describe("a drop on the app", () => {
  test.each([
    ["the page", { tagName: "DIV", isContentEditable: false }, false],
    ["nothing", null, false],
    ["a note", { tagName: "TEXTAREA", readOnly: false, disabled: false, type: "textarea" }, true],
    ["a note only read", { tagName: "TEXTAREA", readOnly: true, disabled: false, type: "textarea" }, false],
    ["the search", { tagName: "INPUT", readOnly: false, disabled: false, type: "search" }, true],
    ["a field that takes nothing now", { tagName: "INPUT", readOnly: false, disabled: true, type: "text" }, false],
    ["a switch", { tagName: "INPUT", readOnly: false, disabled: false, type: "checkbox" }, false],
    ["a draft's words", { tagName: "DIV", isContentEditable: true }, true],
    ["the text of a draft", { parentElement: { tagName: "DIV", isContentEditable: true } }, true],
    ["the text of the page", { parentElement: { tagName: "P", isContentEditable: false } }, false],
  ])("on %s", (_, at, takes) => {
    expect(takesWords(at && over(at))).toBe(takes);
  });

  // dragged is what became of a drag of kinds over the page: whether the
  // web view was kept from it, and what the pointer says a drop would do.
  const dragged = (kinds: string[]) => {
    const e = { target: over({ tagName: "DIV" }), stopped: false, dataTransfer: { types: kinds, dropEffect: "copy" }, preventDefault: () => (e.stopped = true) };
    dropStays(e as unknown as DragEvent);
    return [e.stopped, e.dataTransfer.dropEffect];
  };
  test("a link does nothing, and a file is left to Wails, which the report window takes pictures through", () => {
    expect(dragged(["text/uri-list", "text/plain"])).toEqual([true, "none"]);
    expect(dragged(["Files"])).toEqual([true, "copy"]);
  });
});
