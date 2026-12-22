import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { Drag } from "./drag.svelte";

// The window as the drag hears it, and the next frame, which comes when
// the test says so.
let win: EventTarget;
let frame: (() => void) | undefined;
beforeEach(() => {
  win = new EventTarget();
  vi.stubGlobal("window", win);
  vi.stubGlobal("requestAnimationFrame", (f: () => void) => (frame = f));
});
afterEach(() => vi.unstubAllGlobals());

// A pill 100 px wide at 10, 20, and what the hand does to it.
const took: number[] = [];
const pill = {
  getBoundingClientRect: () => ({ left: 10, top: 20, width: 100, height: 24 }),
  setPointerCapture: (id: number) => took.push(id),
} as unknown as HTMLElement;
const down = (x: number, y: number, button = 0) => ({ button, clientX: x, clientY: y, currentTarget: pill }) as unknown as PointerEvent;
const send = (type: string, over: object = {}) => {
  const e = Object.assign(new Event(type, { cancelable: true }), over);
  win.dispatchEvent(e);
  return e;
};
const to = (x: number, y: number) => send("pointermove", { clientX: x, clientY: y, pointerId: 7 });

function held(lifts = true) {
  took.length = 0;
  const did: string[] = [];
  const drag = new Drag<{ id: string }>({
    lifts: () => lifts,
    follow: (h) => did.push(`${h.id} at ${h.x} ${h.y}`),
    drop: (h) => did.push(`drop ${h.id}`),
    click: (h) => did.push(`click ${h.id}`),
    off: () => did.push("off"),
  });
  return { drag, did };
}

describe("a drag", () => {
  test("a press that moves less than 4 px is a click, and the pointer is not taken", () => {
    const { drag, did } = held();
    drag.start(down(30, 30), { id: "a" });
    to(33, 30);
    expect(drag.held?.moved).toBe(false);
    send("pointerup");
    expect(did).toEqual(["click a"]);
    expect(took).toEqual([]);
    expect(drag.held).toBe(null);
    expect(drag.dropped).toBe(false);
  });

  test("from 4 px on it takes the pointer once, follows the hand, and is let go of", () => {
    const { drag, did } = held();
    drag.start(down(30, 32), { id: "a" });
    expect(drag.held).toMatchObject({ dx: 20, dy: 12, width: 100, height: 24 });
    to(34, 32);
    to(90, 80);
    expect(took).toEqual([7]);
    send("pointerup");
    expect(did).toEqual(["a at 34 32", "a at 90 80", "drop a"]);
    // Nothing follows an empty hand.
    to(200, 200);
    expect(did).toHaveLength(3);
  });

  test("the click its let go sends is none of the hand's, and the next one is", () => {
    const { drag } = held();
    drag.start(down(30, 30), { id: "a" });
    to(60, 60);
    send("pointerup");
    expect(drag.dropped).toBe(true);
    frame!();
    expect(drag.dropped).toBe(false);
  });

  test("Escape calls it off, nothing else reads the key, and the let go after it is no click", () => {
    const { drag, did } = held();
    drag.start(down(30, 30), { id: "a" });
    to(60, 60);
    const read = vi.fn();
    win.addEventListener("keydown", read);
    expect(send("keydown", { key: "Escape" }).defaultPrevented).toBe(true);
    expect(read).not.toHaveBeenCalled();
    expect(drag.held).toBe(null);
    to(90, 90);
    send("pointerup");
    expect(drag.dropped).toBe(true);
    expect(did).toEqual(["a at 60 60", "off"]);
    // The hand is empty, so the key is Today's again.
    expect(send("keydown", { key: "Escape" }).defaultPrevented).toBe(false);
    expect(read).toHaveBeenCalledOnce();
  });

  test("Escape on a press that has not moved is not the drag's", () => {
    const { drag } = held();
    drag.start(down(30, 30), { id: "a" });
    expect(send("keydown", { key: "Escape" }).defaultPrevented).toBe(false);
    expect(drag.held?.id).toBe("a");
  });

  test("the system taking the pointer away calls it off", () => {
    const { drag, did } = held();
    drag.start(down(30, 30), { id: "a" });
    to(60, 60);
    send("pointercancel");
    send("pointerup");
    expect(did).toEqual(["a at 60 60", "off"]);
    expect(drag.held).toBe(null);
  });

  test("what cannot be dragged is clicked, however far the press goes", () => {
    const { drag, did } = held(false);
    drag.start(down(30, 30), { id: "a" });
    to(90, 90);
    expect(drag.held?.moved).toBe(false);
    send("pointerup");
    expect(did).toEqual(["click a"]);
  });

  test("only the main button holds", () => {
    const { drag } = held();
    drag.start(down(30, 30, 2), { id: "a" });
    expect(drag.held).toBe(null);
  });
});

// A drag written where it was needed was copied twice before there was
// this one. A press that must move before it counts is a Drag. An edge
// that sizes from its first pixel, as the story pane's does, is not one.
test("no component keeps a drag of its own", () => {
  const files = import.meta.glob("../**/*.svelte", { query: "?raw", import: "default", eager: true }) as Record<string, string>;
  const own = Object.entries(files).flatMap(([f, code]) => code.match(/setPointerCapture/g)?.map(() => f) ?? []);
  expect(own).toEqual(["../screens/Today.svelte"]);
});
