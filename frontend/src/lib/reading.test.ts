import { describe, expect, test } from "vitest";

import { keepLook, readLook } from "./reading";

// The look of the reading time is kept between runs, starts as the
// numbers, and a storage that fails or holds something else forgets it.
describe("the look of the reading time", () => {
  test("is kept and read back", () => {
    const kept = new Map<string, string>();
    const store = { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) };
    expect(readLook(store)).toBe("numbers");
    keepLook("pill", store);
    expect(readLook(store)).toBe("pill");
    keepLook("numbers", store);
    expect(readLook(store)).toBe("numbers");
  });

  test("starts as the numbers when nothing or something else is kept", () => {
    expect(readLook(null)).toBe("numbers");
    expect(readLook({ getItem: () => "bar" })).toBe("numbers");
    expect(
      readLook({
        getItem: () => {
          throw new Error("no storage");
        },
      }),
    ).toBe("numbers");
    expect(() =>
      keepLook("pill", {
        setItem: () => {
          throw new Error("full");
        },
      }),
    ).not.toThrow();
  });
});
