import { describe, expect, test } from "vitest";
import { hand } from "./hand";

const at = (clientX: number, clientY: number) => ({ clientX, clientY });

describe("a move of the hand", () => {
  test("the first move is the hand's, and one landing where the last did is not", () => {
    const moved = hand(() => true);
    expect(moved(at(10, 20))).toBe(true);
    // WebKit's move for the mouse leaving the window, at the same place.
    expect(moved(at(10, 20))).toBe(false);
    expect(moved(at(11, 20))).toBe(true);
    expect(moved(at(11, 20))).toBe(false);
  });

  test("no move is the hand's while another app is in front, and the first after it is", () => {
    let front = false;
    const moved = hand(() => front);
    expect(moved(at(10, 20))).toBe(false);
    expect(moved(at(30, 40))).toBe(false);
    front = true;
    // Back in front, the pointer where it was left is taken as it comes.
    expect(moved(at(30, 40))).toBe(true);
    expect(moved(at(30, 40))).toBe(false);
  });

  test("two readers of one move each take it", () => {
    const one = hand(() => true);
    const two = hand(() => true);
    expect(one(at(5, 5))).toBe(true);
    expect(two(at(5, 5))).toBe(true);
  });
});
